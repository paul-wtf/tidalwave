package deezer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/matching"
)

const (
	// Deezer allows 50 requests per 5 seconds per client.
	MinInterval       = 110 * time.Millisecond
	SearchLimit       = 5
	DefaultBaseURL    = "https://api.deezer.com"
	quotaExceededCode = 4
)

var DeezerRateLimited = errors.New("deezer rate limited")

type HTTPStatusError struct {
	StatusCode int
	URL        string
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("deezer HTTP %d for %s", e.StatusCode, e.URL)
}

type AlbumHit struct {
	Title    string
	Artist   string
	CoverURL *string
}

type Option func(*DeezerClient)

func WithMinInterval(d time.Duration) Option {
	return func(c *DeezerClient) {
		c.minInterval = d
	}
}

func WithClock(now func() time.Time) Option {
	return func(c *DeezerClient) {
		if now != nil {
			c.now = now
		}
	}
}

func WithSleep(fn func(context.Context, time.Duration) error) Option {
	return func(c *DeezerClient) {
		if fn != nil {
			c.sleep = fn
		}
	}
}

type DeezerClient struct {
	http        *http.Client
	baseURL     string
	minInterval time.Duration
	now         func() time.Time
	sleep       func(context.Context, time.Duration) error

	mu             sync.Mutex
	lastRequest    time.Time
	hasLastRequest bool
}

func NewDeezerClient(httpClient *http.Client, baseURL string, opts ...Option) *DeezerClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	c := &DeezerClient{
		http:        httpClient,
		baseURL:     strings.TrimRight(baseURL, "/"),
		minInterval: MinInterval,
		now:         time.Now,
		sleep:       defaultSleep,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

func defaultSleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *DeezerClient) waitRateLimit(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.hasLastRequest && c.minInterval > 0 {
		if wait := c.lastRequest.Add(c.minInterval).Sub(c.now()); wait > 0 {
			if err := c.sleep(ctx, wait); err != nil {
				return err
			}
		}
	}
	c.lastRequest = c.now()
	c.hasLastRequest = true
	return nil
}

func (c *DeezerClient) search(ctx context.Context, path, query string) ([]json.RawMessage, error) {
	if err := c.waitRateLimit(ctx); err != nil {
		return nil, err
	}

	params := url.Values{
		"q":     {query},
		"limit": {strconv.Itoa(SearchLimit)},
	}
	target := c.baseURL + "/" + path + "?" + params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	body, readErr := io.ReadAll(resp.Body)
	resp.Body.Close()
	if readErr != nil {
		return nil, readErr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &HTTPStatusError{StatusCode: resp.StatusCode, URL: target}
	}

	var payload struct {
		Error json.RawMessage   `json:"error"`
		Data  []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}

	if isTruthyJSON(payload.Error) {
		var errObj struct {
			Code *int `json:"code"`
		}
		if err := json.Unmarshal(payload.Error, &errObj); err == nil && errObj.Code != nil && *errObj.Code == quotaExceededCode {
			return nil, DeezerRateLimited
		}
		return []json.RawMessage{}, nil
	}

	hits := make([]json.RawMessage, 0, len(payload.Data))
	for _, raw := range payload.Data {
		trimmed := strings.TrimSpace(string(raw))
		if strings.HasPrefix(trimmed, "{") {
			hits = append(hits, raw)
		}
	}
	return hits, nil
}

func isTruthyJSON(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	switch s {
	case "", "null", "false", "0", `""`, "[]", "{}":
		return false
	default:
		return true
	}
}

func (c *DeezerClient) SearchTracks(ctx context.Context, artist, title string) ([]matching.TrackCandidate, error) {
	query := fmt.Sprintf("artist:%s track:%s", quoted(firstArtist(artist)), quoted(matching.BareTitle(title)))
	hits, err := c.search(ctx, "search", query)
	if err != nil {
		return nil, err
	}
	candidates := make([]matching.TrackCandidate, 0, len(hits))
	for index, raw := range hits {
		var hit struct {
			Title    string `json:"title"`
			Duration int    `json:"duration"`
			Artist   *struct {
				Name string `json:"name"`
			} `json:"artist"`
			Album *struct {
				Title string `json:"title"`
			} `json:"album"`
		}
		if err := json.Unmarshal(raw, &hit); err != nil {
			return nil, err
		}
		var artistName, albumTitle string
		if hit.Artist != nil {
			artistName = hit.Artist.Name
		}
		if hit.Album != nil {
			albumTitle = hit.Album.Title
		}
		var lengthSec *int
		if hit.Duration != 0 {
			dur := hit.Duration
			lengthSec = &dur
		}
		candidates = append(candidates, matching.TrackCandidate{
			Title:       hit.Title,
			Artists:     []string{artistName},
			Albums:      []string{albumTitle},
			LengthSec:   lengthSec,
			Score:       100 - index,
			FullCredits: false,
		})
	}
	return candidates, nil
}

func (c *DeezerClient) SearchAlbums(ctx context.Context, artist, album string) ([]AlbumHit, error) {
	query := fmt.Sprintf("artist:%s album:%s", quoted(firstArtist(artist)), quoted(album))
	hits, err := c.search(ctx, "search/album", query)
	if err != nil {
		return nil, err
	}
	results := make([]AlbumHit, 0, len(hits))
	for _, raw := range hits {
		var hit struct {
			Title       string `json:"title"`
			CoverMedium string `json:"cover_medium"`
			Artist      *struct {
				Name string `json:"name"`
			} `json:"artist"`
		}
		if err := json.Unmarshal(raw, &hit); err != nil {
			return nil, err
		}
		var artistName string
		if hit.Artist != nil {
			artistName = hit.Artist.Name
		}
		var coverURL *string
		if hit.CoverMedium != "" {
			u := hit.CoverMedium
			coverURL = &u
		}
		results = append(results, AlbumHit{
			Title:    hit.Title,
			Artist:   artistName,
			CoverURL: coverURL,
		})
	}
	return results, nil
}

func quoted(text string) string {
	return `"` + strings.Join(strings.Fields(strings.ReplaceAll(text, `"`, " ")), " ") + `"`
}

func firstArtist(artist string) string {
	if parts := matching.SplitArtists(artist); len(parts) > 0 {
		return parts[0]
	}
	return artist
}
