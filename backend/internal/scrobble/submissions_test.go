package scrobble

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

const testT0 = int64(1796800000)

func makeJSONListen(overrides map[string]any) map[string]any {
	track := map[string]any{
		"artist_name": "Nova Rail",
		"track_name":  "Glass Hour",
	}
	var ts any = testT0
	hasTS := true
	for k, v := range overrides {
		switch k {
		case "listened_at":
			if v == nil {
				hasTS = false
			} else {
				ts = v
			}
		case "additional_info":
			if v != nil {
				track["additional_info"] = v
			}
		default:
			track[k] = v
		}
	}
	item := map[string]any{"track_metadata": track}
	if hasTS {
		item["listened_at"] = ts
	}
	return item
}

func makeBody(t *testing.T, listenType string, items ...any) []byte {
	t.Helper()
	if len(items) == 0 {
		items = []any{makeJSONListen(nil)}
	}
	raw, err := json.Marshal(map[string]any{
		"listen_type": listenType,
		"payload":     items,
	})
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	return raw
}

func TestRejectedPayloads(t *testing.T) {
	tooMany := make([]any, 1001)
	for i := range tooMany {
		tooMany[i] = makeJSONListen(nil)
	}

	cases := []struct {
		name    string
		body    []byte
		message string
	}{
		{"array doc", []byte(`[]`), "Invalid JSON document submitted."},
		{"invalid json", []byte(`{bad`), "Invalid JSON document submitted."},
		{"trailing json", []byte(`{"listen_type":"single","payload":[]} {}`), "Invalid JSON document submitted."},
		{"bogus listen_type", makeBody(t, "bogus"), "listen_type must be one of single, playing_now, import."},
		{"empty payload", []byte(`{"listen_type":"single","payload":[]}`), "payload must be a non-empty list."},
		{"missing payload", []byte(`{"listen_type":"single"}`), "payload must be a non-empty list."},
		{"single with two listens", makeBody(t, "single", makeJSONListen(nil), makeJSONListen(nil)), "single and playing_now take exactly one listen."},
		{"import over 1000", makeBody(t, "import", tooMany...), "import takes at most 1000 listens."},
		{"blank artist", makeBody(t, "single", makeJSONListen(map[string]any{"artist_name": ""})), "track_metadata.artist_name and track_metadata.track_name are required."},
		{"missing track_metadata", makeBody(t, "single", map[string]any{"listened_at": testT0}), "track_metadata.artist_name and track_metadata.track_name are required."},
		{"missing listened_at", makeBody(t, "single", makeJSONListen(map[string]any{"listened_at": nil})), "listened_at is required for single and import."},
		{"string listened_at", makeBody(t, "import", makeJSONListen(map[string]any{"listened_at": "yesterday"})), "listened_at must be an integer timestamp."},
		{"bool listened_at", makeBody(t, "single", makeJSONListen(map[string]any{"listened_at": true})), "listened_at must be an integer timestamp."},
		{"float listened_at", makeBody(t, "single", makeJSONListen(map[string]any{"listened_at": 1796800000.5})), "listened_at must be an integer timestamp."},
		{"playing_now with listened_at", makeBody(t, "playing_now", makeJSONListen(nil)), "playing_now must not carry listened_at."},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseSubmission(tc.body)
			var se *SubmissionError
			if !errors.As(err, &se) {
				t.Fatalf("expected SubmissionError, got %T (%v)", err, err)
			}
			if se.Error() != tc.message {
				t.Fatalf("error = %q, want %q", se.Error(), tc.message)
			}
		})
	}
}

func TestTimestampsOutsideListenBrainzRangeAreRejected(t *testing.T) {
	stamps := []string{
		"100000000000000000000",
		"1000000000000",
		"1000",
		"1033410599",
	}
	for _, stamp := range stamps {
		t.Run(stamp, func(t *testing.T) {
			raw := fmt.Appendf(nil,
				`{"listen_type":"single","payload":[{"listened_at":%s,"track_metadata":{"artist_name":"Nova Rail","track_name":"Glass Hour"}}]}`,
				stamp,
			)
			_, err := ParseSubmission(raw)
			var se *SubmissionError
			if !errors.As(err, &se) {
				t.Fatalf("expected SubmissionError, got %T (%v)", err, err)
			}
			want := "listened_at must lie between 2002-10-01 and now."
			if se.Error() != want {
				t.Fatalf("error = %q, want %q", se.Error(), want)
			}
		})
	}
}

