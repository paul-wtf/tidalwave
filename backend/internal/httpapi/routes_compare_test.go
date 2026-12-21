package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/config"
	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

const socialPkgKey = "httpapi_social"

var socialUserSeq atomic.Int64

func newSocialServer(t *testing.T, q db.Querier, extra map[string]string, httpClient *http.Client) *Server {
	t.Helper()
	settings, err := config.LoadFrom(func(k string) (string, bool) {
		if v, ok := extra[k]; ok {
			return v, true
		}
		switch k {
		case "TIDALWAVE_SESSION_SECRET":
			return "test-secret", true
		case "TIDALWAVE_REGISTRATION_MODE":
			return "open", true
		case "TIDALWAVE_PUBLIC_BASE_URL":
			return "http://test", true
		default:
			return "", false
		}
	})
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	return NewServer(settings, q, httpClient)
}

func seedSocialUser(t *testing.T, q db.Querier, username string, tz *string) int {
	t.Helper()
	var id int
	err := q.QueryRow(context.Background(),
		`INSERT INTO users (username, timezone) VALUES ($1, $2) RETURNING id`,
		username, tz,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert user %s: %v", username, err)
	}
	return id
}

func seedUniqueSocialUser(t *testing.T, q db.Querier, prefix string, tz *string) (int, string) {
	t.Helper()
	name := fmt.Sprintf("%s_%d", prefix, socialUserSeq.Add(1))
	return seedSocialUser(t, q, name, tz), name
}

func seedSocialListen(t *testing.T, q db.Querier, userID int, artist, track string, album *string, playedAt time.Time) {
	t.Helper()
	_, err := q.Exec(context.Background(), `
		INSERT INTO listens (user_id, track_title, track_title_raw, artist, artist_raw, album, album_raw, played_at, source)
		VALUES ($1, $2, $2, $3, $3, $4, $4, $5, 'lastfm')`,
		userID, track, artist, album, playedAt,
	)
	if err != nil {
		t.Fatalf("insert listen: %v", err)
	}
}

func authCookieFor(srv *Server, userID int) *http.Cookie {
	return &http.Cookie{
		Name:  auth.CookieName,
		Value: srv.Sessions.Encode(userID),
	}
}

func socialReq(t *testing.T, srv *Server, method, target string, userID int, body io.Reader, contentType string, validate bool) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, "http://test"+target, body)
	if userID > 0 {
		req.AddCookie(authCookieFor(srv, userID))
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	resp := rec.Result()
	if validate {
		testdb.ValidateResponse(t, req, resp)
	}
	return resp
}

func doJSONReq(t *testing.T, srv *Server, method, target string, userID int, payload any, validate bool) *http.Response {
	t.Helper()
	var body io.Reader
	ct := ""
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		body = bytes.NewReader(raw)
		ct = "application/json"
	}
	return socialReq(t, srv, method, target, userID, body, ct, validate)
}

func decodeJSON[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	defer resp.Body.Close()
	var out T
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	return out
}

func createCompareInvite(t *testing.T, srv *Server, userID int) string {
	t.Helper()
	resp := doJSONReq(t, srv, http.MethodPost, "/comparisons/invites", userID, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create invite status = %d, want 201", resp.StatusCode)
	}
	body := decodeJSON[compareInviteResponse](t, resp)
	return body.Token
}

func createComparePair(t *testing.T, srv *Server, inviterID, guestID int) int {
	t.Helper()
	token := createCompareInvite(t, srv, inviterID)
	resp := doJSONReq(t, srv, http.MethodPost, "/comparisons/invites/"+token+"/accept", guestID, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("accept invite status = %d, want 201", resp.StatusCode)
	}
	body := decodeJSON[comparePairResponse](t, resp)
	return body.ID
}

func seedArtistCounts(t *testing.T, q db.Querier, userID int, counts map[string]int, day int) {
	t.Helper()
	for artist, n := range counts {
		for i := 0; i < n; i++ {
			seedSocialListen(t, q, userID, artist, fmt.Sprintf("%s %d", artist, i), nil,
				time.Date(2026, 11, day, 10, i, 0, 0, time.UTC))
		}
	}
}

func TestComparisonsNeedASession(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)

	cases := [][2]string{
		{http.MethodGet, "/comparisons"},
		{http.MethodPost, "/comparisons/invites"},
		{http.MethodGet, "/comparisons/invites/x"},
		{http.MethodPost, "/comparisons/invites/x/accept"},
		{http.MethodDelete, "/comparisons/invites/x"},
		{http.MethodGet, "/comparisons/1"},
		{http.MethodDelete, "/comparisons/1"},
	}
	for _, tc := range cases {
		resp := doJSONReq(t, srv, tc[0], tc[1], 0, nil, false)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s status = %d, want 401", tc[0], tc[1], resp.StatusCode)
		}
	}
}

