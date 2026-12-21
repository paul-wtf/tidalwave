package deezer

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/matching"
)

func intPtr(v int) *int       { return &v }
func strPtr(v string) *string { return &v }

func newTestClient(t *testing.T, handler http.HandlerFunc, opts ...Option) *DeezerClient {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	allOpts := append([]Option{WithMinInterval(0)}, opts...)
	return NewDeezerClient(srv.Client(), srv.URL+"/", allOpts...)
}

func writeJSON(t *testing.T, w http.ResponseWriter, status int, payload any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		t.Fatalf("encode json: %v", err)
	}
}

func TestSearchTracksMapsCandidates(t *testing.T) {
	var gotQuery url.Values
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		gotQuery = r.URL.Query()
		writeJSON(t, w, http.StatusOK, map[string]any{
			"data": []map[string]any{
				{
					"title":    "Glass Hour",
					"duration": 201,
					"artist":   map[string]any{"name": "Nova Rail"},
					"album":    map[string]any{"title": "Glass Hour"},
				},
				{
					"title":    "Glass Hour (Live)",
					"duration": 230,
					"artist":   map[string]any{"name": "Nova Rail"},
					"album":    map[string]any{"title": "Live 2020"},
				},
			},
		})
	})

	found, err := client.SearchTracks(context.Background(), "Nova Rail, Kite Sun", "Glass Hour (feat. Kite Sun)")
	if err != nil {
		t.Fatalf("SearchTracks: %v", err)
	}
	wantQuery := url.Values{
		"q":     {`artist:"Nova Rail" track:"Glass Hour"`},
		"limit": {"5"},
	}
	if !reflect.DeepEqual(gotQuery, wantQuery) {
		t.Errorf("query = %v, want %v", gotQuery, wantQuery)
	}
	want := []matching.TrackCandidate{
		{
			Title:       "Glass Hour",
			Artists:     []string{"Nova Rail"},
			Albums:      []string{"Glass Hour"},
			LengthSec:   intPtr(201),
			Score:       100,
			FullCredits: false,
		},
		{
			Title:       "Glass Hour (Live)",
			Artists:     []string{"Nova Rail"},
			Albums:      []string{"Live 2020"},
			LengthSec:   intPtr(230),
			Score:       99,
			FullCredits: false,
		},
	}
	if !reflect.DeepEqual(found, want) {
		t.Errorf("found = %+v, want %+v", found, want)
	}
}

func TestQuotesInNamesDoNotBreakQuery(t *testing.T) {
	var got string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query().Get("q")
		writeJSON(t, w, http.StatusOK, map[string]any{"data": []any{}})
	})

	if _, err := client.SearchTracks(context.Background(), `Nova "Rail"`, "Glass"); err != nil {
		t.Fatalf("SearchTracks: %v", err)
	}
	want := `artist:"Nova Rail" track:"Glass"`
	if got != want {
		t.Errorf("q = %q, want %q", got, want)
	}
}

func TestQuotaErrorReturnsRateLimited(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{
			"error": map[string]any{"type": "Exception", "code": 4},
		})
	})

	_, err := client.SearchTracks(context.Background(), "Nova Rail", "Glass Hour")
	if !errors.Is(err, DeezerRateLimited) {
		t.Fatalf("got err %v, want DeezerRateLimited", err)
	}
}

func TestOtherErrorReturnsEmpty(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{
			"error": map[string]any{"type": "DataException", "code": 800},
		})
	})

	found, err := client.SearchTracks(context.Background(), "Nova Rail", "Glass Hour")
	if err != nil {
		t.Fatalf("SearchTracks: %v", err)
	}
	if len(found) != 0 {
		t.Errorf("found = %+v, want empty", found)
	}
}

func TestSearchAlbumsMapsCover(t *testing.T) {
	var got string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/album" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		got = r.URL.Query().Get("q")
		writeJSON(t, w, http.StatusOK, map[string]any{
			"data": []map[string]any{
				{
					"title":        "Glass Hour",
					"artist":       map[string]any{"name": "Nova Rail"},
					"cover_medium": "https://cdn.test/250.jpg",
				},
				{
					"title":  "Other",
					"artist": map[string]any{"name": "Nova Rail"},
				},
			},
		})
	})

	hits, err := client.SearchAlbums(context.Background(), "Nova Rail, Kite Sun", "Glass Hour")
	if err != nil {
		t.Fatalf("SearchAlbums: %v", err)
	}
	wantQuery := `artist:"Nova Rail" album:"Glass Hour"`
	if got != wantQuery {
		t.Errorf("q = %q, want %q", got, wantQuery)
	}
	want := []AlbumHit{
		{Title: "Glass Hour", Artist: "Nova Rail", CoverURL: strPtr("https://cdn.test/250.jpg")},
		{Title: "Other", Artist: "Nova Rail", CoverURL: nil},
	}
	if !reflect.DeepEqual(hits, want) {
		t.Errorf("hits = %+v, want %+v", hits, want)
	}
}

func TestServerErrorsReturnError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	})

	_, err := client.SearchTracks(context.Background(), "Nova Rail", "Glass Hour")
	var statusErr *HTTPStatusError
	if !errors.As(err, &statusErr) || statusErr.StatusCode != http.StatusBadGateway {
		t.Fatalf("got err %v, want HTTPStatusError 502", err)
	}
}

func TestRequestsKeepMinimumInterval(t *testing.T) {
	now := time.Unix(100, 0)
	var slept []time.Duration

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{"data": []any{}})
	},
		WithMinInterval(MinInterval),
		WithClock(func() time.Time { return now }),
		WithSleep(func(_ context.Context, d time.Duration) error {
			slept = append(slept, d)
			now = now.Add(d)
			return nil
		}),
	)

	if _, err := client.SearchTracks(context.Background(), "Nova Rail", "Glass Hour"); err != nil {
		t.Fatalf("first call: %v", err)
	}
	now = now.Add(40 * time.Millisecond)
	if _, err := client.SearchTracks(context.Background(), "Nova Rail", "Glass Hour"); err != nil {
		t.Fatalf("second call: %v", err)
	}

	if len(slept) != 1 || math.Abs(slept[0].Seconds()-0.07) > 1e-6 {
		t.Fatalf("slept = %v, want [70ms]", slept)
	}
}

func TestRateLimiterSerializesConcurrentGoroutines(t *testing.T) {
	var mu sync.Mutex
	now := time.Unix(100, 0)
	var slept []time.Duration

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{"data": []any{}})
	},
		WithMinInterval(MinInterval),
		WithClock(func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		}),
		WithSleep(func(_ context.Context, d time.Duration) error {
			mu.Lock()
			slept = append(slept, d)
			now = now.Add(d)
			mu.Unlock()
			return nil
		}),
	)

	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := client.SearchTracks(context.Background(), "Nova Rail", "Glass Hour")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent SearchTracks: %v", err)
		}
	}
	if len(slept) != 3 {
		t.Fatalf("slept %d times (%v), want 3", len(slept), slept)
	}
	for i, d := range slept {
		if d != MinInterval {
			t.Errorf("slept[%d] = %v, want %v", i, d, MinInterval)
		}
	}
}