func TestSingleListenIsParsed(t *testing.T) {
	sub, err := ParseSubmission(makeBody(t, "single", makeJSONListen(map[string]any{"release_name": " Glass Hour "})))
	if err != nil {
		t.Fatalf("ParseSubmission: %v", err)
	}
	if sub.ListenType != ListenTypeSingle {
		t.Fatalf("listen_type = %q, want single", sub.ListenType)
	}
	ts := time.Unix(testT0, 0).UTC()
	want := []SubmittedListen{{
		Artist:     "Nova Rail",
		Track:      "Glass Hour",
		Album:      strPtr("Glass Hour"),
		ListenedAt: &ts,
	}}
	if !reflect.DeepEqual(sub.Listens, want) {
		t.Fatalf("listens = %+v, want %+v", sub.Listens, want)
	}
}

func TestPlayingNowWithoutOrWithNullListenedAt(t *testing.T) {
	sub, err := ParseSubmission(makeBody(t, "playing_now", makeJSONListen(map[string]any{"listened_at": nil})))
	if err != nil {
		t.Fatalf("ParseSubmission without listened_at: %v", err)
	}
	if sub.Listens[0].ListenedAt != nil {
		t.Fatalf("ListenedAt = %v, want nil", sub.Listens[0].ListenedAt)
	}

	nulled := makeJSONListen(map[string]any{"listened_at": nil})
	nulled["listened_at"] = nil
	sub, err = ParseSubmission(makeBody(t, "playing_now", nulled))
	if err != nil {
		t.Fatalf("ParseSubmission with null listened_at: %v", err)
	}
	if sub.ListenType != ListenTypePlayingNow {
		t.Fatalf("ListenType = %q, want playing_now", sub.ListenType)
	}
}

func TestDurationMSWinsOverDuration(t *testing.T) {
	sub, err := ParseSubmission(makeBody(t, "single", makeJSONListen(map[string]any{
		"additional_info": map[string]any{"duration_ms": 201480, "duration": 5},
	})))
	if err != nil {
		t.Fatalf("ParseSubmission duration_ms: %v", err)
	}
	if sub.Listens[0].DurationSec == nil || *sub.Listens[0].DurationSec != 201 {
		t.Fatalf("DurationSec = %v, want 201", sub.Listens[0].DurationSec)
	}

	sub, err = ParseSubmission(makeBody(t, "single", makeJSONListen(map[string]any{
		"additional_info": map[string]any{"duration": 187},
	})))
	if err != nil {
		t.Fatalf("ParseSubmission duration: %v", err)
	}
	if sub.Listens[0].DurationSec == nil || *sub.Listens[0].DurationSec != 187 {
		t.Fatalf("DurationSec = %v, want 187", sub.Listens[0].DurationSec)
	}
}

func TestOutOfRangeOrOddLengthIsDropped(t *testing.T) {
	cases := []map[string]any{
		{"duration": 0},
		{"duration_ms": 999},
		{"duration_ms": 999, "duration": 180},
		{"duration": 10801},
		{"duration": "long"},
		{"duration": true},
	}
	for i, info := range cases {
		sub, err := ParseSubmission(makeBody(t, "single", makeJSONListen(map[string]any{"additional_info": info})))
		if err != nil {
			t.Fatalf("case %d: ParseSubmission: %v", i, err)
		}
		if sub.Listens[0].DurationSec != nil {
			t.Fatalf("case %d (%v): DurationSec = %d, want nil", i, info, *sub.Listens[0].DurationSec)
		}
	}
}

func TestMBIDsAreMapped(t *testing.T) {
	info := map[string]any{
		"release_mbid":   "rel",
		"track_mbid":     "trk",
		"recording_mbid": "rec",
		"artist_mbids":   []any{"a1", "a2"},
	}
	sub, err := ParseSubmission(makeBody(t, "single", makeJSONListen(map[string]any{"additional_info": info})))
	if err != nil {
		t.Fatalf("ParseSubmission: %v", err)
	}
	l := sub.Listens[0]
	if l.AlbumMBID == nil || *l.AlbumMBID != "rel" ||
		l.TrackMBID == nil || *l.TrackMBID != "trk" ||
		l.ArtistMBID == nil || *l.ArtistMBID != "a1" {
		t.Fatalf("mbids = (%v, %v, %v), want (rel, trk, a1)", l.AlbumMBID, l.TrackMBID, l.ArtistMBID)
	}

	empty, err := ParseSubmission(makeBody(t, "single", makeJSONListen(map[string]any{
		"additional_info": map[string]any{"release_mbid": ""},
	})))
	if err != nil {
		t.Fatalf("ParseSubmission empty mbid: %v", err)
	}
	if empty.Listens[0].AlbumMBID != nil {
		t.Fatalf("AlbumMBID = %v, want nil", *empty.Listens[0].AlbumMBID)
	}
}

func makeSL(opts ...func(*SubmittedListen)) SubmittedListen {
	ts := time.Unix(testT0, 0).UTC()
	l := SubmittedListen{
		Artist:     "Nova Rail",
		Track:      "Glass Hour",
		ListenedAt: &ts,
	}
	for _, fn := range opts {
		fn(&l)
	}
	return l
}

