package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

const (
	tidalTokenURL = "https://auth.tidal.com/v1/oauth2/token"
	tidalMeURL    = "https://openapi.tidal.com/v2/users/me"
)

func tidalIdentityBody(tidalID string, email *string, verified bool, first *string) map[string]any {
	return map[string]any{
		"data": map[string]any{
			"id": tidalID,
			"attributes": map[string]any{
				"email":         email,
				"emailVerified": verified,
				"firstName":     first,
			},
		},
	}
}

func mockTidalClient(
	tokenHandler func(*http.Request) (*http.Response, error),
	meHandler func(*http.Request) (*http.Response, error),
) *http.Client {
	return &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.String() {
			case tidalTokenURL:
				return tokenHandler(r)
			case tidalMeURL:
				return meHandler(r)
			default:
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Body:       io.NopCloser(strings.NewReader("unexpected url " + r.URL.String())),
					Header:     make(http.Header),
				}, nil
			}
		}),
	}
}

func jsonHTTPResponse(status int, v any) *http.Response {
	raw, _ := json.Marshal(v)
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(bytes.NewReader(raw)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}
}

func defaultTidalClient(identity map[string]any) (*http.Client, *[]string) {
	if identity == nil {
		identity = tidalIdentityBody("42", strPtr("ada@example.test"), true, strPtr("Ada Lovelace"))
	}
	var tokenBodies []string
	client := mockTidalClient(
		func(r *http.Request) (*http.Response, error) {
			b, _ := io.ReadAll(r.Body)
			tokenBodies = append(tokenBodies, string(b))
			return jsonHTTPResponse(http.StatusOK, map[string]string{"access_token": "tok"}), nil
		},
		func(r *http.Request) (*http.Response, error) {
			return jsonHTTPResponse(http.StatusOK, identity), nil
		},
	)
	return client, &tokenBodies
}

type cookieJar struct {
	cookies map[string]*http.Cookie
}

func newCookieJar() *cookieJar {
	return &cookieJar{cookies: map[string]*http.Cookie{}}
}

func (j *cookieJar) apply(resp *http.Response) {
	for _, c := range resp.Cookies() {
		if c.MaxAge < 0 || (!c.Expires.IsZero() && c.Expires.Before(time.Now())) {
			delete(j.cookies, c.Name)
		} else {
			j.cookies[c.Name] = c
		}
	}
}

func (j *cookieJar) list() []*http.Cookie {
	out := make([]*http.Cookie, 0, len(j.cookies))
	for _, c := range j.cookies {
		out = append(out, c)
	}
	return out
}

func (j *cookieJar) set(name, value string) {
	j.cookies[name] = &http.Cookie{Name: name, Value: value}
}

func (j *cookieJar) clear() {
	j.cookies = map[string]*http.Cookie{}
}

func startLogin(t *testing.T, srv *Server, jar *cookieJar, intent string) string {
	t.Helper()
	path := "/auth/login"
	if intent != "" {
		path += "?intent=" + url.QueryEscape(intent)
	}
	_, resp, _ := doReq(t, srv, http.MethodGet, path, nil, nil, jar.list())
	if resp.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("GET %s status = %d, want 307", path, resp.StatusCode)
	}
	jar.apply(resp)
	u, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse redirect: %v", err)
	}
	if got := u.Query().Get("redirect_uri"); got != "http://test/auth/tidal/callback" {
		t.Fatalf("redirect_uri = %q", got)
	}
	return u.Query().Get("state")
}

func finishLogin(t *testing.T, srv *Server, jar *cookieJar, state string, extra map[string]string) *http.Response {
	t.Helper()
	q := url.Values{"code": {"c0de"}, "state": {state}}
	for k, v := range extra {
		q.Set(k, v)
	}
	_, resp, _ := doReq(t, srv, http.MethodGet, "/auth/tidal/callback?"+q.Encode(), nil, nil, jar.list())
	jar.apply(resp)
	return resp
}

func parseLoginError(t *testing.T, resp *http.Response) map[string]string {
	t.Helper()
	if resp.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("status = %d, want 307", resp.StatusCode)
	}
	u, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	if u.Path != "/" {
		t.Fatalf("location path = %q, want /", u.Path)
	}
	out := map[string]string{}
	for k, v := range u.Query() {
		if len(v) > 0 {
			out[k] = v[0]
		}
	}
	return out
}

func cookieCleared(resp *http.Response, name string) bool {
	for _, c := range resp.Cookies() {
		if c.Name == name && (c.MaxAge < 0 || (!c.Expires.IsZero() && c.Expires.Year() == 1970)) {
			return true
		}
	}
	return false
}

