package imports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/spellings"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

const testLimit int64 = 10_000_000

var userSeq atomic.Int64

func addUser(t *testing.T, q db.Querier, prefix string) int {
	t.Helper()
	name := fmt.Sprintf("%s_%d", prefix, userSeq.Add(1))
	var id int
	err := q.QueryRow(context.Background(),
		`INSERT INTO users (username) VALUES ($1) RETURNING id`, name,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert user %s: %v", name, err)
	}
	return id
}

func addPoolUser(t *testing.T, pool *pgxpool.Pool, prefix string) int {
	t.Helper()
	id := addUser(t, pool, prefix)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, id)
	})
	return id
}

type listenRow struct {
	artist      string
	artistRaw   string
	trackTitle  string
	album       *string
	source      string
	importID    *int
	durationSec *int
	trackMBID   *string
	playedAt    time.Time
}

func listListens(t *testing.T, q db.Querier, userID int) []listenRow {
	t.Helper()
	rows, err := q.Query(context.Background(), `
		SELECT artist, artist_raw, track_title, album, source, import_id, duration_sec, track_mbid, played_at
		FROM listens
		WHERE user_id = $1
		ORDER BY played_at ASC, id ASC`,
		userID,
	)
	if err != nil {
		t.Fatalf("query listens: %v", err)
	}
	defer rows.Close()

	var out []listenRow
	for rows.Next() {
		var r listenRow
		if err := rows.Scan(
			&r.artist, &r.artistRaw, &r.trackTitle, &r.album,
			&r.source, &r.importID, &r.durationSec, &r.trackMBID, &r.playedAt,
		); err != nil {
			t.Fatalf("scan listen: %v", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows err: %v", err)
	}
	return out
}

func insertLastFMListen(t *testing.T, q db.Querier, userID int, artist, track string, album *string, playedAt time.Time) {
	t.Helper()
	_, err := q.Exec(context.Background(), `
		INSERT INTO listens (user_id, track_title, track_title_raw, artist, artist_raw, album, album_raw, played_at, source)
		VALUES ($1, $2, $2, $3, $3, $4, $4, $5, 'lastfm')`,
		userID, track, artist, album, playedAt,
	)
	if err != nil {
		t.Fatalf("insert listen: %v", err)
	}
}

func copyFile(t *testing.T, src string) string {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "upload")
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return dst
}

func runTestImport(t *testing.T, pool *pgxpool.Pool, userID int, path, name string) *Import {
	t.Helper()
	ctx := context.Background()
	started, err := CreateImport(ctx, pool, userID, name)
	if err != nil {
		t.Fatalf("CreateImport: %v", err)
	}
	RunImport(ctx, pool, started.ID, path, testLimit)
	imp, err := GetImport(ctx, pool, userID, started.ID)
	if err != nil {
		t.Fatalf("GetImport: %v", err)
	}
	return imp
}

func spotifyEntry(track, artist string, ended time.Time, ms int) map[string]any {
	return map[string]any{
		"ts":                                ended.UTC().Format("2006-01-02T15:04:05Z"),
		"ms_played":                         ms,
		"master_metadata_track_name":        track,
		"master_metadata_album_artist_name": artist,
		"master_metadata_album_album_name":  nil,
		"spotify_track_uri":                 "spotify:track:x",
		"episode_name":                      nil,
		"incognito_mode":                    false,
	}
}

func TestSpotifyHistoryAddsScrobblablePlays(t *testing.T) {
	pool, _ := testdb.OpenPool(t, "imports")
	userID := addPoolUser(t, pool, "alice")

	imp := runTestImport(t, pool, userID, copyFile(t, spotifyFixture), "history.json")

	if imp.Status != "done" {
		t.Fatalf("status = %q, want done (err=%v)", imp.Status, imp.Error)
	}
	if imp.Source == nil || *imp.Source != "spotify" {
		t.Fatalf("source = %v, want spotify", imp.Source)
	}
	if imp.Read != 8 || imp.Skipped != 3 || imp.TooShort != 1 || imp.Duplicates != 0 || imp.Added != 4 {
		t.Fatalf("counts = (read=%d skipped=%d too_short=%d dup=%d added=%d)",
			imp.Read, imp.Skipped, imp.TooShort, imp.Duplicates, imp.Added)
	}
	listens := listListens(t, pool, userID)
	want := [][2]string{
		{"The National", "Fake Empire"},
		{"National", "Mistaken for Strangers"},
		{"Kavinsky", "Nightcall"},
		{"Kavinsky", "Nightcall"},
	}
	if len(listens) != len(want) {
		t.Fatalf("len(listens) = %d, want %d", len(listens), len(want))
	}
	for i, w := range want {
		if listens[i].artist != w[0] || listens[i].trackTitle != w[1] {
			t.Errorf("listen[%d] = (%q, %q), want (%q, %q)", i, listens[i].artist, listens[i].trackTitle, w[0], w[1])
		}
		if listens[i].source != "spotify" || listens[i].importID == nil || *listens[i].importID != imp.ID {
			t.Errorf("listen[%d] source/importID = (%q, %v)", i, listens[i].source, listens[i].importID)
		}
	}
	if imp.FirstPlayedAt == nil || !imp.FirstPlayedAt.Equal(time.Date(2021, 4, 15, 18, 0, 0, 0, time.UTC)) {
		t.Errorf("FirstPlayedAt = %v", imp.FirstPlayedAt)
	}
	if imp.LastPlayedAt == nil || !imp.LastPlayedAt.Equal(time.Date(2021, 4, 16, 8, 5, 42, 0, time.UTC)) {
		t.Errorf("LastPlayedAt = %v", imp.LastPlayedAt)
	}
	if imp.FinishedAt == nil {
		t.Error("FinishedAt is nil")
	}
}

func TestUploadedFileIsRemovedAfterwards(t *testing.T) {
	pool, _ := testdb.OpenPool(t, "imports")
	userID := addPoolUser(t, pool, "alice")
	p := copyFile(t, spotifyFixture)

	runTestImport(t, pool, userID, p, "history.json")

	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("expected file %s to be deleted, stat err = %v", p, err)
	}
}

