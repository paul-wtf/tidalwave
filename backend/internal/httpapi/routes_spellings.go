package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"unicode/utf8"

	"github.com/paul-wtf/tidalwave/backend/internal/spellings"
)

type mergeCreateRequest struct {
	Canonical *string   `json:"canonical"`
	Variants  *[]string `json:"variants"`
}

type scopedMergeCreateRequest struct {
	Artist    *string   `json:"artist"`
	Canonical *string   `json:"canonical"`
	Variants  *[]string `json:"variants"`
}

type artistMergesOverview struct {
	Suggestions []spellings.Suggestion `json:"suggestions"`
	Merges      []spellings.Merge      `json:"merges"`
}

type scopedMergesOverview struct {
	Suggestions []spellings.ScopedSuggestion `json:"suggestions"`
	Merges      []spellings.ScopedMerge      `json:"merges"`
}

func (s *Server) artistMergesOverview(ctx context.Context, userID int) (artistMergesOverview, error) {
	sugg, err := spellings.Suggestions(ctx, s.DB, userID, spellings.SuggestionLimit)
	if err != nil {
		return artistMergesOverview{}, err
	}
	if sugg == nil {
		sugg = []spellings.Suggestion{}
	}
	merges, err := spellings.ListMerges(ctx, s.DB, userID)
	if err != nil {
		return artistMergesOverview{}, err
	}
	if merges == nil {
		merges = []spellings.Merge{}
	}
	return artistMergesOverview{Suggestions: sugg, Merges: merges}, nil
}

func (s *Server) albumMergesOverview(ctx context.Context, userID int) (scopedMergesOverview, error) {
	sugg, err := spellings.AlbumSuggestions(ctx, s.DB, userID, spellings.SuggestionLimit)
	if err != nil {
		return scopedMergesOverview{}, err
	}
	if sugg == nil {
		sugg = []spellings.ScopedSuggestion{}
	}
	merges, err := spellings.ListAlbumMerges(ctx, s.DB, userID)
	if err != nil {
		return scopedMergesOverview{}, err
	}
	if merges == nil {
		merges = []spellings.ScopedMerge{}
	}
	return scopedMergesOverview{Suggestions: sugg, Merges: merges}, nil
}

func (s *Server) trackMergesOverview(ctx context.Context, userID int) (scopedMergesOverview, error) {
	sugg, err := spellings.TrackSuggestions(ctx, s.DB, userID, spellings.SuggestionLimit)
	if err != nil {
		return scopedMergesOverview{}, err
	}
	if sugg == nil {
		sugg = []spellings.ScopedSuggestion{}
	}
	merges, err := spellings.ListTrackMerges(ctx, s.DB, userID)
	if err != nil {
		return scopedMergesOverview{}, err
	}
	if merges == nil {
		merges = []spellings.ScopedMerge{}
	}
	return scopedMergesOverview{Suggestions: sugg, Merges: merges}, nil
}

func (s *Server) handleGetArtistMerges(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	ov, err := s.artistMergesOverview(r.Context(), user.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusOK, ov)
}

