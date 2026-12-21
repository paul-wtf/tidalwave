package tidal

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const (
	testAuthURL  = "https://login.tidal.test/authorize"
	testRedirect = "https://tw.test/auth/tidal/callback"
)

func strPtr(s string) *string { return &s }

func equalStrPtr(a, b *string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func TestNewTidalAuthDefaultClient(t *testing.T) {
	client := NewTidalAuth(nil, Config{
		ClientID:     "cid",
		ClientSecret: "secret",
		AuthURL:      testAuthURL,
		TokenURL:     "https://auth.tidal.test/v1/oauth2/token",
		APIURL:       "https://openapi.tidal.test/v2/",
	})
	if client.http == nil {
		t.Fatal("expected non-nil default http.Client")
	}
	if client.http.Timeout != 15*time.Second {
		t.Fatalf("Timeout = %v, want 15s", client.http.Timeout)
	}
	if client.apiURL != "https://openapi.tidal.test/v2" {
		t.Fatalf("apiURL = %q, want trailing slash stripped", client.apiURL)
	}
}

func TestNewPKCEChallengeIsTheS256OfTheVerifier(t *testing.T) {
	verifier, challenge, err := NewPKCE()
	if err != nil {
		t.Fatalf("NewPKCE: %v", err)
	}
	digest := sha256.Sum256([]byte(verifier))
	wantChallenge := base64.RawURLEncoding.EncodeToString(digest[:])
	if challenge != wantChallenge {
		t.Fatalf("challenge = %q, want %q", challenge, wantChallenge)
	}
	if len(verifier) < 43 || len(verifier) > 128 {
		t.Fatalf("len(verifier) = %d, want in [43, 128]", len(verifier))
	}
	if strings.Contains(verifier+challenge, "=") {
		t.Fatalf("unexpected padding in verifier=%q challenge=%q", verifier, challenge)
	}
	verifier2, _, err := NewPKCE()
	if err != nil {
		t.Fatalf("NewPKCE second call: %v", err)
	}
	if verifier2 == verifier {
		t.Fatal("expected distinct verifiers across calls")
	}
}

func TestAuthorizeURLCarriesPKCEStateAndScope(t *testing.T) {
	client := NewTidalAuth(nil, Config{
		ClientID:     "cid",
		ClientSecret: "secret",
		AuthURL:      testAuthURL,
		TokenURL:     "https://auth.tidal.test/v1/oauth2/token",
		APIURL:       "https://openapi.tidal.test/v2/",
	})

	rawURL := client.AuthorizeURL(testRedirect, "st", "ch")
	parts, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("url.Parse(%q): %v", rawURL, err)
	}
	base := parts.Scheme + "://" + parts.Host + parts.Path
	if base != testAuthURL {
		t.Fatalf("base URL = %q, want %q", base, testAuthURL)
	}

	want := map[string]string{
		"response_type":         "code",
		"client_id":             "cid",
		"redirect_uri":          testRedirect,
		"scope":                 "user.read",
		"code_challenge_method": "S256",
		"code_challenge":        "ch",
		"state":                 "st",
	}
	got := parts.Query()
	if len(got) != len(want) {
		t.Fatalf("query param count = %d, want %d (%v)", len(got), len(want), got)
	}
	for k, w := range want {
		if g := got.Get(k); g != w {
			t.Errorf("query[%q] = %q, want %q", k, g, w)
		}
	}
}

func TestExchangePostsTheCodeWithVerifierAndSecret(t *testing.T) {
	var gotMethod, gotContentType string
	var gotForm url.Values

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotContentType = r.Header.Get("Content-Type")
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		gotForm, err = url.ParseQuery(string(body))
		if err != nil {
			t.Errorf("parse form: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"access_token":"tok","expires_in":14400}`))
	}))
	defer srv.Close()

	client := NewTidalAuth(srv.Client(), Config{
		ClientID:     "cid",
		ClientSecret: "secret",
		AuthURL:      testAuthURL,
		TokenURL:     srv.URL + "/v1/oauth2/token",
		APIURL:       srv.URL + "/v2/",
	})

	tok, err := client.Exchange(context.Background(), "c0de", "v", testRedirect)
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if tok != "tok" {
		t.Fatalf("token = %q, want %q", tok, "tok")
	}
	if gotMethod != http.MethodPost {
		t.Fatalf("method = %q, want POST", gotMethod)
	}
	if gotContentType != "application/x-www-form-urlencoded" {
		t.Fatalf("Content-Type = %q, want application/x-www-form-urlencoded", gotContentType)
	}
	wantForm := map[string]string{
		"grant_type":    "authorization_code",
		"client_id":     "cid",
		"client_secret": "secret",
		"code":          "c0de",
		"redirect_uri":  testRedirect,
		"code_verifier": "v",
	}
	if len(gotForm) != len(wantForm) {
		t.Fatalf("form field count = %d, want %d (%v)", len(gotForm), len(wantForm), gotForm)
	}
	for k, w := range wantForm {
		if g := gotForm.Get(k); g != w {
			t.Errorf("form[%q] = %q, want %q", k, g, w)
		}
	}
}