func TestKnownTrackLengthAppliesHalfOrFourMinutesRule(t *testing.T) {
	pool, _ := testdb.OpenPool(t, "imports")
	userID := addPoolUser(t, pool, "alice")
	ctx := context.Background()

	_, err := pool.Exec(ctx, `
		INSERT INTO track_durations (artist, track_title, duration_sec)
		VALUES ('Kavinsky', 'Nightcall', 258)
		ON CONFLICT ON CONSTRAINT uq_track_duration DO UPDATE SET duration_sec = 258`)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`DELETE FROM track_durations WHERE artist = 'Kavinsky' AND track_title = 'Nightcall'`)
	})

	imp := runTestImport(t, pool, userID, copyFile(t, spotifyFixture), "history.json")

	if imp.TooShort != 2 || imp.Added != 3 {
		t.Fatalf("got (too_short=%d, added=%d), want (2, 3)", imp.TooShort, imp.Added)
	}
	var nightcallDurs []int
	for _, l := range listListens(t, pool, userID) {
		if l.trackTitle == "Nightcall" && l.durationSec != nil {
			nightcallDurs = append(nightcallDurs, *l.durationSec)
		}
	}
	if len(nightcallDurs) != 1 || nightcallDurs[0] != 258 {
		t.Fatalf("nightcall durations = %v, want [258]", nightcallDurs)
	}
}

