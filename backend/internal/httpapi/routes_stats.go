package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/stats"
)

type scopeResolver func(w http.ResponseWriter, r *http.Request) (stats.Scope, bool)

type summaryWithPrevious struct {
	stats.Summary
	Previous *stats.Summary `json:"previous"`
}

type scopeResponse struct {
	Floor   *string `json:"floor"`
	Ceiling *string `json:"ceiling"`
	TZ      string  `json:"tz"`
}

var (
	validSortBy         = []string{string(stats.SortListens), string(stats.SortTime)}
	validHistoryBuckets = []string{"day", "week", "month"}
	validTasteBuckets   = []string{"month", "year"}
	validCalendars      = []string{"week", "month", "year"}
	validListenSources  = []string{"lastfm", "scrobble", "spotify", "listenbrainz", "apple_music", "tidal"}
)

func (s *Server) registerStatsRoutes() {
	s.mountStatsRoutes("/stats", s.ownScope)
	s.mountStatsRoutes("/shared/{token}", s.sharedScope)
}

func (s *Server) mountStatsRoutes(prefix string, resolve scopeResolver) {
	s.mux.HandleFunc("GET "+prefix+"/top-artists", s.handleTopArtists(resolve))
	s.mux.HandleFunc("GET "+prefix+"/top-tracks", s.handleTopTracks(resolve))
	s.mux.HandleFunc("GET "+prefix+"/top-albums", s.handleTopAlbums(resolve))
	s.mux.HandleFunc("GET "+prefix+"/clock", s.handleClock(resolve))
	s.mux.HandleFunc("GET "+prefix+"/weekday", s.handleWeekday(resolve))
	s.mux.HandleFunc("GET "+prefix+"/hour-weekday", s.handleHourWeekday(resolve))
	s.mux.HandleFunc("GET "+prefix+"/history", s.handleHistory(resolve))
	s.mux.HandleFunc("GET "+prefix+"/recent", s.handleRecent(resolve))
	s.mux.HandleFunc("GET "+prefix+"/metrics-over-time", s.handleMetricsOverTime(resolve))
	s.mux.HandleFunc("GET "+prefix+"/summary", s.handleSummary(resolve))
	s.mux.HandleFunc("GET "+prefix+"/years", s.handleYears(resolve))
	s.mux.HandleFunc("GET "+prefix+"/year/{year}", s.handleYearInReview(resolve))
	s.mux.HandleFunc("GET "+prefix+"/sources", s.handleSources(resolve))
	s.mux.HandleFunc("GET "+prefix+"/artist", s.handleArtistDetail(resolve))
	s.mux.HandleFunc("GET "+prefix+"/album", s.handleAlbumDetail(resolve))
	s.mux.HandleFunc("GET "+prefix+"/track", s.handleTrackDetail(resolve))
	s.mux.HandleFunc("GET "+prefix+"/genres", s.handleGenres(resolve))
	s.mux.HandleFunc("GET "+prefix+"/genre", s.handleGenreDetail(resolve))
	s.mux.HandleFunc("GET "+prefix+"/artist-race", s.handleArtistRace(resolve))
	s.mux.HandleFunc("GET "+prefix+"/album-runs", s.handleAlbumRuns(resolve))
	s.mux.HandleFunc("GET "+prefix+"/decades", s.handleDecades(resolve))
	s.mux.HandleFunc("GET "+prefix+"/discoveries", s.handleDiscoveries(resolve))
	s.mux.HandleFunc("GET "+prefix+"/on-this-day", s.handleOnThisDay(resolve))
	s.mux.HandleFunc("GET "+prefix+"/records", s.handleRecords(resolve))
	s.mux.HandleFunc("GET "+prefix+"/milestones", s.handleMilestones(resolve))
	s.mux.HandleFunc("GET "+prefix+"/heatmap", s.handleHeatmap(resolve))
	s.mux.HandleFunc("GET "+prefix+"/taste-evolution", s.handleTasteEvolution(resolve))
	s.mux.HandleFunc("GET "+prefix+"/habits", s.handleHabits(resolve))
	s.mux.HandleFunc("GET "+prefix+"/search", s.handleSearch(resolve))
	s.mux.HandleFunc("GET "+prefix+"/scope", s.handleScopeInfo(resolve))
	s.mux.HandleFunc("GET "+prefix+"/now-playing", s.handleNowPlaying(resolve))
}