func TestCompareInviteLifecycle(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)
	alice := seedSocialUser(t, tx, "alice", nil)
	bob := seedSocialUser(t, tx, "bob", nil)

	token := createCompareInvite(t, srv, alice)
	if len(token) != 43 {
		t.Fatalf("token len = %d, want 43", len(token))
	}

	listed := decodeJSON[compareOverviewResponse](t, doJSONReq(t, srv, http.MethodGet, "/comparisons", alice, nil, true))
	if len(listed.Invites) != 1 || listed.Invites[0].Token != token || len(listed.Pairs) != 0 {
		t.Fatalf("unexpected overview: %+v", listed)
	}

	openedResp := doJSONReq(t, srv, http.MethodGet, "/comparisons/invites/"+token, bob, nil, true)
	if openedResp.StatusCode != http.StatusOK {
		t.Fatalf("open invite status = %d, want 200", openedResp.StatusCode)
	}
	opened := decodeJSON[map[string]any](t, openedResp)
	if opened["inviter"] != "alice" || opened["own"] != false {
		t.Fatalf("unexpected open invite: %+v", opened)
	}

	acceptedResp := doJSONReq(t, srv, http.MethodPost, "/comparisons/invites/"+token+"/accept", bob, nil, true)
	if acceptedResp.StatusCode != http.StatusCreated {
		t.Fatalf("accept status = %d, want 201", acceptedResp.StatusCode)
	}
	accepted := decodeJSON[comparePairResponse](t, acceptedResp)
	if accepted.Partner == nil || *accepted.Partner != "alice" {
		t.Fatalf("accepted partner = %v, want alice", accepted.Partner)
	}

	aliceList := decodeJSON[compareOverviewResponse](t, doJSONReq(t, srv, http.MethodGet, "/comparisons", alice, nil, true))
	if len(aliceList.Invites) != 0 || len(aliceList.Pairs) != 1 || *aliceList.Pairs[0].Partner != "bob" {
		t.Fatalf("unexpected alice overview: %+v", aliceList)
	}
	bobList := decodeJSON[compareOverviewResponse](t, doJSONReq(t, srv, http.MethodGet, "/comparisons", bob, nil, true))
	if len(bobList.Pairs) != 1 || *bobList.Pairs[0].Partner != "alice" {
		t.Fatalf("unexpected bob overview: %+v", bobList)
	}
}

func TestCompareInviteWorksOnlyOnce(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)
	alice := seedSocialUser(t, tx, "alice", nil)
	bob := seedSocialUser(t, tx, "bob", nil)
	carol := seedSocialUser(t, tx, "carol", nil)

	token := createCompareInvite(t, srv, alice)
	r1 := doJSONReq(t, srv, http.MethodPost, "/comparisons/invites/"+token+"/accept", bob, nil, true)
	r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("first accept = %d, want 201", r1.StatusCode)
	}

	again := doJSONReq(t, srv, http.MethodPost, "/comparisons/invites/"+token+"/accept", carol, nil, false)
	again.Body.Close()
	if again.StatusCode != http.StatusNotFound {
		t.Fatalf("second accept = %d, want 404", again.StatusCode)
	}
	get := doJSONReq(t, srv, http.MethodGet, "/comparisons/invites/"+token, carol, nil, false)
	get.Body.Close()
	if get.StatusCode != http.StatusNotFound {
		t.Fatalf("open used invite = %d, want 404", get.StatusCode)
	}
}

func TestCompareRevokedInviteAndPermissions(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)
	alice := seedSocialUser(t, tx, "alice", nil)
	bob := seedSocialUser(t, tx, "bob", nil)

	token := createCompareInvite(t, srv, alice)

	byBob := doJSONReq(t, srv, http.MethodDelete, "/comparisons/invites/"+token, bob, nil, false)
	byBob.Body.Close()
	if byBob.StatusCode != http.StatusNotFound {
		t.Fatalf("bob revoke = %d, want 404", byBob.StatusCode)
	}

	byAlice := doJSONReq(t, srv, http.MethodDelete, "/comparisons/invites/"+token, alice, nil, true)
	byAlice.Body.Close()
	if byAlice.StatusCode != http.StatusNoContent {
		t.Fatalf("alice revoke = %d, want 204", byAlice.StatusCode)
	}

	accept := doJSONReq(t, srv, http.MethodPost, "/comparisons/invites/"+token+"/accept", bob, nil, false)
	accept.Body.Close()
	if accept.StatusCode != http.StatusNotFound {
		t.Fatalf("accept revoked = %d, want 404", accept.StatusCode)
	}
	listed := decodeJSON[compareOverviewResponse](t, doJSONReq(t, srv, http.MethodGet, "/comparisons", alice, nil, true))
	if len(listed.Invites) != 0 {
		t.Fatalf("revoked invite still listed: %+v", listed.Invites)
	}
}