func TestImportingSameFileAgainAddsNothing(t *testing.T) {
	pool, _ := testdb.OpenPool(t, "imports")
	userID := addPoolUser(t, pool, "alice")

	runTestImport(t, pool, userID, copyFile(t, spotifyFixture), "history.json")
	again := runTestImport(t, pool, userID, copyFile(t, spotifyFixture), "history.json")

	if again.Added != 0 || again.Duplicates != 4 {
		t.Fatalf("got (added=%d, duplicates=%d), want (0, 4)", again.Added, again.Duplicates)
	}
	if len(listListens(t, pool, userID)) != 4 {
		t.Fatalf("len(listens) = %d, want 4", len(listListens(t, pool, userID)))
	}
}

func TestZipImportsLikeFileInside(t *testing.T) {
	pool, _ := testdb.OpenPool(t, "imports")
	userID := addPoolUser(t, pool, "alice")

	runTestImport(t, pool, userID, copyFile(t, spotifyFixture), "history.json")
	again := runTestImport(t, pool, userID, makeSpotifyZip(t), "my_spotify_data.zip")

	if again.Status != "done" || again.Read != 8 || again.Added != 0 || again.Duplicates != 4 {
		t.Fatalf("got %+v", again)
	}
}

func TestPlayLastFMAlreadyHasCountsAsDuplicate(t *testing.T) {
	pool, _ := testdb.OpenPool(t, "imports")
	userID := addPoolUser(t, pool, "alice")

	insertLastFMListen(t, pool, userID, "The National", "Fake Empire", strPtr("Boxer"),
		time.Date(2021, 4, 15, 18, 1, 10, 0, time.UTC))
	insertLastFMListen(t, pool, userID, "The National", "Mistaken For Strangers", strPtr("Boxer"),
		time.Date(2021, 4, 15, 18, 3, 0, 0, time.UTC))

	imp := runTestImport(t, pool, userID, copyFile(t, spotifyFixture), "history.json")

	if imp.Duplicates != 2 || imp.Added != 2 {
		t.Fatalf("got (dup=%d, added=%d), want (2, 2)", imp.Duplicates, imp.Added)
	}
	listens := listListens(t, pool, userID)
	wantSources := []string{"lastfm", "lastfm", "spotify", "spotify"}
	if len(listens) != len(wantSources) {
		t.Fatalf("len(listens) = %d, want 4", len(listens))
	}
	for i, s := range wantSources {
		if listens[i].source != s {
			t.Errorf("listens[%d].source = %q, want %q", i, listens[i].source, s)
		}
	}
}

func TestOneLastFMListenAbsorbsOnlyOneImportedPlay(t *testing.T) {
	pool, _ := testdb.OpenPool(t, "imports")
	userID := addPoolUser(t, pool, "alice")

	start := time.Date(2022, 5, 1, 20, 0, 0, 0, time.UTC)
	insertLastFMListen(t, pool, userID, "Kavinsky", "Nightcall", nil, start.Add(4*time.Minute+30*time.Second))

	raw, _ := json.Marshal([]map[string]any{
		spotifyEntry("Nightcall", "Kavinsky", start.Add(4*time.Minute), 240_000),
		spotifyEntry("Nightcall", "Kavinsky", start.Add(8*time.Minute+20*time.Second), 250_000),
	})
	p := filepath.Join(t.TempDir(), "repeat.json")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	imp := runTestImport(t, pool, userID, p, "repeat.json")

	if imp.Duplicates != 1 || imp.Added != 1 {
		t.Fatalf("got (dup=%d, added=%d), want (1, 1)", imp.Duplicates, imp.Added)
	}
	if len(listListens(t, pool, userID)) != 2 {
		t.Fatalf("len(listens) = %d, want 2", len(listListens(t, pool, userID)))
	}
}

