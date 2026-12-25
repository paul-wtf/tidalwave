package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/config"
	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/stats"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

const statsPkgKey = "httpapi_stats"

type statsListenSeed struct {
	artist      string
	trackTitle  string
	album       *string
	playedAt    time.Time
	durationSec *int
	source      string
}

func statsStrPtr(s string) *string { return &s }

func statsUTC(y int, m time.Month, d, hh, mm, ss int) time.Time {
	return time.Date(y, m, d, hh, mm, ss, 0, time.UTC)
}

func newStatsTestServer(t *testing.T) (*Server, db.Querier) {
	t.Helper()
	tx := testdb.BeginTx(t, statsPkgKey)
	settings, err := config.LoadFrom(func(k string) (string, bool) {
		switch k {
		case "TIDALWAVE_SESSION_SECRET":
			return "test-secret", true
		case "TIDALWAVE_REGISTRATION_MODE":
			return "open", true
		case "TIDALWAVE_PUBLIC_BASE_URL":
			return "http://test", true
		default:
			return "", false
		}
	})
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	return NewServer(settings, tx, nil), tx
}

func seedStatsUser(t *testing.T, q db.Querier, username string, tz *string) int {
	t.Helper()
	var id int
	err := q.QueryRow(context.Background(),
		`INSERT INTO users (username, timezone) VALUES ($1, $2) RETURNING id`,
		username, tz,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert user %q: %v", username, err)
	}
	return id
}

func seedListens(t *testing.T, q db.Querier, userID int, rows []statsListenSeed) {
	t.Helper()
	for _, r := range rows {
		src := r.source
		if src == "" {
			src = "lastfm"
		}
		_, err := q.Exec(context.Background(), `
			INSERT INTO listens (
				user_id, track_title, track_title_raw, artist, artist_raw, album, album_raw,
				played_at, duration_sec, source
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT ON CONSTRAINT uq_listen_dedup DO NOTHING`,
			userID, r.trackTitle, r.trackTitle, r.artist, r.artist, r.album, r.album,
			r.playedAt, r.durationSec, src,
		)
		if err != nil {
			t.Fatalf("insert listen: %v", err)
		}
	}
}

func seedAlbumArt(t *testing.T, q db.Querier, artist, album, imageURL string) {
	t.Helper()
	_, err := q.Exec(context.Background(),
		`INSERT INTO album_art (artist, album, image_url) VALUES ($1, $2, $3)`,
		artist, album, imageURL,
	)
	if err != nil {
		t.Fatalf("insert album_art: %v", err)
	}
}

func seedArtistTags(t *testing.T, q db.Querier, artist string, tags []string) {
	t.Helper()
	_, err := q.Exec(context.Background(),
		`INSERT INTO artist_tags (artist, tags) VALUES ($1, $2)`,
		artist, tags,
	)
	if err != nil {
		t.Fatalf("insert artist_tags: %v", err)
	}
}

func seedAlbumYear(t *testing.T, q db.Querier, artist, album string, year int) {
	t.Helper()
	_, err := q.Exec(context.Background(),
		`INSERT INTO album_years (artist, album, year) VALUES ($1, $2, $3)`,
		artist, album, year,
	)
	if err != nil {
		t.Fatalf("insert album_years: %v", err)
	}
}

