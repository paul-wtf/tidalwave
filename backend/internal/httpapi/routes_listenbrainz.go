package httpapi

import (
	"errors"
	"io"
	"net/http"

	"github.com/paul-wtf/tidalwave/backend/internal/scrobble"
)

func (s *Server) registerListenBrainzRoutes() {
	s.mux.HandleFunc("GET /listenbrainz/1/validate-token", s.handleLBValidateToken)
	s.mux.HandleFunc("POST /listenbrainz/1/submit-listens", s.handleLBSubmitListens)
}

func writeListenBrainzError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, map[string]any{"code": status, "error": message})
}

func (s *Server) handleLBValidateToken(w http.ResponseWriter, r *http.Request) {
	raw := scrobble.TokenFromRequest(r.Header.Get("Authorization"), r.URL.Query().Get("token"))
	user, _, err := scrobble.Authenticate(r.Context(), s.DB, raw)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if user == nil {
		WriteJSON(w, http.StatusOK, map[string]any{
			"code":    200,
			"message": "Token invalid.",
			"valid":   false,
		})
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"code":      200,
		"message":   "Token valid.",
		"valid":     true,
		"user_name": user.Username,
	})
}

func (s *Server) handleLBSubmitListens(w http.ResponseWriter, r *http.Request) {
	raw := scrobble.TokenFromRequest(r.Header.Get("Authorization"), r.URL.Query().Get("token"))
	user, tok, err := scrobble.Authenticate(r.Context(), s.DB, raw)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if user == nil {
		writeListenBrainzError(w, http.StatusUnauthorized, "Invalid authorization token.")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeListenBrainzError(w, http.StatusBadRequest, "Invalid JSON document submitted.")
		return
	}
	submission, err := scrobble.ParseSubmission(body)
	if err != nil {
		msg := "Invalid JSON document submitted."
		var se *scrobble.SubmissionError
		if errors.As(err, &se) {
			msg = se.Error()
		}
		writeListenBrainzError(w, http.StatusBadRequest, msg)
		return
	}
	if submission.ListenType == scrobble.ListenTypePlayingNow {
		if err := scrobble.SetPlaying(r.Context(), s.DB, user.ID, submission.Listens[0]); err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		if err := scrobble.MarkUsed(r.Context(), s.DB, tok.ID); err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
	} else {
		if _, err := scrobble.StoreListens(r.Context(), s.DB, user.ID, tok.ID, submission.Listens); err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		if err := scrobble.ClearIfPlaying(r.Context(), s.DB, user.ID, submission.Listens); err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
	}
	WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
