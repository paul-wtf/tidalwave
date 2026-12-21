package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/reports"
	"github.com/paul-wtf/tidalwave/backend/internal/stats"
	"github.com/paul-wtf/tidalwave/backend/internal/tidal"
)

var (
	exportBatchSize  = 5000
	loadLocation     = time.LoadLocation
	exportFilenameRE = regexp.MustCompile(`[^A-Za-z0-9_.-]`)
)

func (s *Server) registerAuthRoutes() {
	s.mux.HandleFunc("GET /auth/login", s.handleAuthLogin)
	s.mux.HandleFunc("GET /auth/tidal/callback", s.handleTidalCallback)
	s.mux.HandleFunc("GET /auth/pending", s.handleAuthPending)
	s.mux.HandleFunc("POST /auth/register", s.handleAuthRegister)
	s.mux.HandleFunc("PATCH /auth/me/username", s.handleAuthRenameMe)
	s.mux.HandleFunc("POST /auth/logout", s.handleAuthLogout)
	s.mux.HandleFunc("GET /auth/config", s.handleAuthConfig)
	s.mux.HandleFunc("GET /auth/me", s.handleAuthMe)
	s.mux.HandleFunc("PATCH /auth/me", s.handleAuthUpdateMe)
	s.mux.HandleFunc("PUT /auth/me/webhook", s.handleAuthSetWebhook)
	s.mux.HandleFunc("DELETE /auth/me/webhook", s.handleAuthClearWebhook)
	s.mux.HandleFunc("POST /auth/me/webhook/test", s.handleAuthTestWebhook)
	s.mux.HandleFunc("DELETE /auth/me", s.handleAuthDeleteMe)
	s.mux.HandleFunc("GET /auth/export", s.handleAuthExport)

	s.registerAdminRoutes()
	s.registerScrobbleTokenRoutes()
	s.registerListenBrainzRoutes()
}

func (s *Server) setCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   strings.HasPrefix(s.Settings.PublicBaseURL, "https"),
	})
}

func deleteCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) redirectURI() string {
	return s.Settings.PublicBaseURL + "/auth/tidal/callback"
}

func (s *Server) signedIn(w http.ResponseWriter, user *auth.User) {
	s.setCookie(w, auth.CookieName, s.Sessions.Encode(user.ID), 0)
}

func writeRedirect(w http.ResponseWriter, location string) {
	w.Header().Set("Location", location)
	w.WriteHeader(http.StatusTemporaryRedirect)
}

func loginError(w http.ResponseWriter, code string, extra map[string]string) {
	params := url.Values{"login_error": {code}}
	for k, v := range extra {
		params.Set(k, v)
	}
	deleteCookie(w, auth.FlowCookie)
	writeRedirect(w, "/?"+params.Encode())
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		WriteValidationError(w, []any{"body"}, "JSON decode error", "json_invalid")
		return false
	}
	return true
}

func randomState() (string, error) {
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}

type meResponse struct {
	Username            string  `json:"username"`
	IsAdmin             bool    `json:"is_admin"`
	Timezone            *string `json:"timezone"`
	TidalUserID         *string `json:"tidal_user_id"`
	WeeklyReportWebhook *string `json:"weekly_report_webhook"`
}

func mePayload(user *auth.User) meResponse {
	var masked *string
	if user.DiscordWebhookURL != nil && *user.DiscordWebhookURL != "" {
		m := reports.Mask(*user.DiscordWebhookURL)
		masked = &m
	}
	return meResponse{
		Username:            user.Username,
		IsAdmin:             user.IsAdmin,
		Timezone:            user.Timezone,
		TidalUserID:         user.TidalUserID,
		WeeklyReportWebhook: masked,
	}
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	intent := "signin"
	if r.URL.Query().Has("intent") {
		intent = r.URL.Query().Get("intent")
	}
	if intent != "signin" && intent != "attach" {
		WriteValidationError(w, []any{"query", "intent"}, "Input should be 'signin' or 'attach'", "literal_error")
		return
	}

	user, err := auth.OptionalUser(r, s.DB, s.Sessions)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if intent == "attach" && user == nil {
		WriteError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}

	state, err := randomState()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	verifier, challenge, err := tidal.NewPKCE()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	flowTok, err := s.Flows.EncodeFlow(state, verifier, intent)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	s.setCookie(w, auth.FlowCookie, flowTok, auth.FlowMaxAge)
	writeRedirect(w, s.Tidal.AuthorizeURL(s.redirectURI(), state, challenge))
}

