package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func TestAuthMeAnonymousAndAuthenticated(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)

	_, resp, _ := doReq(t, srv, http.MethodGet, "/auth/me", nil, nil, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous /auth/me status = %d, want 401", resp.StatusCode)
	}

	user := seedUser(t, tx, "alice", strPtr("1234"))
	req, resp, raw := doReq(t, srv, http.MethodGet, "/auth/me", nil,
		map[string]string{"Cookie": sessionCookieHeader(srv, user.ID)}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authenticated /auth/me status = %d, want 200", resp.StatusCode)
	}
	testdb.ValidateResponse(t, req, resp)

	got := decodeJSONMap(t, raw)
	want := map[string]any{
		"username":              "alice",
		"is_admin":              true,
		"timezone":              nil,
		"tidal_user_id":         "1234",
		"weekly_report_webhook": nil,
	}
	if len(got) != len(want) {
		t.Fatalf("me keys = %v, want %v", got, want)
	}
	for k, wv := range want {
		if got[k] != wv {
			t.Errorf("me[%q] = %#v, want %#v", k, got[k], wv)
		}
	}
}

func TestAuthMeTimezoneAndNoSyncFields(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	user := seedUser(t, tx, "alice", nil)
	if _, err := tx.Exec(context.Background(), `UPDATE users SET timezone = 'Europe/Berlin' WHERE id = $1`, user.ID); err != nil {
		t.Fatalf("set timezone: %v", err)
	}

	req, resp, raw := doReq(t, srv, http.MethodGet, "/auth/me", nil,
		map[string]string{"Cookie": sessionCookieHeader(srv, user.ID)}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	testdb.ValidateResponse(t, req, resp)
	body := decodeJSONMap(t, raw)
	if body["timezone"] != "Europe/Berlin" {
		t.Errorf("timezone = %v, want Europe/Berlin", body["timezone"])
	}
	for _, gone := range []string{"disconnected", "last_synced_at", "last_played_at"} {
		if _, ok := body[gone]; ok {
			t.Errorf("unexpected field %q in /auth/me", gone)
		}
	}
}

func TestAuthSyncEndpointIsGone(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	user := seedUser(t, tx, "alice", nil)
	headers := map[string]string{"Cookie": sessionCookieHeader(srv, user.ID)}

	for _, method := range []string{http.MethodPost, http.MethodGet} {
		_, resp, _ := doReq(t, srv, method, "/auth/sync", nil, headers, nil)
		if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s /auth/sync status = %d, want 404 or 405", method, resp.StatusCode)
		}
	}
}

func TestPatchMeTimezone(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	user := seedUser(t, tx, "alice", nil)
	headers := map[string]string{"Cookie": sessionCookieHeader(srv, user.ID)}

	req, resp, raw := doReq(t, srv, http.MethodPatch, "/auth/me", map[string]string{"timezone": "Europe/Berlin"}, headers, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", resp.StatusCode, string(raw))
	}
	testdb.ValidateResponse(t, req, resp)
	if got := decodeJSONMap(t, raw)["timezone"]; got != "Europe/Berlin" {
		t.Errorf("timezone = %v, want Europe/Berlin", got)
	}
	reloaded, err := auth.LoadUserByID(context.Background(), tx, user.ID)
	if err != nil || reloaded.Timezone == nil || *reloaded.Timezone != "Europe/Berlin" {
		t.Fatalf("persisted timezone = %v (err=%v)", reloaded.Timezone, err)
	}
}

func TestPatchMeRejectsBadTimezones(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	user := seedUser(t, tx, "alice", nil)
	headers := map[string]string{"Cookie": sessionCookieHeader(srv, user.ID)}

	bad := []string{
		"Mars/Olympus",
		"",
		"../etc/passwd",
		"/etc/passwd",
		"Europe",
		"Europe/",
		"Europe/Berlin\x00",
		"\x00",
	}
	for _, tz := range bad {
		_, resp, _ := doReq(t, srv, http.MethodPatch, "/auth/me", map[string]string{"timezone": tz}, headers, nil)
		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("timezone %q status = %d, want 422", tz, resp.StatusCode)
		}
	}
	reloaded, err := auth.LoadUserByID(context.Background(), tx, user.ID)
	if err != nil || reloaded.Timezone != nil {
		t.Fatalf("timezone changed unexpectedly: %v (err=%v)", reloaded.Timezone, err)
	}
}

func TestPatchMeRejectsTimezoneUnknownToPostgres(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	user := seedUser(t, tx, "alice", nil)
	headers := map[string]string{"Cookie": sessionCookieHeader(srv, user.ID)}

	orig := loadLocation
	loadLocation = func(string) (*time.Location, error) { return time.UTC, nil }
	t.Cleanup(func() { loadLocation = orig })

	_, resp, _ := doReq(t, srv, http.MethodPatch, "/auth/me", map[string]string{"timezone": "Mars/Olympus_Mons"}, headers, nil)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", resp.StatusCode)
	}
	reloaded, err := auth.LoadUserByID(context.Background(), tx, user.ID)
	if err != nil || reloaded.Timezone != nil {
		t.Fatalf("timezone changed unexpectedly: %v (err=%v)", reloaded.Timezone, err)
	}
}

func TestAuthConfig(t *testing.T) {
	srv := newAuthTestServer(t, nil, nil, nil)
	req, resp, raw := doReq(t, srv, http.MethodGet, "/auth/config", nil, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	testdb.ValidateResponse(t, req, resp)
	var body map[string]*string
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body["linkhop_url"] != nil {
		t.Errorf("linkhop_url = %v, want nil", *body["linkhop_url"])
	}

	srv2 := newAuthTestServer(t, nil, map[string]string{
		"TIDALWAVE_LINKHOP_URL": "https://linkhop.example/",
	}, nil)
	req2, resp2, raw2 := doReq(t, srv2, http.MethodGet, "/auth/config", nil, nil, nil)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp2.StatusCode)
	}
	testdb.ValidateResponse(t, req2, resp2)
	if got := decodeJSONMap(t, raw2)["linkhop_url"]; got != "https://linkhop.example" {
		t.Errorf("linkhop_url = %v, want https://linkhop.example", got)
	}
}

func TestAuthLogoutClearsCookie(t *testing.T) {
	srv := newAuthTestServer(t, nil, nil, nil)
	_, resp, _ := doReq(t, srv, http.MethodPost, "/auth/logout", nil, nil, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", resp.StatusCode)
	}
	cleared := false
	for _, c := range resp.Cookies() {
		if c.Name == auth.CookieName && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Errorf("expected %s cookie to be cleared, got %v", auth.CookieName, resp.Header.Values("Set-Cookie"))
	}
}
