package stats

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func TestSourceSummaryCountsImportedBeforeFirstLive(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "Parquet Courts", trackTitle: "Wide Awake", source: "lastfm", playedAt: utc(2021, time.April, 16, 8, 0, 0)},
		{artist: "A", trackTitle: "t1", source: "spotify", playedAt: utc(2021, time.April, 10, 8, 0, 0)},
		{artist: "A", trackTitle: "t2", source: "spotify", playedAt: utc(2021, time.April, 11, 8, 0, 0)},
		{artist: "A", trackTitle: "t3", source: "spotify", playedAt: utc(2021, time.April, 12, 8, 0, 0)},
		{artist: "A", trackTitle: "t4", source: "spotify", playedAt: utc(2021, time.April, 20, 8, 0, 0)},
	})

	got, err := GetSourceSummary(ctx, tx, utcScope(userID))
	if err != nil {
		t.Fatalf("GetSourceSummary: %v", err)
	}
	want := SourceSummary{
		Imported:           4,
		ImportedBeforeLive: 3,
		FirstLive:          strPtr("2021-04-16T08:00:00+00:00"),
		Sources:            []SourceCount{{Source: "spotify", Listens: 4}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestScrobbleListensAreNotImported(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", source: "scrobble", playedAt: utc(2026, time.December, 2, 0, 0, 0)},
		{artist: "A", trackTitle: "u", source: "spotify", playedAt: utc(2026, time.December, 1, 0, 0, 0)},
	})

	got, err := GetSourceSummary(ctx, tx, utcScope(userID))
	if err != nil {
		t.Fatalf("GetSourceSummary: %v", err)
	}
	want := SourceSummary{
		Imported:           1,
		ImportedBeforeLive: 1,
		FirstLive:          strPtr("2026-12-02T00:00:00+00:00"),
		Sources:            []SourceCount{{Source: "spotify", Listens: 1}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSourceSummaryEmptyWithoutImports(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	got, err := GetSourceSummary(ctx, tx, utcScope(userID))
	if err != nil {
		t.Fatalf("GetSourceSummary: %v", err)
	}
	want := SourceSummary{
		Imported:           0,
		ImportedBeforeLive: 0,
		FirstLive:          nil,
		Sources:            []SourceCount{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	raw, _ := json.Marshal(got)
	if string(raw) != `{"imported":0,"imported_before_live":0,"first_live":null,"sources":[]}` {
		t.Fatalf("json=%s", raw)
	}
}

func TestSourceSummaryImportedWithoutAnyLiveCountsAllAsBeforeLive(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t1", source: "spotify", playedAt: utc(2024, time.January, 1, 0, 0, 0)},
		{artist: "A", trackTitle: "t2", source: "tidal", playedAt: utc(2024, time.January, 2, 0, 0, 0)},
	})

	got, err := GetSourceSummary(ctx, tx, utcScope(userID))
	if err != nil {
		t.Fatalf("GetSourceSummary: %v", err)
	}
	want := SourceSummary{
		Imported:           2,
		ImportedBeforeLive: 2,
		FirstLive:          nil,
		Sources: []SourceCount{
			{Source: "spotify", Listens: 1},
			{Source: "tidal", Listens: 1},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