func seedShare(
	t *testing.T,
	q db.Querier,
	userID int,
	token string,
	rangeFrom, rangeTo *time.Time,
	rangeKey *string,
	includeNowPlaying bool,
	revokedAt *time.Time,
) {
	t.Helper()
	_, err := q.Exec(context.Background(), `
		INSERT INTO shares (share_token, user_id, range_from, range_to, range_key, include_now_playing, revoked_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		token, userID, rangeFrom, rangeTo, rangeKey, includeNowPlaying, revokedAt,
	)
	if err != nil {
		t.Fatalf("insert share: %v", err)
	}
}

func authCookie(srv *Server, userID int) string {
	return auth.CookieName + "=" + srv.Sessions.Encode(userID)
}

func doGet(t *testing.T, srv *Server, path string, cookie string, validate bool) *http.Response {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "http://test"+path, nil)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	resp := rec.Result()
	if validate {
		testdb.ValidateResponse(t, req, resp)
	}
	return resp
}

func TestStatsRequiresAuth(t *testing.T) {
	srv, _ := newStatsTestServer(t)
	resp := doGet(t, srv, "/stats/top-artists", "", false)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

func TestStatsReturnsOwnData(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "alice", nil)
	seedListens(t, q, userID, []statsListenSeed{
		{artist: "Daft Punk", trackTitle: "a", playedAt: time.Unix(0, 0).UTC()},
	})

	resp := doGet(t, srv, "/stats/top-artists", authCookie(srv, userID), true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	got := decodeJSON[[]map[string]any](t, resp)
	want := []map[string]any{{"artist": "Daft Punk", "count": float64(1), "seconds": float64(0), "image_url": nil}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestTopTracksResponseCarriesCovers(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "cover_user", nil)
	seedListens(t, q, userID, []statsListenSeed{
		{artist: "Daft Punk", trackTitle: "Aerodynamic", album: statsStrPtr("Discovery"), playedAt: statsUTC(2024, time.June, 1, 10, 0, 0)},
		{artist: "Daft Punk", trackTitle: "Aerodynamic", album: statsStrPtr("Discovery"), playedAt: statsUTC(2024, time.June, 2, 10, 0, 0)},
		{artist: "Daft Punk", trackTitle: "Storm", playedAt: statsUTC(2024, time.June, 3, 10, 0, 0)},
	})
	seedAlbumArt(t, q, "Daft Punk", "Discovery", "https://img.test/discovery.jpg")
	token := strings.Repeat("C", 43)
	seedShare(t, q, userID, token, nil, nil, nil, false, nil)

	for path, cookie := range map[string]string{
		"/stats/top-tracks":                authCookie(srv, userID),
		"/shared/" + token + "/top-tracks": "",
	} {
		resp := doGet(t, srv, path, cookie, true)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200", path, resp.StatusCode)
		}
		got := decodeJSON[[]map[string]any](t, resp)
		if len(got) != 2 || got[0]["image_url"] != "https://img.test/discovery.jpg" {
			t.Fatalf("%s: got %#v", path, got)
		}
		if cover, present := got[1]["image_url"]; !present || cover != nil {
			t.Fatalf("%s: second image_url = %#v, present=%v, want null", path, cover, present)
		}
	}
}

func TestWeekdayReturns7ElementList(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "weekday_user", nil)
	monday := statsUTC(2024, time.June, 17, 10, 0, 0)
	seedListens(t, q, userID, []statsListenSeed{
		{artist: "A", trackTitle: "mon_track", playedAt: monday},
	})

	resp := doGet(t, srv, "/stats/weekday", authCookie(srv, userID), true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	data := decodeJSON[[]int](t, resp)
	if len(data) != 7 || data[0] != 1 {
		t.Fatalf("got %v, want 7 elements with index 0 == 1", data)
	}
	sum := 0
	for _, v := range data {
		sum += v
	}
	if sum != 1 {
		t.Fatalf("sum = %d, want 1", sum)
	}
}

func TestHistoryBucketsByDay(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "history_user", nil)
	day1 := statsUTC(2024, time.May, 1, 6, 0, 0)
	day2 := statsUTC(2024, time.May, 3, 14, 0, 0)
	seedListens(t, q, userID, []statsListenSeed{
		{artist: "B", trackTitle: "h1", playedAt: day1},
		{artist: "B", trackTitle: "h2", playedAt: day1},
		{artist: "B", trackTitle: "h3", playedAt: day2},
	})

	resp := doGet(t, srv, "/stats/history?bucket=day", authCookie(srv, userID), true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	data := decodeJSON[[]stats.HistoryPoint](t, resp)
	if len(data) != 2 || data[0].Count != 2 || data[1].Count != 1 || !(data[0].Period < data[1].Period) {
		t.Fatalf("unexpected history: %#v", data)
	}
}

func TestHistoryInvalidBucketReturns422(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "history_422_user", nil)
	resp := doGet(t, srv, "/stats/history?bucket=nonsense", authCookie(srv, userID), true)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", resp.StatusCode)
	}
}

func TestSummarySinceFiltersListens(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "bob", nil)
	seedListens(t, q, userID, []statsListenSeed{
		{artist: "Artist A", trackTitle: "old", playedAt: statsUTC(2024, time.January, 1, 0, 0, 0)},
		{artist: "Artist A", trackTitle: "new1", playedAt: statsUTC(2024, time.June, 1, 0, 0, 0)},
		{artist: "Artist B", trackTitle: "new2", playedAt: statsUTC(2024, time.July, 1, 0, 0, 0)},
	})

	resp := doGet(t, srv, "/stats/summary?since=2024-06-01T00:00:00", authCookie(srv, userID), true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	body := decodeJSON[stats.Summary](t, resp)
	if body.TotalListens != 2 || body.DistinctArtists != 2 || body.DistinctTracks != 2 || body.TotalSeconds != 0 {
		t.Fatalf("unexpected summary: %#v", body)
	}
}

func TestClockUsesUserTimezone(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "tz_user", statsStrPtr("Europe/Berlin"))
	seedListens(t, q, userID, []statsListenSeed{
		{artist: "A", trackTitle: "t", playedAt: statsUTC(2026, time.July, 1, 10, 0, 0)},
	})

	resp := doGet(t, srv, "/stats/clock", authCookie(srv, userID), true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	data := decodeJSON[[]int](t, resp)
	if len(data) != 24 || data[12] != 1 {
		t.Fatalf("unexpected clock: %v", data)
	}
}

func TestHourWeekdayUsesUserTimezone(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "grid_user", statsStrPtr("Europe/Berlin"))
	seedListens(t, q, userID, []statsListenSeed{
		{artist: "A", trackTitle: "t", playedAt: statsUTC(2026, time.July, 5, 22, 30, 0)},
	})

	resp := doGet(t, srv, "/stats/hour-weekday", authCookie(srv, userID), true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	grid := decodeJSON[[][]int](t, resp)
	if len(grid) != 7 || grid[0][0] != 1 {
		t.Fatalf("unexpected grid: %v", grid)
	}
	total := 0
	for _, row := range grid {
		for _, v := range row {
			total += v
		}
	}
	if total != 1 {
		t.Fatalf("grid total = %d, want 1", total)
	}
}

func TestMilestonesReportThe1000thListenForAnySelectedRange(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "ms_user", nil)
	start := statsUTC(2024, time.January, 1, 0, 0, 0)
	seeds := make([]statsListenSeed, 0, 1002)
	for i := 1; i <= 1002; i++ {
		seeds = append(seeds, statsListenSeed{
			artist:     "A",
			trackTitle: fmt.Sprintf("t%d", i),
			playedAt:   start.Add(time.Duration(i) * time.Hour),
		})
	}
	seedListens(t, q, userID, seeds)

	resp := doGet(t, srv, "/stats/milestones?since=2030-01-01T00:00:00Z", authCookie(srv, userID), true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	got := decodeJSON[map[string]any](t, resp)
	want := map[string]any{
		"total": float64(1002),
		"reached": []any{map[string]any{
			"count":     float64(1000),
			"played_at": stats.ISOFormat(start.Add(1000 * time.Hour)),
			"track":     "t1000",
			"artist":    "A",
			"album":     nil,
		}},
		"next": map[string]any{"count": float64(5000), "remaining": float64(3998)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestLimitCappedAt500(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "cap_user", nil)
	cookie := authCookie(srv, userID)

	for _, path := range []string{"/stats/top-artists?limit=501", "/stats/top-artists?limit=0"} {
		resp := doGet(t, srv, path, cookie, true)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("%s: status = %d, want 422", path, resp.StatusCode)
		}
	}
	resp := doGet(t, srv, "/stats/top-artists?limit=500", cookie, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("limit=500: status = %d, want 200", resp.StatusCode)
	}
}

func TestSummaryCompareOmittedForAllTimeAndShares(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "cmp", nil)
	seedListens(t, q, userID, []statsListenSeed{
		{artist: "A", trackTitle: "old", playedAt: statsUTC(2024, time.January, 15, 0, 0, 0)},
		{artist: "A", trackTitle: "new", playedAt: statsUTC(2024, time.February, 15, 0, 0, 0)},
	})
	cookie := authCookie(srv, userID)

	allTime := decodeJSON[map[string]any](t, doGet(t, srv, "/stats/summary?compare=true", cookie, true))
	if v, ok := allTime["previous"]; !ok || v != nil {
		t.Fatalf("all-time compare previous = (%v, %v), want (nil, true)", v, ok)
	}

	plain := decodeJSON[map[string]any](t, doGet(t, srv, "/stats/summary", cookie, true))
	if _, ok := plain["previous"]; ok {
		t.Fatalf("plain summary unexpectedly has previous: %#v", plain)
	}

	ranged := decodeJSON[map[string]any](t, doGet(t, srv, "/stats/summary?compare=true&since=2024-02-01T00:00:00Z&until=2024-03-01T00:00:00Z", cookie, true))
	if ranged["total_listens"] != float64(1) {
		t.Fatalf("ranged total_listens = %v, want 1", ranged["total_listens"])
	}
	prev, ok := ranged["previous"].(map[string]any)
	if !ok || prev["total_listens"] != float64(1) {
		t.Fatalf("ranged previous = %#v, want total_listens=1", ranged["previous"])
	}

	token := strings.Repeat("S", 43)
	seedShare(t, q, userID, token, nil, nil, nil, false, nil)
	sharedResp := doGet(t, srv, "/shared/"+token+"/summary?compare=true&since=2024-02-01T00:00:00Z", "", true)
	if sharedResp.StatusCode != http.StatusOK {
		t.Fatalf("shared status = %d, want 200", sharedResp.StatusCode)
	}
	sharedBody := decodeJSON[map[string]any](t, sharedResp)
	if v, ok := sharedBody["previous"]; !ok || v != nil {
		t.Fatalf("shared compare previous = (%v, %v), want (nil, true)", v, ok)
	}
}

const nastyName = `AC/DC & "Friends" #1 ?+ Ünïcode`

func TestDetailRoundtripsSpecialCharacters(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "nasty", nil)
	when := statsUTC(2024, time.January, 1, 0, 0, 0)
	seedListens(t, q, userID, []statsListenSeed{
		{artist: nastyName, trackTitle: nastyName, album: statsStrPtr(nastyName), playedAt: when},
		{artist: "Other", trackTitle: "o", album: statsStrPtr("Oalbum"), playedAt: when.AddDate(0, 0, 1)},
	})
	cookie := authCookie(srv, userID)

	artistParams := url.Values{"artist": {nastyName}}.Encode()
	artistResp := doGet(t, srv, "/stats/artist?"+artistParams, cookie, true)
	if artistResp.StatusCode != http.StatusOK {
		t.Fatalf("artist status = %d, want 200", artistResp.StatusCode)
	}
	if got := decodeJSON[map[string]any](t, artistResp)["artist"]; got != nastyName {
		t.Fatalf("artist = %v, want %q", got, nastyName)
	}

	albumParams := url.Values{"artist": {nastyName}, "album": {nastyName}}.Encode()
	if got := decodeJSON[map[string]any](t, doGet(t, srv, "/stats/album?"+albumParams, cookie, true))["album"]; got != nastyName {
		t.Fatalf("album = %v, want %q", got, nastyName)
	}

	trackParams := url.Values{"artist": {nastyName}, "track": {nastyName}}.Encode()
	trackBody := decodeJSON[map[string]any](t, doGet(t, srv, "/stats/track?"+trackParams, cookie, true))
	if trackBody["track"] != nastyName || trackBody["album"] != nastyName {
		t.Fatalf("track body = %#v", trackBody)
	}

	recent := decodeJSON[[]stats.RecentItem](t, doGet(t, srv, "/stats/recent?"+albumParams, cookie, true))
	if len(recent) != 1 || recent[0].Artist != nastyName {
		t.Fatalf("recent = %#v", recent)
	}

	albums := decodeJSON[[]stats.AlbumCount](t, doGet(t, srv, "/stats/top-albums?"+artistParams, cookie, true))
	if len(albums) != 1 || albums[0].Album == nil || *albums[0].Album != nastyName {
		t.Fatalf("top-albums = %#v", albums)
	}

	metrics := decodeJSON[[]stats.MetricPoint](t, doGet(t, srv, "/stats/metrics-over-time?"+artistParams, cookie, true))
	if len(metrics) != 1 || metrics[0].Listens != 1 {
		t.Fatalf("filtered metrics = %#v", metrics)
	}

	unfiltered := decodeJSON[[]stats.MetricPoint](t, doGet(t, srv, "/stats/metrics-over-time", cookie, true))
	sum := 0
	for _, m := range unfiltered {
		sum += m.Listens
	}
	if sum != 2 {
		t.Fatalf("unfiltered metrics sum = %d, want 2", sum)
	}
}

func TestDetail404ForUnknownEntity(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "empty", nil)
	seedListens(t, q, userID, []statsListenSeed{
		{artist: "Known", trackTitle: "k", playedAt: statsUTC(2024, time.January, 1, 0, 0, 0)},
	})
	cookie := authCookie(srv, userID)

	cases := []struct {
		path string
		want int
	}{
		{"/stats/artist?artist=Known", http.StatusOK},
		{"/stats/track?artist=Known&track=k", http.StatusOK},
		{"/stats/artist?artist=Nobody", http.StatusNotFound},
		{"/stats/album?artist=N&album=M", http.StatusNotFound},
		{"/stats/track?artist=N&track=M", http.StatusNotFound},
		{"/stats/artist", http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		validate := tc.want != http.StatusNotFound
		resp := doGet(t, srv, tc.path, cookie, validate)
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.path, resp.StatusCode, tc.want)
		}
	}
}