func (s *Server) handleCreateArtistMerge(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var body mergeCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		WriteValidationError(w, []any{"body"}, "JSON decode error", "json_invalid")
		return
	}
	if body.Canonical == nil {
		WriteValidationError(w, []any{"body", "canonical"}, "Field required", "missing")
		return
	}
	if utf8.RuneCountInString(*body.Canonical) > 500 {
		WriteValidationError(w, []any{"body", "canonical"}, "String should have at most 500 characters", "string_too_long")
		return
	}
	if body.Variants == nil {
		WriteValidationError(w, []any{"body", "variants"}, "Field required", "missing")
		return
	}
	if len(*body.Variants) > 50 {
		WriteValidationError(w, []any{"body", "variants"}, "List should have at most 50 items", "too_long")
		return
	}

	if err := spellings.MergeSpellings(r.Context(), s.DB, user.ID, *body.Canonical, *body.Variants); err != nil {
		var mergeErr *spellings.MergeError
		if errors.As(err, &mergeErr) {
			WriteError(w, http.StatusUnprocessableEntity, mergeErr.Error())
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	ov, err := s.artistMergesOverview(r.Context(), user.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusCreated, ov)
}

func (s *Server) handleDeleteArtistMerge(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	if !q.Has("canonical") {
		WriteValidationError(w, []any{"query", "canonical"}, "Field required", "missing")
		return
	}
	canonical := q.Get("canonical")
	var variant *string
	if q.Has("variant") {
		v := q.Get("variant")
		variant = &v
	}
	n, err := spellings.Unmerge(r.Context(), s.DB, user.ID, canonical, variant)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if n == 0 {
		WriteError(w, http.StatusNotFound, "No such merge")
		return
	}
	ov, err := s.artistMergesOverview(r.Context(), user.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusOK, ov)
}

func decodeScopedMergeCreate(w http.ResponseWriter, r *http.Request) (string, string, []string, bool) {
	var body scopedMergeCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		WriteValidationError(w, []any{"body"}, "JSON decode error", "json_invalid")
		return "", "", nil, false
	}
	if body.Artist == nil {
		WriteValidationError(w, []any{"body", "artist"}, "Field required", "missing")
		return "", "", nil, false
	}
	if utf8.RuneCountInString(*body.Artist) > 500 {
		WriteValidationError(w, []any{"body", "artist"}, "String should have at most 500 characters", "string_too_long")
		return "", "", nil, false
	}
	if body.Canonical == nil {
		WriteValidationError(w, []any{"body", "canonical"}, "Field required", "missing")
		return "", "", nil, false
	}
	if utf8.RuneCountInString(*body.Canonical) > 500 {
		WriteValidationError(w, []any{"body", "canonical"}, "String should have at most 500 characters", "string_too_long")
		return "", "", nil, false
	}
	if body.Variants == nil {
		WriteValidationError(w, []any{"body", "variants"}, "Field required", "missing")
		return "", "", nil, false
	}
	if len(*body.Variants) > 50 {
		WriteValidationError(w, []any{"body", "variants"}, "List should have at most 50 items", "too_long")
		return "", "", nil, false
	}
	return *body.Artist, *body.Canonical, *body.Variants, true
}

func (s *Server) handleGetAlbumMerges(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	ov, err := s.albumMergesOverview(r.Context(), user.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusOK, ov)
}

func (s *Server) handleCreateAlbumMerge(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	artist, canonical, variants, ok := decodeScopedMergeCreate(w, r)
	if !ok {
		return
	}
	if err := spellings.MergeAlbums(r.Context(), s.DB, user.ID, artist, canonical, variants); err != nil {
		var mergeErr *spellings.MergeError
		if errors.As(err, &mergeErr) {
			WriteError(w, http.StatusUnprocessableEntity, mergeErr.Error())
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	ov, err := s.albumMergesOverview(r.Context(), user.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusCreated, ov)
}

func (s *Server) handleDeleteAlbumMerge(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	if !q.Has("artist") {
		WriteValidationError(w, []any{"query", "artist"}, "Field required", "missing")
		return
	}
	if !q.Has("canonical") {
		WriteValidationError(w, []any{"query", "canonical"}, "Field required", "missing")
		return
	}
	artist := q.Get("artist")
	canonical := q.Get("canonical")
	var variant *string
	if q.Has("variant") {
		v := q.Get("variant")
		variant = &v
	}
	n, err := spellings.UnmergeAlbum(r.Context(), s.DB, user.ID, artist, canonical, variant)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if n == 0 {
		WriteError(w, http.StatusNotFound, "No such merge")
		return
	}
	ov, err := s.albumMergesOverview(r.Context(), user.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusOK, ov)
}

func (s *Server) handleGetTrackMerges(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	ov, err := s.trackMergesOverview(r.Context(), user.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusOK, ov)
}

func (s *Server) handleCreateTrackMerge(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	artist, canonical, variants, ok := decodeScopedMergeCreate(w, r)
	if !ok {
		return
	}
	if err := spellings.MergeTracks(r.Context(), s.DB, user.ID, artist, canonical, variants); err != nil {
		var mergeErr *spellings.MergeError
		if errors.As(err, &mergeErr) {
			WriteError(w, http.StatusUnprocessableEntity, mergeErr.Error())
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	ov, err := s.trackMergesOverview(r.Context(), user.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusCreated, ov)
}

func (s *Server) handleDeleteTrackMerge(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	if !q.Has("artist") {
		WriteValidationError(w, []any{"query", "artist"}, "Field required", "missing")
		return
	}
	if !q.Has("canonical") {
		WriteValidationError(w, []any{"query", "canonical"}, "Field required", "missing")
		return
	}
	artist := q.Get("artist")
	canonical := q.Get("canonical")
	var variant *string
	if q.Has("variant") {
		v := q.Get("variant")
		variant = &v
	}
	n, err := spellings.UnmergeTrack(r.Context(), s.DB, user.ID, artist, canonical, variant)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if n == 0 {
		WriteError(w, http.StatusNotFound, "No such merge")
		return
	}
	ov, err := s.trackMergesOverview(r.Context(), user.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	WriteJSON(w, http.StatusOK, ov)
}
