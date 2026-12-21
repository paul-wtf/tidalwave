package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/paul-wtf/tidalwave/backend/internal/config"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	settings, err := config.LoadFrom(func(k string) (string, bool) {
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
	return NewServer(settings, nil, nil)
}

func TestHealthAndOpenAPIValidation(t *testing.T) {
	srv := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "http://test/health", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	resp := rec.Result()
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	testdb.ValidateResponse(t, req, resp)

	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["status"] != "ok" {
		t.Errorf("body = %v, want status=ok", body)
	}
}

func TestCORSBehaviour(t *testing.T) {
	srv := newTestServer(t)

	// /shared/* gets Access-Control-Allow-Origin: * on GET with Origin.
	req := httptest.NewRequest(http.MethodGet, "http://test/shared/x/summary", nil)
	req.Header.Set("Origin", "https://example.com")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("/shared/ ACAO = %q, want *", got)
	}

	// /listenbrainz//1/submit-listens preflight folds slashes and allows Authorization + Content-Type.
	pre := httptest.NewRequest(http.MethodOptions, "http://test/listenbrainz//1/submit-listens", nil)
	pre.Header.Set("Origin", "https://listen.tidal.com")
	pre.Header.Set("Access-Control-Request-Method", "POST")
	pre.Header.Set("Access-Control-Request-Headers", "Authorization, Content-Type")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, pre)
	if rec.Code != http.StatusOK {
		t.Errorf("listenbrainz preflight status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("listenbrainz ACAO = %q, want *", got)
	}

	// Non-CORS route /auth/me must not send Access-Control-Allow-Origin.
	me := httptest.NewRequest(http.MethodGet, "http://test/auth/me", nil)
	me.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, me)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("/auth/me ACAO = %q, want empty", got)
	}
}

func TestRouteParity(t *testing.T) {
	if os.Getenv("TIDALWAVE_ROUTE_PARITY") != "1" {
		t.Skip("set TIDALWAVE_ROUTE_PARITY=1 once all routes are registered")
	}
	srv := newTestServer(t)
	routes := testdb.OpenAPIRoutes(t)
	var missing []string
	for _, rt := range routes {
		// Replace OpenAPI {param} placeholders with sample path segments.
		samplePath := rt.Path
		for strings.Contains(samplePath, "{") {
			start := strings.IndexByte(samplePath, '{')
			end := strings.IndexByte(samplePath, '}')
			if end < start {
				break
			}
			samplePath = samplePath[:start] + "1" + samplePath[end+1:]
		}
		req := httptest.NewRequest(rt.Method, "http://test"+samplePath, nil)
		_, pattern := srv.mux.Handler(req)
		if pattern == "" {
			missing = append(missing, rt.Method+" "+rt.Path)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("unregistered OpenAPI routes (%d):\n%s", len(missing), strings.Join(missing, "\n"))
	}
}
