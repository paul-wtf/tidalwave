package httpapi

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/stats"
)

func (s *Server) registerSocialRoutes() {
	s.mux.HandleFunc("GET /comparisons", s.handleCompareOverview)
	s.mux.HandleFunc("POST /comparisons/invites", s.handleCompareCreateInvite)
	s.mux.HandleFunc("GET /comparisons/invites/{token}", s.handleCompareOpenInvite)
	s.mux.HandleFunc("POST /comparisons/invites/{token}/accept", s.handleCompareAcceptInvite)
	s.mux.HandleFunc("DELETE /comparisons/invites/{token}", s.handleCompareRevokeInvite)
	s.mux.HandleFunc("GET /comparisons/{pair_id}", s.handleCompareGet)
	s.mux.HandleFunc("DELETE /comparisons/{pair_id}", s.handleCompareDelete)

	s.mux.HandleFunc("POST /shares", s.handleCreateShare)
	s.mux.HandleFunc("GET /shares", s.handleListShares)
	s.mux.HandleFunc("DELETE /shares/{token}", s.handleRevokeShare)

	s.mux.HandleFunc("GET /s/{token}", s.handleSharePage)
	s.mux.HandleFunc("GET /s/{token}/{rest...}", s.handleSharePage)

	s.mux.HandleFunc("GET /merges", s.handleGetArtistMerges)
	s.mux.HandleFunc("POST /merges", s.handleCreateArtistMerge)
	s.mux.HandleFunc("DELETE /merges", s.handleDeleteArtistMerge)
	s.mux.HandleFunc("GET /merges/albums", s.handleGetAlbumMerges)
	s.mux.HandleFunc("POST /merges/albums", s.handleCreateAlbumMerge)
	s.mux.HandleFunc("DELETE /merges/albums", s.handleDeleteAlbumMerge)
	s.mux.HandleFunc("GET /merges/tracks", s.handleGetTrackMerges)
	s.mux.HandleFunc("POST /merges/tracks", s.handleCreateTrackMerge)
	s.mux.HandleFunc("DELETE /merges/tracks", s.handleDeleteTrackMerge)

	s.mux.HandleFunc("POST /imports", s.handleUploadImport)
	s.mux.HandleFunc("GET /imports", s.handleListImports)
	s.mux.HandleFunc("GET /imports/{import_id}", s.handleGetImport)
	s.mux.HandleFunc("DELETE /imports/{import_id}", s.handleUndoImport)
}

func generateURLToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func parseISOParam(raw string) (time.Time, error) {
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05",
	} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, errors.New("Input should be a valid datetime")
}

func parseDateParam(raw string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return time.Time{}, errors.New("Input should be a valid date")
	}
	return t, nil
}

func parseIntPath(w http.ResponseWriter, r *http.Request, name string) (int, bool) {
	raw := r.PathValue(name)
	v, err := strconv.Atoi(raw)
	if err != nil {
		WriteValidationError(w, []any{"path", name}, "Input should be a valid integer", "int_parsing")
		return 0, false
	}
	return v, true
}

func parseOwnScope(w http.ResponseWriter, r *http.Request, user *auth.User) (stats.Scope, bool) {
	q := r.URL.Query()
	var since, until, start, end *time.Time

	if raw := strings.TrimSpace(q.Get("since")); raw != "" {
		t, err := parseISOParam(raw)
		if err != nil {
			WriteValidationError(w, []any{"query", "since"}, err.Error(), "datetime_parsing")
			return stats.Scope{}, false
		}
		since = &t
	}
	if raw := strings.TrimSpace(q.Get("until")); raw != "" {
		t, err := parseISOParam(raw)
		if err != nil {
			WriteValidationError(w, []any{"query", "until"}, err.Error(), "datetime_parsing")
			return stats.Scope{}, false
		}
		until = &t
	}
	if raw := strings.TrimSpace(q.Get("start")); raw != "" {
		t, err := parseDateParam(raw)
		if err != nil {
			WriteValidationError(w, []any{"query", "start"}, err.Error(), "date_parsing")
			return stats.Scope{}, false
		}
		start = &t
	}
	if raw := strings.TrimSpace(q.Get("end")); raw != "" {
		t, err := parseDateParam(raw)
		if err != nil {
			WriteValidationError(w, []any{"query", "end"}, err.Error(), "date_parsing")
			return stats.Scope{}, false
		}
		end = &t
	}

	tz := user.TimezoneOrUTC()
	lo, hi, err := stats.ResolveRange(tz, since, until, start, end)
	if err != nil {
		WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return stats.Scope{}, false
	}
	return stats.Scope{
		UserID: user.ID,
		TZ:     tz,
		Since:  lo,
		Until:  hi,
	}, true
}