func withArtist(a string) func(*SubmittedListen) {
	return func(l *SubmittedListen) { l.Artist = a }
}

func withTrack(tr string) func(*SubmittedListen) {
	return func(l *SubmittedListen) { l.Track = tr }
}

func withAt(unix int64) func(*SubmittedListen) {
	return func(l *SubmittedListen) {
		ts := time.Unix(unix, 0).UTC()
		l.ListenedAt = &ts
	}
}

func withDuration(sec int) func(*SubmittedListen) {
	return func(l *SubmittedListen) { l.DurationSec = intPtr(sec) }
}

func setupSubmissionTest(t *testing.T, ctx context.Context, q db.Querier) (int, Token, Token) {
	t.Helper()
	userID := addUser(t, ctx, q, "alice")
	pc, _, err := CreateToken(ctx, q, userID, strPtr("PC"))
	if err != nil {
		t.Fatalf("CreateToken PC: %v", err)
	}
	phone, _, err := CreateToken(ctx, q, userID, strPtr("Phone"))
	if err != nil {
		t.Fatalf("CreateToken Phone: %v", err)
	}
	return userID, pc, phone
}

type storedRow struct {
	artist          string
	artistRaw       string
	trackTitle      string
	source          string
	scrobbleTokenID *int
	durationSec     *int
}