func TestGenresAndGenrePageEndpoints(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "genre_user", nil)
	seedListens(t, q, userID, []statsListenSeed{
		{artist: "Daft Punk", trackTitle: "a", playedAt: statsUTC(2024, time.June, 1, 0, 0, 0)},
		{artist: "Daft Punk", trackTitle: "b", playedAt: statsUTC(2024, time.June, 2, 0, 0, 0)},
		{artist: "Slayer", trackTitle: "c", playedAt: statsUTC(2024, time.June, 3, 0, 0, 0)},
	})
	seedArtistTags(t, q, "Daft Punk", []string{"french house", "electronic"})
	cookie := authCookie(srv, userID)

	ranking := decodeJSON[stats.GenresResult](t, doGet(t, srv, "/stats/genres", cookie, true))
	wantRanking := stats.GenresResult{
		Genres: []stats.GenreCount{
			{Genre: "electronic", Listens: 2, Seconds: 0, Artists: 1},
			{Genre: "french house", Listens: 2, Seconds: 0, Artists: 1},
		},
		Artists:       2,
		TaggedArtists: 1,
	}
	if !reflect.DeepEqual(ranking, wantRanking) {
		t.Fatalf("ranking = %#v, want %#v", ranking, wantRanking)
	}

	limited := decodeJSON[stats.GenresResult](t, doGet(t, srv, "/stats/genres?limit=1", cookie, true))
	if !reflect.DeepEqual(limited.Genres, []stats.GenreCount{{Genre: "electronic", Listens: 2, Seconds: 0, Artists: 1}}) {
		t.Fatalf("limited genres = %#v", limited.Genres)
	}

	ranged := decodeJSON[stats.GenresResult](t, doGet(t, srv, "/stats/genres?since=2024-06-02T12:00:00Z", cookie, true))
	if len(ranged.Genres) != 0 || ranged.Artists != 1 || ranged.TaggedArtists != 0 {
		t.Fatalf("ranged genres = %#v", ranged)
	}

	detail := decodeJSON[stats.GenreDetail](t, doGet(t, srv, "/stats/genre?"+url.Values{"genre": {" French House "}}.Encode(), cookie, true))
	wantDetail := stats.GenreDetail{Genre: "french house", Listens: 2, Seconds: 0, Artists: 1, UnknownDurationListens: 2}
	if detail != wantDetail {
		t.Fatalf("detail = %#v, want %#v", detail, wantDetail)
	}

	if resp := doGet(t, srv, "/stats/genre?genre=polka", cookie, false); resp.StatusCode != http.StatusNotFound {
		resp.Body.Close()
		t.Fatalf("unknown genre status = %d, want 404", resp.StatusCode)
	}
	if resp := doGet(t, srv, "/stats/genre", cookie, true); resp.StatusCode != http.StatusUnprocessableEntity {
		resp.Body.Close()
		t.Fatalf("missing genre status = %d, want 422", resp.StatusCode)
	}

	artists := decodeJSON[[]stats.ArtistCount](t, doGet(t, srv, "/stats/top-artists?"+url.Values{"genre": {"French House"}}.Encode(), cookie, true))
	if len(artists) != 1 || artists[0].Artist != "Daft Punk" || artists[0].Count != 2 {
		t.Fatalf("top-artists by genre = %#v", artists)
	}

	metrics := decodeJSON[[]stats.MetricPoint](t, doGet(t, srv, "/stats/metrics-over-time?"+url.Values{"genre": {"french house"}, "bucket": {"month"}}.Encode(), cookie, true))
	if len(metrics) != 1 || metrics[0].Listens != 2 {
		t.Fatalf("metrics by genre = %#v", metrics)
	}

	if resp := doGet(t, srv, "/stats/genres", "", false); resp.StatusCode != http.StatusUnauthorized {
		resp.Body.Close()
		t.Fatalf("unauth genres status = %d, want 401", resp.StatusCode)
	}
}

