package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func TestSharesRequireLogin(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)

	for _, tc := range [][2]string{
		{http.MethodGet, "/shares"},
		{http.MethodPost, "/shares"},
		{http.MethodDelete, "/shares/tok"},
	} {
		resp := doJSONReq(t, srv, tc[0], tc[1], 0, nil, false)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s = %d, want 401", tc[0], tc[1], resp.StatusCode)
		}
	}
}

func TestCreateShareWithLabelAndFixedRange(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)
	alice := seedSocialUser(t, tx, "alice", nil)

	resp := doJSONReq(t, srv, http.MethodPost, "/shares", alice, map[string]any{
		"label":      "Summer",
		"range_from": "2026-06-01T00:00:00Z",
		"range_to":   "2026-09-01T00:00:00Z",
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201", resp.StatusCode)
	}
	body := decodeJSON[shareResponse](t, resp)
	if body.Label == nil || *body.Label != "Summer" {
		t.Fatalf("label = %v, want Summer", body.Label)
	}
	if body.RangeFrom == nil || !strings.HasPrefix(*body.RangeFrom, "2026-06-01T00:00:00") {
		t.Fatalf("range_from = %v", body.RangeFrom)
	}
	if body.RangeTo == nil || !strings.HasPrefix(*body.RangeTo, "2026-09-01T00:00:00") {
		t.Fatalf("range_to = %v", body.RangeTo)
	}
	if body.CreatedAt == "" || len(body.ShareToken) != 43 {
		t.Fatalf("token/created_at = %q / %q", body.ShareToken, body.CreatedAt)
	}
}

func TestCreateShareLocalDatesUseOwnerTimezone(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)
	berlin := "Europe/Berlin"
	alice := seedSocialUser(t, tx, "alice", &berlin)

	resp := doJSONReq(t, srv, http.MethodPost, "/shares", alice, map[string]any{
		"start": "2026-10-01",
		"end":   "2026-11-01",
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201", resp.StatusCode)
	}
	body := decodeJSON[shareResponse](t, resp)
	gotFrom, err := time.Parse(time.RFC3339, *body.RangeFrom)
	if err != nil || !gotFrom.Equal(time.Date(2026, 9, 30, 22, 0, 0, 0, time.UTC)) {
		t.Fatalf("range_from = %v (err=%v)", body.RangeFrom, err)
	}
	gotTo, err := time.Parse(time.RFC3339, *body.RangeTo)
	if err != nil || !gotTo.Equal(time.Date(2026, 10, 31, 23, 0, 0, 0, time.UTC)) {
		t.Fatalf("range_to = %v (err=%v)", body.RangeTo, err)
	}
}

func TestCreateShareStartWithoutEndAndEmptyBody(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)
	alice := seedSocialUser(t, tx, "alice", nil)

	before := time.Now().UTC().Truncate(time.Second)
	resp := doJSONReq(t, srv, http.MethodPost, "/shares", alice, map[string]any{
		"start": "2026-01-01",
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("start only status = %d, want 201", resp.StatusCode)
	}
	body := decodeJSON[shareResponse](t, resp)
	end, err := time.Parse(time.RFC3339Nano, *body.RangeTo)
	if err != nil || end.Before(before) || end.After(time.Now().UTC().Add(time.Second)) {
		t.Fatalf("range_to = %v, want ~now", body.RangeTo)
	}

	emptyResp := doJSONReq(t, srv, http.MethodPost, "/shares", alice, nil, true)
	if emptyResp.StatusCode != http.StatusCreated {
		t.Fatalf("empty body status = %d, want 201", emptyResp.StatusCode)
	}
	empty := decodeJSON[shareResponse](t, emptyResp)
	if empty.Label != nil || empty.RangeFrom != nil || empty.RangeTo != nil || empty.RangeKey != nil {
		t.Fatalf("expected nil fields: %+v", empty)
	}
}