type comparePairResponse struct {
	ID        int     `json:"id"`
	Partner   *string `json:"partner"`
	CreatedAt string  `json:"created_at"`
}

type compareInviteResponse struct {
	Token     string `json:"token"`
	CreatedAt string `json:"created_at"`
}

type compareOverviewResponse struct {
	Pairs   []comparePairResponse   `json:"pairs"`
	Invites []compareInviteResponse `json:"invites"`
}

type compareClockResponse struct {
	You     []int `json:"you"`
	Partner []int `json:"partner"`
}

type compareDetailResponse struct {
	ID            int                  `json:"id"`
	Partner       *string              `json:"partner"`
	CreatedAt     string               `json:"created_at"`
	Overlap       *float64             `json:"overlap"`
	Listens       stats.CompareListens `json:"listens"`
	SharedArtists int                  `json:"shared_artists"`
	Shared        []stats.SharedArtist `json:"shared"`
	OnlyYou       []stats.OnlyArtist   `json:"only_you"`
	OnlyPartner   []stats.OnlyArtist   `json:"only_partner"`
	SharedTracks  []stats.SharedTrack  `json:"shared_tracks"`
	SharedAlbums  []stats.SharedAlbum  `json:"shared_albums"`
	SharedGenres  []stats.SharedGenre  `json:"shared_genres"`
	Clock         compareClockResponse `json:"clock"`
}

func (s *Server) handleCompareOverview(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	ctx := r.Context()

	pairRows, err := s.DB.Query(ctx, `
		SELECT cp.id, u.username, cp.created_at
		FROM compare_pairs cp
		LEFT JOIN users u ON u.id = CASE WHEN cp.low_user_id = $1 THEN cp.high_user_id ELSE cp.low_user_id END
		WHERE cp.low_user_id = $1 OR cp.high_user_id = $1
		ORDER BY cp.created_at DESC`,
		user.ID,
	)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	defer pairRows.Close()

	pairs := []comparePairResponse{}
	for pairRows.Next() {
		var p comparePairResponse
		var createdAt time.Time
		if err := pairRows.Scan(&p.ID, &p.Partner, &createdAt); err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		p.CreatedAt = stats.ISOFormat(createdAt.UTC())
		pairs = append(pairs, p)
	}
	if err := pairRows.Err(); err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	inviteRows, err := s.DB.Query(ctx, `
		SELECT token, created_at
		FROM compare_invites
		WHERE user_id = $1 AND revoked_at IS NULL AND accepted_at IS NULL
		ORDER BY created_at DESC, id DESC`,
		user.ID,
	)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	defer inviteRows.Close()

	invites := []compareInviteResponse{}
	for inviteRows.Next() {
		var inv compareInviteResponse
		var createdAt time.Time
		if err := inviteRows.Scan(&inv.Token, &createdAt); err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		inv.CreatedAt = stats.ISOFormat(createdAt.UTC())
		invites = append(invites, inv)
	}
	if err := inviteRows.Err(); err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	WriteJSON(w, http.StatusOK, compareOverviewResponse{
		Pairs:   pairs,
		Invites: invites,
	})
}