func TestDecadesEndpoint(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "decade_user", nil)
	seedListens(t, q, userID, []statsListenSeed{
		{artist: "Morcheeba", trackTitle: "a", album: statsStrPtr("Big Calm"), playedAt: statsUTC(2024, time.June, 1, 0, 0, 0)},
		{artist: "Morcheeba", trackTitle: "b", playedAt: statsUTC(2024, time.June, 2, 0, 0, 0)},
	})
	seedAlbumYear(t, q, "Morcheeba", "Big Calm", 1998)
	cookie := authCookie(srv, userID)

	got := decodeJSON[stats.DecadesResult](t, doGet(t, srv, "/stats/decades", cookie, true))
	want := stats.DecadesResult{
		Decades: []stats.DecadeCount{{Decade: 1990, Listens: 1}},
		Known:   1,
		Unknown: 1,
		Pending: 0,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decades = %#v, want %#v", got, want)
	}

	later := decodeJSON[stats.DecadesResult](t, doGet(t, srv, "/stats/decades?since=2024-06-01T12:00:00Z", cookie, true))
	if len(later.Decades) != 0 || later.Known != 0 || later.Unknown != 1 || later.Pending != 0 {
		t.Fatalf("later decades = %#v", later)
	}

	if resp := doGet(t, srv, "/stats/decades", "", false); resp.StatusCode != http.StatusUnauthorized {
		resp.Body.Close()
		t.Fatalf("unauth decades status = %d, want 401", resp.StatusCode)
	}
}

func TestAlbumRunsEndpoint(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "runs_user", nil)
	start := statsUTC(2024, time.June, 1, 20, 0, 0)
	var seeds []statsListenSeed
	for i := 0; i < 6; i++ {
		seeds = append(seeds, statsListenSeed{
			artist:     "Daft Punk",
			trackTitle: fmt.Sprintf("t%d", i),
			album:      statsStrPtr("Discovery"),
			playedAt:   start.Add(time.Duration(4*i) * time.Minute),
		})
	}
	for i := 0; i < 7; i++ {
		seeds = append(seeds, statsListenSeed{
			artist:     "Kavinsky",
			trackTitle: fmt.Sprintf("t%d", i),
			album:      statsStrPtr("OutRun"),
			playedAt:   start.Add(24*time.Hour + time.Duration(4*i)*time.Minute),
		})
	}
	seedListens(t, q, userID, seeds)
	cookie := authCookie(srv, userID)

	body := decodeJSON[stats.AlbumRunsResult](t, doGet(t, srv, "/stats/album-runs", cookie, true))
	if body.Total != 2 || len(body.Runs) != 2 {
		t.Fatalf("album-runs = %#v", body)
	}
	wantFirst := stats.AlbumRun{
		Artist:    "Kavinsky",
		Album:     "OutRun",
		StartedAt: stats.ISOFormat(start.Add(24 * time.Hour)),
		Tracks:    7,
		Listens:   7,
		Seconds:   0,
		ImageURL:  nil,
	}
	if !reflect.DeepEqual(body.Runs[0], wantFirst) || body.Runs[1].Album != "Discovery" {
		t.Fatalf("runs = %#v, want first %#v", body.Runs, wantFirst)
	}

	limited := decodeJSON[stats.AlbumRunsResult](t, doGet(t, srv, "/stats/album-runs?limit=1", cookie, true))
	if limited.Total != 2 || len(limited.Runs) != 1 {
		t.Fatalf("limited = %#v", limited)
	}

	one := decodeJSON[stats.AlbumRunsResult](t, doGet(t, srv, "/stats/album-runs?"+url.Values{"artist": {"Daft Punk"}, "album": {"Discovery"}}.Encode(), cookie, true))
	if one.Total != 1 || len(one.Runs) != 1 || one.Runs[0].Album != "Discovery" {
		t.Fatalf("filtered = %#v", one)
	}

	ranged := decodeJSON[stats.AlbumRunsResult](t, doGet(t, srv, "/stats/album-runs?since=2024-06-02T00:00:00Z", cookie, true))
	if len(ranged.Runs) != 1 || ranged.Runs[0].Album != "OutRun" {
		t.Fatalf("ranged = %#v", ranged)
	}

	if resp := doGet(t, srv, "/stats/album-runs?limit=0", cookie, true); resp.StatusCode != http.StatusUnprocessableEntity {
		resp.Body.Close()
		t.Fatalf("limit=0 status = %d, want 422", resp.StatusCode)
	}
	if resp := doGet(t, srv, "/stats/album-runs", "", false); resp.StatusCode != http.StatusUnauthorized {
		resp.Body.Close()
		t.Fatalf("unauth status = %d, want 401", resp.StatusCode)
	}
}

