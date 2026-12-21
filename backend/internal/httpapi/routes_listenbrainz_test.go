package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/scrobble"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

const (
	lbT0     = int64(1796800000)
	lbSubmit = "/listenbrainz/1/submit-listens"
)

func lbListen(ts *int64, extraMeta map[string]any) map[string]any {
	meta := map[string]any{
		"artist_name":  "Nova Rail",
		"track_name":   "Glass Hour",
		"release_name": "Glass Hour",
	}
	for k, v := range extraMeta {
		meta[k] = v
	}
	item := map[string]any{"track_metadata": meta}
	if ts != nil {
		item["listened_at"] = *ts
	}
	return item
}

func int64Ptr(v int64) *int64 { return &v }

func TestListenBrainzValidateToken(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	alice := seedUser(t, tx, "alice", nil)
	_, rawToken, err := scrobble.CreateToken(context.Background(), tx, alice.ID, strPtr("PC"))
	if err != nil {
		t.Fatalf("create token: %v", err)
	}

	req, resp, raw := doReq(t, srv, http.MethodGet, "/listenbrainz/1/validate-token", nil,
		map[string]string{"Authorization": "Token " + rawToken}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	testdb.ValidateResponse(t, req, resp)
	body := decodeJSONMap(t, raw)
	if body["valid"] != true || body["user_name"] != "alice" || body["message"] != "Token valid." || body["code"] != float64(200) {
		t.Errorf("valid body = %v", body)
	}

	_, badResp, badRaw := doReq(t, srv, http.MethodGet, "/listenbrainz/1/validate-token", nil,
		map[string]string{"Authorization": "Token nope"}, nil)
	if badResp.StatusCode != http.StatusOK {
		t.Fatalf("bad status = %d", badResp.StatusCode)
	}
	badBody := decodeJSONMap(t, badRaw)
	if badBody["valid"] != false || badBody["message"] != "Token invalid." || badBody["user_name"] != nil {
		t.Errorf("invalid body = %v", badBody)
	}

	_, missResp, missRaw := doReq(t, srv, http.MethodGet, "/listenbrainz/1/validate-token", nil, nil, nil)
	if missResp.StatusCode != http.StatusOK || decodeJSONMap(t, missRaw)["valid"] != false {
		t.Errorf("missing token = %d %s", missResp.StatusCode, string(missRaw))
	}

	_, lowerResp, lowerRaw := doReq(t, srv, http.MethodGet, "/listenbrainz/1/validate-token", nil,
		map[string]string{"Authorization": "token " + rawToken}, nil)
	if lowerResp.StatusCode != http.StatusOK || decodeJSONMap(t, lowerRaw)["user_name"] != "alice" {
		t.Errorf("lowercase scheme = %d %s", lowerResp.StatusCode, string(lowerRaw))
	}

	_, qResp, qRaw := doReq(t, srv, http.MethodGet, "/listenbrainz/1/validate-token?token="+rawToken, nil, nil, nil)
	if qResp.StatusCode != http.StatusOK || decodeJSONMap(t, qRaw)["valid"] != true {
		t.Errorf("query token = %d %s", qResp.StatusCode, string(qRaw))
	}
}

func TestListenBrainzSubmitListens(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	alice := seedUser(t, tx, "alice", nil)
	_, rawToken, err := scrobble.CreateToken(context.Background(), tx, alice.ID, strPtr("PC"))
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	ctx := context.Background()

	_, unauthResp, unauthRaw := doReq(t, srv, http.MethodPost, lbSubmit,
		map[string]any{"listen_type": "single", "payload": []any{lbListen(int64Ptr(lbT0), nil)}},
		map[string]string{"Authorization": "Token nope"}, nil)
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth status = %d, want 401", unauthResp.StatusCode)
	}
	if decodeJSONMap(t, unauthRaw)["error"] != "Invalid authorization token." {
		t.Errorf("unauth body = %s", string(unauthRaw))
	}

	req, resp, raw := doReq(t, srv, http.MethodPost, lbSubmit,
		map[string]any{
			"listen_type": "single",
			"payload": []any{lbListen(int64Ptr(lbT0), map[string]any{
				"additional_info": map[string]any{"duration": 201, "isrc": "X"},
			})},
		},
		map[string]string{"Authorization": "Token " + rawToken}, nil)
	if resp.StatusCode != http.StatusOK || decodeJSONMap(t, raw)["status"] != "ok" {
		t.Fatalf("single submit = %d %s", resp.StatusCode, string(raw))
	}
	testdb.ValidateResponse(t, req, resp)

	var artist, track, source string
	var dur int
	var playedAt time.Time
	if err := tx.QueryRow(ctx, `SELECT artist, track_title, duration_sec, source, played_at FROM listens WHERE user_id = $1`, alice.ID).
		Scan(&artist, &track, &dur, &source, &playedAt); err != nil {
		t.Fatalf("query listen: %v", err)
	}
	if artist != "Nova Rail" || track != "Glass Hour" || dur != 201 || source != "scrobble" || !playedAt.Equal(time.Unix(lbT0, 0).UTC()) {
		t.Errorf("stored listen = (%q, %q, %d, %q, %v)", artist, track, dur, source, playedAt)
	}

	_, impResp, impRaw := doReq(t, srv, http.MethodPost, lbSubmit,
		map[string]any{
			"listen_type": "import",
			"payload":     []any{lbListen(int64Ptr(lbT0+60), nil), lbListen(int64Ptr(lbT0+300), map[string]any{"track_name": "Paper Crown"})},
		},
		map[string]string{"Authorization": "token " + rawToken}, nil)
	if impResp.StatusCode != http.StatusOK || decodeJSONMap(t, impRaw)["status"] != "ok" {
		t.Fatalf("import submit = %d %s", impResp.StatusCode, string(impRaw))
	}
	var listenCount int
	_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM listens WHERE user_id = $1`, alice.ID).Scan(&listenCount)
	if listenCount != 3 {
		t.Errorf("listen count = %d, want 3", listenCount)
	}

	_, badResp, badRaw := doReq(t, srv, http.MethodPost, lbSubmit,
		map[string]any{"listen_type": "single", "payload": []any{}},
		map[string]string{"Authorization": "Token " + rawToken}, nil)
	if badResp.StatusCode != http.StatusBadRequest || decodeJSONMap(t, badRaw)["error"] != "payload must be a non-empty list." {
		t.Errorf("empty payload = %d %s", badResp.StatusCode, string(badRaw))
	}

	_, brokenResp, brokenRaw := doReq(t, srv, http.MethodPost, lbSubmit, "{not json",
		map[string]string{"Authorization": "Token " + rawToken}, nil)
	if brokenResp.StatusCode != http.StatusBadRequest || decodeJSONMap(t, brokenRaw)["error"] != "Invalid JSON document submitted." {
		t.Errorf("broken json = %d %s", brokenResp.StatusCode, string(brokenRaw))
	}

	_, qResp, qRaw := doReq(t, srv, http.MethodPost, lbSubmit+"?token="+rawToken,
		map[string]any{"listen_type": "single", "payload": []any{lbListen(int64Ptr(lbT0+600), nil)}}, nil, nil)
	if qResp.StatusCode != http.StatusOK || decodeJSONMap(t, qRaw)["status"] != "ok" {
		t.Errorf("query token submit = %d %s", qResp.StatusCode, string(qRaw))
	}
}

func TestListenBrainzPlayingNowAndAliases(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	alice := seedUser(t, tx, "alice", nil)
	_, rawToken, err := scrobble.CreateToken(context.Background(), tx, alice.ID, strPtr("PC"))
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	ctx := context.Background()
	headers := map[string]string{"Authorization": "token " + rawToken}

	if _, err := tx.Exec(ctx, `INSERT INTO artist_merges (user_id, variant, canonical) VALUES ($1, 'Nova Rail, Kite Sun', 'Nova Rail')`, alice.ID); err != nil {
		t.Fatalf("insert merge: %v", err)
	}

	_, resp, raw := doReq(t, srv, http.MethodPost, lbSubmit+"?return_msid=true",
		map[string]any{
			"listen_type": "playing_now",
			"payload": []any{lbListen(nil, map[string]any{
				"artist_name":     "Nova Rail, Kite Sun",
				"additional_info": map[string]any{"duration_ms": 200000},
			})},
		}, headers, nil)
	if resp.StatusCode != http.StatusOK || decodeJSONMap(t, raw)["status"] != "ok" {
		t.Fatalf("playing_now = %d %s", resp.StatusCode, string(raw))
	}

	var lastUsed *time.Time
	_ = tx.QueryRow(ctx, `SELECT last_used_at FROM scrobble_tokens WHERE user_id = $1`, alice.ID).Scan(&lastUsed)
	if lastUsed == nil {
		t.Errorf("expected playing_now to mark token as used")
	}

	np, err := scrobble.Current(ctx, tx, alice.ID)
	if err != nil || np == nil {
		t.Fatalf("now_playing = %+v err=%v", np, err)
	}
	if np.Artist != "Nova Rail" || np.Track != "Glass Hour" {
		t.Errorf("now_playing = %+v, want canonical Nova Rail / Glass Hour", np)
	}
	if d := np.ExpiresAt.Sub(np.StartedAt); d != 200*time.Second {
		t.Errorf("now_playing duration = %v, want 200s", d)
	}

	started := time.Now().UTC().Unix() - 100
	doReq(t, srv, http.MethodPost, lbSubmit,
		map[string]any{
			"listen_type": "single",
			"payload": []any{lbListen(&started, map[string]any{
				"additional_info": map[string]any{"duration": 200},
			})},
		}, headers, nil)
	npMid, err := scrobble.Current(ctx, tx, alice.ID)
	if err != nil || npMid == nil {
		t.Fatalf("mid-track scrobble should keep now_playing active")
	}

	doReq(t, srv, http.MethodPost, lbSubmit,
		map[string]any{"listen_type": "single", "payload": []any{lbListen(int64Ptr(lbT0), nil)}},
		headers, nil)
	npCleared, err := scrobble.Current(ctx, tx, alice.ID)
	if err != nil || npCleared != nil {
		t.Fatalf("single without duration should clear now_playing, got %+v", npCleared)
	}
}

func TestListenBrainzCORSAndDoubledSlash(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	alice := seedUser(t, tx, "alice", nil)
	_, rawToken, _ := scrobble.CreateToken(context.Background(), tx, alice.ID, strPtr("PC"))

	preHeaders := map[string]string{
		"Origin":                         "https://desktop.tidal.com",
		"Access-Control-Request-Method":  "POST",
		"Access-Control-Request-Headers": "authorization,content-type",
	}
	_, lbPre, _ := doReq(t, srv, http.MethodOptions, lbSubmit, nil, preHeaders, nil)
	if lbPre.StatusCode != http.StatusOK || lbPre.Header.Get("Access-Control-Allow-Origin") != "*" ||
		!strings.Contains(strings.ToLower(lbPre.Header.Get("Access-Control-Allow-Headers")), "authorization") {
		t.Errorf("preflight headers = %v status=%d", lbPre.Header, lbPre.StatusCode)
	}

	_, postResp, _ := doReq(t, srv, http.MethodPost, lbSubmit,
		map[string]any{"listen_type": "single", "payload": []any{lbListen(int64Ptr(lbT0), nil)}},
		map[string]string{"Authorization": "Token " + rawToken, "Origin": "https://desktop.tidal.com"}, nil)
	if postResp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("missing ACAO on actual submit")
	}

	_, dblPost, dblPostRaw := doReq(t, srv, http.MethodPost, "/listenbrainz//1/submit-listens",
		map[string]any{"listen_type": "single", "payload": []any{lbListen(int64Ptr(lbT0+120), nil)}},
		map[string]string{"Authorization": "Token " + rawToken}, nil)
	if dblPost.StatusCode != http.StatusOK || decodeJSONMap(t, dblPostRaw)["status"] != "ok" {
		t.Errorf("doubled slash submit = %d %s", dblPost.StatusCode, string(dblPostRaw))
	}

	_, dblVal, dblValRaw := doReq(t, srv, http.MethodGet, "/listenbrainz//1/validate-token", nil,
		map[string]string{"Authorization": "Token " + rawToken}, nil)
	if dblVal.StatusCode != http.StatusOK || decodeJSONMap(t, dblValRaw)["valid"] != true {
		t.Errorf("doubled slash validate = %d %s", dblVal.StatusCode, string(dblValRaw))
	}
}
