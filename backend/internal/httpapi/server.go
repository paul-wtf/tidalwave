package httpapi

import (
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/config"
	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

type Server struct {
	Settings   config.Settings
	DB         db.Querier
	HTTPClient *http.Client
	Sessions   *auth.SessionCodec
	Flows      *auth.FlowCodec
	mux        *http.ServeMux
	handler    http.Handler
}

func NewServer(settings config.Settings, q db.Querier, httpClient *http.Client) *Server {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	s := &Server{
		Settings:   settings,
		DB:         q,
		HTTPClient: httpClient,
		Sessions:   auth.NewSessionCodec(settings.SessionSecret),
		Flows:      auth.NewFlowCodec(settings.SessionSecret),
		mux:        http.NewServeMux(),
	}
	s.registerRoutes()
	s.handler = withAPICORS(s.mux)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /health", s.handleHealth)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) requireUser(w http.ResponseWriter, r *http.Request) (*auth.User, bool) {
	u, err := auth.OptionalUser(r, s.DB, s.Sessions)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return nil, false
	}
	if u == nil {
		WriteError(w, http.StatusUnauthorized, "Not authenticated")
		return nil, false
	}
	return u, true
}

func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) (*auth.User, bool) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return nil, false
	}
	if !u.IsAdmin {
		WriteError(w, http.StatusForbidden, "Admins only")
		return nil, false
	}
	return u, true
}

func RequestScheme(r *http.Request) string {
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		return strings.TrimSpace(strings.Split(proto, ",")[0])
	}
	if r.TLS != nil {
		return "https"
	}
	return "http"
}

func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