func (s *Server) ownScope(w http.ResponseWriter, r *http.Request) (stats.Scope, bool) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return stats.Scope{}, false
	}
	since, until, start, end, ok := parseRangeParams(w, r.URL.Query())
	if !ok {
		return stats.Scope{}, false
	}
	tz := u.TimezoneOrUTC()
	lo, hi, err := stats.ResolveRange(tz, since, until, start, end)
	if err != nil {
		WriteValidationError(w, []any{"query"}, err.Error(), "value_error")
		return stats.Scope{}, false
	}
	return stats.Scope{
		UserID: u.ID,
		TZ:     tz,
		Since:  lo,
		Until:  hi,
	}, true
}

func (s *Server) sharedScope(w http.ResponseWriter, r *http.Request) (stats.Scope, bool) {
	since, until, start, end, ok := parseRangeParams(w, r.URL.Query())
	if !ok {
		return stats.Scope{}, false
	}
	if s.DB == nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return stats.Scope{}, false
	}
	token := r.PathValue("token")
	var (
		userID            int
		rangeKey          *string
		rangeFrom         *time.Time
		rangeTo           *time.Time
		includeNowPlaying bool
		ownerTZ           *string
	)
	err := s.DB.QueryRow(r.Context(), `
		SELECT s.user_id, s.range_key, s.range_from, s.range_to, s.include_now_playing, u.timezone
		FROM shares s
		LEFT JOIN users u ON u.id = s.user_id
		WHERE s.share_token = $1 AND s.revoked_at IS NULL`,
		token,
	).Scan(&userID, &rangeKey, &rangeFrom, &rangeTo, &includeNowPlaying, &ownerTZ)
	if err != nil {
		if db.IsNotFound(err) {
			WriteError(w, http.StatusNotFound, "Share not found")
			return stats.Scope{}, false
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return stats.Scope{}, false
	}
	tz := stats.UserTZ(ownerTZ)
	lo, hi, err := stats.ResolveRange(tz, since, until, start, end)
	if err != nil {
		WriteValidationError(w, []any{"query"}, err.Error(), "value_error")
		return stats.Scope{}, false
	}
	floor, ceiling := stats.ShareBounds(rangeKey, rangeFrom, rangeTo, tz, time.Now().UTC())
	lo, hi = stats.Intersect(lo, hi, floor, ceiling)
	return stats.Scope{
		UserID:            userID,
		TZ:                tz,
		Since:             lo,
		Until:             hi,
		Floor:             floor,
		Ceiling:           ceiling,
		Shared:            true,
		IncludeNowPlaying: includeNowPlaying,
	}, true
}