func TestPlayOutsideWindowIsNotDuplicate(t *testing.T) {
	pool, _ := testdb.OpenPool(t, "imports")
	userID := addPoolUser(t, pool, "alice")

	start := time.Date(2022, 5, 1, 20, 0, 0, 0, time.UTC)
	insertLastFMListen(t, pool, userID, "Kavinsky", "Nightcall", nil, start.Add(11*time.Minute))

	raw, _ := json.Marshal([]map[string]any{
		spotifyEntry("Nightcall", "Kavinsky", start.Add(4*time.Minute), 240_000),
	})
	p := filepath.Join(t.TempDir(), "far.json")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	imp := runTestImport(t, pool, userID, p, "far.json")

	if imp.Duplicates != 0 || imp.Added != 1 {
		t.Fatalf("got (dup=%d, added=%d), want (0, 1)", imp.Duplicates, imp.Added)
	}
}

func TestPlaysOfAnotherUserAreNotDuplicates(t *testing.T) {
	pool, _ := testdb.OpenPool(t, "imports")
	alice := addPoolUser(t, pool, "alice")
	bob := addPoolUser(t, pool, "bob")

	runTestImport(t, pool, bob, copyFile(t, spotifyFixture), "history.json")
	imp := runTestImport(t, pool, alice, copyFile(t, spotifyFixture), "history.json")

	if imp.Added != 4 {
		t.Fatalf("alice added = %d, want 4", imp.Added)
	}
}

func TestMergedSpellingsApplyToImportedPlays(t *testing.T) {
	pool, _ := testdb.OpenPool(t, "imports")
	userID := addPoolUser(t, pool, "alice")
	ctx := context.Background()

	if err := spellings.MergeSpellings(ctx, pool, userID, "The National", []string{"National"}); err != nil {
		t.Fatal(err)
	}
	if err := spellings.MergeAlbums(ctx, pool, userID, "The National", "Boxer (Deluxe)", []string{"Boxer"}); err != nil {
		t.Fatal(err)
	}
	if err := spellings.MergeTracks(ctx, pool, userID, "The National", "Fake Empire (Remaster)", []string{"Fake Empire"}); err != nil {
		t.Fatal(err)
	}

	runTestImport(t, pool, userID, copyFile(t, spotifyFixture), "history.json")

	listens := listListens(t, pool, userID)
	if len(listens) < 2 {
		t.Fatalf("len(listens) = %d", len(listens))
	}
	if listens[0].artist != "The National" || listens[0].artistRaw != "The National" ||
		listens[0].trackTitle != "Fake Empire (Remaster)" ||
		listens[0].album == nil || *listens[0].album != "Boxer (Deluxe)" {
		t.Errorf("listens[0] = %+v", listens[0])
	}
	if listens[1].artist != "The National" || listens[1].artistRaw != "National" ||
		listens[1].album == nil || *listens[1].album != "Boxer (Deluxe)" {
		t.Errorf("listens[1] = %+v", listens[1])
	}
}

func TestListenBrainzExportIsImported(t *testing.T) {
	pool, _ := testdb.OpenPool(t, "imports")
	userID := addPoolUser(t, pool, "alice")

	imp := runTestImport(t, pool, userID, makeListenBrainzZip(t), "lb.zip")

	if imp.Status != "done" || imp.Source == nil || *imp.Source != "listenbrainz" {
		t.Fatalf("got status=%q source=%v", imp.Status, imp.Source)
	}
	if imp.Read != 6 || imp.Skipped != 1 || imp.TooShort != 2 || imp.Duplicates != 0 || imp.Added != 3 {
		t.Fatalf("counts = (read=%d skipped=%d too_short=%d dup=%d added=%d)",
			imp.Read, imp.Skipped, imp.TooShort, imp.Duplicates, imp.Added)
	}
	listens := listListens(t, pool, userID)
	if len(listens) != 3 {
		t.Fatalf("len(listens) = %d, want 3", len(listens))
	}
	if listens[0].artist != "Röyksopp" || listens[0].durationSec == nil || *listens[0].durationSec != 402 ||
		listens[0].trackMBID == nil || *listens[0].trackMBID != "30d08f4c-d825-4ae1-b79c-44242cddd7c0" {
		t.Errorf("listens[0] = %+v", listens[0])
	}
	if listens[1].artist != "Sigur Ros" || listens[1].durationSec == nil || *listens[1].durationSec != 375 || listens[1].trackMBID != nil {
		t.Errorf("listens[1] = %+v", listens[1])
	}
	if listens[2].artist != "The National" || listens[2].durationSec != nil || listens[2].trackMBID != nil {
		t.Errorf("listens[2] = %+v", listens[2])
	}
}

