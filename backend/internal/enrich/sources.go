package enrich

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/deezer"
	"github.com/paul-wtf/tidalwave/backend/internal/matching"
	"github.com/paul-wtf/tidalwave/backend/internal/musicbrainz"
)

const (
	// A hanging source costs a full client timeout per item; three in a row skips it for the run.
	MaxFailuresInARow = 3

	CAA = "https://coverartarchive.org"
)

var ErrLookupUnavailable = errors.New("lookup unavailable")

type HTTPStatusError struct {
	StatusCode int
	URL        string
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("HTTP %d for %s", e.StatusCode, e.URL)
}

func isTransientError(err error) bool {
	if errors.Is(err, musicbrainz.MusicBrainzBusy) {
		return true
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	var mbHTTP *musicbrainz.HTTPStatusError
	if errors.As(err, &mbHTTP) {
		return true
	}
	var dzHTTP *deezer.HTTPStatusError
	if errors.As(err, &dzHTTP) {
		return true
	}
	var statusErr *HTTPStatusError
	return errors.As(err, &statusErr)
}

func AskEach[T any, R any](
	ctx context.Context,
	source string,
	items []T,
	ask func(context.Context, T) (R, error),
	record func(context.Context, T, R) error,
) error {
	failures := 0
	for _, item := range items {
		answer, err := ask(ctx, item)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if errors.Is(err, ErrLookupUnavailable) {
				slog.Warn("source unavailable for the rest of this run", "source", source, "err", err)
				return nil
			}
			if isTransientError(err) {
				slog.Warn("source lookup failed", "source", source, "item", item, "err", err)
				failures++
				if failures >= MaxFailuresInARow {
					slog.Warn("source failed repeatedly, skipping it this run", "source", source, "failures", failures)
					return nil
				}
				continue
			}
			slog.Error("source lookup errored", "source", source, "item", item, "err", err)
			continue
		}
		failures = 0
		if err := record(ctx, item, answer); err != nil {
			return err
		}
	}
	return nil
}

type LengthSource interface {
	Name() string
	TrackLength(ctx context.Context, wanted matching.Wanted) (*int, error)
}

type RecordingSearch interface {
	SearchRecordings(ctx context.Context, artist, title string) ([]matching.TrackCandidate, error)
}

type TrackSearch interface {
	SearchTracks(ctx context.Context, artist, title string) ([]matching.TrackCandidate, error)
}

type MusicBrainzLengths struct {
	client RecordingSearch
}

func NewMusicBrainzLengths(client RecordingSearch) *MusicBrainzLengths {
	return &MusicBrainzLengths{client: client}
}

func (s *MusicBrainzLengths) Name() string {
	return "musicbrainz"
}

func (s *MusicBrainzLengths) TrackLength(ctx context.Context, wanted matching.Wanted) (*int, error) {
	found, err := s.client.SearchRecordings(ctx, wanted.Artist, wanted.Title)
	if err != nil {
		if errors.Is(err, musicbrainz.MusicBrainzRateLimited) {
			return nil, fmt.Errorf("%w: MusicBrainz is rate limiting", ErrLookupUnavailable)
		}
		return nil, err
	}
	length, ok := matching.PickLength(wanted, found)
	if !ok {
		return nil, nil
	}
	return &length, nil
}

type DeezerLengths struct {
	client TrackSearch
}

func NewDeezerLengths(client TrackSearch) *DeezerLengths {
	return &DeezerLengths{client: client}
}

func (s *DeezerLengths) Name() string {
	return "deezer"
}

func (s *DeezerLengths) TrackLength(ctx context.Context, wanted matching.Wanted) (*int, error) {
	found, err := s.client.SearchTracks(ctx, wanted.Artist, wanted.Title)
	if err != nil {
		if errors.Is(err, deezer.DeezerRateLimited) {
			return nil, fmt.Errorf("%w: Deezer quota exceeded", ErrLookupUnavailable)
		}
		return nil, err
	}
	length, ok := matching.PickLength(wanted, found)
	if !ok {
		return nil, nil
	}
	return &length, nil
}

type CoverSource interface {
	Name() string
	AlbumCover(ctx context.Context, artist string, artistRaw *string, album string) (*matching.AlbumInfo, error)
}

type ReleaseGroupSearch interface {
	SearchReleaseGroups(ctx context.Context, artist, album string) ([]musicbrainz.ReleaseGroupHit, error)
}

type AlbumSearch interface {
	SearchAlbums(ctx context.Context, artist, album string) ([]deezer.AlbumHit, error)
}