func (s *Server) handleTidalCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var flowCookieVal string
	if c, err := r.Cookie(auth.FlowCookie); err == nil {
		flowCookieVal = c.Value
	}
	started, ok := s.Flows.DecodeFlow(flowCookieVal)
	if q.Has("error") {
		loginError(w, "denied", nil)
		return
	}
	code := q.Get("code")
	state := q.Get("state")
	if !ok || started == nil || code == "" || state != started.State {
		loginError(w, "expired", nil)
		return
	}

	token, err := s.Tidal.Exchange(r.Context(), code, started.Verifier, s.redirectURI())
	if err != nil {
		loginError(w, "tidal", nil)
		return
	}
	identity, err := s.Tidal.Identity(r.Context(), token)
	if err != nil {
		loginError(w, "tidal", nil)
		return
	}

	if started.Intent == "attach" {
		user, err := auth.OptionalUser(r, s.DB, s.Sessions)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		if user == nil {
			loginError(w, "expired", nil)
			return
		}
		if err := auth.AttachTidal(r.Context(), s.DB, user, identity.ID); err != nil {
			if errors.Is(err, auth.ErrTidalIDInUse) {
				loginError(w, "in_use", nil)
				return
			}
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		deleteCookie(w, auth.FlowCookie)
		writeRedirect(w, "/")
		return
	}

	known, err := auth.ProfileForTidalID(r.Context(), s.DB, identity.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	deleteCookie(w, auth.FlowCookie)
	if known != nil {
		deleteCookie(w, auth.PendingCookie)
		s.signedIn(w, known)
		writeRedirect(w, "/")
		return
	}

	err = auth.CheckRegistrationAllowed(
		r.Context(), s.DB, identity.Email, identity.EmailVerified,
		s.Settings.RegistrationMode, s.Settings.RegistrationAllowlist,
	)
	if err != nil {
		if errors.Is(err, auth.ErrRegistrationDenied) {
			loginError(w, "not_allowed", map[string]string{"tidal_id": identity.ID})
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	pendingTok, err := s.Flows.EncodePending(identity.ID, identity.FirstName)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	s.setCookie(w, auth.PendingCookie, pendingTok, auth.PendingMaxAge)
	writeRedirect(w, "/")
}

func (s *Server) pendingRegistration(w http.ResponseWriter, r *http.Request) (*auth.PendingRegistration, bool) {
	var raw string
	if c, err := r.Cookie(auth.PendingCookie); err == nil {
		raw = c.Value
	}
	pending, ok := s.Flows.DecodePending(raw)
	if !ok || pending == nil || pending.TidalUserID == "" {
		WriteError(w, http.StatusNotFound, "No sign-in waiting for a name")
		return nil, false
	}
	return pending, true
}

func (s *Server) handleAuthPending(w http.ResponseWriter, r *http.Request) {
	pending, ok := s.pendingRegistration(w, r)
	if !ok {
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{
		"suggested_name": auth.SuggestName(pending.FirstName),
		"tidal_user_id":  pending.TidalUserID,
	})
}

type nameBody struct {
	Username *string `json:"username"`
}

func (s *Server) handleAuthRegister(w http.ResponseWriter, r *http.Request) {
	var body nameBody
	if !decodeJSONBody(w, r, &body) {
		return
	}
	if body.Username == nil {
		WriteValidationError(w, []any{"body", "username"}, "Field required", "missing")
		return
	}

	pending, ok := s.pendingRegistration(w, r)
	if !ok {
		return
	}

	user, err := auth.ProfileForTidalID(r.Context(), s.DB, pending.TidalUserID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if user == nil {
		tidalID := pending.TidalUserID
		user, err = auth.CreateProfile(r.Context(), s.DB, strings.TrimSpace(*body.Username), &tidalID)
		if err != nil {
			if errors.Is(err, auth.ErrUsernameTaken) {
				WriteError(w, http.StatusConflict, "That name is taken")
				return
			}
			if errors.Is(err, auth.ErrInvalidUsername) {
				WriteError(w, http.StatusUnprocessableEntity, "Not a valid name")
				return
			}
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
	}

	deleteCookie(w, auth.PendingCookie)
	s.signedIn(w, user)
	WriteJSON(w, http.StatusCreated, mePayload(user))
}

func (s *Server) handleAuthRenameMe(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var body nameBody
	if !decodeJSONBody(w, r, &body) {
		return
	}
	if body.Username == nil {
		WriteValidationError(w, []any{"body", "username"}, "Field required", "missing")
		return
	}

	if err := auth.RenameProfile(r.Context(), s.DB, user, strings.TrimSpace(*body.Username)); err != nil {
		if errors.Is(err, auth.ErrUsernameTaken) {
			WriteError(w, http.StatusConflict, "That name is taken")
			return
		}
		if errors.Is(err, auth.ErrInvalidUsername) {
			WriteError(w, http.StatusUnprocessableEntity, "Not a valid name")
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusOK, mePayload(user))
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	deleteCookie(w, auth.CookieName)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAuthConfig(w http.ResponseWriter, r *http.Request) {
	var linkhop *string
	if s.Settings.LinkhopURL != "" {
		v := s.Settings.LinkhopURL
		linkhop = &v
	}
	WriteJSON(w, http.StatusOK, map[string]*string{"linkhop_url": linkhop})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	WriteJSON(w, http.StatusOK, mePayload(user))
}

type meUpdateBody struct {
	Timezone *string `json:"timezone"`
}

func validTimezoneShape(tz string) bool {
	if tz == "" || strings.ContainsRune(tz, 0) {
		return false
	}
	if strings.HasPrefix(tz, "/") || strings.HasSuffix(tz, "/") || strings.Contains(tz, "..") {
		return false
	}
	return true
}

func (s *Server) handleAuthUpdateMe(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var body meUpdateBody
	if !decodeJSONBody(w, r, &body) {
		return
	}
	if body.Timezone == nil {
		WriteValidationError(w, []any{"body", "timezone"}, "Field required", "missing")
		return
	}
	tz := *body.Timezone
	if !validTimezoneShape(tz) {
		WriteError(w, http.StatusUnprocessableEntity, "Unknown timezone")
		return
	}
	if _, err := loadLocation(tz); err != nil {
		WriteError(w, http.StatusUnprocessableEntity, "Unknown timezone")
		return
	}
	var known int
	err := s.DB.QueryRow(r.Context(), `SELECT 1 FROM pg_timezone_names WHERE name = $1`, tz).Scan(&known)
	if err != nil {
		if db.IsNotFound(err) {
			WriteError(w, http.StatusUnprocessableEntity, "Unknown timezone")
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE users SET timezone = $1 WHERE id = $2`, tz, user.ID); err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	user.Timezone = &tz
	WriteJSON(w, http.StatusOK, mePayload(user))
}

type webhookUpdateBody struct {
	URL *string `json:"url"`
}

func (s *Server) handleAuthSetWebhook(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var body webhookUpdateBody
	if !decodeJSONBody(w, r, &body) {
		return
	}
	if body.URL == nil {
		WriteValidationError(w, []any{"body", "url"}, "Field required", "missing")
		return
	}
	cleaned, valid := reports.ValidWebhook(*body.URL)
	if !valid {
		WriteError(w, http.StatusUnprocessableEntity, "Not a Discord webhook URL (https://discord.com/api/webhooks/…)")
		return
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE users SET discord_webhook_url = $1 WHERE id = $2`, cleaned, user.ID); err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	user.DiscordWebhookURL = &cleaned
	WriteJSON(w, http.StatusOK, mePayload(user))
}

func (s *Server) handleAuthClearWebhook(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE users SET discord_webhook_url = NULL WHERE id = $1`, user.ID); err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	user.DiscordWebhookURL = nil
	WriteJSON(w, http.StatusOK, mePayload(user))
}

func (s *Server) handleAuthTestWebhook(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if user.DiscordWebhookURL == nil || *user.DiscordWebhookURL == "" {
		WriteError(w, http.StatusConflict, "No webhook saved")
		return
	}
	embed := reports.ConnectedEmbed(*user, s.Settings.PublicBaseURL)
	if err := reports.Post(r.Context(), s.HTTPClient, *user.DiscordWebhookURL, embed); err != nil {
		var wf *reports.WebhookFailed
		if errors.As(err, &wf) {
			WriteError(w, http.StatusBadGateway, wf.Error())
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAuthDeleteMe(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if err := auth.DeleteAccount(r.Context(), s.DB, user.ID); err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	deleteCookie(w, auth.CookieName)
	w.WriteHeader(http.StatusNoContent)
}

var (
	exportCSVHeader = []string{
		"played_at", "artist", "track", "album", "track_mbid", "artist_mbid", "album_mbid",
		"duration_sec", "artist_raw", "track_title_raw", "album_raw", "source", "loved",
	}
	mergeCSVHeader = []string{"variant", "canonical", "merged_at"}
)

type exportListen struct {
	PlayedAt      string  `json:"played_at"`
	Artist        string  `json:"artist"`
	Track         string  `json:"track"`
	Album         *string `json:"album"`
	TrackMBID     *string `json:"track_mbid"`
	ArtistMBID    *string `json:"artist_mbid"`
	AlbumMBID     *string `json:"album_mbid"`
	DurationSec   *int    `json:"duration_sec"`
	ArtistRaw     string  `json:"artist_raw"`
	TrackTitleRaw string  `json:"track_title_raw"`
	AlbumRaw      *string `json:"album_raw"`
	Source        string  `json:"source"`
	Loved         bool    `json:"loved"`
	playedAtRaw   time.Time
	id            int
}

type exportMerge struct {
	Variant   string `json:"variant"`
	Canonical string `json:"canonical"`
	MergedAt  string `json:"merged_at"`
}

type exportScopedMerge struct {
	Artist    string `json:"artist"`
	Variant   string `json:"variant"`
	Canonical string `json:"canonical"`
	MergedAt  string `json:"merged_at"`
}

func (s *Server) queryExportBatch(ctx context.Context, userID int, afterTime *time.Time, afterID int) ([]exportListen, error) {
	var (
		query string
		args  []any
	)
	if afterTime == nil {
		query = `
			SELECT played_at, artist, track_title, album,
			       track_mbid, artist_mbid, album_mbid, duration_sec,
			       artist_raw, track_title_raw, album_raw, source, loved, id
			FROM listens
			WHERE user_id = $1
			ORDER BY played_at, id
			LIMIT $2`
		args = []any{userID, exportBatchSize}
	} else {
		query = `
			SELECT played_at, artist, track_title, album,
			       track_mbid, artist_mbid, album_mbid, duration_sec,
			       artist_raw, track_title_raw, album_raw, source, loved, id
			FROM listens
			WHERE user_id = $1 AND (played_at, id) > ($2, $3)
			ORDER BY played_at, id
			LIMIT $4`
		args = []any{userID, *afterTime, afterID, exportBatchSize}
	}
	rows, err := s.DB.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var batch []exportListen
	for rows.Next() {
		var item exportListen
		if err := rows.Scan(
			&item.playedAtRaw, &item.Artist, &item.Track, &item.Album,
			&item.TrackMBID, &item.ArtistMBID, &item.AlbumMBID, &item.DurationSec,
			&item.ArtistRaw, &item.TrackTitleRaw, &item.AlbumRaw, &item.Source, &item.Loved, &item.id,
		); err != nil {
			return nil, err
		}
		item.PlayedAt = stats.ISOFormat(item.playedAtRaw.UTC())
		batch = append(batch, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return batch, nil
}

func (s *Server) queryExportMerges(ctx context.Context, userID int) ([]exportMerge, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT variant, canonical, created_at
		FROM artist_merges
		WHERE user_id = $1
		ORDER BY canonical, variant`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []exportMerge{}
	for rows.Next() {
		var m exportMerge
		var at time.Time
		if err := rows.Scan(&m.Variant, &m.Canonical, &at); err != nil {
			return nil, err
		}
		m.MergedAt = stats.ISOFormat(at.UTC())
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Server) queryExportScopedMerges(ctx context.Context, table string, userID int) ([]exportScopedMerge, error) {
	rows, err := s.DB.Query(ctx, fmt.Sprintf(`
		SELECT artist, variant, canonical, created_at
		FROM %s
		WHERE user_id = $1
		ORDER BY artist, canonical, variant`, table), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []exportScopedMerge{}
	for rows.Next() {
		var m exportScopedMerge
		var at time.Time
		if err := rows.Scan(&m.Artist, &m.Variant, &m.Canonical, &at); err != nil {
			return nil, err
		}
		m.MergedAt = stats.ISOFormat(at.UTC())
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func optStr(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func optInt(v *int) string {
	if v == nil {
		return ""
	}
	return strconv.Itoa(*v)
}

func pyBool(v bool) string {
	if v {
		return "True"
	}
	return "False"
}

func marshalNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func (s *Server) handleAuthExport(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	format := q.Get("format")
	if format != "csv" && format != "json" {
		WriteValidationError(w, []any{"query", "format"}, "Input should be 'csv' or 'json'", "literal_error")
		return
	}
	part := "listens"
	if q.Has("part") {
		part = q.Get("part")
	}
	if part != "listens" && part != "merges" {
		WriteValidationError(w, []any{"query", "part"}, "Input should be 'listens' or 'merges'", "literal_error")
		return
	}
	if part == "merges" && format != "csv" {
		WriteError(w, http.StatusUnprocessableEntity, "The JSON export already holds the merges")
		return
	}

	name := exportFilenameRE.ReplaceAllString(user.Username, "_")
	if part == "merges" {
		name += "-merges"
	}
	mediaType := "application/json"
	if format == "csv" {
		mediaType = "text/csv; charset=utf-8"
	}
	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="tidalwave-%s.%s"`, name, format))

	ctx := r.Context()
	if part == "merges" {
		merges, err := s.queryExportMerges(ctx, user.ID)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		w.WriteHeader(http.StatusOK)
		cw := csv.NewWriter(w)
		_ = cw.Write(mergeCSVHeader)
		for _, m := range merges {
			_ = cw.Write([]string{m.Variant, m.Canonical, m.MergedAt})
		}
		cw.Flush()
		return
	}

	if format == "csv" {
		w.WriteHeader(http.StatusOK)
		cw := csv.NewWriter(w)
		_ = cw.Write(exportCSVHeader)
		var afterTime *time.Time
		var afterID int
		for {
			batch, err := s.queryExportBatch(ctx, user.ID, afterTime, afterID)
			if err != nil {
				slog.Error("export csv batch", "err", err)
				return
			}
			if len(batch) == 0 {
				break
			}
			for _, item := range batch {
				_ = cw.Write([]string{
					item.PlayedAt, item.Artist, item.Track, optStr(item.Album),
					optStr(item.TrackMBID), optStr(item.ArtistMBID), optStr(item.AlbumMBID),
					optInt(item.DurationSec), item.ArtistRaw, item.TrackTitleRaw,
					optStr(item.AlbumRaw), item.Source, pyBool(item.Loved),
				})
			}
			cw.Flush()
			last := batch[len(batch)-1]
			t := last.playedAtRaw
			afterTime = &t
			afterID = last.id
		}
		cw.Flush()
		return
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"listens": [`))
	sep := "\n"
	var afterTime *time.Time
	var afterID int
	for {
		batch, err := s.queryExportBatch(ctx, user.ID, afterTime, afterID)
		if err != nil {
			slog.Error("export json batch", "err", err)
			return
		}
		if len(batch) == 0 {
			break
		}
		for _, item := range batch {
			raw, err := marshalNoEscape(item)
			if err != nil {
				slog.Error("marshal export listen", "err", err)
				return
			}
			_, _ = w.Write([]byte(sep))
			_, _ = w.Write(raw)
			sep = ",\n"
		}
		last := batch[len(batch)-1]
		t := last.playedAtRaw
		afterTime = &t
		afterID = last.id
	}

	merges, err := s.queryExportMerges(ctx, user.ID)
	if err != nil {
		slog.Error("export json merges", "err", err)
		return
	}
	albumMerges, err := s.queryExportScopedMerges(ctx, "album_merges", user.ID)
	if err != nil {
		slog.Error("export json album merges", "err", err)
		return
	}
	trackMerges, err := s.queryExportScopedMerges(ctx, "track_merges", user.ID)
	if err != nil {
		slog.Error("export json track merges", "err", err)
		return
	}

	mergesRaw, _ := marshalNoEscape(merges)
	albumRaw, _ := marshalNoEscape(albumMerges)
	trackRaw, _ := marshalNoEscape(trackMerges)
	_, _ = fmt.Fprintf(w, "\n], \"merges\": %s, \"album_merges\": %s, \"track_merges\": %s}\n", mergesRaw, albumRaw, trackRaw)
}