func TestBrokenFileFailsWithReason(t *testing.T) {
	pool, _ := testdb.OpenPool(t, "imports")
	userID := addPoolUser(t, pool, "alice")

	p := filepath.Join(t.TempDir(), "broken.json")
	if err := os.WriteFile(p, []byte(`[{"ts": "2021-04-15T18:03:20Z", "ms_played": 1`), 0o600); err != nil {
		t.Fatal(err)
	}

	imp := runTestImport(t, pool, userID, p, "broken.json")

	if imp.Status != "failed" || imp.Error == nil || !strings.Contains(*imp.Error, "JSON") {
		t.Fatalf("got status=%q err=%v", imp.Status, imp.Error)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("expected file to be deleted")
	}
}

func TestFileWithoutAnyListenFails(t *testing.T) {
	pool, _ := testdb.OpenPool(t, "imports")
	userID := addPoolUser(t, pool, "alice")

	p := filepath.Join(t.TempDir(), "other.json")
	if err := os.WriteFile(p, []byte(`[{"endTime": "2021-04-15 18:03", "artistName": "A", "msPlayed": 1}]`), 0o600); err != nil {
		t.Fatal(err)
	}

	imp := runTestImport(t, pool, userID, p, "other.json")

	if imp.Status != "failed" || imp.Error == nil || !strings.Contains(*imp.Error, "Extended streaming history") {
		t.Fatalf("got status=%q err=%v", imp.Status, imp.Error)
	}
}

func TestOnlyOneImportRunsPerUser(t *testing.T) {
	tx := testdb.BeginTx(t, "imports")
	ctx := context.Background()
	alice := addUser(t, tx, "alice")
	bob := addUser(t, tx, "bob")

	if _, err := CreateImport(ctx, tx, alice, "a.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateImport(ctx, tx, alice, "b.json"); !errors.Is(err, ErrImportBusy) {
		t.Fatalf("second import for alice: got %v, want ErrImportBusy", err)
	}
	if _, err := CreateImport(ctx, tx, bob, "c.json"); err != nil {
		t.Fatalf("import for bob: %v", err)
	}
}

func TestStaleImportNoLongerBlocks(t *testing.T) {
	tx := testdb.BeginTx(t, "imports")
	ctx := context.Background()
	userID := addUser(t, tx, "alice")

	stale, err := CreateImport(ctx, tx, userID, "a.json")
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx,
		`UPDATE imports SET status = 'running', updated_at = $1 WHERE id = $2`,
		time.Now().UTC().Add(-time.Hour), stale.ID,
	)
	if err != nil {
		t.Fatal(err)
	}

	fresh, err := CreateImport(ctx, tx, userID, "b.json")
	if err != nil {
		t.Fatalf("CreateImport after stale: %v", err)
	}
	reloaded, err := GetImport(ctx, tx, userID, stale.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Status != "failed" {
		t.Errorf("stale.Status = %q, want failed", reloaded.Status)
	}
	if fresh.Status != "pending" {
		t.Errorf("fresh.Status = %q, want pending", fresh.Status)
	}
}

