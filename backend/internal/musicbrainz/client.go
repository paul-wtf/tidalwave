package musicbrainz

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/matching"
)

const (
	// MusicBrainz blocks clients that do not say who they are and how to reach them.
	UserAgent = "tidalwave/0.1.0 (https://github.com/paul-wtf/tidalwave)"

	// MusicBrainz allows one request per second per client; the margin covers jitter.
	MinInterval = 1100 * time.Millisecond

	BusyAttempts  = 5
	MaxRetryAfter = 5
	SearchLimit   = 5

	DefaultBaseURL = "https://musicbrainz.org/ws/2"

	luceneSpecial = `+-&|!(){}[]^"~*?:\/`
)

var (
	MusicBrainzRateLimited = errors.New("musicbrainz rate limited")
	MusicBrainzBusy        = errors.New("musicbrainz busy")

	yearRE = regexp.MustCompile(`^[0-9]{4}`)
)

type HTTPStatusError struct {
	StatusCode int
	URL        string
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("musicbrainz HTTP %d for %s", e.StatusCode, e.URL)
}

type ReleaseGroupHit struct {
	ID        string
	Title     string
	Artists   []string
	ReleaseID *string
}

type Option func(*MusicBrainzClient)

func WithMinInterval(d time.Duration) Option {
	return func(c *MusicBrainzClient) {
		c.minInterval = d
	}
}

func WithClock(now func() time.Time) Option {
	return func(c *MusicBrainzClient) {
		if now != nil {
			c.now = now
		}
	}
}

func WithSleep(fn func(context.Context, time.Duration) error) Option {
	return func(c *MusicBrainzClient) {
		if fn != nil {
			c.sleep = fn
		}
	}
}

type MusicBrainzClient struct {
	http        *http.Client
	baseURL     string
	minInterval time.Duration
	now         func() time.Time
	sleep       func(context.Context, time.Duration) error

	mu             sync.Mutex
	lastRequest    time.Time
	hasLastRequest bool
}

func NewMusicBrainzClient(httpClient *http.Client, baseURL string, opts ...Option) *MusicBrainzClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	c := &MusicBrainzClient{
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

func (c *MusicBrainzClient) waitRateLimit(ctx context.Context) error {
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

func parseSeconds(value string) (int, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0, false
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, false
	}
	return n, true
}

func parseYear(date string) (int, bool) {
	m := yearRE.FindString(date)
	if m == "" {
		return 0, false
	}
	y, err := strconv.Atoi(m)
	if err != nil {
		return 0, false
	}
	return y, true
}

type mbRelease struct {
	Date         string `json:"date"`
	ReleaseGroup *struct {
		FirstReleaseDate string `json:"first-release-date"`
	} `json:"release-group"`
}

func releaseYear(r mbRelease) *int {
	// A release carries the date of its own pressing; the release group has the original date.
	if r.ReleaseGroup != nil {
		if y, ok := parseYear(r.ReleaseGroup.FirstReleaseDate); ok && y != 0 {
			return &y
		}
	}
	if y, ok := parseYear(r.Date); ok && y != 0 {
		return &y
	}
	return nil
}

func (c *MusicBrainzClient) get(ctx context.Context, path string, params url.Values) ([]byte, bool, error) {
	query := url.Values{}
	for k, vals := range params {
		query[k] = append([]string(nil), vals...)
	}
	query.Set("fmt", "json")
	target := c.baseURL + "/" + path + "?" + query.Encode()

	for attempt := 1; attempt <= BusyAttempts; attempt++ {
		if err := c.waitRateLimit(ctx); err != nil {
			return nil, false, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, false, err
		}
		req.Header.Set("User-Agent", UserAgent)

		resp, err := c.http.Do(req)
		if err != nil {
			return nil, false, err
		}

		if resp.StatusCode == http.StatusServiceUnavailable {
			retryHeader := resp.Header.Get("Retry-After")
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()

			// The search servers shed load with 503 and "Retry-After: 1" even under the rate limit.
			retryAfter, ok := parseSeconds(retryHeader)
			if !ok || retryAfter > MaxRetryAfter {
				return nil, false, MusicBrainzRateLimited
			}
			if attempt == BusyAttempts {
				return nil, false, MusicBrainzBusy
			}
			waitSec := max(retryAfter, attempt)
			if err := c.sleep(ctx, time.Duration(waitSec)*time.Second); err != nil {
				return nil, false, err
			}
			continue
		}

		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return nil, false, readErr
		}

		if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusNotFound {
			return nil, false, nil
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, false, &HTTPStatusError{StatusCode: resp.StatusCode, URL: target}
		}
		return body, true, nil
	}

	return nil, false, MusicBrainzBusy
}

