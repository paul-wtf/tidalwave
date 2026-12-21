package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/paul-wtf/tidalwave/backend/internal/scrobble"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func TestScrobbleTokenRoutesRequireLogin(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)

	if _, r, _ := doReq(t, srv, http.MethodGet, "/auth/scrobble-tokens", nil, nil, nil); r.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET = %d, want 401", r.StatusCode)
	}
	if _, r, _ := doReq(t, srv, http.MethodPost, "/auth/scrobble-tokens", map[string]any{}, nil, nil); r.StatusCode != http.StatusUnauthorized {
		t.Errorf("POST = %d, want 401", r.StatusCode)
	}
	if _, r, _ := doReq(t, srv, http.MethodDelete, "/auth/scrobble-tokens/1", nil, nil, nil); r.StatusCode != http.StatusUnauthorized {
		t.Errorf("DELETE = %d, want 401", r.StatusCode)
	}
}

func TestScrobbleTokenCreateListDelete(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	alice := seedUser(t, tx, "alice", nil)
	bob := seedUser(t, tx, "bob", nil)
	aliceHeaders := map[string]string{"Cookie": sessionCookieHeader(srv, alice.ID)}
	bobHeaders := map[string]string{"Cookie": sessionCookieHeader(srv, bob.ID)}

	cReq, cResp, cRaw := doReq(t, srv, http.MethodPost, "/auth/scrobble-tokens", map[string]string{"label": "  PC  "}, aliceHeaders, nil)
	if cResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST = %d (%s)", cResp.StatusCode, string(cRaw))
	}
	testdb.ValidateResponse(t, cReq, cResp)
	created := decodeJSONMap(t, cRaw)
	if created["label"] != "PC" || created["last_used_at"] != nil {
		t.Fatalf("created = %v", created)
	}
	rawToken := created["token"].(string)
	if u, _, err := scrobble.Authenticate(context.Background(), tx, rawToken); err != nil || u == nil || u.ID != alice.ID {
		t.Fatalf("authenticate created token failed: u=%v err=%v", u, err)
	}

	lReq, lResp, lRaw := doReq(t, srv, http.MethodGet, "/auth/scrobble-tokens", nil, aliceHeaders, nil)
	if lResp.StatusCode != http.StatusOK {
		t.Fatalf("GET = %d", lResp.StatusCode)
	}
	testdb.ValidateResponse(t, lReq, lResp)
	var listed []map[string]any
	if err := json.Unmarshal(lRaw, &listed); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	if len(listed) != 1 || listed[0]["id"] != created["id"] || listed[0]["label"] != "PC" || listed[0]["token"] != nil {
		t.Fatalf("listed = %v", listed)
	}

	tokenID := strconv.Itoa(int(created["id"].(float64)))
	if _, r, _ := doReq(t, srv, http.MethodDelete, "/auth/scrobble-tokens/"+tokenID, nil, bobHeaders, nil); r.StatusCode != http.StatusNotFound {
		t.Errorf("bob delete alice token = %d, want 404", r.StatusCode)
	}

	dReq, dResp, _ := doReq(t, srv, http.MethodDelete, "/auth/scrobble-tokens/"+tokenID, nil, aliceHeaders, nil)
	if dResp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE = %d, want 204", dResp.StatusCode)
	}
	testdb.ValidateResponse(t, dReq, dResp)

	_, _, lRaw2 := doReq(t, srv, http.MethodGet, "/auth/scrobble-tokens", nil, aliceHeaders, nil)
	if strings.TrimSpace(string(lRaw2)) != "[]" {
		t.Errorf("empty list = %q, want []", string(lRaw2))
	}
}

func TestScrobbleTokenLabelValidation(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	alice := seedUser(t, tx, "alice", nil)
	headers := map[string]string{"Cookie": sessionCookieHeader(srv, alice.ID)}

	_, r1, raw1 := doReq(t, srv, http.MethodPost, "/auth/scrobble-tokens", map[string]string{"label": "   "}, headers, nil)
	if r1.StatusCode != http.StatusCreated || decodeJSONMap(t, raw1)["label"] != nil {
		t.Errorf("blank label = %d %s", r1.StatusCode, string(raw1))
	}
	_, r2, raw2 := doReq(t, srv, http.MethodPost, "/auth/scrobble-tokens", map[string]any{}, headers, nil)
	if r2.StatusCode != http.StatusCreated || decodeJSONMap(t, raw2)["label"] != nil {
		t.Errorf("missing label = %d %s", r2.StatusCode, string(raw2))
	}
	req3, r3, _ := doReq(t, srv, http.MethodPost, "/auth/scrobble-tokens", map[string]string{"label": strings.Repeat("x", 41)}, headers, nil)
	if r3.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("long label = %d, want 422", r3.StatusCode)
	}
	testdb.ValidateResponse(t, req3, r3)
}