func (s *Server) handleTopArtists(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		limit, ok := parseQueryInt(w, q, "limit", 20, 1, 500)
		if !ok {
			return
		}
		sortBy, ok := parseQueryEnum(w, q, "sort", string(stats.SortListens), validSortBy)
		if !ok {
			return
		}
		genre := optionalNormalizedGenre(q)
		res, err := stats.TopArtists(r.Context(), s.DB, scope, limit, genre, stats.SortBy(sortBy))
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleTopTracks(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		limit, ok := parseQueryInt(w, q, "limit", 20, 1, 500)
		if !ok {
			return
		}
		sortBy, ok := parseQueryEnum(w, q, "sort", string(stats.SortListens), validSortBy)
		if !ok {
			return
		}
		res, err := stats.TopTracks(
			r.Context(), s.DB, scope, limit,
			optionalQueryString(q, "artist"),
			optionalQueryString(q, "album"),
			optionalQueryString(q, "track"),
			stats.SortBy(sortBy),
		)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleTopAlbums(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		limit, ok := parseQueryInt(w, q, "limit", 20, 1, 500)
		if !ok {
			return
		}
		sortBy, ok := parseQueryEnum(w, q, "sort", string(stats.SortListens), validSortBy)
		if !ok {
			return
		}
		res, err := stats.TopAlbums(
			r.Context(), s.DB, scope, limit,
			optionalQueryString(q, "artist"),
			optionalQueryString(q, "album"),
			optionalQueryString(q, "track"),
			stats.SortBy(sortBy),
		)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleClock(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		res, err := stats.ListeningClock(
			r.Context(), s.DB, scope,
			optionalQueryString(q, "artist"),
			optionalQueryString(q, "album"),
			optionalQueryString(q, "track"),
		)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleWeekday(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		res, err := stats.ListeningWeekday(
			r.Context(), s.DB, scope,
			optionalQueryString(q, "artist"),
			optionalQueryString(q, "album"),
			optionalQueryString(q, "track"),
		)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleHourWeekday(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		res, err := stats.ListeningHourWeekday(r.Context(), s.DB, scope)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleHistory(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		bucket, ok := parseQueryEnum(w, r.URL.Query(), "bucket", "day", validHistoryBuckets)
		if !ok {
			return
		}
		res, err := stats.ListensOverTime(r.Context(), s.DB, scope, bucket)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleRecent(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		limit, ok := parseQueryInt(w, q, "limit", 50, 1, 500)
		if !ok {
			return
		}
		beforePlayedAt, ok := parseOptionalDateTime(w, q, "before_played_at")
		if !ok {
			return
		}
		beforeID, ok := parseOptionalInt(w, q, "before_id")
		if !ok {
			return
		}
		source, ok := parseOptionalEnum(w, q, "source", validListenSources)
		if !ok {
			return
		}
		queryText := optionalQueryString(q, "q")
		if queryText != nil && utf8.RuneCountInString(*queryText) > 200 {
			WriteValidationError(w, []any{"query", "q"}, "String should have at most 200 characters", "string_too_long")
			return
		}
		res, err := stats.RecentListens(r.Context(), s.DB, scope, stats.RecentFilter{
			Limit:          limit,
			Artist:         optionalQueryString(q, "artist"),
			Album:          optionalQueryString(q, "album"),
			Track:          optionalQueryString(q, "track"),
			BeforePlayedAt: beforePlayedAt,
			BeforeID:       beforeID,
			Source:         source,
			Query:          queryText,
		})
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleMetricsOverTime(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		bucket, ok := parseQueryEnum(w, q, "bucket", "day", validHistoryBuckets)
		if !ok {
			return
		}
		res, err := stats.MetricsOverTime(
			r.Context(), s.DB, scope, bucket,
			optionalQueryString(q, "artist"),
			optionalQueryString(q, "album"),
			optionalQueryString(q, "track"),
			optionalNormalizedGenre(q),
		)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleSummary(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		compare, ok := parseQueryBool(w, q, "compare", false)
		if !ok {
			return
		}
		calendar, ok := parseOptionalEnum(w, q, "calendar", validCalendars)
		if !ok {
			return
		}
		current, err := stats.SummaryStats(r.Context(), s.DB, scope)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		if !compare {
			WriteJSON(w, http.StatusOK, current)
			return
		}
		var previous *stats.Summary
		if scope.Since != nil && !scope.Shared {
			cal := ""
			if calendar != nil {
				cal = *calendar
			}
			prevSince, prevUntil := stats.PreviousRange(scope.TZ, *scope.Since, scope.Until, cal, time.Now().UTC())
			prevScope := scope
			prevScope.Since = &prevSince
			prevScope.Until = &prevUntil
			prev, err := stats.SummaryStats(r.Context(), s.DB, prevScope)
			if err != nil {
				WriteError(w, http.StatusInternalServerError, "Internal server error")
				return
			}
			previous = &prev
		}
		WriteJSON(w, http.StatusOK, summaryWithPrevious{Summary: current, Previous: previous})
	}
}

func (s *Server) handleYears(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		res, err := stats.Years(r.Context(), s.DB, scope)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleYearInReview(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		rawYear := r.PathValue("year")
		year, err := strconv.Atoi(rawYear)
		if err != nil {
			WriteValidationError(w, []any{"path", "year"}, "Input should be a valid integer", "int_parsing")
			return
		}
		if year < 1900 {
			WriteValidationError(w, []any{"path", "year"}, "Input should be greater than or equal to 1900", "greater_than_equal")
			return
		}
		if year > 2999 {
			WriteValidationError(w, []any{"path", "year"}, "Input should be less than or equal to 2999", "less_than_equal")
			return
		}
		sortBy, ok := parseQueryEnum(w, r.URL.Query(), "sort", string(stats.SortListens), validSortBy)
		if !ok {
			return
		}
		scoped := stats.YearScope(scope, year)
		if scoped == nil {
			WriteError(w, http.StatusNotFound, "This share does not cover that year")
			return
		}
		res, err := stats.YearInReview(r.Context(), s.DB, *scoped, year, !scope.Shared, stats.SortBy(sortBy))
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleSources(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		res, err := stats.GetSourceSummary(r.Context(), s.DB, scope)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleArtistDetail(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		artist, ok := requireQueryString(w, r.URL.Query(), "artist")
		if !ok {
			return
		}
		res, err := stats.GetArtistDetail(r.Context(), s.DB, scope, artist)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		if res == nil {
			WriteError(w, http.StatusNotFound, "Not found")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleAlbumDetail(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		artist, ok := requireQueryString(w, q, "artist")
		if !ok {
			return
		}
		album, ok := requireQueryString(w, q, "album")
		if !ok {
			return
		}
		res, err := stats.GetAlbumDetail(r.Context(), s.DB, scope, artist, album)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		if res == nil {
			WriteError(w, http.StatusNotFound, "Not found")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleTrackDetail(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		artist, ok := requireQueryString(w, q, "artist")
		if !ok {
			return
		}
		track, ok := requireQueryString(w, q, "track")
		if !ok {
			return
		}
		res, err := stats.GetTrackDetail(r.Context(), s.DB, scope, artist, track)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		if res == nil {
			WriteError(w, http.StatusNotFound, "Not found")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleGenres(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		limit, ok := parseQueryInt(w, q, "limit", 20, 1, 500)
		if !ok {
			return
		}
		sortBy, ok := parseQueryEnum(w, q, "sort", string(stats.SortListens), validSortBy)
		if !ok {
			return
		}
		res, err := stats.Genres(r.Context(), s.DB, scope, limit, stats.SortBy(sortBy))
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleGenreDetail(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		genre, ok := requireQueryString(w, r.URL.Query(), "genre")
		if !ok {
			return
		}
		res, err := stats.GetGenreDetail(r.Context(), s.DB, scope, genre)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		if res == nil {
			WriteError(w, http.StatusNotFound, "Not found")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleArtistRace(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		bucketPtr, ok := parseOptionalEnum(w, q, "bucket", validHistoryBuckets)
		if !ok {
			return
		}
		limit, ok := parseQueryInt(w, q, "limit", 10, 1, 50)
		if !ok {
			return
		}
		sortBy, ok := parseQueryEnum(w, q, "sort", string(stats.SortListens), validSortBy)
		if !ok {
			return
		}
		bucket := ""
		if bucketPtr != nil {
			bucket = *bucketPtr
		}
		res, err := stats.ArtistRace(r.Context(), s.DB, scope, bucket, limit, stats.SortBy(sortBy))
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleAlbumRuns(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		limit, ok := parseQueryInt(w, q, "limit", 20, 1, 500)
		if !ok {
			return
		}
		res, err := stats.AlbumRuns(
			r.Context(), s.DB, scope, limit,
			optionalQueryString(q, "artist"),
			optionalQueryString(q, "album"),
		)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleDecades(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		res, err := stats.Decades(r.Context(), s.DB, scope)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleDiscoveries(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		limit, ok := parseQueryInt(w, r.URL.Query(), "limit", 20, 1, 500)
		if !ok {
			return
		}
		res, err := stats.Discoveries(r.Context(), s.DB, scope, limit)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleOnThisDay(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		res, err := stats.OnThisDay(r.Context(), s.DB, scope, nil)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleRecords(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		res, err := stats.Records(r.Context(), s.DB, scope, nil)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleMilestones(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		res, err := stats.Milestones(r.Context(), s.DB, scope, nil)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleHeatmap(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		res, err := stats.Heatmap(r.Context(), s.DB, scope, nil)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleTasteEvolution(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		bucket, ok := parseQueryEnum(w, r.URL.Query(), "bucket", "month", validTasteBuckets)
		if !ok {
			return
		}
		res, err := stats.TasteEvolution(r.Context(), s.DB, scope, bucket)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleHabits(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		res, err := stats.ListeningHabits(r.Context(), s.DB, scope)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleSearch(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		queryText, ok := requireQueryString(w, r.URL.Query(), "q")
		if !ok {
			return
		}
		if utf8.RuneCountInString(queryText) > 200 {
			WriteValidationError(w, []any{"query", "q"}, "String should have at most 200 characters", "string_too_long")
			return
		}
		res, err := stats.Search(r.Context(), s.DB, scope, queryText)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleScopeInfo(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		var floor, ceiling *string
		if scope.Floor != nil {
			s := stats.ISOFormat(*scope.Floor)
			floor = &s
		}
		if scope.Ceiling != nil {
			s := stats.ISOFormat(*scope.Ceiling)
			ceiling = &s
		}
		WriteJSON(w, http.StatusOK, scopeResponse{
			Floor:   floor,
			Ceiling: ceiling,
			TZ:      scope.TZ,
		})
	}
}

func (s *Server) handleNowPlaying(resolve scopeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := resolve(w, r)
		if !ok {
			return
		}
		if scope.Shared && !scope.IncludeNowPlaying {
			WriteJSON(w, http.StatusOK, nil)
			return
		}
		res, err := stats.NowPlaying(r.Context(), s.DB, scope.UserID)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func parseRangeParams(w http.ResponseWriter, q url.Values) (*time.Time, *time.Time, *time.Time, *time.Time, bool) {
	since, ok := parseOptionalDateTime(w, q, "since")
	if !ok {
		return nil, nil, nil, nil, false
	}
	until, ok := parseOptionalDateTime(w, q, "until")
	if !ok {
		return nil, nil, nil, nil, false
	}
	start, ok := parseOptionalDate(w, q, "start")
	if !ok {
		return nil, nil, nil, nil, false
	}
	end, ok := parseOptionalDate(w, q, "end")
	if !ok {
		return nil, nil, nil, nil, false
	}
	return since, until, start, end, true
}

func optionalQueryString(q url.Values, name string) *string {
	if !q.Has(name) {
		return nil
	}
	v := q.Get(name)
	return &v
}

func optionalNormalizedGenre(q url.Values) *string {
	raw := optionalQueryString(q, "genre")
	if raw == nil {
		return nil
	}
	v := strings.ToLower(strings.TrimSpace(*raw))
	return &v
}

func requireQueryString(w http.ResponseWriter, q url.Values, name string) (string, bool) {
	if !q.Has(name) {
		WriteValidationError(w, []any{"query", name}, "Field required", "missing")
		return "", false
	}
	return q.Get(name), true
}

func parseQueryInt(w http.ResponseWriter, q url.Values, name string, def, minVal, maxVal int) (int, bool) {
	if !q.Has(name) {
		return def, true
	}
	v, err := strconv.Atoi(q.Get(name))
	if err != nil {
		WriteValidationError(w, []any{"query", name}, "Input should be a valid integer", "int_parsing")
		return 0, false
	}
	if v < minVal {
		WriteValidationError(w, []any{"query", name}, "Input should be greater than or equal to "+strconv.Itoa(minVal), "greater_than_equal")
		return 0, false
	}
	if v > maxVal {
		WriteValidationError(w, []any{"query", name}, "Input should be less than or equal to "+strconv.Itoa(maxVal), "less_than_equal")
		return 0, false
	}
	return v, true
}

func parseOptionalInt(w http.ResponseWriter, q url.Values, name string) (*int, bool) {
	if !q.Has(name) {
		return nil, true
	}
	v, err := strconv.Atoi(q.Get(name))
	if err != nil {
		WriteValidationError(w, []any{"query", name}, "Input should be a valid integer", "int_parsing")
		return nil, false
	}
	return &v, true
}

func parseQueryBool(w http.ResponseWriter, q url.Values, name string, def bool) (bool, bool) {
	if !q.Has(name) {
		return def, true
	}
	switch strings.ToLower(q.Get(name)) {
	case "1", "true", "t", "yes", "y", "on":
		return true, true
	case "0", "false", "f", "no", "n", "off":
		return false, true
	default:
		WriteValidationError(w, []any{"query", name}, "Input should be a valid boolean", "bool_parsing")
		return false, false
	}
}

func parseQueryEnum(w http.ResponseWriter, q url.Values, name, def string, allowed []string) (string, bool) {
	if !q.Has(name) {
		return def, true
	}
	v := q.Get(name)
	for _, a := range allowed {
		if v == a {
			return v, true
		}
	}
	WriteValidationError(w, []any{"query", name}, "Input should be one of: "+strings.Join(allowed, ", "), "literal_error")
	return "", false
}

func parseOptionalEnum(w http.ResponseWriter, q url.Values, name string, allowed []string) (*string, bool) {
	if !q.Has(name) {
		return nil, true
	}
	v := q.Get(name)
	for _, a := range allowed {
		if v == a {
			return &v, true
		}
	}
	WriteValidationError(w, []any{"query", name}, "Input should be one of: "+strings.Join(allowed, ", "), "literal_error")
	return nil, false
}

var queryDateTimeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02T15:04Z07:00",
	"2006-01-02T15:04",
	"2006-01-02 15:04Z07:00",
	"2006-01-02 15:04",
	"2006-01-02",
}

func parseQueryDateTime(raw string) (time.Time, error) {
	for _, layout := range queryDateTimeLayouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, errors.New("Input should be a valid datetime")
}

func parseOptionalDateTime(w http.ResponseWriter, q url.Values, name string) (*time.Time, bool) {
	if !q.Has(name) {
		return nil, true
	}
	t, err := parseQueryDateTime(q.Get(name))
	if err != nil {
		WriteValidationError(w, []any{"query", name}, err.Error(), "datetime_parsing")
		return nil, false
	}
	return &t, true
}

func parseOptionalDate(w http.ResponseWriter, q url.Values, name string) (*time.Time, bool) {
	if !q.Has(name) {
		return nil, true
	}
	t, err := time.Parse("2006-01-02", q.Get(name))
	if err != nil {
		WriteValidationError(w, []any{"query", name}, "Input should be a valid date", "date_parsing")
		return nil, false
	}
	return &t, true
}
