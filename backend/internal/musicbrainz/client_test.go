package musicbrainz

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/matching"
)

const (
	testRelease = "0c0f9ff9-0b07-4d12-8978-6522601eca9d"
	testTrack   = "e077bfa8-c27c-4d9c-9416-2bf6ee4168b4"
)

func intPtr(v int) *int       { return &v }
func strPtr(v string) *string { return &v }

func newTestClient(t *testing.T, handler http.HandlerFunc, opts ...Option) *MusicBrainzClient {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	allOpts := append([]Option{WithMinInterval(0)}, opts...)
	return NewMusicBrainzClient(srv.Client(), srv.URL+"/ws/2/", allOpts...)
}

func writeJSON(t *testing.T, w http.ResponseWriter, status int, payload any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		t.Fatalf("encode json: %v", err)
	}
}

func TestReleaseYearPrefersFirstReleaseOfReleaseGroup(t *testing.T) {
	var gotQuery url.Values
	var gotUA string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ws/2/release/"+testRelease {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		gotQuery = r.URL.Query()
		gotUA = r.Header.Get("User-Agent")
		writeJSON(t, w, http.StatusOK, map[string]any{
			"id":            testRelease,
			"title":         "Streetlights",
			"date":          "2001-10-16",
			"release-group": map[string]any{"id": "x", "first-release-date": "1974"},
		})
	})

	year, err := client.ReleaseYear(context.Background(), testRelease)
	if err != nil {
		t.Fatalf("ReleaseYear: %v", err)
	}
	if year == nil || *year != 1974 {
		t.Fatalf("got %v, want 1974", year)
	}
	wantQuery := url.Values{"fmt": {"json"}, "inc": {"release-groups"}}
	if !reflect.DeepEqual(gotQuery, wantQuery) {
		t.Errorf("query = %v, want %v", gotQuery, wantQuery)
	}
	if !strings.HasPrefix(gotUA, "tidalwave/") {
		t.Errorf("User-Agent %q does not start with tidalwave/", gotUA)
	}
	if !strings.Contains(gotUA, "https://github.com/paul-wtf/tidalwave") {
		t.Errorf("User-Agent %q missing repo URL", gotUA)
	}
}

func TestReleaseYearFallsBackToReleaseDate(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{
			"date":          "1998-03-17",
			"release-group": map[string]any{"first-release-date": ""},
		})
	})
	year, err := client.ReleaseYear(context.Background(), testRelease)
	if err != nil {
		t.Fatalf("ReleaseYear: %v", err)
	}
	if year == nil || *year != 1998 {
		t.Fatalf("got %v, want 1998", year)
	}
}

func TestReleaseYearNilWithoutAnyDate(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{"date": "", "release-group": map[string]any{}})
	})
	year, err := client.ReleaseYear(context.Background(), testRelease)
	if err != nil {
		t.Fatalf("ReleaseYear: %v", err)
	}
	if year != nil {
		t.Fatalf("got %v, want nil", *year)
	}
}

func TestReleaseYearNilForUnknownID(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusNotFound} {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, status, map[string]any{"error": "Not Found"})
		})
		year, err := client.ReleaseYear(context.Background(), testRelease)
		if err != nil {
			t.Fatalf("status %d: ReleaseYear: %v", status, err)
		}
		if year != nil {
			t.Fatalf("status %d: got %v, want nil", status, *year)
		}
	}
}

func TestTrackReleaseYearTakesEarliestRelease(t *testing.T) {
	var gotQuery url.Values
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ws/2/release" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		gotQuery = r.URL.Query()
		writeJSON(t, w, http.StatusOK, map[string]any{
			"releases": []map[string]any{
				{"date": "2018-12-26", "release-group": map[string]any{"first-release-date": "1977-09-29"}},
				{"date": "1975", "release-group": map[string]any{}},
				{"date": "", "release-group": map[string]any{}},
			},
		})
	})

	year, err := client.TrackReleaseYear(context.Background(), testTrack)
	if err != nil {
		t.Fatalf("TrackReleaseYear: %v", err)
	}
	if year == nil || *year != 1975 {
		t.Fatalf("got %v, want 1975", year)
	}
	wantQuery := url.Values{"track": {testTrack}, "fmt": {"json"}, "inc": {"release-groups"}}
	if !reflect.DeepEqual(gotQuery, wantQuery) {
		t.Errorf("query = %v, want %v", gotQuery, wantQuery)
	}
}

