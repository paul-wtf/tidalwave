package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/paul-wtf/tidalwave/backend/internal/scrobble"
	"github.com/paul-wtf/tidalwave/backend/internal/stats"
)

func (s *Server) registerScrobbleTokenRoutes() {
	s.mux.HandleFunc("GET /auth/scrobble-tokens", s.handleListScrobbleTokens)
	s.mux.HandleFunc("POST /auth/scrobble-tokens", s.handleCreateScrobbleToken)
	s.mux.HandleFunc("DELETE /auth/scrobble-tokens/{token_id}", s.handleDeleteScrobbleToken)
}

type scrobbleTokenResponse struct {
	ID         int     `json:"id"`
	Label      *string `json:"label"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at"`
}

type scrobbleTokenCreatedResponse struct {
	scrobbleTokenResponse
	Token string `json:"token"`
}

func scrobbleTokenPayload(tok scrobble.Token) scrobbleTokenResponse {
	var lastUsed *string
	if tok.LastUsedAt != nil {
		ts := stats.ISOFormat(tok.LastUsedAt.UTC())
		lastUsed = &ts
	}
	return scrobbleTokenResponse{
		ID:         tok.ID,
		Label:      tok.Label,
		CreatedAt:  stats.ISOFormat(tok.CreatedAt.UTC()),
		LastUsedAt: lastUsed,
	}
}

func (s *Server) handleListScrobbleTokens(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	rows, err := scrobble.ListTokens(r.Context(), s.DB, user.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	out := make([]scrobbleTokenResponse, 0, len(rows))
	for _, row := range rows {
		out = append(out, scrobbleTokenPayload(row))
	}
	WriteJSON(w, http.StatusOK, out)
}

type scrobbleTokenCreateBody struct {
	Label *string `json:"label"`
}

func (s *Server) handleCreateScrobbleToken(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var body scrobbleTokenCreateBody
	if !decodeJSONBody(w, r, &body) {
		return
	}
	var label *string
	if body.Label != nil {
		if utf8.RuneCountInString(*body.Label) > 40 {
			WriteValidationError(w, []any{"body", "label"}, "String should have at most 40 characters", "string_too_long")
			return
		}
		trimmed := strings.TrimSpace(*body.Label)
		if trimmed != "" {
			label = &trimmed
		}
	}
	row, rawToken, err := scrobble.CreateToken(r.Context(), s.DB, user.ID, label)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusCreated, scrobbleTokenCreatedResponse{
		scrobbleTokenResponse: scrobbleTokenPayload(row),
		Token:                 rawToken,
	})
}

func (s *Server) handleDeleteScrobbleToken(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	tokenID, err := strconv.Atoi(r.PathValue("token_id"))
	if err != nil {
		WriteValidationError(w, []any{"path", "token_id"}, "Input should be a valid integer", "int_parsing")
		return
	}
	deleted, err := scrobble.DeleteToken(r.Context(), s.DB, user.ID, tokenID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if !deleted {
		WriteError(w, http.StatusNotFound, "No such token")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