func TestArtistRaceEndpoint(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "race_user", nil)
	seedListens(t, q, userID, []statsListenSeed{
		{artist: "A", trackTitle: "a", playedAt: statsUTC(2024, time.June, 1, 10, 0, 0)},
		{artist: "B", trackTitle: "b", playedAt: statsUTC(2024, time.June, 2, 10, 0, 0)},
		{artist: "B", trackTitle: "b", playedAt: statsUTC(2024, time.June, 2, 11, 0, 0)},
	})
	cookie := authCookie(srv, userID)

	got := decodeJSON[stats.ArtistRaceResult](t, doGet(t, srv, "/stats/artist-race?bucket=day", cookie, true))
	want := stats.ArtistRaceResult{
		Bucket:  "day",
		Sort:    stats.SortListens,
		Periods: []string{"2024-06-01T00:00:00", "2024-06-02T00:00:00"},
		Artists: []stats.RaceArtist{
			{Artist: "B", ImageURL: nil, Totals: []int{0, 2}},
			{Artist: "A", ImageURL: nil, Totals: []int{1, 1}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("race = %#v, want %#v", got, want)
	}

	top := decodeJSON[stats.ArtistRaceResult](t, doGet(t, srv, "/stats/artist-race?bucket=month&limit=1", cookie, true))
	wantTop := stats.ArtistRaceResult{
		Bucket:  "month",
		Sort:    stats.SortListens,
		Periods: []string{"2024-06-01T00:00:00"},
		Artists: []stats.RaceArtist{{Artist: "B", ImageURL: nil, Totals: []int{2}}},
	}
	if !reflect.DeepEqual(top, wantTop) {
		t.Fatalf("top race = %#v, want %#v", top, wantTop)
	}

	auto := decodeJSON[stats.ArtistRaceResult](t, doGet(t, srv, "/stats/artist-race", cookie, true))
	if auto.Bucket != "day" {
		t.Fatalf("auto bucket = %q, want day", auto.Bucket)
	}

	if resp := doGet(t, srv, "/stats/artist-race?bucket=hour", cookie, true); resp.StatusCode != http.StatusUnprocessableEntity {
		resp.Body.Close()
		t.Fatalf("bucket=hour status = %d, want 422", resp.StatusCode)
	}
	if resp := doGet(t, srv, "/stats/artist-race?limit=51", cookie, true); resp.StatusCode != http.StatusUnprocessableEntity {
		resp.Body.Close()
		t.Fatalf("limit=51 status = %d, want 422", resp.StatusCode)
	}
	if resp := doGet(t, srv, "/stats/artist-race", "", false); resp.StatusCode != http.StatusUnauthorized {
		resp.Body.Close()
		t.Fatalf("unauth status = %d, want 401", resp.StatusCode)
	}
}

func seedSearchDataset(t *testing.T, q db.Querier) int {
	t.Helper()
	userID := seedStatsUser(t, q, "alice", nil)
	seedListens(t, q, userID, []statsListenSeed{
		{artist: "Daft Punk", trackTitle: "Around the World", album: statsStrPtr("Homework"), playedAt: statsUTC(2026, time.October, 1, 12, 0, 0)},
		{artist: "Daft Punk", trackTitle: "Around the World", album: statsStrPtr("Homework"), playedAt: statsUTC(2026, time.October, 2, 12, 0, 0)},
		{artist: "Daft Punk", trackTitle: "Da Funk", album: statsStrPtr("Homework"), playedAt: statsUTC(2026, time.October, 3, 12, 0, 0)},
		{artist: "Daftside", trackTitle: "Worldwide", album: statsStrPtr("Planet"), playedAt: statsUTC(2026, time.October, 20, 12, 0, 0)},
		{artist: "Kavinsky", trackTitle: "Nightcall", album: statsStrPtr("OutRun"), playedAt: statsUTC(2026, time.October, 21, 12, 0, 0)},
		{artist: "100% Fun", trackTitle: "50%_off", playedAt: statsUTC(2026, time.October, 22, 12, 0, 0)},
	})
	seedAlbumArt(t, q, "Daft Punk", "Homework", "https://img/homework.jpg")
	return userID
}

func TestSearchRequiresAuth(t *testing.T) {
	srv, _ := newStatsTestServer(t)
	resp := doGet(t, srv, "/stats/search?q=daft", "", false)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

func TestSearchMatchesSubstringsCaseInsensitively(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedSearchDataset(t, q)
	cookie := authCookie(srv, userID)

	body := decodeJSON[stats.SearchResults](t, doGet(t, srv, "/stats/search?q=DAFT", cookie, true))
	wantArtists := []stats.SearchArtist{
		{Artist: "Daft Punk", Count: 3, ImageURL: statsStrPtr("https://img/homework.jpg")},
		{Artist: "Daftside", Count: 1, ImageURL: nil},
	}
	if !reflect.DeepEqual(body.Artists, wantArtists) || len(body.Albums) != 0 || len(body.Tracks) != 0 {
		t.Fatalf("DAFT search = %#v", body)
	}

	body = decodeJSON[stats.SearchResults](t, doGet(t, srv, "/stats/search?q=world", cookie, true))
	wantTracks := []stats.SearchTrack{
		{Track: "Around the World", Artist: "Daft Punk", Count: 2},
		{Track: "Worldwide", Artist: "Daftside", Count: 1},
	}
	if len(body.Artists) != 0 || !reflect.DeepEqual(body.Tracks, wantTracks) {
		t.Fatalf("world search = %#v", body)
	}

	body = decodeJSON[stats.SearchResults](t, doGet(t, srv, "/stats/search?q=homew", cookie, true))
	wantAlbums := []stats.SearchAlbum{
		{Album: "Homework", Artist: "Daft Punk", Count: 3, ImageURL: statsStrPtr("https://img/homework.jpg")},
	}
	if !reflect.DeepEqual(body.Albums, wantAlbums) {
		t.Fatalf("homew search = %#v", body)
	}
}

func TestSearchOrdersByListensInRangeThenAllTime(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedSearchDataset(t, q)
	cookie := authCookie(srv, userID)

	body := decodeJSON[stats.SearchResults](t, doGet(t, srv, "/stats/search?q=daft&since=2026-10-15T00:00:00Z", cookie, true))
	want := []stats.SearchArtist{
		{Artist: "Daftside", Count: 1, ImageURL: nil},
		{Artist: "Daft Punk", Count: 0, ImageURL: statsStrPtr("https://img/homework.jpg")},
	}
	if !reflect.DeepEqual(body.Artists, want) {
		t.Fatalf("ranged search artists = %#v, want %#v", body.Artists, want)
	}
}

func TestSearchTreatsLikeWildcardsLiterally(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedSearchDataset(t, q)
	cookie := authCookie(srv, userID)

	body := decodeJSON[stats.SearchResults](t, doGet(t, srv, "/stats/search?"+url.Values{"q": {"%"}}.Encode(), cookie, true))
	if len(body.Artists) != 1 || body.Artists[0].Artist != "100% Fun" {
		t.Fatalf("percent artists = %#v", body.Artists)
	}
	if len(body.Tracks) != 1 || body.Tracks[0].Track != "50%_off" {
		t.Fatalf("percent tracks = %#v", body.Tracks)
	}

	body = decodeJSON[stats.SearchResults](t, doGet(t, srv, "/stats/search?"+url.Values{"q": {"_"}}.Encode(), cookie, true))
	if len(body.Artists) != 0 || len(body.Tracks) != 1 || body.Tracks[0].Track != "50%_off" {
		t.Fatalf("underscore search = %#v", body)
	}
}

func TestSearchReturnsAtMostFivePerKind(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "alice", nil)
	var seeds []statsListenSeed
	for i := 0; i < 7; i++ {
		seeds = append(seeds, statsListenSeed{
			artist:     fmt.Sprintf("Band %d", i),
			trackTitle: fmt.Sprintf("Song %d", i),
			album:      statsStrPtr(fmt.Sprintf("Record %d", i)),
			playedAt:   statsUTC(2026, time.October, 1+i, 12, 0, 0),
		})
	}
	seedListens(t, q, userID, seeds)
	cookie := authCookie(srv, userID)

	if n := len(decodeJSON[stats.SearchResults](t, doGet(t, srv, "/stats/search?q=band", cookie, true)).Artists); n != 5 {
		t.Fatalf("artists len = %d, want 5", n)
	}
	if n := len(decodeJSON[stats.SearchResults](t, doGet(t, srv, "/stats/search?q=song", cookie, true)).Tracks); n != 5 {
		t.Fatalf("tracks len = %d, want 5", n)
	}
	if n := len(decodeJSON[stats.SearchResults](t, doGet(t, srv, "/stats/search?q=record", cookie, true)).Albums); n != 5 {
		t.Fatalf("albums len = %d, want 5", n)
	}
}

func TestBlankQueryReturnsNothing(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedSearchDataset(t, q)
	body := decodeJSON[stats.SearchResults](t, doGet(t, srv, "/stats/search?"+url.Values{"q": {"  "}}.Encode(), authCookie(srv, userID), true))
	if len(body.Artists) != 0 || len(body.Albums) != 0 || len(body.Tracks) != 0 {
		t.Fatalf("blank query = %#v, want empty", body)
	}
}

func TestSharedSearchNeverLeavesTheShareRange(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedSearchDataset(t, q)
	token := strings.Repeat("T", 43)
	from := statsUTC(2026, time.October, 15, 0, 0, 0)
	to := statsUTC(2026, time.October, 22, 0, 0, 0)
	seedShare(t, q, userID, token, &from, &to, nil, false, nil)
	base := "/shared/" + token + "/search"

	body := decodeJSON[stats.SearchResults](t, doGet(t, srv, base+"?q=daft", "", true))
	want := []stats.SearchArtist{{Artist: "Daftside", Count: 1, ImageURL: nil}}
	if !reflect.DeepEqual(body.Artists, want) {
		t.Fatalf("shared daft = %#v, want %#v", body.Artists, want)
	}
	if albums := decodeJSON[stats.SearchResults](t, doGet(t, srv, base+"?q=homework", "", true)).Albums; len(albums) != 0 {
		t.Fatalf("shared homework = %#v, want empty", albums)
	}
	if tracks := decodeJSON[stats.SearchResults](t, doGet(t, srv, base+"?q=around", "", true)).Tracks; len(tracks) != 0 {
		t.Fatalf("shared around = %#v, want empty", tracks)
	}
	if artists := decodeJSON[stats.SearchResults](t, doGet(t, srv, base+"?q=fun", "", true)).Artists; len(artists) != 0 {
		t.Fatalf("shared fun = %#v, want empty", artists)
	}

	widened := decodeJSON[stats.SearchResults](t, doGet(t, srv, base+"?q=daft&since=2026-01-01T00:00:00Z", "", true))
	if len(widened.Artists) != 1 || widened.Artists[0].Artist != "Daftside" {
		t.Fatalf("widened = %#v", widened.Artists)
	}
}

func berlinAt(t *testing.T, y int, m time.Month, d, hh, mm int) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatalf("load Europe/Berlin: %v", err)
	}
	return time.Date(y, m, d, hh, mm, 0, 0, loc).UTC()
}