func (c *MusicBrainzClient) ReleaseYear(ctx context.Context, releaseMBID string) (*int, error) {
	body, ok, err := c.get(ctx, "release/"+releaseMBID, url.Values{"inc": {"release-groups"}})
	if err != nil || !ok {
		return nil, err
	}
	var rel mbRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		return nil, err
	}
	return releaseYear(rel), nil
}

func (c *MusicBrainzClient) TrackReleaseYear(ctx context.Context, trackMBID string) (*int, error) {
	body, ok, err := c.get(ctx, "release", url.Values{
		"track": {trackMBID},
		"inc":   {"release-groups"},
	})
	if err != nil || !ok {
		return nil, err
	}
	var payload struct {
		Releases []mbRelease `json:"releases"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	var earliest *int
	for _, r := range payload.Releases {
		y := releaseYear(r)
		if y != nil && (earliest == nil || *y < *earliest) {
			v := *y
			earliest = &v
		}
	}
	return earliest, nil
}

func (c *MusicBrainzClient) search(ctx context.Context, entity, query string) ([]json.RawMessage, error) {
	body, ok, err := c.get(ctx, entity, url.Values{
		"query": {query},
		"limit": {strconv.Itoa(SearchLimit)},
	})
	if err != nil || !ok {
		return nil, err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	key := entity + "s"
	if entity == "release-group" {
		key = "release-groups"
	}
	itemsRaw, exists := raw[key]
	if !exists || len(itemsRaw) == 0 || string(itemsRaw) == "null" {
		return nil, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(itemsRaw, &items); err != nil {
		return nil, err
	}
	return items, nil
}

type mbCredit struct {
	Name string `json:"name"`
}

func credited(rawCredits []json.RawMessage) []string {
	artists := make([]string, 0, len(rawCredits))
	for _, raw := range rawCredits {
		var credit mbCredit
		if err := json.Unmarshal(raw, &credit); err != nil {
			continue
		}
		if credit.Name != "" {
			artists = append(artists, credit.Name)
		}
	}
	return artists
}

type flexInt int

func (f *flexInt) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	var n int
	if err := json.Unmarshal(data, &n); err == nil {
		*f = flexInt(n)
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		if s == "" {
			return nil
		}
		parsed, err := strconv.Atoi(s)
		if err != nil {
			return err
		}
		*f = flexInt(parsed)
		return nil
	}
	return fmt.Errorf("cannot unmarshal %s as int", string(data))
}

func (c *MusicBrainzClient) SearchRecordings(ctx context.Context, artist, title string) ([]matching.TrackCandidate, error) {
	query := fmt.Sprintf(
		`recording:"%s" AND artist:"%s"`,
		escapeLucene(matching.BareTitle(title)),
		escapeLucene(firstArtist(artist)),
	)
	hits, err := c.search(ctx, "recording", query)
	if err != nil {
		return nil, err
	}
	candidates := make([]matching.TrackCandidate, 0, len(hits))
	for _, raw := range hits {
		var hit struct {
			Title        string            `json:"title"`
			Score        flexInt           `json:"score"`
			Length       *flexInt          `json:"length"`
			ArtistCredit []json.RawMessage `json:"artist-credit"`
			Releases     []struct {
				Title string `json:"title"`
			} `json:"releases"`
		}
		if err := json.Unmarshal(raw, &hit); err != nil {
			return nil, err
		}
		albums := make([]string, 0, len(hit.Releases))
		for _, r := range hit.Releases {
			albums = append(albums, r.Title)
		}
		var lengthSec *int
		if hit.Length != nil && *hit.Length != 0 {
			sec := int(*hit.Length) / 1000
			lengthSec = &sec
		}
		candidates = append(candidates, matching.TrackCandidate{
			Title:       hit.Title,
			Artists:     credited(hit.ArtistCredit),
			Albums:      albums,
			LengthSec:   lengthSec,
			Score:       int(hit.Score),
			FullCredits: true,
		})
	}
	return candidates, nil
}

func (c *MusicBrainzClient) SearchReleaseGroups(ctx context.Context, artist, album string) ([]ReleaseGroupHit, error) {
	query := fmt.Sprintf(
		`releasegroup:"%s" AND artist:"%s"`,
		escapeLucene(album),
		escapeLucene(firstArtist(artist)),
	)
	hits, err := c.search(ctx, "release-group", query)
	if err != nil {
		return nil, err
	}
	results := make([]ReleaseGroupHit, 0, len(hits))
	for _, raw := range hits {
		var hit struct {
			ID           string            `json:"id"`
			Title        string            `json:"title"`
			ArtistCredit []json.RawMessage `json:"artist-credit"`
			Releases     []struct {
				ID string `json:"id"`
			} `json:"releases"`
		}
		if err := json.Unmarshal(raw, &hit); err != nil {
			return nil, err
		}
		if hit.ID == "" {
			continue
		}
		var releaseID *string
		if len(hit.Releases) > 0 && hit.Releases[0].ID != "" {
			id := hit.Releases[0].ID
			releaseID = &id
		}
		results = append(results, ReleaseGroupHit{
			ID:        hit.ID,
			Title:     hit.Title,
			Artists:   credited(hit.ArtistCredit),
			ReleaseID: releaseID,
		})
	}
	return results, nil
}

func (c *MusicBrainzClient) ArtistGenres(ctx context.Context, name string) ([]matching.WeightedTag, bool, error) {
	hits, err := c.search(ctx, "artist", fmt.Sprintf(`artist:"%s"`, escapeLucene(name)))
	if err != nil {
		return nil, false, err
	}
	type artistHit struct {
		ID    string  `json:"id"`
		Name  string  `json:"name"`
		Score flexInt `json:"score"`
	}
	parsed := make([]artistHit, 0, len(hits))
	for _, raw := range hits {
		var h artistHit
		if err := json.Unmarshal(raw, &h); err != nil {
			return nil, false, err
		}
		parsed = append(parsed, h)
	}
	slices.SortStableFunc(parsed, func(a, b artistHit) int {
		return cmp.Compare(b.Score, a.Score)
	})
	wanted := matching.NameKey(name)
	var matchID string
	for _, h := range parsed {
		if h.ID != "" && matching.NameKey(h.Name) == wanted {
			matchID = h.ID
			break
		}
	}
	if matchID == "" {
		return nil, false, nil
	}

	body, ok, err := c.get(ctx, "artist/"+matchID, url.Values{"inc": {"genres tags"}})
	if err != nil || !ok {
		return nil, false, err
	}
	type mbTag struct {
		Name  string  `json:"name"`
		Count flexInt `json:"count"`
	}
	var payload struct {
		Genres []mbTag `json:"genres"`
		Tags   []mbTag `json:"tags"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, false, err
	}
	source := payload.Genres
	if len(source) == 0 {
		source = payload.Tags
	}
	type vote struct {
		name  string
		count int
	}
	votes := make([]vote, 0, len(source))
	top := 0
	for _, g := range source {
		if g.Name == "" {
			continue
		}
		cnt := int(g.Count)
		votes = append(votes, vote{name: g.Name, count: cnt})
		if cnt > top {
			top = cnt
		}
	}
	if top <= 0 {
		return []matching.WeightedTag{}, true, nil
	}
	slices.SortStableFunc(votes, func(a, b vote) int {
		return cmp.Compare(b.count, a.count)
	})
	scaled := make([]matching.WeightedTag, 0, len(votes))
	for _, v := range votes {
		scaled = append(scaled, matching.WeightedTag{
			Name:   v.name,
			Weight: int(math.RoundToEven(100.0 * float64(v.count) / float64(top))),
		})
	}
	return scaled, true, nil
}

func escapeLucene(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		if strings.ContainsRune(luceneSpecial, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func firstArtist(artist string) string {
	if parts := matching.SplitArtists(artist); len(parts) > 0 {
		return parts[0]
	}
	return artist
}