func TestTrackReleaseYearNilWithoutReleases(t *testing.T) {
	var call int
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		call++
		if call == 1 {
			writeJSON(t, w, http.StatusOK, map[string]any{"releases": []any{}})
			return
		}
		writeJSON(t, w, http.StatusNotFound, map[string]any{"error": "Not Found"})
	})

	year, err := client.TrackReleaseYear(context.Background(), testTrack)
	if err != nil || year != nil {
		t.Fatalf("empty releases: got (%v, %v), want (nil, nil)", year, err)
	}
	year, err = client.TrackReleaseYear(context.Background(), testTrack)
	if err != nil || year != nil {
		t.Fatalf("404: got (%v, %v), want (nil, nil)", year, err)
	}
}

func Test503IsReportedAsRateLimiting(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusServiceUnavailable, map[string]any{"error": "rate limited"})
	})
	_, err := client.ReleaseYear(context.Background(), testRelease)
	if !errors.Is(err, MusicBrainzRateLimited) {
		t.Fatalf("got err %v, want MusicBrainzRateLimited", err)
	}
}

func TestOtherFailuresReturnError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	_, err := client.ReleaseYear(context.Background(), testRelease)
	var statusErr *HTTPStatusError
	if !errors.As(err, &statusErr) || statusErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("got err %v, want HTTPStatusError 500", err)
	}
}

func TestRequestsKeepMinimumInterval(t *testing.T) {
	now := time.Unix(100, 0)
	var slept []time.Duration

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{"date": "1998"})
	},
		WithMinInterval(1100*time.Millisecond),
		WithClock(func() time.Time { return now }),
		WithSleep(func(_ context.Context, d time.Duration) error {
			slept = append(slept, d)
			now = now.Add(d)
			return nil
		}),
	)

	if _, err := client.ReleaseYear(context.Background(), testRelease); err != nil {
		t.Fatalf("first call: %v", err)
	}
	now = now.Add(400 * time.Millisecond)
	if _, err := client.ReleaseYear(context.Background(), testRelease); err != nil {
		t.Fatalf("second call: %v", err)
	}

	if len(slept) != 1 || math.Abs(slept[0].Seconds()-0.7) > 1e-6 {
		t.Fatalf("slept = %v, want [700ms]", slept)
	}
}

func TestRateLimiterSerializesConcurrentGoroutines(t *testing.T) {
	var mu sync.Mutex
	now := time.Unix(100, 0)
	var slept []time.Duration

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{"date": "2020"})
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
			_, err := client.ReleaseYear(context.Background(), testRelease)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent ReleaseYear: %v", err)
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

func TestRequestsFollowRedirectsOfMergedIDs(t *testing.T) {
	oldID := "11111111-1111-1111-1111-111111111111"
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws/2/release/"+oldID {
			http.Redirect(w, r, "/ws/2/release/"+testRelease+"?fmt=json&inc=release-groups", http.StatusMovedPermanently)
			return
		}
		if r.URL.Path == "/ws/2/release/"+testRelease {
			writeJSON(t, w, http.StatusOK, map[string]any{"date": "2004"})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})

	year, err := client.ReleaseYear(context.Background(), oldID)
	if err != nil {
		t.Fatalf("ReleaseYear: %v", err)
	}
	if year == nil || *year != 2004 {
		t.Fatalf("got %v, want 2004", year)
	}
}

func TestSearchRecordingsMapsCandidatesAndBuildsQuery(t *testing.T) {
	var gotQuery url.Values
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ws/2/recording" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		gotQuery = r.URL.Query()
		writeJSON(t, w, http.StatusOK, map[string]any{
			"recordings": []map[string]any{
				{
					"title":  "Glass Hour",
					"score":  97,
					"length": 201480,
					"artist-credit": []map[string]any{
						{"name": "Nova Rail", "joinphrase": " & "},
						{"name": "Kite Sun"},
					},
					"releases": []map[string]any{
						{"title": "Glass Hour"},
						{"title": "Night Drives"},
					},
				},
				{
					"title":         "Glass Hour",
					"score":         60,
					"artist-credit": []map[string]any{{"name": "Nova Rail"}},
				},
			},
		})
	})

	found, err := client.SearchRecordings(context.Background(), "Nova Rail, Kite Sun", "Glass Hour (feat. Kite Sun)")
	if err != nil {
		t.Fatalf("SearchRecordings: %v", err)
	}
	wantQuery := url.Values{
		"query": {`recording:"Glass Hour" AND artist:"Nova Rail"`},
		"limit": {"5"},
		"fmt":   {"json"},
	}
	if !reflect.DeepEqual(gotQuery, wantQuery) {
		t.Errorf("query = %v, want %v", gotQuery, wantQuery)
	}
	want := []matching.TrackCandidate{
		{
			Title:       "Glass Hour",
			Artists:     []string{"Nova Rail", "Kite Sun"},
			Albums:      []string{"Glass Hour", "Night Drives"},
			LengthSec:   intPtr(201),
			Score:       97,
			FullCredits: true,
		},
		{
			Title:       "Glass Hour",
			Artists:     []string{"Nova Rail"},
			Albums:      []string{},
			LengthSec:   nil,
			Score:       60,
			FullCredits: true,
		},
	}
	if !reflect.DeepEqual(found, want) {
		t.Errorf("found = %+v, want %+v", found, want)
	}
}