func seedYearHistory(t *testing.T, srv *Server, q db.Querier) (int, string) {
	t.Helper()
	userID := seedStatsUser(t, q, "alice", statsStrPtr("Europe/Berlin"))
	var seeds []statsListenSeed
	runStart := berlinAt(t, 2025, time.June, 7, 20, 0)
	for i := 0; i < 6; i++ {
		seeds = append(seeds, statsListenSeed{
			artist:     "Boards of Canada",
			trackTitle: fmt.Sprintf("Track %d", i),
			album:      statsStrPtr("Music Has the Right to Children"),
			playedAt:   runStart.Add(time.Duration(5*i) * time.Minute),
		})
	}
	seeds = append(seeds,
		statsListenSeed{artist: "Radiohead", trackTitle: "Reckoner", album: statsStrPtr("In Rainbows"), playedAt: berlinAt(t, 2024, time.December, 31, 23, 30)},
		statsListenSeed{artist: "Kavinsky", trackTitle: "Nightcall", album: statsStrPtr("OutRun"), playedAt: berlinAt(t, 2025, time.January, 1, 0, 15)},
		statsListenSeed{artist: "Kavinsky", trackTitle: "Nightcall", album: statsStrPtr("OutRun"), playedAt: berlinAt(t, 2025, time.January, 2, 9, 0)},
		statsListenSeed{artist: "Radiohead", trackTitle: "Reckoner", album: statsStrPtr("In Rainbows"), playedAt: berlinAt(t, 2025, time.January, 3, 9, 0)},
		statsListenSeed{artist: "Kavinsky", trackTitle: "Odd Look", album: statsStrPtr("OutRun"), playedAt: berlinAt(t, 2025, time.March, 10, 18, 0)},
		statsListenSeed{artist: "Kavinsky", trackTitle: "Nightcall", album: statsStrPtr("OutRun"), playedAt: berlinAt(t, 2025, time.March, 10, 18, 5)},
		statsListenSeed{artist: "Sigur Rós", trackTitle: "Hoppípolla", album: statsStrPtr("Takk..."), playedAt: berlinAt(t, 2025, time.March, 10, 18, 10)},
		statsListenSeed{artist: "Radiohead", trackTitle: "Nude", album: statsStrPtr("In Rainbows"), playedAt: berlinAt(t, 2025, time.December, 31, 23, 50)},
		statsListenSeed{artist: "Kavinsky", trackTitle: "Nightcall", album: statsStrPtr("OutRun"), playedAt: berlinAt(t, 2026, time.January, 1, 0, 5)},
	)
	seedListens(t, q, userID, seeds)
	seedAlbumArt(t, q, "Kavinsky", "OutRun", "http://img/outrun.jpg")
	seedAlbumYear(t, q, "Kavinsky", "OutRun", 2013)
	seedAlbumYear(t, q, "Radiohead", "In Rainbows", 2007)
	seedArtistTags(t, q, "Kavinsky", []string{"synthwave", "electronic"})
	seedArtistTags(t, q, "Radiohead", []string{"alternative", "rock"})
	return userID, authCookie(srv, userID)
}