func TestLoginRedirectsToTidalWithPKCEAndCookieFlags(t *testing.T) {
	srv := newAuthTestServer(t, nil, map[string]string{
		"TIDALWAVE_PUBLIC_BASE_URL": "https://music.example",
	}, nil)

	_, resp, _ := doReq(t, srv, http.MethodGet, "/auth/login", nil, nil, nil)
	if resp.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("status = %d, want 307", resp.StatusCode)
	}
	u, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	if u.Scheme+"://"+u.Host+u.Path != "https://login.tidal.com/authorize" {
		t.Errorf("authorize base = %s", u.String())
	}
	if u.Query().Get("scope") != "user.read" || u.Query().Get("code_challenge_method") != "S256" {
		t.Errorf("unexpected query: %v", u.Query())
	}
	var flowCookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == auth.FlowCookie {
			flowCookie = c
		}
	}
	if flowCookie == nil {
		t.Fatalf("missing %s cookie", auth.FlowCookie)
	}
	if !flowCookie.HttpOnly || !flowCookie.Secure || flowCookie.SameSite != http.SameSiteLaxMode || flowCookie.Path != "/" {
		t.Errorf("unexpected cookie flags: %+v", flowCookie)
	}
}

func TestKnownTidalAccountSignsStraightIn(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	client, tokenBodies := defaultTidalClient(nil)
	srv := newAuthTestServer(t, tx, nil, client)
	user := seedUser(t, tx, "ada", strPtr("42"))

	jar := newCookieJar()
	state := startLogin(t, srv, jar, "")
	resp := finishLogin(t, srv, jar, state, nil)

	if resp.StatusCode != http.StatusTemporaryRedirect || resp.Header.Get("Location") != "/" {
		t.Fatalf("status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	sessCookie := jar.cookies[auth.CookieName]
	if sessCookie == nil {
		t.Fatalf("missing session cookie")
	}
	if uid, ok := srv.Sessions.Decode(sessCookie.Value); !ok || uid != user.ID {
		t.Fatalf("decoded uid=%d ok=%v, want %d", uid, ok, user.ID)
	}
	if !cookieCleared(resp, auth.FlowCookie) {
		t.Errorf("expected flow cookie cleared")
	}
	if len(*tokenBodies) != 1 {
		t.Fatalf("token calls = %d, want 1", len(*tokenBodies))
	}
	vals, _ := url.ParseQuery((*tokenBodies)[0])
	if vals.Get("code_verifier") == "" {
		t.Errorf("missing code_verifier in token exchange")
	}
}

func TestNewAccountChoosesNameAndGetsProfile(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	client, _ := defaultTidalClient(nil)
	srv := newAuthTestServer(t, tx, nil, client)

	jar := newCookieJar()
	resp := finishLogin(t, srv, jar, startLogin(t, srv, jar, ""), nil)
	if resp.StatusCode != http.StatusTemporaryRedirect || resp.Header.Get("Location") != "/" {
		t.Fatalf("status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if jar.cookies[auth.CookieName] != nil {
		t.Fatalf("unexpected session cookie before register")
	}

	req, pResp, pRaw := doReq(t, srv, http.MethodGet, "/auth/pending", nil, nil, jar.list())
	if pResp.StatusCode != http.StatusOK {
		t.Fatalf("/auth/pending status = %d", pResp.StatusCode)
	}
	testdb.ValidateResponse(t, req, pResp)
	pending := decodeJSONMap(t, pRaw)
	if pending["suggested_name"] != "Ada_Lovelace" || pending["tidal_user_id"] != "42" {
		t.Fatalf("pending = %v", pending)
	}

	rReq, rResp, rRaw := doReq(t, srv, http.MethodPost, "/auth/register", map[string]string{"username": "ada"}, nil, jar.list())
	if rResp.StatusCode != http.StatusCreated {
		t.Fatalf("/auth/register status = %d (%s)", rResp.StatusCode, string(rRaw))
	}
	testdb.ValidateResponse(t, rReq, rResp)
	jar.apply(rResp)
	created := decodeJSONMap(t, rRaw)
	if created["username"] != "ada" || created["tidal_user_id"] != "42" {
		t.Fatalf("created = %v", created)
	}

	_, meResp, meRaw := doReq(t, srv, http.MethodGet, "/auth/me", nil, nil, jar.list())
	if meResp.StatusCode != http.StatusOK || decodeJSONMap(t, meRaw)["username"] != "ada" {
		t.Fatalf("me = %d %s", meResp.StatusCode, string(meRaw))
	}
	_, p2Resp, _ := doReq(t, srv, http.MethodGet, "/auth/pending", nil, nil, jar.list())
	if p2Resp.StatusCode != http.StatusNotFound {
		t.Fatalf("pending after register = %d, want 404", p2Resp.StatusCode)
	}
	u, err := auth.ProfileForTidalID(context.Background(), tx, "42")
	if err != nil || u == nil || !u.IsAdmin {
		t.Fatalf("first user should be admin: %+v err=%v", u, err)
	}
}

func TestRegisteringTakenOrInvalidNameRefused(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	client, _ := defaultTidalClient(nil)
	srv := newAuthTestServer(t, tx, nil, client)
	seedUser(t, tx, "ada", nil)

	jar := newCookieJar()
	finishLogin(t, srv, jar, startLogin(t, srv, jar, ""), nil)

	_, resp409, _ := doReq(t, srv, http.MethodPost, "/auth/register", map[string]string{"username": "ADA"}, nil, jar.list())
	if resp409.StatusCode != http.StatusConflict {
		t.Errorf("taken name status = %d, want 409", resp409.StatusCode)
	}
	_, resp422, _ := doReq(t, srv, http.MethodPost, "/auth/register", map[string]string{"username": "a"}, nil, jar.list())
	if resp422.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("invalid name status = %d, want 422", resp422.StatusCode)
	}
	_, pResp, _ := doReq(t, srv, http.MethodGet, "/auth/pending", nil, nil, jar.list())
	if pResp.StatusCode != http.StatusOK {
		t.Errorf("pending still available status = %d, want 200", pResp.StatusCode)
	}
}

func TestRegisterWithoutPendingIs404(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)

	_, r1, _ := doReq(t, srv, http.MethodGet, "/auth/pending", nil, nil, nil)
	if r1.StatusCode != http.StatusNotFound {
		t.Errorf("pending status = %d, want 404", r1.StatusCode)
	}
	_, r2, _ := doReq(t, srv, http.MethodPost, "/auth/register", map[string]string{"username": "ada"}, nil, nil)
	if r2.StatusCode != http.StatusNotFound {
		t.Errorf("register status = %d, want 404", r2.StatusCode)
	}
	_, r3, _ := doReq(t, srv, http.MethodGet, "/auth/pending", nil, nil, []*http.Cookie{{Name: auth.PendingCookie, Value: "forged"}})
	if r3.StatusCode != http.StatusNotFound {
		t.Errorf("forged pending status = %d, want 404", r3.StatusCode)
	}
}

func TestDeniedConsentAndExpiredFlows(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	client, _ := defaultTidalClient(nil)
	srv := newAuthTestServer(t, tx, nil, client)

	jar := newCookieJar()
	state := startLogin(t, srv, jar, "")
	_, deniedResp, _ := doReq(t, srv, http.MethodGet, "/auth/tidal/callback?error=access_denied&state="+url.QueryEscape(state), nil, nil, jar.list())
	if got := parseLoginError(t, deniedResp); got["login_error"] != "denied" {
		t.Errorf("denied = %v", got)
	}
	if !cookieCleared(deniedResp, auth.FlowCookie) {
		t.Errorf("expected flow cookie cleared on denied")
	}

	jar.clear()
	startLogin(t, srv, jar, "")
	if got := parseLoginError(t, finishLogin(t, srv, jar, "other-state", nil)); got["login_error"] != "expired" {
		t.Errorf("mismatch state = %v", got)
	}

	jar.clear()
	if got := parseLoginError(t, finishLogin(t, srv, jar, "any", nil)); got["login_error"] != "expired" {
		t.Errorf("missing cookie = %v", got)
	}

	jar.set(auth.FlowCookie, "tampered")
	if got := parseLoginError(t, finishLogin(t, srv, jar, "any", nil)); got["login_error"] != "expired" {
		t.Errorf("tampered cookie = %v", got)
	}

	jar.clear()
	jar.set(auth.FlowCookie, expiredFlowCookie("test-secret", "st", "ver", "signin"))
	if got := parseLoginError(t, finishLogin(t, srv, jar, "st", nil)); got["login_error"] != "expired" {
		t.Errorf("expired cookie = %v", got)
	}
}

func TestTidalFailuresReported(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	cases := []struct {
		name   string
		client *http.Client
	}{
		{
			name: "token",
			client: mockTidalClient(
				func(*http.Request) (*http.Response, error) {
					return jsonHTTPResponse(http.StatusBadRequest, map[string]string{"error": "invalid_grant"}), nil
				},
				func(*http.Request) (*http.Response, error) {
					t.Fatal("identity should not be called")
					return nil, nil
				},
			),
		},
		{
			name: "identity",
			client: mockTidalClient(
				func(*http.Request) (*http.Response, error) {
					return jsonHTTPResponse(http.StatusOK, map[string]string{"access_token": "tok"}), nil
				},
				func(*http.Request) (*http.Response, error) {
					return nil, errors.New("connect error")
				},
			),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := newAuthTestServer(t, tx, nil, tc.client)
			jar := newCookieJar()
			resp := finishLogin(t, srv, jar, startLogin(t, srv, jar, ""), nil)
			if got := parseLoginError(t, resp); got["login_error"] != "tidal" {
				t.Errorf("got %v, want login_error=tidal", got)
			}
		})
	}
}

