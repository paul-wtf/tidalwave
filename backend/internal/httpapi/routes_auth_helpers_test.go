package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/config"
	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

const testAuthPkgKey = "httpapi_auth"

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func testSettings(t *testing.T, overrides map[string]string) config.Settings {
	t.Helper()
	env := map[string]string{
		"TIDALWAVE_SESSION_SECRET":    "test-secret",
		"TIDALWAVE_REGISTRATION_MODE": "open",
		"TIDALWAVE_PUBLIC_BASE_URL":   "http://test",
	}
	for k, v := range overrides {
		env[k] = v
	}
	settings, err := config.LoadFrom(func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	})
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	return settings
}

func newAuthTestServer(t *testing.T, q db.Querier, overrides map[string]string, client *http.Client) *Server {
	t.Helper()
	return NewServer(testSettings(t, overrides), q, client)
}

func seedUser(t *testing.T, q db.Querier, username string, tidalUserID *string) *auth.User {
	t.Helper()
	u, err := auth.CreateProfile(context.Background(), q, username, tidalUserID)
	if err != nil {
		t.Fatalf("create user %q: %v", username, err)
	}
	return u
}

func strPtr(s string) *string {
	return &s
}

func intPtr(i int) *int {
	return &i
}

func sessionCookieHeader(srv *Server, userID int) string {
	return auth.CookieName + "=" + srv.Sessions.Encode(userID)
}

func doReq(
	t *testing.T,
	srv *Server,
	method, path string,
	body any,
	headers map[string]string,
	cookies []*http.Cookie,
) (*http.Request, *http.Response, []byte) {
	t.Helper()
	var bodyReader io.Reader
	if body != nil {
		switch v := body.(type) {
		case []byte:
			bodyReader = bytes.NewReader(v)
		case string:
			bodyReader = bytes.NewBufferString(v)
		default:
			raw, err := json.Marshal(v)
			if err != nil {
				t.Fatalf("marshal request body: %v", err)
			}
			bodyReader = bytes.NewReader(raw)
		}
	}
	req := httptest.NewRequest(method, "http://test"+path, bodyReader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	resp := rec.Result()
	rawResp, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	resp.Body = io.NopCloser(bytes.NewReader(rawResp))
	return req, resp, rawResp
}

func decodeJSONMap(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal json object (%q): %v", string(raw), err)
	}
	return out
}

func expiredFlowCookie(secret, state, verifier, intent string) string {
	key := sha256.Sum256([]byte("tidalwave-flow:" + secret))
	env := map[string]any{
		"d": auth.FlowState{State: state, Verifier: verifier, Intent: intent},
		"e": time.Now().Unix() - 10,
	}
	raw, _ := json.Marshal(env)
	payload := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, key[:])
	mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + sig
}

type seedListenInput struct {
	Artist      string
	ArtistRaw   string
	Track       string
	TrackRaw    string
	Album       *string
	AlbumRaw    *string
	PlayedAt    time.Time
	TrackMBID   *string
	ArtistMBID  *string
	AlbumMBID   *string
	DurationSec *int
	Source      string
	Loved       bool
}

func insertListen(t *testing.T, q db.Querier, userID int, l seedListenInput) {
	t.Helper()
	artistRaw := l.ArtistRaw
	if artistRaw == "" {
		artistRaw = l.Artist
	}
	trackRaw := l.TrackRaw
	if trackRaw == "" {
		trackRaw = l.Track
	}
	albumRaw := l.AlbumRaw
	if albumRaw == nil {
		albumRaw = l.Album
	}
	source := l.Source
	if source == "" {
		source = "lastfm"
	}
	_, err := q.Exec(context.Background(), `
		INSERT INTO listens (
			user_id, track_title, track_title_raw, artist, artist_raw, album, album_raw,
			played_at, track_mbid, artist_mbid, album_mbid, duration_sec, source, loved
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		userID, l.Track, trackRaw, l.Artist, artistRaw, l.Album, albumRaw,
		l.PlayedAt, l.TrackMBID, l.ArtistMBID, l.AlbumMBID, l.DurationSec, source, l.Loved,
	)
	if err != nil {
		t.Fatalf("insert listen: %v", err)
	}
}