func TestYearInReviewAndYearsEndpoints(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID, cookie := seedYearHistory(t, srv, q)

	resp := doGet(t, srv, "/stats/year/2025", cookie, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	year := decodeJSON[stats.YearReview](t, resp)

	if year.Year != 2025 || year.Summary.TotalListens != 13 {
		t.Fatalf("year/summary = %d / %#v", year.Year, year.Summary)
	}
	if year.Previous == nil || year.Previous.TotalListens != 1 {
		t.Fatalf("previous = %#v, want total_listens=1", year.Previous)
	}
	if len(year.TopArtists) < 2 || year.TopArtists[0].Artist != "Boards of Canada" || year.TopArtists[1].Artist != "Kavinsky" {
		t.Fatalf("top_artists = %#v", year.TopArtists)
	}
	if year.TopArtists[1].ImageURL == nil || *year.TopArtists[1].ImageURL != "http://img/outrun.jpg" {
		t.Fatalf("kavinsky image_url = %v", year.TopArtists[1].ImageURL)
	}
	wantTopTrack := stats.TrackCount{Track: "Nightcall", Artist: "Kavinsky", Count: 3, ImageURL: statsStrPtr("http://img/outrun.jpg")}
	if len(year.TopTracks) == 0 || !reflect.DeepEqual(year.TopTracks[0], wantTopTrack) {
		t.Fatalf("top_tracks = %#v", year.TopTracks)
	}
	if len(year.TopAlbums) == 0 || year.TopAlbums[0].Album == nil || *year.TopAlbums[0].Album != "Music Has the Right to Children" {
		t.Fatalf("top_albums = %#v", year.TopAlbums)
	}

	if len(year.Months) != 12 {
		t.Fatalf("months len = %d, want 12", len(year.Months))
	}
	wantListens := []int{3, 0, 3, 0, 0, 6, 0, 0, 0, 0, 0, 1}
	for i, m := range year.Months {
		if m.Month != i+1 || m.Listens != wantListens[i] {
			t.Fatalf("month %d = %#v, want listens=%d", i+1, m, wantListens[i])
		}
	}
	if year.Months[0].TopArtist == nil || *year.Months[0].TopArtist != "Kavinsky" {
		t.Fatalf("jan top_artist = %v", year.Months[0].TopArtist)
	}
	if year.Months[1].TopArtist != nil {
		t.Fatalf("feb top_artist = %v, want nil", year.Months[1].TopArtist)
	}
	if year.Months[5].TopArtist == nil || *year.Months[5].TopArtist != "Boards of Canada" {
		t.Fatalf("jun top_artist = %v", year.Months[5].TopArtist)
	}

	wantBusiest := &stats.YearBusiestDay{Date: "2025-06-07", Listens: 6, TopArtist: statsStrPtr("Boards of Canada")}
	if !reflect.DeepEqual(year.BusiestDay, wantBusiest) {
		t.Fatalf("busiest_day = %#v, want %#v", year.BusiestDay, wantBusiest)
	}
	if year.FirstListen == nil || year.FirstListen.Track != "Nightcall" || year.FirstListen.PlayedAt != "2025-01-01T00:15:00+01:00" || year.FirstListen.ImageURL == nil || *year.FirstListen.ImageURL != "http://img/outrun.jpg" {
		t.Fatalf("first_listen = %#v", year.FirstListen)
	}
	if year.LastListen == nil || year.LastListen.Track != "Nude" || year.LastListen.PlayedAt != "2025-12-31T23:50:00+01:00" {
		t.Fatalf("last_listen = %#v", year.LastListen)
	}

	if year.NewArtists.Count != 3 || len(year.NewArtists.Top) != 3 ||
		year.NewArtists.Top[0].Artist != "Boards of Canada" ||
		year.NewArtists.Top[1].Artist != "Kavinsky" ||
		year.NewArtists.Top[2].Artist != "Sigur Rós" {
		t.Fatalf("new_artists = %#v", year.NewArtists)
	}

	var genreNames []string
	for _, g := range year.Genres.Genres {
		genreNames = append(genreNames, g.Genre)
	}
	if !reflect.DeepEqual(genreNames, []string{"electronic", "synthwave", "alternative", "rock"}) {
		t.Fatalf("genres = %v", genreNames)
	}
	found2010 := false
	for _, d := range year.Decades.Decades {
		if d.Decade == 2010 && d.Listens == 4 {
			found2010 = true
		}
	}
	if !found2010 {
		t.Fatalf("decades = %#v, want 2010:4", year.Decades.Decades)
	}
	wantStreak := &stats.LongestStreak{Days: 3, Start: "2025-01-01", End: "2025-01-03"}
	if !reflect.DeepEqual(year.LongestStreak, wantStreak) {
		t.Fatalf("longest_streak = %#v, want %#v", year.LongestStreak, wantStreak)
	}
	if year.AlbumRuns.Total != 1 || len(year.AlbumRuns.Runs) != 1 || year.AlbumRuns.Runs[0].Album != "Music Has the Right to Children" {
		t.Fatalf("album_runs = %#v", year.AlbumRuns)
	}

	emptyYear := decodeJSON[stats.YearReview](t, doGet(t, srv, "/stats/year/2019", cookie, true))
	if emptyYear.Summary.TotalListens != 0 || emptyYear.FirstListen != nil || emptyYear.BusiestDay != nil {
		t.Fatalf("empty year = %#v", emptyYear)
	}

	for _, bad := range []string{"1899", "3000", "abc"} {
		resp := doGet(t, srv, "/stats/year/"+bad, cookie, true)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("/stats/year/%s: status = %d, want 422", bad, resp.StatusCode)
		}
	}

	years := decodeJSON[[]stats.YearCount](t, doGet(t, srv, "/stats/years", cookie, true))
	wantYears := []stats.YearCount{
		{Year: 2026, Listens: 1},
		{Year: 2025, Listens: 13},
		{Year: 2024, Listens: 1},
	}
	if !reflect.DeepEqual(years, wantYears) {
		t.Fatalf("years = %#v, want %#v", years, wantYears)
	}

	fullYearFrom := berlinAt(t, 2025, time.January, 1, 0, 0)
	fullYearTo := berlinAt(t, 2026, time.January, 1, 0, 0)
	tokFull := strings.Repeat("Y", 43)
	seedShare(t, q, userID, tokFull, &fullYearFrom, &fullYearTo, nil, false, nil)
	sharedYearResp := doGet(t, srv, "/shared/"+tokFull+"/year/2025", "", true)
	if sharedYearResp.StatusCode != http.StatusOK {
		t.Fatalf("shared year status = %d, want 200", sharedYearResp.StatusCode)
	}
	sharedYear := decodeJSON[stats.YearReview](t, sharedYearResp)
	if sharedYear.Summary.TotalListens != 13 || sharedYear.Previous != nil {
		t.Fatalf("shared year = %#v", sharedYear)
	}
	sharedYears := decodeJSON[[]stats.YearCount](t, doGet(t, srv, "/shared/"+tokFull+"/years", "", true))
	if !reflect.DeepEqual(sharedYears, []stats.YearCount{{Year: 2025, Listens: 13}}) {
		t.Fatalf("shared years = %#v", sharedYears)
	}

	partialFrom := berlinAt(t, 2025, time.March, 1, 0, 0)
	tokPartial := strings.Repeat("P", 43)
	seedShare(t, q, userID, tokPartial, &partialFrom, &fullYearTo, nil, false, nil)
	if resp := doGet(t, srv, "/shared/"+tokPartial+"/year/2025", "", false); resp.StatusCode != http.StatusNotFound {
		resp.Body.Close()
		t.Fatalf("partial share 2025 status = %d, want 404", resp.StatusCode)
	}
	if resp := doGet(t, srv, "/shared/"+tokPartial+"/year/2024", "", false); resp.StatusCode != http.StatusNotFound {
		resp.Body.Close()
		t.Fatalf("partial share 2024 status = %d, want 404", resp.StatusCode)
	}
	if partialYears := decodeJSON[[]stats.YearCount](t, doGet(t, srv, "/shared/"+tokPartial+"/years", "", true)); len(partialYears) != 0 {
		t.Fatalf("partial share years = %#v, want empty", partialYears)
	}

	tokAll := strings.Repeat("A", 43)
	seedShare(t, q, userID, tokAll, nil, nil, nil, false, nil)
	if resp := doGet(t, srv, "/shared/"+tokAll+"/year/2024", "", true); resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("all-time share 2024 status = %d, want 200", resp.StatusCode)
	}
	if allYears := decodeJSON[[]stats.YearCount](t, doGet(t, srv, "/shared/"+tokAll+"/years", "", true)); len(allYears) != 3 {
		t.Fatalf("all-time share years len = %d, want 3", len(allYears))
	}
}