func TestAllowlistModeRegistration(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	allowEnv := map[string]string{
		"TIDALWAVE_REGISTRATION_MODE":      "allowlist",
		"TIDALWAVE_REGISTRATION_ALLOWLIST": "ada@example.test",
	}

	deniedCases := []struct {
		email    *string
		verified bool
	}{
		{strPtr("ada@example.test"), false},
		{strPtr("eve@example.test"), true},
		{nil, true},
	}
	for _, dc := range deniedCases {
		client, _ := defaultTidalClient(tidalIdentityBody("42", dc.email, dc.verified, strPtr("Ada")))
		srv := newAuthTestServer(t, tx, allowEnv, client)
		jar := newCookieJar()
		resp := finishLogin(t, srv, jar, startLogin(t, srv, jar, ""), nil)
		got := parseLoginError(t, resp)
		if got["login_error"] != "not_allowed" || got["tidal_id"] != "42" {
			t.Errorf("denied = %v, want not_allowed + tidal_id=42", got)
		}
		if jar.cookies[auth.PendingCookie] != nil {
			t.Errorf("unexpected pending cookie")
		}
	}

	client, _ := defaultTidalClient(tidalIdentityBody("42", strPtr("ADA@example.test"), true, strPtr("Ada")))
	srv := newAuthTestServer(t, tx, allowEnv, client)
	jar := newCookieJar()
	finishLogin(t, srv, jar, startLogin(t, srv, jar, ""), nil)
	if _, pResp, _ := doReq(t, srv, http.MethodGet, "/auth/pending", nil, nil, jar.list()); pResp.StatusCode != http.StatusOK {
		t.Fatalf("listed email pending status = %d, want 200", pResp.StatusCode)
	}

	if _, err := tx.Exec(context.Background(), `INSERT INTO allowlist_entries (email) VALUES ('bob@example.test')`); err != nil {
		t.Fatalf("insert allowlist entry: %v", err)
	}
	client2, _ := defaultTidalClient(tidalIdentityBody("7", strPtr("bob@example.test"), true, strPtr("Bob")))
	srv2 := newAuthTestServer(t, tx, allowEnv, client2)
	jar.clear()
	finishLogin(t, srv2, jar, startLogin(t, srv2, jar, ""), nil)
	_, pResp2, pRaw2 := doReq(t, srv2, http.MethodGet, "/auth/pending", nil, nil, jar.list())
	if pResp2.StatusCode != http.StatusOK || decodeJSONMap(t, pRaw2)["tidal_user_id"] != "7" {
		t.Fatalf("runtime email pending = %d %s", pResp2.StatusCode, string(pRaw2))
	}

	seedUser(t, tx, "eve", strPtr("9"))
	client3, _ := defaultTidalClient(tidalIdentityBody("9", strPtr("eve@example.test"), true, strPtr("Eve")))
	srv3 := newAuthTestServer(t, tx, allowEnv, client3)
	jar.clear()
	resp3 := finishLogin(t, srv3, jar, startLogin(t, srv3, jar, ""), nil)
	if resp3.Header.Get("Location") != "/" || jar.cookies[auth.CookieName] == nil {
		t.Fatalf("existing user should sign in regardless of allowlist")
	}
}

