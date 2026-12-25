package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/paul-wtf/tidalwave/backend/internal/stats"
)

var validMovingRanges = map[string]struct{}{
	"rolling_7d":   {},
	"rolling_30d":  {},
	"rolling_90d":  {},
	"rolling_365d": {},
	"this_week":    {},
	"this_month":   {},
	"this_year":    {},
}

type shareCreateRequest struct {
	Label             *string `json:"label"`
	RangeFrom         *string `json:"range_from"`
	RangeTo           *string `json:"range_to"`
	Start             *string `json:"start"`
	End               *string `json:"end"`
	RangeKey          *string `json:"range_key"`
	IncludeNowPlaying bool    `json:"include_now_playing"`
}

type shareResponse struct {
	ShareToken        string  `json:"share_token"`
	Label             *string `json:"label"`
	RangeFrom         *string `json:"range_from"`
	RangeTo           *string `json:"range_to"`
	RangeKey          *string `json:"range_key"`
	IncludeNowPlaying bool    `json:"include_now_playing"`
	CreatedAt         string  `json:"created_at"`
}

func formatOptISO(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := stats.ISOFormat(t.UTC())
	return &s
}

func (s *Server) handleCreateShare(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}

	var body shareCreateRequest
	if r.Body != nil {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "Could not read request body")
			return
		}
		if len(strings.TrimSpace(string(raw))) > 0 {
			if err := json.Unmarshal(raw, &body); err != nil {
				WriteValidationError(w, []any{"body"}, "JSON decode error", "json_invalid")
				return
			}
		}
	}

	var label *string
	if body.Label != nil {
		if utf8.RuneCountInString(*body.Label) > 200 {
			WriteValidationError(w, []any{"body", "label"}, "String should have at most 200 characters", "string_too_long")
			return
		}
		trimmed := strings.TrimSpace(*body.Label)
		if trimmed != "" {
			label = &trimmed
		}
	}

	var rangeFrom, rangeTo, start, end *time.Time
	if body.RangeFrom != nil {
		t, err := parseISOParam(*body.RangeFrom)
		if err != nil {
			WriteValidationError(w, []any{"body", "range_from"}, err.Error(), "datetime_parsing")
			return
		}
		rangeFrom = &t
	}
	if body.RangeTo != nil {
		t, err := parseISOParam(*body.RangeTo)
		if err != nil {
			WriteValidationError(w, []any{"body", "range_to"}, err.Error(), "datetime_parsing")
			return
		}
		rangeTo = &t
	}
	if body.Start != nil {
		t, err := parseDateParam(*body.Start)
		if err != nil {
			WriteValidationError(w, []any{"body", "start"}, err.Error(), "date_parsing")
			return
		}
		start = &t
	}
	if body.End != nil {
		t, err := parseDateParam(*body.End)
		if err != nil {
			WriteValidationError(w, []any{"body", "end"}, err.Error(), "date_parsing")
			return
		}
		end = &t
	}
	if body.RangeKey != nil {
		if _, valid := validMovingRanges[*body.RangeKey]; !valid {
			WriteValidationError(w, []any{"body", "range_key"}, "Invalid range_key", "literal_error")
			return
		}
	}

	lo, hi, err := stats.ResolveRange(user.TimezoneOrUTC(), rangeFrom, rangeTo, start, end)
	if err != nil {
		WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if body.RangeKey != nil && (lo != nil || hi != nil) {
		WriteError(w, http.StatusUnprocessableEntity, "Use either range_key or a fixed range")
		return
	}
	if start != nil && hi == nil {
		now := s.now().UTC()
		hi = &now
	}
	if lo != nil && hi != nil && !lo.Before(*hi) {
		WriteError(w, http.StatusUnprocessableEntity, "Range start must be before its end")
		return
	}

	token, err := generateURLToken()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	var (
		outToken     string
		outLabel     *string
		outRangeFrom *time.Time
		outRangeTo   *time.Time
		outRangeKey  *string
		outIncludeNP bool
		outCreatedAt time.Time
	)
	err = s.DB.QueryRow(r.Context(), `
		INSERT INTO shares (share_token, user_id, label, range_from, range_to, range_key, include_now_playing)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING share_token, label, range_from, range_to, range_key, include_now_playing, created_at`,
		token, user.ID, label, lo, hi, body.RangeKey, body.IncludeNowPlaying,
	).Scan(&outToken, &outLabel, &outRangeFrom, &outRangeTo, &outRangeKey, &outIncludeNP, &outCreatedAt)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	WriteJSON(w, http.StatusCreated, shareResponse{
		ShareToken:        outToken,
		Label:             outLabel,
		RangeFrom:         formatOptISO(outRangeFrom),
		RangeTo:           formatOptISO(outRangeTo),
		RangeKey:          outRangeKey,
		IncludeNowPlaying: outIncludeNP,
		CreatedAt:         stats.ISOFormat(outCreatedAt.UTC()),
	})
}

func (s *Server) handleListShares(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	rows, err := s.DB.Query(r.Context(), `
		SELECT share_token, label, range_from, range_to, range_key, include_now_playing, created_at
		FROM shares
		WHERE user_id = $1 AND revoked_at IS NULL
		ORDER BY created_at DESC, id DESC`,
		user.ID,
	)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	defer rows.Close()

	out := []shareResponse{}
	for rows.Next() {
		var (
			token     string
			label     *string
			rangeFrom *time.Time
			rangeTo   *time.Time
			rangeKey  *string
			includeNP bool
			createdAt time.Time
		)
		if err := rows.Scan(&token, &label, &rangeFrom, &rangeTo, &rangeKey, &includeNP, &createdAt); err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		out = append(out, shareResponse{
			ShareToken:        token,
			Label:             label,
			RangeFrom:         formatOptISO(rangeFrom),
			RangeTo:           formatOptISO(rangeTo),
			RangeKey:          rangeKey,
			IncludeNowPlaying: includeNP,
			CreatedAt:         stats.ISOFormat(createdAt.UTC()),
		})
	}
	if err := rows.Err(); err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (s *Server) handleRevokeShare(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	token := r.PathValue("token")
	if _, err := s.DB.Exec(r.Context(), `
		UPDATE shares
		SET revoked_at = NOW()
		WHERE share_token = $1 AND user_id = $2 AND revoked_at IS NULL`,
		token, user.ID,
	); err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