func TestSearchEscapesLuceneSyntax(t *testing.T) {
	var got string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query().Get("query")
		writeJSON(t, w, http.StatusOK, map[string]any{"recordings": []any{}})
	})

	if _, err := client.SearchRecordings(context.Background(), "AC/DC", `Who? "Me": (Live)!`); err != nil {
		t.Fatalf("SearchRecordings: %v", err)
	}
	want := `recording:"Who\? \"Me\"\: \(Live\)\!" AND artist:"AC\/DC"`
	if got != want {
		t.Errorf("query = %q, want %q", got, want)
	}
}

func TestSearchReleaseGroupsMapsHits(t *testing.T) {
	var got string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ws/2/release-group" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		got = r.URL.Query().Get("query")
		writeJSON(t, w, http.StatusOK, map[string]any{
			"release-groups": []map[string]any{
				{
					"id":            "rg-1",
					"title":         "Glass Hour",
					"score":         100,
					"artist-credit": []map[string]any{{"name": "Nova Rail"}},
					"releases":      []map[string]any{{"id": "rel-1"}, {"id": "rel-2"}},
				},
			},
		})
	})

	hits, err := client.SearchReleaseGroups(context.Background(), "Nova Rail, Kite Sun", "Glass Hour (Deluxe)")
	if err != nil {
		t.Fatalf("SearchReleaseGroups: %v", err)
	}
	wantQuery := `releasegroup:"Glass Hour \(Deluxe\)" AND artist:"Nova Rail"`
	if got != wantQuery {
		t.Errorf("query = %q, want %q", got, wantQuery)
	}
	want := []ReleaseGroupHit{
		{
			ID:        "rg-1",
			Title:     "Glass Hour",
			Artists:   []string{"Nova Rail"},
			ReleaseID: strPtr("rel-1"),
		},
	}
	if !reflect.DeepEqual(hits, want) {
		t.Errorf("hits = %+v, want %+v", hits, want)
	}
}

func TestArtistGenresScalesCounts(t *testing.T) {
	var lookupInc string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ws/2/artist":
			writeJSON(t, w, http.StatusOK, map[string]any{
				"artists": []map[string]any{
					{"id": "a-2", "name": "Nova Rails", "score": 100},
					{"id": "a-1", "name": "Nova Rail", "score": 90},
				},
			})
		case "/ws/2/artist/a-1":
			lookupInc = r.URL.Query().Get("inc")
			writeJSON(t, w, http.StatusOK, map[string]any{
				"genres": []map[string]any{
					{"name": "hardstyle", "count": 4},
					{"name": "edm", "count": 2},
					{"name": "rawstyle", "count": 1},
				},
				"tags": []map[string]any{{"name": "ignored", "count": 9}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	tags, found, err := client.ArtistGenres(context.Background(), "Nova Rail")
	if err != nil {
		t.Fatalf("ArtistGenres: %v", err)
	}
	if !found {
		t.Fatalf("found = false, want true")
	}
	want := []matching.WeightedTag{
		{Name: "hardstyle", Weight: 100},
		{Name: "edm", Weight: 50},
		{Name: "rawstyle", Weight: 25},
	}
	if !reflect.DeepEqual(tags, want) {
		t.Errorf("tags = %+v, want %+v", tags, want)
	}
	if lookupInc != "genres tags" {
		t.Errorf("inc = %q, want %q", lookupInc, "genres tags")
	}
}

func TestArtistGenresFallsBackToTags(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ws/2/artist":
			writeJSON(t, w, http.StatusOK, map[string]any{
				"artists": []map[string]any{{"id": "a-1", "name": "Nova Rail"}},
			})
		case "/ws/2/artist/a-1":
			writeJSON(t, w, http.StatusOK, map[string]any{
				"genres": []any{},
				"tags":   []map[string]any{{"name": "synthwave", "count": 3}},
			})
		}
	})

	tags, found, err := client.ArtistGenres(context.Background(), "Nova Rail")
	if err != nil || !found {
		t.Fatalf("got (%v, %v, %v), want found=true", tags, found, err)
	}
	want := []matching.WeightedTag{{Name: "synthwave", Weight: 100}}
	if !reflect.DeepEqual(tags, want) {
		t.Errorf("tags = %+v, want %+v", tags, want)
	}
}