func TestAttachTidalFlows(t *testing.T) {
	t.Run("needs session", func(t *testing.T) {
		tx := testdb.BeginTx(t, testAuthPkgKey)
		srv := newAuthTestServer(t, tx, nil, nil)
		_, resp, _ := doReq(t, srv, http.MethodGet, "/auth/login?intent=attach", nil, nil, nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", resp.StatusCode)
		}
	})

	t.Run("connects old profile", func(t *testing.T) {
		tx := testdb.BeginTx(t, testAuthPkgKey)
		client, _ := defaultTidalClient(nil)
		srv := newAuthTestServer(t, tx, nil, client)
		old := seedUser(t, tx, "oldtimer", nil)

		jar := newCookieJar()
		jar.set(auth.CookieName, srv.Sessions.Encode(old.ID))
		resp := finishLogin(t, srv, jar, startLogin(t, srv, jar, "attach"), nil)
		if resp.Header.Get("Location") != "/" {
			t.Fatalf("location = %q, want /", resp.Header.Get("Location"))
		}
		_, meResp, meRaw := doReq(t, srv, http.MethodGet, "/auth/me", nil, nil, jar.list())
		if meResp.StatusCode != http.StatusOK || decodeJSONMap(t, meRaw)["tidal_user_id"] != "42" {
			t.Fatalf("me = %d %s", meResp.StatusCode, string(meRaw))
		}
	})

	t.Run("takes id from empty profile", func(t *testing.T) {
		tx := testdb.BeginTx(t, testAuthPkgKey)
		client, _ := defaultTidalClient(nil)
		srv := newAuthTestServer(t, tx, nil, client)
		old := seedUser(t, tx, "oldtimer", nil)
		fresh := seedUser(t, tx, "fresh", strPtr("42"))

		jar := newCookieJar()
		jar.set(auth.CookieName, srv.Sessions.Encode(old.ID))
		resp := finishLogin(t, srv, jar, startLogin(t, srv, jar, "attach"), nil)
		if resp.Header.Get("Location") != "/" {
			t.Fatalf("location = %q, want /", resp.Header.Get("Location"))
		}
		reloadedOld, _ := auth.LoadUserByID(context.Background(), tx, old.ID)
		if reloadedOld.TidalUserID == nil || *reloadedOld.TidalUserID != "42" {
			t.Fatalf("old tidal_user_id = %v, want 42", reloadedOld.TidalUserID)
		}
		reloadedFresh, _ := auth.LoadUserByID(context.Background(), tx, fresh.ID)
		if reloadedFresh != nil {
			t.Fatalf("expected empty profile deleted, still exists")
		}
	})

	t.Run("refuses id on profile with listens", func(t *testing.T) {
		tx := testdb.BeginTx(t, testAuthPkgKey)
		client, _ := defaultTidalClient(nil)
		srv := newAuthTestServer(t, tx, nil, client)
		old := seedUser(t, tx, "oldtimer", nil)
		other := seedUser(t, tx, "other", strPtr("42"))
		insertListen(t, tx, other.ID, seedListenInput{
			Artist:   "A",
			Track:    "T",
			PlayedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		})

		jar := newCookieJar()
		jar.set(auth.CookieName, srv.Sessions.Encode(old.ID))
		resp := finishLogin(t, srv, jar, startLogin(t, srv, jar, "attach"), nil)
		if got := parseLoginError(t, resp); got["login_error"] != "in_use" {
			t.Fatalf("got %v, want in_use", got)
		}
		reloadedOld, _ := auth.LoadUserByID(context.Background(), tx, old.ID)
		if reloadedOld.TidalUserID != nil {
			t.Fatalf("old tidal_user_id = %v, want nil", *reloadedOld.TidalUserID)
		}
	})
}