func loadStored(t *testing.T, ctx context.Context, q db.Querier) []storedRow {
	t.Helper()
	rows, err := q.Query(ctx, `
		SELECT artist, artist_raw, track_title, source, scrobble_token_id, duration_sec
		FROM listens
		ORDER BY played_at, id`,
	)
	if err != nil {
		t.Fatalf("select listens: %v", err)
	}
	defer rows.Close()

	out := []storedRow{}
	for rows.Next() {
		var r storedRow
		if err := rows.Scan(&r.artist, &r.artistRaw, &r.trackTitle, &r.source, &r.scrobbleTokenID, &r.durationSec); err != nil {
			t.Fatalf("scan listen: %v", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows err: %v", err)
	}
	return out
}

func TestSingleListenIsStoredAsScrobble(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID, pc, _ := setupSubmissionTest(t, ctx, tx)

	n, err := StoreListens(ctx, tx, userID, pc.ID, []SubmittedListen{makeSL(withDuration(201))})
	if err != nil {
		t.Fatalf("StoreListens: %v", err)
	}
	if n != 1 {
		t.Fatalf("inserted = %d, want 1", n)
	}

	got := loadStored(t, ctx, tx)
	want := []storedRow{{
		artist:          "Nova Rail",
		artistRaw:       "Nova Rail",
		trackTitle:      "Glass Hour",
		source:          "scrobble",
		scrobbleTokenID: intPtr(pc.ID),
		durationSec:     intPtr(201),
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("stored = %+v, want %+v", got, want)
	}
}

func TestSubmissionUsesMergeAliases(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID, pc, _ := setupSubmissionTest(t, ctx, tx)

	if _, err := tx.Exec(ctx, `
		INSERT INTO artist_merges (user_id, variant, canonical)
		VALUES ($1, 'Nova Rail, Kite Sun', 'Nova Rail')`, userID,
	); err != nil {
		t.Fatalf("insert artist_merge: %v", err)
	}

	if _, err := StoreListens(ctx, tx, userID, pc.ID, []SubmittedListen{makeSL(withArtist("Nova Rail, Kite Sun"))}); err != nil {
		t.Fatalf("StoreListens: %v", err)
	}

	got := loadStored(t, ctx, tx)
	if len(got) != 1 || got[0].artist != "Nova Rail" || got[0].artistRaw != "Nova Rail, Kite Sun" {
		t.Fatalf("stored = %+v, want artist=Nova Rail artistRaw=Nova Rail, Kite Sun", got)
	}
}

func TestRetryWithSameTimestampIsDropped(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID, pc, _ := setupSubmissionTest(t, ctx, tx)

	if _, err := StoreListens(ctx, tx, userID, pc.ID, []SubmittedListen{makeSL()}); err != nil {
		t.Fatalf("first StoreListens: %v", err)
	}
	n, err := StoreListens(ctx, tx, userID, pc.ID, []SubmittedListen{makeSL()})
	if err != nil {
		t.Fatalf("second StoreListens: %v", err)
	}
	if n != 0 {
		t.Fatalf("inserted = %d, want 0", n)
	}
}

func TestSamePlayFromOtherTokenIsDropped(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID, pc, phone := setupSubmissionTest(t, ctx, tx)

	if _, err := StoreListens(ctx, tx, userID, pc.ID, []SubmittedListen{makeSL()}); err != nil {
		t.Fatalf("first StoreListens: %v", err)
	}
	n, err := StoreListens(ctx, tx, userID, phone.ID, []SubmittedListen{makeSL(withAt(testT0 + 4))})
	if err != nil {
		t.Fatalf("second StoreListens: %v", err)
	}
	if n != 0 {
		t.Fatalf("inserted = %d, want 0", n)
	}
	n, err = StoreListens(ctx, tx, userID, phone.ID, []SubmittedListen{makeSL(withArtist("Nova Rail, Kite Sun"), withAt(testT0+3))})
	if err != nil {
		t.Fatalf("third StoreListens: %v", err)
	}
	if n != 0 {
		t.Fatalf("inserted = %d, want 0", n)
	}
}

func TestRepeatPlayThroughSameTokenIsKept(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID, pc, _ := setupSubmissionTest(t, ctx, tx)

	if _, err := StoreListens(ctx, tx, userID, pc.ID, []SubmittedListen{makeSL()}); err != nil {
		t.Fatalf("first StoreListens: %v", err)
	}
	n, err := StoreListens(ctx, tx, userID, pc.ID, []SubmittedListen{makeSL(withAt(testT0 + 201))})
	if err != nil {
		t.Fatalf("second StoreListens: %v", err)
	}
	if n != 1 {
		t.Fatalf("inserted = %d, want 1", n)
	}
}

func TestImportBatchWithTwoPlaysOfOneTrackKeepsBoth(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID, _, phone := setupSubmissionTest(t, ctx, tx)

	n, err := StoreListens(ctx, tx, userID, phone.ID, []SubmittedListen{makeSL(), makeSL(withAt(testT0 + 200))})
	if err != nil {
		t.Fatalf("StoreListens: %v", err)
	}
	if n != 2 {
		t.Fatalf("inserted = %d, want 2", n)
	}
}

func TestOneExistingListenCoversOnlyOneSubmittedPlay(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID, pc, phone := setupSubmissionTest(t, ctx, tx)

	if _, err := StoreListens(ctx, tx, userID, pc.ID, []SubmittedListen{makeSL()}); err != nil {
		t.Fatalf("first StoreListens: %v", err)
	}
	n, err := StoreListens(ctx, tx, userID, phone.ID, []SubmittedListen{
		makeSL(withAt(testT0 + 2)),
		makeSL(withAt(testT0 + 210)),
	})
	if err != nil {
		t.Fatalf("second StoreListens: %v", err)
	}
	if n != 1 {
		t.Fatalf("inserted = %d, want 1", n)
	}
}

func TestSubmittedLengthFillsUnknownCacheRowButNotKnownOne(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID, pc, _ := setupSubmissionTest(t, ctx, tx)

	if _, err := tx.Exec(ctx, `
		INSERT INTO track_durations (artist, track_title, duration_sec, sources_asked)
		VALUES
			('Nova Rail', 'Glass Hour', NULL, ARRAY['lastfm']),
			('Nova Rail', 'Paper Crown', 180, ARRAY[]::text[])`,
	); err != nil {
		t.Fatalf("insert track_durations: %v", err)
	}

	_, err := StoreListens(ctx, tx, userID, pc.ID, []SubmittedListen{
		makeSL(withDuration(201)),
		makeSL(withTrack("Paper Crown"), withAt(testT0+300), withDuration(175)),
		makeSL(withTrack("New One"), withAt(testT0+600), withDuration(99)),
	})
	if err != nil {
		t.Fatalf("StoreListens: %v", err)
	}

	rows, err := tx.Query(ctx, `SELECT track_title, duration_sec FROM track_durations`)
	if err != nil {
		t.Fatalf("select track_durations: %v", err)
	}
	defer rows.Close()

	got := map[string]int{}
	for rows.Next() {
		var title string
		var dur int
		if err := rows.Scan(&title, &dur); err != nil {
			t.Fatalf("scan track_duration: %v", err)
		}
		got[title] = dur
	}
	want := map[string]int{
		"Glass Hour":  201,
		"Paper Crown": 180,
		"New One":     99,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("track_durations = %v, want %v", got, want)
	}
}

func TestLastUsedAtIsSet(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID, pc, _ := setupSubmissionTest(t, ctx, tx)

	before := time.Now().UTC().Add(-5 * time.Second)
	if _, err := StoreListens(ctx, tx, userID, pc.ID, []SubmittedListen{makeSL()}); err != nil {
		t.Fatalf("StoreListens: %v", err)
	}

	var used *time.Time
	if err := tx.QueryRow(ctx, `SELECT last_used_at FROM scrobble_tokens WHERE id = $1`, pc.ID).Scan(&used); err != nil {
		t.Fatalf("select last_used_at: %v", err)
	}
	if used == nil || used.Before(before) {
		t.Fatalf("last_used_at = %v, want >= %v", used, before)
	}
}
