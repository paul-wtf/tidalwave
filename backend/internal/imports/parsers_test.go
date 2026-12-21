package imports

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var (
	fixturesDir     = filepath.Join("..", "..", "tests", "fixtures", "imports")
	spotifyFixture  = filepath.Join(fixturesDir, "Streaming_History_Audio_2021_0.json")
	spotifyVideo    = filepath.Join(fixturesDir, "Streaming_History_Video_2021.json")
	listenbrainzDir = filepath.Join(fixturesDir, "listenbrainz")
)

type parsedItem struct {
	play *Play
	skip Skip
}

func readPlays(t *testing.T, p string) []parsedItem {
	t.Helper()
	var out []parsedItem
	for rec, err := range ReadRecords(p, 10_000_000) {
		if err != nil {
			t.Fatalf("ReadRecords(%s): %v", p, err)
		}
		play, skip := ParseRecord(rec)
		out = append(out, parsedItem{play: play, skip: skip})
	}
	return out
}

func makeSpotifyZip(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "my_spotify_data.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	folder := "Spotify Extended Streaming History/"
	addFileToZip(t, zw, spotifyFixture, folder+filepath.Base(spotifyFixture))
	addFileToZip(t, zw, spotifyVideo, folder+"Streaming_History_Video_2021.json")
	w, err := zw.Create(folder + "ReadMeFirst_ExtendedStreamingHistory.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("%PDF-1.4 not really")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func makeListenBrainzZip(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "listenbrainz_listener_1731400000.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	err = filepath.WalkDir(listenbrainzDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(listenbrainzDir, path)
		if err != nil {
			return err
		}
		addFileToZip(t, zw, path, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func addFileToZip(t *testing.T, zw *zip.Writer, src, name string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
}

type chunkedReader struct {
	r     io.Reader
	chunk int
}

func (c *chunkedReader) Read(p []byte) (int, error) {
	if len(p) > c.chunk {
		p = p[:c.chunk]
	}
	return c.r.Read(p)
}

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

func TestIterJSONReadsArrayInSmallPieces(t *testing.T) {
	items := make([]map[string]any, 500)
	for i := range items {
		items[i] = map[string]any{"a": i, "s": strings.Repeat("x", 50)}
	}
	raw, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}

	var got []int
	for rec, err := range IterJSON(&chunkedReader{r: strings.NewReader(string(raw)), chunk: 64}) {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		n := intOrNone(rec["a"])
		if n == nil {
			t.Fatalf("missing int a in %v", rec)
		}
		got = append(got, *n)
	}
	if len(got) != 500 {
		t.Fatalf("got %d items, want 500", len(got))
	}
	for i, v := range got {
		if v != i {
			t.Fatalf("index %d: got %d, want %d", i, v, i)
		}
	}
}

func TestIterJSONReadsOneObjectPerLine(t *testing.T) {
	text := "{\"a\": 1}\n{\"a\": 2}\n\n{\"a\": 3}\n"
	var got []int
	for rec, err := range IterJSON(&chunkedReader{r: strings.NewReader(text), chunk: 5}) {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		got = append(got, *intOrNone(rec["a"]))
	}
	want := []int{1, 2, 3}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestIterJSONRefusesBrokenFiles(t *testing.T) {
	cases := []string{
		`[{"a": 1}, {"a": `,
		"{\"a\": 1}\n{\"a\" 2}\n",
		`[1, 2]`,
		"nonsense",
	}
	for _, tc := range cases {
		var sawErr error
		for _, err := range IterJSON(&chunkedReader{r: strings.NewReader(tc), chunk: 4}) {
			if err != nil {
				sawErr = err
				break
			}
		}
		var fileErr *ImportFileError
		if !errors.As(sawErr, &fileErr) {
			t.Errorf("input %q: got error %v, want *ImportFileError", tc, sawErr)
		}
	}
}

func TestSpotifyEntriesBecomePlaysStartedMsPlayedBeforeTS(t *testing.T) {
	plays := readPlays(t, spotifyFixture)

	got := plays[0].play
	if got == nil {
		t.Fatalf("plays[0] skipped: %v", plays[0].skip)
	}
	if got.Source != "spotify" || got.Artist != "The National" || got.Track != "Fake Empire" ||
		got.Album == nil || *got.Album != "Boxer" ||
		!got.PlayedAt.Equal(time.Date(2021, 4, 15, 18, 0, 0, 0, time.UTC)) ||
		got.PlayedMS == nil || *got.PlayedMS != 200_000 {
		t.Fatalf("unexpected plays[0]: %+v", got)
	}
	if !plays[1].play.PlayedAt.Equal(time.Date(2021, 4, 15, 18, 3, 25, 0, time.UTC)) {
		t.Fatalf("plays[1].PlayedAt = %v", plays[1].play.PlayedAt)
	}
	if !plays[7].play.PlayedAt.Equal(time.Date(2021, 4, 16, 8, 5, 42, 0, time.UTC)) {
		t.Fatalf("plays[7].PlayedAt = %v", plays[7].play.PlayedAt)
	}
}

func TestSpotifyPodcastsPrivateSessionsAndEmptyEntriesSkipped(t *testing.T) {
	plays := readPlays(t, spotifyFixture)

	if plays[3].skip != SkipNotMusic {
		t.Errorf("plays[3] = %+v, want SkipNotMusic", plays[3])
	}
	if plays[4].skip != SkipPrivate {
		t.Errorf("plays[4] = %+v, want SkipPrivate", plays[4])
	}
	if plays[5].skip != SkipNotMusic {
		t.Errorf("plays[5] = %+v, want SkipNotMusic", plays[5])
	}
}

func TestSpotifyZipReadsAudioAndSkipsVideoAndReadme(t *testing.T) {
	plays := readPlays(t, makeSpotifyZip(t))

	if len(plays) != 8 {
		t.Fatalf("len(plays) = %d, want 8", len(plays))
	}
	if plays[0].play == nil || plays[0].play.Track != "Fake Empire" {
		t.Fatalf("plays[0] = %+v", plays[0])
	}
}

func TestListenBrainzExportZipReadsMonthlyFiles(t *testing.T) {
	plays := readPlays(t, makeListenBrainzZip(t))

	if len(plays) != 6 {
		t.Fatalf("len(plays) = %d, want 6", len(plays))
	}
	p0 := plays[0].play
	if p0 == nil {
		t.Fatalf("plays[0] skipped: %v", plays[0].skip)
	}
	if p0.Source != "listenbrainz" || p0.Artist != "Röyksopp" || p0.Track != "Some Resolve" ||
		p0.Album == nil || *p0.Album != "Profound Mysteries II" ||
		!p0.PlayedAt.Equal(time.Date(2021, 4, 15, 15, 23, 20, 0, time.UTC)) ||
		p0.DurationMS == nil || *p0.DurationMS != 402_390 ||
		p0.TrackMBID == nil || *p0.TrackMBID != "30d08f4c-d825-4ae1-b79c-44242cddd7c0" ||
		p0.ArtistMBID == nil || *p0.ArtistMBID != "1c70a3fc-fa3c-4be1-8b55-c3192db8a884" ||
		p0.AlbumMBID == nil || *p0.AlbumMBID != "f1418001-7f1e-46af-bfdb-95faeded8841" {
		t.Fatalf("unexpected plays[0]: %+v", p0)
	}
	if plays[1].play.DurationMS == nil || *plays[1].play.DurationMS != 375_000 {
		t.Fatalf("plays[1].DurationMS = %v", plays[1].play.DurationMS)
	}
	if plays[3].skip != SkipNotMusic {
		t.Fatalf("plays[3] = %+v, want SkipNotMusic", plays[3])
	}
	if plays[4].play.PlayedMS == nil || *plays[4].play.PlayedMS != 60_000 {
		t.Fatalf("plays[4].PlayedMS = %v", plays[4].play.PlayedMS)
	}
	if plays[5].play.Album == nil || *plays[5].play.Album != "Boxer" {
		t.Fatalf("plays[5].Album = %v", plays[5].play.Album)
	}
}

func TestSingleListenBrainzFileIsRead(t *testing.T) {
	plays := readPlays(t, filepath.Join(listenbrainzDir, "listens", "2021", "4.jsonl"))
	if len(plays) != 6 {
		t.Fatalf("len(plays) = %d, want 6", len(plays))
	}
}

func TestOlderListenBrainzJSONArrayIsRead(t *testing.T) {
	plays := readPlays(t, filepath.Join(fixturesDir, "listenbrainz_listener_legacy.json"))
	if len(plays) != 2 {
		t.Fatalf("len(plays) = %d, want 2", len(plays))
	}
	if plays[0].play.Track != "Some Resolve" || plays[1].play.Track != "Glósóli" {
		t.Fatalf("tracks = [%s, %s]", plays[0].play.Track, plays[1].play.Track)
	}
	if !plays[0].play.PlayedAt.Equal(time.Date(2021, 4, 15, 15, 23, 20, 0, time.UTC)) {
		t.Fatalf("plays[0].PlayedAt = %v", plays[0].play.PlayedAt)
	}
}

func TestRecordsOfNeitherFormatAreSkipped(t *testing.T) {
	play, skip := ParseRecord(map[string]any{"endTime": "2021-04-15 18:03", "artistName": "A"})
	if play != nil || skip != SkipUnknown {
		t.Fatalf("got (%+v, %v), want (nil, SkipUnknown)", play, skip)
	}
}

func TestZipWithoutListeningHistorySaysSo(t *testing.T) {
	p := filepath.Join(t.TempDir(), "other.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("notes.txt")
	_, _ = w.Write([]byte("hello"))
	_ = zw.Close()
	_ = f.Close()

	var sawErr error
	for _, err := range ReadRecords(p, 1000) {
		if err != nil {
			sawErr = err
			break
		}
	}
	var fileErr *ImportFileError
	if !errors.As(sawErr, &fileErr) || !strings.Contains(fileErr.Error(), "no listening history") {
		t.Fatalf("got error %v, want *ImportFileError mentioning 'no listening history'", sawErr)
	}
}

func TestZipUnpackingBeyondLimitIsRefused(t *testing.T) {
	p := filepath.Join(t.TempDir(), "big.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("Streaming_History_Audio_2021_0.json")
	_, _ = w.Write([]byte("[" + strings.Repeat(" ", 5000) + "]"))
	_ = zw.Close()
	_ = f.Close()

	var sawErr error
	for _, err := range ReadRecords(p, 1000) {
		if err != nil {
			sawErr = err
			break
		}
	}
	var fileErr *ImportFileError
	if !errors.As(sawErr, &fileErr) || !strings.Contains(fileErr.Error(), "unpacks to more") {
		t.Fatalf("got error %v, want *ImportFileError mentioning 'unpacks to more'", sawErr)
	}
}

func TestFileNeitherZipNorJSONIsRefused(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.json")
	if err := os.WriteFile(p, []byte("\x89PNG\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var sawErr error
	for _, err := range ReadRecords(p, 1000) {
		if err != nil {
			sawErr = err
			break
		}
	}
	var fileErr *ImportFileError
	if !errors.As(sawErr, &fileErr) {
		t.Fatalf("got error %v, want *ImportFileError", sawErr)
	}
}

func TestAppleMusicCSV(t *testing.T) {
	csvData := strings.Join([]string{
		"Media Type,Artist Name,Song Name,Album Name,Event Start Timestamp,Play Duration Milliseconds,Media Duration In Milliseconds",
		"AUDIO,The National,Fake Empire,Boxer,2021-04-15T18:00:00.500Z,200000,205000",
		"VIDEO,Some Director,Music Video,,2021-04-15T19:00:00Z,180000,180000",
		",,,,,,",
	}, "\n")
	p := filepath.Join(t.TempDir(), "Apple Music Play Activity.csv")
	if err := os.WriteFile(p, []byte("\xEF\xBB\xBF"+csvData), 0o600); err != nil {
		t.Fatal(err)
	}

	plays := readPlays(t, p)
	if len(plays) != 2 {
		t.Fatalf("len(plays) = %d, want 2", len(plays))
	}
	p0 := plays[0].play
	if p0 == nil || p0.Source != "apple_music" || p0.Artist != "The National" || p0.Track != "Fake Empire" ||
		p0.Album == nil || *p0.Album != "Boxer" ||
		!p0.PlayedAt.Equal(time.Date(2021, 4, 15, 18, 0, 0, 0, time.UTC)) ||
		p0.PlayedMS == nil || *p0.PlayedMS != 200_000 ||
		p0.DurationMS == nil || *p0.DurationMS != 205_000 {
		t.Fatalf("unexpected apple music play: %+v", p0)
	}
	if plays[1].skip != SkipNotMusic {
		t.Fatalf("plays[1] = %+v, want SkipNotMusic", plays[1])
	}
}

func TestTidalJSONAndCSV(t *testing.T) {
	jsonPath := filepath.Join(t.TempDir(), "tidal.json")
	raw := `[{"artistName":"Kavinsky","trackName":"Nightcall","albumName":"OutRun","playedAt":"2021-04-16T08:05:42Z","playDuration":258,"duration":258}]`
	if err := os.WriteFile(jsonPath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	plays := readPlays(t, jsonPath)
	if len(plays) != 1 || plays[0].play == nil {
		t.Fatalf("got %+v", plays)
	}
	p0 := plays[0].play
	if p0.Source != "tidal" || p0.Artist != "Kavinsky" || p0.Track != "Nightcall" ||
		p0.Album == nil || *p0.Album != "OutRun" ||
		p0.PlayedMS == nil || *p0.PlayedMS != 258_000 ||
		p0.DurationMS == nil || *p0.DurationMS != 258_000 {
		t.Fatalf("unexpected tidal play: %+v", p0)
	}

	csvPath := filepath.Join(t.TempDir(), "upload-no-ext")
	csvData := "Artist,Title,Album,Date,Duration\nSigur Rós,Glósóli,Takk...,2021-04-15T15:30:10Z,375\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0o600); err != nil {
		t.Fatal(err)
	}
	csvPlays := readPlays(t, csvPath)
	if len(csvPlays) != 1 || csvPlays[0].play == nil || csvPlays[0].play.Source != "tidal" ||
		csvPlays[0].play.DurationMS == nil || *csvPlays[0].play.DurationMS != 375_000 {
		t.Fatalf("unexpected tidal csv plays: %+v", csvPlays)
	}
}

func TestOnlyPlaysLastFMWouldScrobbleCount(t *testing.T) {
	cases := []struct {
		playedMS   *int
		durationMS *int
		want       bool
	}{
		{intPtr(29_999), nil, false},
		{intPtr(30_000), nil, true},
		{intPtr(95_000), intPtr(258_000), false},
		{intPtr(129_000), intPtr(258_000), true},
		{intPtr(240_000), intPtr(600_000), true},
		{intPtr(239_000), intPtr(600_000), false},
		{nil, intPtr(21_000), false},
		{nil, intPtr(402_390), true},
		{nil, nil, true},
		{intPtr(40_000), intPtr(45_000), true},
	}
	for _, tc := range cases {
		play := Play{
			Source:   "spotify",
			Artist:   "A",
			Track:    "T",
			PlayedAt: time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC),
			PlayedMS: tc.playedMS,
		}
		if got := Scrobblable(play, tc.durationMS); got != tc.want {
			t.Errorf("Scrobblable(played=%v, dur=%v) = %v, want %v", tc.playedMS, tc.durationMS, got, tc.want)
		}
	}
}