func TestArtistGenresNotFoundWithoutExactName(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{
			"artists": []map[string]any{{"id": "a-2", "name": "Nova Rails"}},
		})
	})

	tags, found, err := client.ArtistGenres(context.Background(), "Nova Rail")
	if err != nil {
		t.Fatalf("ArtistGenres: %v", err)
	}
	if found || tags != nil {
		t.Errorf("got (%v, %v), want (nil, false)", tags, found)
	}
}

func TestArtistGenresFoundWithNoTagsReturnsEmptySlice(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ws/2/artist":
			writeJSON(t, w, http.StatusOK, map[string]any{
				"artists": []map[string]any{{"id": "a-1", "name": "Nova Rail"}},
			})
		case "/ws/2/artist/a-1":
			writeJSON(t, w, http.StatusOK, map[string]any{"genres": []any{}, "tags": []any{}})
		}
	})

	tags, found, err := client.ArtistGenres(context.Background(), "Nova Rail")
	if err != nil {
		t.Fatalf("ArtistGenres: %v", err)
	}
	if !found || len(tags) != 0 {
		t.Errorf("got (%v, %v), want ([], true)", tags, found)
	}
}

func TestSearch503ReturnsRateLimited(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}, WithSleep(func(context.Context, time.Duration) error { return nil }))

	_, err := client.SearchRecordings(context.Background(), "Nova Rail", "Glass Hour")
	if !errors.Is(err, MusicBrainzRateLimited) {
		t.Fatalf("got err %v, want MusicBrainzRateLimited", err)
	}
}

func TestShortRetryAfterIsWaitedOut(t *testing.T) {
	var slept []time.Duration
	var call atomic.Int32
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch call.Add(1) {
		case 1:
			w.Header().Set("Retry-After", "1")
			writeJSON(t, w, http.StatusServiceUnavailable, map[string]any{"error": "busy"})
		case 2:
			w.Header().Set("Retry-After", "2")
			writeJSON(t, w, http.StatusServiceUnavailable, map[string]any{"error": "busy"})
		default:
			writeJSON(t, w, http.StatusOK, map[string]any{
				"recordings": []map[string]any{
					{
						"title":         "Glass Hour",
						"score":         100,
						"length":        200000,
						"artist-credit": []map[string]any{{"name": "Nova Rail"}},
						"releases":      []any{},
					},
				},
			})
		}
	}, WithSleep(func(_ context.Context, d time.Duration) error {
		slept = append(slept, d)
		return nil
	}))

	found, err := client.SearchRecordings(context.Background(), "Nova Rail", "Glass Hour")
	if err != nil {
		t.Fatalf("SearchRecordings: %v", err)
	}
	if len(found) != 1 || found[0].LengthSec == nil || *found[0].LengthSec != 200 {
		t.Fatalf("found = %+v, want length 200", found)
	}
	wantSlept := []time.Duration{1 * time.Second, 2 * time.Second}
	if !reflect.DeepEqual(slept, wantSlept) {
		t.Errorf("slept = %v, want %v", slept, wantSlept)
	}
}

func TestBusyAnswersWaitLongerEachTimeAndEndAsBusy(t *testing.T) {
	var slept []time.Duration
	var calls atomic.Int32
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusServiceUnavailable)
	}, WithSleep(func(_ context.Context, d time.Duration) error {
		slept = append(slept, d)
		return nil
	}))

	_, err := client.SearchRecordings(context.Background(), "Nova Rail", "Glass Hour")
	if !errors.Is(err, MusicBrainzBusy) {
		t.Fatalf("got err %v, want MusicBrainzBusy", err)
	}
	if calls.Load() != 5 {
		t.Errorf("calls = %d, want 5", calls.Load())
	}
	wantSlept := []time.Duration{
		1 * time.Second,
		2 * time.Second,
		3 * time.Second,
		4 * time.Second,
	}
	if !reflect.DeepEqual(slept, wantSlept) {
		t.Errorf("slept = %v, want %v", slept, wantSlept)
	}
}

func TestLongRetryAfterIsRateLimiting(t *testing.T) {
	var calls atomic.Int32
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusServiceUnavailable)
	}, WithSleep(func(context.Context, time.Duration) error { return nil }))

	_, err := client.SearchReleaseGroups(context.Background(), "Nova Rail", "Glass Hour")
	if !errors.Is(err, MusicBrainzRateLimited) {
		t.Fatalf("got err %v, want MusicBrainzRateLimited", err)
	}
	if calls.Load() != 1 {
		t.Errorf("calls = %d, want 1", calls.Load())
	}
}