func TestListAndGetImportsExpireStaleAndOrderNewestFirst(t *testing.T) {
	tx := testdb.BeginTx(t, "imports")
	ctx := context.Background()
	userID := addUser(t, tx, "alice")

	empty, err := ListImports(ctx, tx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("empty list = %#v, want non-nil empty slice", empty)
	}

	first, err := CreateImport(ctx, tx, userID, "a.json")
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx,
		`UPDATE imports SET status = 'running', updated_at = $1 WHERE id = $2`,
		time.Now().UTC().Add(-15*time.Minute), first.ID,
	)
	if err != nil {
		t.Fatal(err)
	}

	listed, err := ListImports(ctx, tx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].Status != "failed" || listed[0].Error == nil || *listed[0].Error != "The import was interrupted" {
		t.Fatalf("listed = %+v", listed)
	}

	second, err := CreateImport(ctx, tx, userID, "b.json")
	if err != nil {
		t.Fatal(err)
	}
	listed, err = ListImports(ctx, tx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].ID != second.ID || listed[1].ID != first.ID {
		t.Fatalf("order = [%d, %d], want [%d, %d]", listed[0].ID, listed[1].ID, second.ID, first.ID)
	}
}

func TestUndoRemovesExactlyTheListensAnImportAdded(t *testing.T) {
	pool, _ := testdb.OpenPool(t, "imports")
	userID := addPoolUser(t, pool, "alice")
	ctx := context.Background()

	insertLastFMListen(t, pool, userID, "The National", "Fake Empire", strPtr("Boxer"),
		time.Date(2021, 4, 15, 18, 1, 10, 0, time.UTC))
	first := runTestImport(t, pool, userID, copyFile(t, spotifyFixture), "history.json")
	second := runTestImport(t, pool, userID, makeListenBrainzZip(t), "lb.zip")

	undone, err := UndoImport(ctx, pool, userID, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if undone == nil || undone.Status != "undone" {
		t.Fatalf("undone = %+v", undone)
	}
	listens := listListens(t, pool, userID)
	sources := map[string]bool{}
	for _, l := range listens {
		sources[l.source] = true
	}
	if !sources["lastfm"] || !sources["listenbrainz"] || len(sources) != 2 {
		t.Fatalf("sources = %v, want {lastfm, listenbrainz}", sources)
	}
	if len(listens) != 1+second.Added {
		t.Fatalf("len(listens) = %d, want %d", len(listens), 1+second.Added)
	}
}

func TestRunningImportCannotBeUndone(t *testing.T) {
	tx := testdb.BeginTx(t, "imports")
	ctx := context.Background()
	userID := addUser(t, tx, "alice")

	running, err := CreateImport(ctx, tx, userID, "a.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UndoImport(ctx, tx, userID, running.ID); !errors.Is(err, ErrImportBusy) {
		t.Fatalf("got %v, want ErrImportBusy", err)
	}
}

func TestUndoOfAnotherUsersImportFindsNothing(t *testing.T) {
	pool, _ := testdb.OpenPool(t, "imports")
	alice := addPoolUser(t, pool, "alice")
	bob := addPoolUser(t, pool, "bob")

	imp := runTestImport(t, pool, alice, copyFile(t, spotifyFixture), "history.json")

	undone, err := UndoImport(context.Background(), pool, bob, imp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if undone != nil {
		t.Fatalf("expected nil, got %+v", undone)
	}
	if len(listListens(t, pool, alice)) != 4 {
		t.Fatalf("alice listens = %d, want 4", len(listListens(t, pool, alice)))
	}
}

func TestSerializeFormatsTimezoneAndNulls(t *testing.T) {
	ts := time.Date(2021, 4, 15, 18, 0, 0, 0, time.UTC)
	imp := Import{
		ID:            7,
		Filename:      "a.json",
		Status:        "done",
		FirstPlayedAt: &ts,
		CreatedAt:     ts,
	}
	s := Serialize(imp, "UTC")
	if s.FirstPlayedAt == nil || *s.FirstPlayedAt != "2021-04-15T18:00:00+00:00" {
		t.Fatalf("FirstPlayedAt = %v", s.FirstPlayedAt)
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"source":null`) || !strings.Contains(string(raw), `"error":null`) {
		t.Fatalf("expected explicit nulls in JSON: %s", string(raw))
	}
}