func (s *Server) handleCompareCreateInvite(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	token, err := generateURLToken()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	var createdAt time.Time
	err = s.DB.QueryRow(r.Context(), `
		INSERT INTO compare_invites (token, user_id)
		VALUES ($1, $2)
		RETURNING created_at`,
		token, user.ID,
	).Scan(&createdAt)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusCreated, compareInviteResponse{
		Token:     token,
		CreatedAt: stats.ISOFormat(createdAt.UTC()),
	})
}

func (s *Server) handleCompareOpenInvite(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	token := r.PathValue("token")
	var inviterID int
	var inviterUsername string
	err := s.DB.QueryRow(r.Context(), `
		SELECT ci.user_id, u.username
		FROM compare_invites ci
		JOIN users u ON u.id = ci.user_id
		WHERE ci.token = $1 AND ci.revoked_at IS NULL AND ci.accepted_at IS NULL`,
		token,
	).Scan(&inviterID, &inviterUsername)
	if err != nil {
		if db.IsNotFound(err) {
			WriteError(w, http.StatusNotFound, "Invite not found")
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"inviter": inviterUsername,
		"own":     inviterID == user.ID,
	})
}

func (s *Server) handleCompareAcceptInvite(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	token := r.PathValue("token")

	var inviterID int
	err := s.DB.QueryRow(ctx, `
		SELECT user_id
		FROM compare_invites
		WHERE token = $1 AND revoked_at IS NULL AND accepted_at IS NULL`,
		token,
	).Scan(&inviterID)
	if err != nil {
		if db.IsNotFound(err) {
			WriteError(w, http.StatusNotFound, "Invite not found")
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if inviterID == user.ID {
		WriteError(w, http.StatusConflict, "This is your own invite")
		return
	}

	low, high := inviterID, user.ID
	if low > high {
		low, high = high, low
	}

	var existingID int
	err = s.DB.QueryRow(ctx, `
		SELECT id FROM compare_pairs WHERE low_user_id = $1 AND high_user_id = $2`,
		low, high,
	).Scan(&existingID)
	if err == nil {
		WriteError(w, http.StatusConflict, "You already compare with each other")
		return
	}
	if !db.IsNotFound(err) {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	var claimedID int
	err = s.DB.QueryRow(ctx, `
		UPDATE compare_invites
		SET accepted_at = NOW()
		WHERE token = $1 AND revoked_at IS NULL AND accepted_at IS NULL
		RETURNING id`,
		token,
	).Scan(&claimedID)
	if err != nil {
		if db.IsNotFound(err) {
			WriteError(w, http.StatusNotFound, "Invite not found")
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	var pairID int
	var createdAt time.Time
	err = s.DB.QueryRow(ctx, `
		INSERT INTO compare_pairs (low_user_id, high_user_id)
		VALUES ($1, $2)
		RETURNING id, created_at`,
		low, high,
	).Scan(&pairID, &createdAt)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	var partner *string
	var username string
	if err := s.DB.QueryRow(ctx, `SELECT username FROM users WHERE id = $1`, inviterID).Scan(&username); err == nil {
		partner = &username
	} else if !db.IsNotFound(err) {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	WriteJSON(w, http.StatusCreated, comparePairResponse{
		ID:        pairID,
		Partner:   partner,
		CreatedAt: stats.ISOFormat(createdAt.UTC()),
	})
}

func (s *Server) handleCompareRevokeInvite(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	token := r.PathValue("token")
	var revokedID int
	err := s.DB.QueryRow(r.Context(), `
		UPDATE compare_invites
		SET revoked_at = NOW()
		WHERE token = $1 AND revoked_at IS NULL AND accepted_at IS NULL AND user_id = $2
		RETURNING id`,
		token, user.ID,
	).Scan(&revokedID)
	if err != nil {
		if db.IsNotFound(err) {
			WriteError(w, http.StatusNotFound, "Invite not found")
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCompareGet(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	pairID, ok := parseIntPath(w, r, "pair_id")
	if !ok {
		return
	}
	limit := 10
	if raw := r.URL.Query().Get("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			WriteValidationError(w, []any{"query", "limit"}, "Input should be a valid integer", "int_parsing")
			return
		}
		if v < 1 {
			WriteValidationError(w, []any{"query", "limit"}, "Input should be greater than or equal to 1", "greater_than_equal")
			return
		}
		if v > 50 {
			WriteValidationError(w, []any{"query", "limit"}, "Input should be less than or equal to 50", "less_than_equal")
			return
		}
		limit = v
	}

	scope, ok := parseOwnScope(w, r, user)
	if !ok {
		return
	}
	ctx := r.Context()

	var lowID, highID int
	var createdAt time.Time
	err := s.DB.QueryRow(ctx, `
		SELECT low_user_id, high_user_id, created_at
		FROM compare_pairs
		WHERE id = $1 AND (low_user_id = $2 OR high_user_id = $2)`,
		pairID, user.ID,
	).Scan(&lowID, &highID, &createdAt)
	if err != nil {
		if db.IsNotFound(err) {
			WriteError(w, http.StatusNotFound, "No such comparison")
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	partnerID := lowID
	if lowID == user.ID {
		partnerID = highID
	}

	var partner *string
	var username string
	if err := s.DB.QueryRow(ctx, `SELECT username FROM users WHERE id = $1`, partnerID).Scan(&username); err == nil {
		partner = &username
	} else if !db.IsNotFound(err) {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	partnerScope := scope
	partnerScope.UserID = partnerID

	youArtists, err := stats.ArtistCounts(ctx, s.DB, scope)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	partnerArtists, err := stats.ArtistCounts(ctx, s.DB, partnerScope)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	youTracks, err := stats.TrackCounts(ctx, s.DB, scope)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	partnerTracks, err := stats.TrackCounts(ctx, s.DB, partnerScope)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	youAlbums, err := stats.AlbumCounts(ctx, s.DB, scope)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	partnerAlbums, err := stats.AlbumCounts(ctx, s.DB, partnerScope)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	youGenres, err := stats.GenreCounts(ctx, s.DB, scope)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	partnerGenres, err := stats.GenreCounts(ctx, s.DB, partnerScope)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	youClock, err := stats.ListeningClock(ctx, s.DB, scope, nil, nil, nil)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	partnerClock, err := stats.ListeningClock(ctx, s.DB, partnerScope, nil, nil, nil)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	cmp := stats.Compare(youArtists, partnerArtists, limit)
	WriteJSON(w, http.StatusOK, compareDetailResponse{
		ID:            pairID,
		Partner:       partner,
		CreatedAt:     stats.ISOFormat(createdAt.UTC()),
		Overlap:       cmp.Overlap,
		Listens:       cmp.Listens,
		SharedArtists: cmp.SharedArtists,
		Shared:        cmp.Shared,
		OnlyYou:       cmp.OnlyYou,
		OnlyPartner:   cmp.OnlyPartner,
		SharedTracks:  stats.CompareTracks(youTracks, partnerTracks, limit),
		SharedAlbums:  stats.CompareAlbums(youAlbums, partnerAlbums, limit),
		SharedGenres:  stats.CompareGenres(youGenres, partnerGenres, limit),
		Clock: compareClockResponse{
			You:     youClock,
			Partner: partnerClock,
		},
	})
}

func (s *Server) handleCompareDelete(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	pairID, ok := parseIntPath(w, r, "pair_id")
	if !ok {
		return
	}
	var deletedID int
	err := s.DB.QueryRow(r.Context(), `
		DELETE FROM compare_pairs
		WHERE id = $1 AND (low_user_id = $2 OR high_user_id = $2)
		RETURNING id`,
		pairID, user.ID,
	).Scan(&deletedID)
	if err != nil {
		if db.IsNotFound(err) {
			WriteError(w, http.StatusNotFound, "No such comparison")
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