func TestCompareSelfAcceptAndDuplicatePairRefused(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)
	alice := seedSocialUser(t, tx, "alice", nil)
	bob := seedSocialUser(t, tx, "bob", nil)

	ownToken := createCompareInvite(t, srv, alice)
	opened := decodeJSON[map[string]any](t, doJSONReq(t, srv, http.MethodGet, "/comparisons/invites/"+ownToken, alice, nil, true))
	if opened["inviter"] != "alice" || opened["own"] != true {
		t.Fatalf("own open = %+v", opened)
	}
	selfResp := doJSONReq(t, srv, http.MethodPost, "/comparisons/invites/"+ownToken+"/accept", alice, nil, false)
	selfResp.Body.Close()
	if selfResp.StatusCode != http.StatusConflict {
		t.Fatalf("self accept = %d, want 409", selfResp.StatusCode)
	}

	createComparePair(t, srv, alice, bob)
	secondToken := createCompareInvite(t, srv, bob)
	dupResp := doJSONReq(t, srv, http.MethodPost, "/comparisons/invites/"+secondToken+"/accept", alice, nil, false)
	dupResp.Body.Close()
	if dupResp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate pair accept = %d, want 409", dupResp.StatusCode)
	}
	bobList := decodeJSON[compareOverviewResponse](t, doJSONReq(t, srv, http.MethodGet, "/comparisons", bob, nil, true))
	if len(bobList.Invites) != 1 || bobList.Invites[0].Token != secondToken {
		t.Fatalf("second invite should stay open: %+v", bobList.Invites)
	}
}

func TestCompareEndPairAndAccessControl(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)
	alice := seedSocialUser(t, tx, "alice", nil)
	bob := seedSocialUser(t, tx, "bob", nil)
	carol := seedSocialUser(t, tx, "carol", nil)

	first := createComparePair(t, srv, alice, bob)
	second := createComparePair(t, srv, carol, alice)

	r := doJSONReq(t, srv, http.MethodGet, fmt.Sprintf("/comparisons/%d", first), carol, nil, false)
	r.Body.Close()
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("carol get alice-bob = %d, want 404", r.StatusCode)
	}
	r = doJSONReq(t, srv, http.MethodGet, "/comparisons/999999", alice, nil, false)
	r.Body.Close()
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("missing pair = %d, want 404", r.StatusCode)
	}

	r = doJSONReq(t, srv, http.MethodDelete, fmt.Sprintf("/comparisons/%d", first), carol, nil, false)
	r.Body.Close()
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("carol delete = %d, want 404", r.StatusCode)
	}
	r = doJSONReq(t, srv, http.MethodDelete, fmt.Sprintf("/comparisons/%d", first), alice, nil, true)
	r.Body.Close()
	if r.StatusCode != http.StatusNoContent {
		t.Fatalf("alice delete = %d, want 204", r.StatusCode)
	}
	r = doJSONReq(t, srv, http.MethodDelete, fmt.Sprintf("/comparisons/%d", second), carol, nil, true)
	r.Body.Close()
	if r.StatusCode != http.StatusNoContent {
		t.Fatalf("carol delete own = %d, want 204", r.StatusCode)
	}

	r = doJSONReq(t, srv, http.MethodGet, fmt.Sprintf("/comparisons/%d", first), bob, nil, false)
	r.Body.Close()
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("bob get deleted = %d, want 404", r.StatusCode)
	}
}