func TestExchangeFailureRaises(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{name: "400_error", status: http.StatusBadRequest, body: `{"error":"invalid_grant"}`},
		{name: "missing_access_token", status: http.StatusOK, body: `{"token_type":"Bearer"}`},
		{name: "not_json", status: http.StatusOK, body: "not json"},
		{name: "non_object_json", status: http.StatusOK, body: `[]`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			client := NewTidalAuth(srv.Client(), Config{
				ClientID:     "cid",
				ClientSecret: "secret",
				AuthURL:      testAuthURL,
				TokenURL:     srv.URL + "/v1/oauth2/token",
				APIURL:       srv.URL + "/v2/",
			})

			_, err := client.Exchange(context.Background(), "c0de", "v", testRedirect)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			var te *TidalError
			if !errors.As(err, &te) {
				t.Fatalf("expected *TidalError, got %T: %v", err, err)
			}
		})
	}
}

func TestIdentityReadsUsersMe(t *testing.T) {
	var gotMethod, gotPath, gotAuth, gotAccept string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotAccept = r.Header.Get("Accept")
		w.Header().Set("Content-Type", "application/vnd.api+json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":{"id":"42","type":"users","attributes":{"email":"a@b.test","emailVerified":true,"firstName":"Ada"}}}`))
	}))
	defer srv.Close()

	client := NewTidalAuth(srv.Client(), Config{
		ClientID:     "cid",
		ClientSecret: "secret",
		AuthURL:      testAuthURL,
		TokenURL:     srv.URL + "/v1/oauth2/token",
		APIURL:       srv.URL + "/v2/",
	})

	got, err := client.Identity(context.Background(), "tok")
	if err != nil {
		t.Fatalf("Identity: %v", err)
	}
	want := TidalProfile{
		ID:            "42",
		Email:         strPtr("a@b.test"),
		EmailVerified: true,
		FirstName:     strPtr("Ada"),
	}
	if got.ID != want.ID || !equalStrPtr(got.Email, want.Email) || got.EmailVerified != want.EmailVerified || !equalStrPtr(got.FirstName, want.FirstName) {
		t.Fatalf("Identity = %+v, want %+v", got, want)
	}
	if gotMethod != http.MethodGet {
		t.Fatalf("method = %q, want GET", gotMethod)
	}
	if gotPath != "/v2/users/me" {
		t.Fatalf("path = %q, want /v2/users/me", gotPath)
	}
	if gotAuth != "Bearer tok" {
		t.Fatalf("Authorization = %q, want %q", gotAuth, "Bearer tok")
	}
	if gotAccept != "application/vnd.api+json" {
		t.Fatalf("Accept = %q, want %q", gotAccept, "application/vnd.api+json")
	}
}

func TestIdentityWithoutOptionalAttributes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.api+json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":{"id":"42","attributes":{}}}`))
	}))
	defer srv.Close()

	client := NewTidalAuth(srv.Client(), Config{
		ClientID:     "cid",
		ClientSecret: "secret",
		AuthURL:      testAuthURL,
		TokenURL:     srv.URL + "/v1/oauth2/token",
		APIURL:       srv.URL + "/v2/",
	})

	got, err := client.Identity(context.Background(), "tok")
	if err != nil {
		t.Fatalf("Identity: %v", err)
	}
	if got.ID != "42" || got.Email != nil || got.EmailVerified || got.FirstName != nil {
		t.Fatalf("Identity = %+v, want {ID:42 Email:<nil> EmailVerified:false FirstName:<nil>}", got)
	}
}

func TestIdentityNonStringOrEmptyOptionalAttributes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.api+json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":{"id":"42","attributes":{"email":"","emailVerified":"true","firstName":123}}}`))
	}))
	defer srv.Close()

	client := NewTidalAuth(srv.Client(), Config{
		ClientID:     "cid",
		ClientSecret: "secret",
		AuthURL:      testAuthURL,
		TokenURL:     srv.URL + "/v1/oauth2/token",
		APIURL:       srv.URL + "/v2/",
	})

	got, err := client.Identity(context.Background(), "tok")
	if err != nil {
		t.Fatalf("Identity: %v", err)
	}
	if got.ID != "42" || got.Email != nil || got.EmailVerified || got.FirstName != nil {
		t.Fatalf("Identity = %+v, want {ID:42 Email:<nil> EmailVerified:false FirstName:<nil>}", got)
	}
}

func TestIdentityFailureRaises(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{name: "401_unauthorized", status: http.StatusUnauthorized, body: `{"errors":[]}`},
		{name: "missing_user_id", status: http.StatusOK, body: `{"data":{"attributes":{}}}`},
		{name: "not_json", status: http.StatusOK, body: "not json"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			client := NewTidalAuth(srv.Client(), Config{
				ClientID:     "cid",
				ClientSecret: "secret",
				AuthURL:      testAuthURL,
				TokenURL:     srv.URL + "/v1/oauth2/token",
				APIURL:       srv.URL + "/v2/",
			})

			_, err := client.Identity(context.Background(), "tok")
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			var te *TidalError
			if !errors.As(err, &te) {
				t.Fatalf("expected *TidalError, got %T: %v", err, err)
			}
		})
	}
}