func TestCreateShareValidationAndLabelTrimming(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)
	alice := seedSocialUser(t, tx, "alice", nil)

	badPayloads := []map[string]any{
		{"range_from": "2026-02-01T00:00:00Z", "range_to": "2026-01-01T00:00:00Z"},
		{"range_from": "2026-02-01T00:00:00Z", "range_to": "2026-02-01T00:00:00Z"},
		{"start": "2026-02-01", "end": "2026-01-01"},
		{"range_from": "2026-01-01T00:00:00Z", "start": "2026-01-01"},
		{"label": strings.Repeat("x", 201)},
		{"range_key": "rolling_24h"},
		{"range_key": "last_month"},
		{"range_key": "rolling_7d", "range_from": "2026-10-01T00:00:00Z"},
		{"range_key": "this_month", "start": "2026-10-01"},
	}
	for _, p := range badPayloads {
		resp := doJSONReq(t, srv, http.MethodPost, "/shares", alice, p, false)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("payload %v status = %d, want 422", p, resp.StatusCode)
		}
	}

	ok200 := doJSONReq(t, srv, http.MethodPost, "/shares", alice, map[string]any{"label": strings.Repeat("x", 200)}, true)
	ok200.Body.Close()
	if ok200.StatusCode != http.StatusCreated {
		t.Fatalf("200-char label status = %d, want 201", ok200.StatusCode)
	}

	for _, blank := range []string{"", "   \t"} {
		b := decodeJSON[shareResponse](t, doJSONReq(t, srv, http.MethodPost, "/shares", alice, map[string]any{"label": blank}, true))
		if b.Label != nil {
			t.Errorf("blank label %q stored as %q, want nil", blank, *b.Label)
		}
	}
	trimmed := decodeJSON[shareResponse](t, doJSONReq(t, srv, http.MethodPost, "/shares", alice, map[string]any{"label": "  Summer "}, true))
	if trimmed.Label == nil || *trimmed.Label != "Summer" {
		t.Fatalf("trimmed label = %v, want Summer", trimmed.Label)
	}
}

func TestCreateShareAcceptsRolling90d(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)
	alice := seedSocialUser(t, tx, "alice", nil)

	resp := doJSONReq(t, srv, http.MethodPost, "/shares", alice, map[string]any{"range_key": "rolling_90d"}, true)
	if resp.StatusCode != http.StatusCreated {
		resp.Body.Close()
		t.Fatalf("status = %d, want 201", resp.StatusCode)
	}
	body := decodeJSON[shareResponse](t, resp)
	if body.RangeKey == nil || *body.RangeKey != "rolling_90d" {
		t.Fatalf("body = %+v", body)
	}
}

func TestCreateMovingSharesAndListAndRevoke(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)
	alice := seedSocialUser(t, tx, "alice", nil)
	bob := seedSocialUser(t, tx, "bob", nil)

	movingKeys := []string{"rolling_7d", "rolling_30d", "rolling_365d", "this_week", "this_month", "this_year"}
	for _, key := range movingKeys {
		resp := doJSONReq(t, srv, http.MethodPost, "/shares", alice, map[string]any{"range_key": key}, true)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("key %s status = %d, want 201", key, resp.StatusCode)
		}
		body := decodeJSON[shareResponse](t, resp)
		if body.RangeKey == nil || *body.RangeKey != key || body.RangeFrom != nil || body.RangeTo != nil {
			t.Fatalf("key %s body = %+v", key, body)
		}
		del := doJSONReq(t, srv, http.MethodDelete, "/shares/"+body.ShareToken, alice, nil, true)
		del.Body.Close()
		if del.StatusCode != http.StatusNoContent {
			t.Fatalf("revoke %s status = %d, want 204", key, del.StatusCode)
		}
	}

	first := decodeJSON[shareResponse](t, doJSONReq(t, srv, http.MethodPost, "/shares", alice, map[string]any{"label": "first"}, true))
	second := decodeJSON[shareResponse](t, doJSONReq(t, srv, http.MethodPost, "/shares", alice, map[string]any{"label": "second"}, true))
	revoked := decodeJSON[shareResponse](t, doJSONReq(t, srv, http.MethodPost, "/shares", alice, map[string]any{"label": "gone"}, true))
	del := doJSONReq(t, srv, http.MethodDelete, "/shares/"+revoked.ShareToken, alice, nil, true)
	del.Body.Close()
	bobResp := doJSONReq(t, srv, http.MethodPost, "/shares", bob, map[string]any{"label": "bobs"}, true)
	bobResp.Body.Close()

	listResp := doJSONReq(t, srv, http.MethodGet, "/shares", alice, nil, true)
	if listResp.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d, want 200", listResp.StatusCode)
	}
	listed := decodeJSON[[]shareResponse](t, listResp)
	if len(listed) != 2 || listed[0].ShareToken != second.ShareToken || listed[1].ShareToken != first.ShareToken {
		t.Fatalf("listed = %+v", listed)
	}

	// /shares does not send CORS headers.
	req := httptest.NewRequest(http.MethodGet, "http://test/shares", nil)
	req.AddCookie(authCookieFor(srv, alice))
	req.Header.Set("Origin", "https://example.org")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("cors check status = %d", rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("unexpected ACAO on /shares")
	}
}