type MusicBrainzCoversOption func(*MusicBrainzCovers)

func WithCAAURL(baseURL string) MusicBrainzCoversOption {
	return func(s *MusicBrainzCovers) {
		if baseURL != "" {
			s.caaURL = strings.TrimRight(baseURL, "/")
		}
	}
}

type MusicBrainzCovers struct {
	client ReleaseGroupSearch
	http   *http.Client
	caaURL string
}

func NewMusicBrainzCovers(client ReleaseGroupSearch, httpClient *http.Client, opts ...MusicBrainzCoversOption) *MusicBrainzCovers {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	s := &MusicBrainzCovers{
		client: client,
		http:   httpClient,
		caaURL: CAA,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *MusicBrainzCovers) Name() string {
	return "musicbrainz"
}

func (s *MusicBrainzCovers) AlbumCover(ctx context.Context, artist string, artistRaw *string, album string) (*matching.AlbumInfo, error) {
	groups, err := s.client.SearchReleaseGroups(ctx, artist, album)
	if err != nil {
		if errors.Is(err, musicbrainz.MusicBrainzRateLimited) {
			return nil, fmt.Errorf("%w: MusicBrainz is rate limiting", ErrLookupUnavailable)
		}
		return nil, err
	}
	ours := matching.WantedFor(artist, artistRaw, album, &album).Artists
	limit := min(len(groups), matching.MaxCandidates)
	var group *musicbrainz.ReleaseGroupHit
	for i := range limit {
		if matching.AcceptsAlbum(ours, album, groups[i].Title, groups[i].Artists) {
			group = &groups[i]
			break
		}
	}
	if group == nil {
		return nil, nil
	}
	target := fmt.Sprintf("%s/release-group/%s/front-250", s.caaURL, group.ID)
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, target, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return &matching.AlbumInfo{ImageURL: nil, MBID: group.ReleaseID}, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &HTTPStatusError{StatusCode: resp.StatusCode, URL: target}
	}
	return &matching.AlbumInfo{ImageURL: &target, MBID: group.ReleaseID}, nil
}

type DeezerCovers struct {
	client AlbumSearch
}

func NewDeezerCovers(client AlbumSearch) *DeezerCovers {
	return &DeezerCovers{client: client}
}

func (s *DeezerCovers) Name() string {
	return "deezer"
}

func (s *DeezerCovers) AlbumCover(ctx context.Context, artist string, artistRaw *string, album string) (*matching.AlbumInfo, error) {
	hits, err := s.client.SearchAlbums(ctx, artist, album)
	if err != nil {
		if errors.Is(err, deezer.DeezerRateLimited) {
			return nil, fmt.Errorf("%w: Deezer quota exceeded", ErrLookupUnavailable)
		}
		return nil, err
	}
	ours := matching.WantedFor(artist, artistRaw, album, &album).Artists
	limit := min(len(hits), matching.MaxCandidates)
	for i := range limit {
		h := hits[i]
		if h.CoverURL != nil && *h.CoverURL != "" && matching.AcceptsAlbum(ours, album, h.Title, []string{h.Artist}) {
			u := *h.CoverURL
			return &matching.AlbumInfo{ImageURL: &u}, nil
		}
	}
	return nil, nil
}

type GenreSource interface {
	Name() string
	ArtistGenres(ctx context.Context, artist string) ([]string, error)
}

type ArtistGenresClient interface {
	ArtistGenres(ctx context.Context, name string) ([]matching.WeightedTag, bool, error)
}

type MusicBrainzGenres struct {
	client ArtistGenresClient
}

func NewMusicBrainzGenres(client ArtistGenresClient) *MusicBrainzGenres {
	return &MusicBrainzGenres{client: client}
}

func (s *MusicBrainzGenres) Name() string {
	return "musicbrainz"
}

func (s *MusicBrainzGenres) ArtistGenres(ctx context.Context, artist string) ([]string, error) {
	first := artist
	if parts := matching.SplitArtists(artist); len(parts) > 0 {
		first = parts[0]
	}
	names := []string{artist}
	if first != artist {
		names = append(names, first)
	}
	for _, name := range names {
		votes, found, err := s.client.ArtistGenres(ctx, name)
		if err != nil {
			if errors.Is(err, musicbrainz.MusicBrainzRateLimited) {
				return nil, fmt.Errorf("%w: MusicBrainz is rate limiting", ErrLookupUnavailable)
			}
			return nil, err
		}
		if found {
			return matching.PickGenres(name, votes), nil
		}
	}
	return nil, nil
}
