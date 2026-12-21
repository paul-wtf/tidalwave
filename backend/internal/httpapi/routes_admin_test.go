package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func TestAdminRoutesRequireAuthAndAdmin(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	seedUser(t, tx, "paul", strPtr("1"))
	bob := seedUser(t, tx, "bob", nil)

	requests := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/auth/admin/users", nil},
		{http.MethodDelete, "/auth/admin/users/1", nil},
		{http.MethodGet, "/auth/admin/allowlist", nil},
		{http.MethodPost, "/auth/admin/allowlist", map[string]string{"email": "carol@example.test"}},
		{http.MethodDelete, "/auth/admin/allowlist/carol@example.test", nil},
	}

	bobHeaders := map[string]string{"Cookie": sessionCookieHeader(srv, bob.ID)}
	for _, r := range requests {
		if _, resp, _ := doReq(t, srv, r.method, r.path, r.body, nil, nil); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("anon %s %s = %d, want 401", r.method, r.path, resp.StatusCode)
		}
		if _, resp, _ := doReq(t, srv, r.method, r.path, r.body, bobHeaders, nil); resp.StatusCode != http.StatusForbidden {
			t.Errorf("non-admin %s %s = %d, want 403", r.method, r.path, resp.StatusCode)
		}
	}
}

func TestAdminListAndDeleteUsers(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	admin := seedUser(t, tx, "paul", strPtr("1"))
	bob := seedUser(t, tx, "bob", nil)
	ctx := context.Background()

	insertListen(t, tx, bob.ID, seedListenInput{Artist: "Kavinsky", Track: "Nightcall", PlayedAt: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)})
	insertListen(t, tx, bob.ID, seedListenInput{Artist: "Kavinsky", Track: "Roadgame", PlayedAt: time.Date(2026, 11, 1, 13, 0, 0, 0, time.UTC)})
	insertListen(t, tx, admin.ID, seedListenInput{Artist: "Kavinsky", Track: "Nightcall", PlayedAt: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)})
	if _, err := tx.Exec(ctx, `INSERT INTO shares (share_token, user_id) VALUES ($1, $2)`, strings.Repeat("t", 43), bob.ID); err != nil {
		t.Fatalf("insert share: %v", err)
	}

	headers := map[string]string{"Cookie": sessionCookieHeader(srv, admin.ID)}
	req, resp, raw := doReq(t, srv, http.MethodGet, "/auth/admin/users", nil, headers, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /auth/admin/users = %d", resp.StatusCode)
	}
	testdb.ValidateResponse(t, req, resp)
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	byName := map[string]map[string]any{}
	for _, row := range rows {
		byName[row["username"].(string)] = row
	}
	if len(byName) != 2 {
		t.Fatalf("users = %v", byName)
	}
	if byName["paul"]["is_admin"] != true || byName["paul"]["listens"] != float64(1) || byName["paul"]["tidal_linked"] != true {
		t.Errorf("paul row = %v", byName["paul"])
	}
	if byName["bob"]["is_admin"] != false || byName["bob"]["listens"] != float64(2) || byName["bob"]["tidal_linked"] != false {
		t.Errorf("bob row = %v", byName["bob"])
	}
	if _, err := time.Parse(time.RFC3339Nano, byName["bob"]["created_at"].(string)); err != nil {
		t.Errorf("bob created_at not ISO8601 with tz: %v", byName["bob"]["created_at"])
	}

	if _, r, _ := doReq(t, srv, http.MethodDelete, "/auth/admin/users/"+strconv.Itoa(admin.ID), nil, headers, nil); r.StatusCode != http.StatusConflict {
		t.Errorf("delete self = %d, want 409", r.StatusCode)
	}
	if _, r, _ := doReq(t, srv, http.MethodDelete, "/auth/admin/users/999999", nil, headers, nil); r.StatusCode != http.StatusNotFound {
		t.Errorf("delete unknown = %d, want 404", r.StatusCode)
	}

	dReq, dResp, _ := doReq(t, srv, http.MethodDelete, "/auth/admin/users/"+strconv.Itoa(bob.ID), nil, headers, nil)
	if dResp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete bob = %d, want 204", dResp.StatusCode)
	}
	testdb.ValidateResponse(t, dReq, dResp)
	if strings.Contains(dResp.Header.Get("Set-Cookie"), auth.CookieName) {
		t.Errorf("deleting another user must not clear admin cookie")
	}
	if u, _ := auth.LoadUserByID(ctx, tx, bob.ID); u != nil {
		t.Errorf("bob still exists")
	}
	var adminListens int
	_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM listens WHERE user_id = $1`, admin.ID).Scan(&adminListens)
	if adminListens != 1 {
		t.Errorf("admin listens = %d, want 1", adminListens)
	}
}

func TestAdminAllowlist(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, map[string]string{
		"TIDALWAVE_REGISTRATION_MODE":      "allowlist",
		"TIDALWAVE_REGISTRATION_ALLOWLIST": "Dave@example.test, erin@example.test, oldname",
	}, nil)
	admin := seedUser(t, tx, "paul", strPtr("1"))
	headers := map[string]string{"Cookie": sessionCookieHeader(srv, admin.ID)}

	req, resp, raw := doReq(t, srv, http.MethodGet, "/auth/admin/allowlist", nil, headers, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET allowlist = %d", resp.StatusCode)
	}
	testdb.ValidateResponse(t, req, resp)
	var listBody struct {
		Mode    string `json:"mode"`
		Entries []struct {
			Email   string  `json:"email"`
			Fixed   bool    `json:"fixed"`
			Ignored bool    `json:"ignored"`
			AddedAt *string `json:"added_at"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(raw, &listBody); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if listBody.Mode != "allowlist" || len(listBody.Entries) != 3 {
		t.Fatalf("allowlist = %+v", listBody)
	}
	if listBody.Entries[0].Email != "Dave@example.test" || !listBody.Entries[0].Fixed || listBody.Entries[0].Ignored {
		t.Errorf("entry[0] = %+v", listBody.Entries[0])
	}
	if listBody.Entries[2].Email != "oldname" || !listBody.Entries[2].Fixed || !listBody.Entries[2].Ignored {
		t.Errorf("entry[2] = %+v", listBody.Entries[2])
	}

	addReq, addResp, addRaw := doReq(t, srv, http.MethodPost, "/auth/admin/allowlist", map[string]string{"email": " Carol@Example.test "}, headers, nil)
	if addResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST allowlist = %d (%s)", addResp.StatusCode, string(addRaw))
	}
	testdb.ValidateResponse(t, addReq, addResp)
	added := decodeJSONMap(t, addRaw)
	if added["email"] != "Carol@Example.test" || added["fixed"] != false || added["ignored"] != false || added["added_at"] == nil {
		t.Errorf("added = %v", added)
	}

	for _, dup := range []string{"carol@example.test", "CAROL@EXAMPLE.TEST", "dave@example.test"} {
		if _, r, _ := doReq(t, srv, http.MethodPost, "/auth/admin/allowlist", map[string]string{"email": dup}, headers, nil); r.StatusCode != http.StatusConflict {
			t.Errorf("duplicate %q = %d, want 409", dup, r.StatusCode)
		}
	}

	for _, bad := range []string{"", "   ", "carol", "carol@", "a b@c.test", strings.Repeat("x", 250) + "@a.test"} {
		bReq, bResp, _ := doReq(t, srv, http.MethodPost, "/auth/admin/allowlist", map[string]string{"email": bad}, headers, nil)
		if bResp.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("invalid email %q = %d, want 422", bad, bResp.StatusCode)
		}
		testdb.ValidateResponse(t, bReq, bResp)
	}

	_, _, raw2 := doReq(t, srv, http.MethodGet, "/auth/admin/allowlist", nil, headers, nil)
	_ = json.Unmarshal(raw2, &listBody)
	var emails []string
	for _, e := range listBody.Entries {
		emails = append(emails, e.Email)
	}
	if !reflect.DeepEqual(emails, []string{"Carol@Example.test", "Dave@example.test", "erin@example.test", "oldname"}) {
		t.Errorf("emails = %v", emails)
	}

	delReq, delResp, _ := doReq(t, srv, http.MethodDelete, "/auth/admin/allowlist/carol@example.test", nil, headers, nil)
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE allowlist = %d, want 204", delResp.StatusCode)
	}
	testdb.ValidateResponse(t, delReq, delResp)

	for _, fixed := range []string{"DAVE@example.test", "oldname"} {
		if _, r, _ := doReq(t, srv, http.MethodDelete, "/auth/admin/allowlist/"+fixed, nil, headers, nil); r.StatusCode != http.StatusConflict {
			t.Errorf("delete fixed %q = %d, want 409", fixed, r.StatusCode)
		}
	}
	if _, r, _ := doReq(t, srv, http.MethodDelete, "/auth/admin/allowlist/nobody@example.test", nil, headers, nil); r.StatusCode != http.StatusNotFound {
		t.Errorf("delete unknown = %d, want 404", r.StatusCode)
	}
}
