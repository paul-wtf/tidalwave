package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/config"
	"github.com/paul-wtf/tidalwave/backend/internal/stats"
)

func (s *Server) registerAdminRoutes() {
	s.mux.HandleFunc("GET /auth/admin/users", s.handleAdminListUsers)
	s.mux.HandleFunc("DELETE /auth/admin/users/{user_id}", s.handleAdminDeleteUser)
	s.mux.HandleFunc("GET /auth/admin/allowlist", s.handleAdminListAllowlist)
	s.mux.HandleFunc("POST /auth/admin/allowlist", s.handleAdminAddAllowlist)
	s.mux.HandleFunc("DELETE /auth/admin/allowlist/{email}", s.handleAdminRemoveAllowlist)
}

type adminUserResponse struct {
	ID          int    `json:"id"`
	Username    string `json:"username"`
	IsAdmin     bool   `json:"is_admin"`
	TidalLinked bool   `json:"tidal_linked"`
	CreatedAt   string `json:"created_at"`
	Listens     int    `json:"listens"`
}

type allowlistEntryResponse struct {
	Email   string  `json:"email"`
	Fixed   bool    `json:"fixed"`
	Ignored bool    `json:"ignored"`
	AddedAt *string `json:"added_at"`
}

type allowlistListResponse struct {
	Mode    string                   `json:"mode"`
	Entries []allowlistEntryResponse `json:"entries"`
}

func allowlistEntryPayload(entry auth.AllowlistEntry) allowlistEntryResponse {
	var addedAt *string
	if entry.AddedAt != nil {
		ts := stats.ISOFormat(entry.AddedAt.UTC())
		addedAt = &ts
	}
	return allowlistEntryResponse{
		Email:   entry.Email,
		Fixed:   entry.Fixed,
		Ignored: entry.Ignored,
		AddedAt: addedAt,
	}
}

func (s *Server) fixedAllowlist() []string {
	out := make([]string, 0, len(s.Settings.RegistrationAllowlist)+len(s.Settings.IgnoredAllowlist))
	out = append(out, s.Settings.RegistrationAllowlist...)
	out = append(out, s.Settings.IgnoredAllowlist...)
	return out
}

func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	rows, err := s.DB.Query(r.Context(), `
		SELECT u.id, u.username, u.is_admin, u.tidal_user_id IS NOT NULL, u.created_at, COALESCE(l.n, 0)
		FROM users u
		LEFT JOIN (
			SELECT user_id, COUNT(*) AS n
			FROM listens
			GROUP BY user_id
		) l ON l.user_id = u.id
		ORDER BY u.created_at, u.id`)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	defer rows.Close()

	out := []adminUserResponse{}
	for rows.Next() {
		var u adminUserResponse
		var createdAt time.Time
		if err := rows.Scan(&u.ID, &u.Username, &u.IsAdmin, &u.TidalLinked, &createdAt, &u.Listens); err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		u.CreatedAt = stats.ISOFormat(createdAt.UTC())
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	userID, err := strconv.Atoi(r.PathValue("user_id"))
	if err != nil {
		WriteValidationError(w, []any{"path", "user_id"}, "Input should be a valid integer", "int_parsing")
		return
	}
	if userID == admin.ID {
		WriteError(w, http.StatusConflict, "Delete your own account from the account panel")
		return
	}
	user, err := auth.LoadUserByID(r.Context(), s.DB, userID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if user == nil {
		WriteError(w, http.StatusNotFound, "No such user")
		return
	}
	if err := auth.DeleteAccount(r.Context(), s.DB, user.ID); err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminListAllowlist(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	found, err := auth.AllowlistEntries(r.Context(), s.DB, s.Settings.RegistrationAllowlist, s.Settings.IgnoredAllowlist)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	entries := make([]allowlistEntryResponse, 0, len(found))
	for _, e := range found {
		entries = append(entries, allowlistEntryPayload(e))
	}
	WriteJSON(w, http.StatusOK, allowlistListResponse{
		Mode:    s.Settings.RegistrationMode,
		Entries: entries,
	})
}

type allowlistAddBody struct {
	Email *string `json:"email"`
}

func (s *Server) handleAdminAddAllowlist(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	var body allowlistAddBody
	if !decodeJSONBody(w, r, &body) {
		return
	}
	if body.Email == nil {
		WriteValidationError(w, []any{"body", "email"}, "Field required", "missing")
		return
	}
	email := strings.TrimSpace(*body.Email)
	if !config.ValidEmail(email) {
		WriteValidationError(w, []any{"body", "email"}, "Value error, Not an email address", "value_error")
		return
	}
	entry, err := auth.AddAllowlistEntry(r.Context(), s.DB, s.fixedAllowlist(), email)
	if err != nil {
		if errors.Is(err, auth.ErrAlreadyListed) {
			WriteError(w, http.StatusConflict, "Already on the allowlist")
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusCreated, allowlistEntryPayload(entry))
}

func (s *Server) handleAdminRemoveAllowlist(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	email := r.PathValue("email")
	removed, err := auth.RemoveAllowlistEntry(r.Context(), s.DB, s.fixedAllowlist(), email)
	if err != nil {
		if errors.Is(err, auth.ErrFixedEntry) {
			WriteError(w, http.StatusConflict, "Set in TIDALWAVE_REGISTRATION_ALLOWLIST")
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if !removed {
		WriteError(w, http.StatusNotFound, "Not on the allowlist")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