func TestCompareCountsAndSpellingsAndTimezone(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)
	berlin := "Europe/Berlin"
	alice := seedSocialUser(t, tx, "alice", nil)
	bob := seedSocialUser(t, tx, "bob", nil)

	seedArtistCounts(t, tx, alice, map[string]int{"A": 6, "B": 3, "C": 1}, 5)
	seedArtistCounts(t, tx, bob, map[string]int{"A": 2, "B": 2, "D": 4}, 5)
	seedArtistCounts(t, tx, bob, map[string]int{"C": 5}, 1)

	pair := createComparePair(t, srv, bob, alice)
	query := "?since=2026-11-03T00:00:00Z&until=2026-11-10T00:00:00Z"

	resp := doJSONReq(t, srv, http.MethodGet, fmt.Sprintf("/comparisons/%d%s", pair, query), alice, nil, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get comparison = %d, want 200", resp.StatusCode)
	}
	body := decodeJSON[compareDetailResponse](t, resp)
	if *body.Partner != "bob" || body.Overlap == nil || math.Abs(*body.Overlap-0.5) > 1e-9 {
		t.Fatalf("unexpected comparison header: partner=%v overlap=%v", body.Partner, body.Overlap)
	}
	if body.Listens.You != 10 || body.Listens.Partner != 8 {
		t.Fatalf("listens = %+v", body.Listens)
	}
	if len(body.Shared) != 2 || body.Shared[0].Artist != "A" || body.Shared[1].Artist != "B" {
		t.Fatalf("shared = %+v", body.Shared)
	}
	if len(body.OnlyYou) != 1 || body.OnlyYou[0].Artist != "C" || body.OnlyYou[0].Count != 1 {
		t.Fatalf("only_you = %+v", body.OnlyYou)
	}
	if len(body.OnlyPartner) != 1 || body.OnlyPartner[0].Artist != "D" || body.OnlyPartner[0].Count != 4 {
		t.Fatalf("only_partner = %+v", body.OnlyPartner)
	}

	other := decodeJSON[compareDetailResponse](t, doJSONReq(t, srv, http.MethodGet, fmt.Sprintf("/comparisons/%d%s", pair, query), bob, nil, true))
	if *other.Partner != "alice" || other.Listens.You != 8 || other.Listens.Partner != 10 || other.OnlyYou[0].Artist != "D" {
		t.Fatalf("other side = %+v", other)
	}

	everything := decodeJSON[compareDetailResponse](t, doJSONReq(t, srv, http.MethodGet, fmt.Sprintf("/comparisons/%d", pair), alice, nil, true))
	if len(everything.OnlyYou) != 0 || everything.SharedArtists != 3 {
		t.Fatalf("everything = %+v", everything)
	}

	// Timezone resolution for start/end.
	dave := seedSocialUser(t, tx, "dave", &berlin)
	erin := seedSocialUser(t, tx, "erin", nil)
	seedSocialListen(t, tx, erin, "Late", "t", nil, time.Date(2026, 11, 4, 23, 30, 0, 0, time.UTC))
	tzPair := createComparePair(t, srv, dave, erin)
	tzBody := decodeJSON[compareDetailResponse](t, doJSONReq(t, srv, http.MethodGet, fmt.Sprintf("/comparisons/%d?start=2026-11-05&end=2026-11-06", tzPair), dave, nil, true))
	if len(tzBody.OnlyPartner) != 1 || tzBody.OnlyPartner[0].Artist != "Late" || tzBody.Overlap != nil {
		t.Fatalf("tz comparison = %+v", tzBody)
	}

	// Cross-user spelling matching.
	frank := seedSocialUser(t, tx, "frank", nil)
	grace := seedSocialUser(t, tx, "grace", nil)
	seedArtistCounts(t, tx, frank, map[string]int{"The National": 3, "Bonobo": 1}, 5)
	seedArtistCounts(t, tx, grace, map[string]int{"National": 2, "Röyksopp": 1}, 5)
	spPair := createComparePair(t, srv, grace, frank)
	mine := decodeJSON[compareDetailResponse](t, doJSONReq(t, srv, http.MethodGet, fmt.Sprintf("/comparisons/%d", spPair), frank, nil, true))
	theirs := decodeJSON[compareDetailResponse](t, doJSONReq(t, srv, http.MethodGet, fmt.Sprintf("/comparisons/%d", spPair), grace, nil, true))
	if len(mine.Shared) != 1 || mine.Shared[0].Artist != "The National" || mine.Shared[0].You != 3 || mine.Shared[0].Partner != 2 {
		t.Fatalf("mine shared = %+v", mine.Shared)
	}
	if len(theirs.Shared) != 1 || theirs.Shared[0].Artist != "National" || theirs.Shared[0].You != 2 || theirs.Shared[0].Partner != 3 {
		t.Fatalf("theirs shared = %+v", theirs.Shared)
	}
	if math.Abs(*mine.Overlap-*theirs.Overlap) > 1e-9 {
		t.Fatalf("overlap mismatch: %v vs %v", *mine.Overlap, *theirs.Overlap)
	}
}