func TestRenameMe(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	alice := seedUser(t, tx, "alice", nil)
	seedUser(t, tx, "bob", nil)
	headers := map[string]string{"Cookie": sessionCookieHeader(srv, alice.ID)}

	if _, r, _ := doReq(t, srv, http.MethodPatch, "/auth/me/username", map[string]string{"username": "BOB"}, headers, nil); r.StatusCode != http.StatusConflict {
		t.Errorf("taken rename = %d, want 409", r.StatusCode)
	}
	if _, r, _ := doReq(t, srv, http.MethodPatch, "/auth/me/username", map[string]string{"username": "a b"}, headers, nil); r.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("invalid rename = %d, want 422", r.StatusCode)
	}
	req, renamed, raw := doReq(t, srv, http.MethodPatch, "/auth/me/username", map[string]string{"username": "Alice"}, headers, nil)
	if renamed.StatusCode != http.StatusOK {
		t.Fatalf("rename = %d, want 200", renamed.StatusCode)
	}
	testdb.ValidateResponse(t, req, renamed)
	if decodeJSONMap(t, raw)["username"] != "Alice" {
		t.Errorf("username = %v, want Alice", decodeJSONMap(t, raw)["username"])
	}
	if _, r, _ := doReq(t, srv, http.MethodPatch, "/auth/me/username", map[string]string{"username": "x1"}, nil, nil); r.StatusCode != http.StatusUnauthorized {
		t.Errorf("unauth rename = %d, want 401", r.StatusCode)
	}
}