func TestSharedTokenNotFoundRevokedAndNowPlaying(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "np_user", statsStrPtr("Europe/Berlin"))
	now := time.Now().UTC()
	_, err := q.Exec(context.Background(), `
		INSERT INTO now_playing (user_id, artist, track, album, started_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		userID, "Daft Punk", "Veridis Quo", statsStrPtr("Discovery"), now, now.Add(10*time.Minute),
	)
	if err != nil {
		t.Fatalf("insert now_playing: %v", err)
	}

	unknownResp := doGet(t, srv, "/shared/does-not-exist/summary", "", false)
	if unknownResp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown share status = %d, want 404", unknownResp.StatusCode)
	}
	if body := decodeJSON[ErrorBody](t, unknownResp); body.Detail != "Share not found" {
		t.Fatalf("unknown share detail = %q, want Share not found", body.Detail)
	}

	revokedTok := strings.Repeat("R", 43)
	seedShare(t, q, userID, revokedTok, nil, nil, nil, true, &now)
	revokedResp := doGet(t, srv, "/shared/"+revokedTok+"/summary", "", false)
	if revokedResp.StatusCode != http.StatusNotFound {
		t.Fatalf("revoked share status = %d, want 404", revokedResp.StatusCode)
	}
	revokedResp.Body.Close()

	ownNP := decodeJSON[*stats.NowPlayingResult](t, doGet(t, srv, "/stats/now-playing", authCookie(srv, userID), true))
	if ownNP == nil || ownNP.Track != "Veridis Quo" || ownNP.Artist != "Daft Punk" {
		t.Fatalf("own now-playing = %#v", ownNP)
	}

	hiddenTok := strings.Repeat("H", 43)
	seedShare(t, q, userID, hiddenTok, nil, nil, nil, false, nil)
	hiddenNP := decodeJSON[*stats.NowPlayingResult](t, doGet(t, srv, "/shared/"+hiddenTok+"/now-playing", "", true))
	if hiddenNP != nil {
		t.Fatalf("shared hidden now-playing = %#v, want nil", hiddenNP)
	}

	shownTok := strings.Repeat("V", 43)
	seedShare(t, q, userID, shownTok, nil, nil, nil, true, nil)
	shownNP := decodeJSON[*stats.NowPlayingResult](t, doGet(t, srv, "/shared/"+shownTok+"/now-playing", "", true))
	if shownNP == nil || shownNP.Track != "Veridis Quo" {
		t.Fatalf("shared visible now-playing = %#v", shownNP)
	}
}

func TestRangeValidationAndRemainingEndpointsOpenAPI(t *testing.T) {
	srv, q := newStatsTestServer(t)
	userID := seedStatsUser(t, q, "full_user", statsStrPtr("Europe/Berlin"))
	seedListens(t, q, userID, []statsListenSeed{
		{artist: "Daft Punk", trackTitle: "One More Time", album: statsStrPtr("Discovery"), playedAt: statsUTC(2025, time.June, 1, 12, 0, 0)},
	})
	cookie := authCookie(srv, userID)
	tok := strings.Repeat("Z", 43)
	from := statsUTC(2025, time.January, 1, 0, 0, 0)
	to := statsUTC(2026, time.January, 1, 0, 0, 0)
	seedShare(t, q, userID, tok, &from, &to, nil, false, nil)

	mixed := doGet(t, srv, "/stats/summary?since=2025-01-01T00:00:00Z&start=2025-01-01", cookie, true)
	mixed.Body.Close()
	if mixed.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("mixed range status = %d, want 422", mixed.StatusCode)
	}

	badSource := doGet(t, srv, "/stats/recent?source=invalid", cookie, true)
	badSource.Body.Close()
	if badSource.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("bad source status = %d, want 422", badSource.StatusCode)
	}

	longQ := doGet(t, srv, "/stats/search?q="+strings.Repeat("a", 201), cookie, true)
	longQ.Body.Close()
	if longQ.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("long q status = %d, want 422", longQ.StatusCode)
	}

	for _, path := range []string{
		"/stats/top-tracks",
		"/stats/sources",
		"/stats/discoveries",
		"/stats/on-this-day",
		"/stats/records",
		"/stats/heatmap",
		"/stats/taste-evolution",
		"/stats/habits",
		"/stats/scope",
		"/shared/" + tok + "/top-tracks",
		"/shared/" + tok + "/sources",
		"/shared/" + tok + "/discoveries",
		"/shared/" + tok + "/on-this-day",
		"/shared/" + tok + "/records",
		"/shared/" + tok + "/heatmap",
		"/shared/" + tok + "/taste-evolution",
		"/shared/" + tok + "/habits",
		"/shared/" + tok + "/scope",
	} {
		c := cookie
		if strings.HasPrefix(path, "/shared/") {
			c = ""
		}
		resp := doGet(t, srv, path, c, true)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", path, resp.StatusCode)
		}
	}

	scopeBody := decodeJSON[scopeResponse](t, doGet(t, srv, "/shared/"+tok+"/scope", "", true))
	if scopeBody.TZ != "Europe/Berlin" || scopeBody.Floor == nil || *scopeBody.Floor != stats.ISOFormat(from) || scopeBody.Ceiling == nil || *scopeBody.Ceiling != stats.ISOFormat(to) {
		t.Fatalf("shared scope = %#v", scopeBody)
	}
}

func TestStatsAndSharedRouteParity(t *testing.T) {
	srv := newTestServer(t)
	routes := testdb.OpenAPIRoutes(t)
	var checked int
	var missing []string
	for _, rt := range routes {
		if !strings.HasPrefix(rt.Path, "/stats/") && !strings.HasPrefix(rt.Path, "/shared/") {
			continue
		}
		checked++
		samplePath := rt.Path
		for strings.Contains(samplePath, "{") {
			start := strings.IndexByte(samplePath, '{')
			end := strings.IndexByte(samplePath, '}')
			if end < start {
				break
			}
			samplePath = samplePath[:start] + "1" + samplePath[end+1:]
		}
		req := httptest.NewRequest(rt.Method, "http://test"+samplePath, nil)
		_, pattern := srv.mux.Handler(req)
		if pattern == "" {
			missing = append(missing, rt.Method+" "+rt.Path)
		}
	}
	if checked != 62 {
		t.Fatalf("checked %d routes, want 62", checked)
	}
	if len(missing) > 0 {
		t.Fatalf("unregistered stats/shared routes (%d):\n%s", len(missing), strings.Join(missing, "\n"))
	}
}
