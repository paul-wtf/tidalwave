package stats

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func TestTasteEvolutionAndHabits(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "h1")

	insertArtistTags(t, ctx, tx, "Kavinsky", []string{"synthwave", "electronic"})
	insertArtistTags(t, ctx, tx, "Daft Punk", []string{"french house"})
	insertAlbumYear(t, ctx, tx, "Kavinsky", "OutRun", intPtr(2013))
	insertAlbumYear(t, ctx, tx, "Daft Punk", "Discovery", intPtr(2001))

	t0 := utc(2026, time.January, 10, 10, 0, 0)
	var rows []listenSeed
	for i := 0; i < 4; i++ {
		rows = append(rows, listenSeed{
			artist:      "Kavinsky",
			trackTitle:  "Nightcall",
			album:       strPtr("OutRun"),
			playedAt:    t0.Add(time.Duration(i*4) * time.Minute),
			durationSec: intPtr(240),
		})
	}
	t1 := utc(2026, time.February, 10, 12, 0, 0)
	rows = append(rows,
		listenSeed{
			artist:      "Kavinsky",
			trackTitle:  "Nightcall",
			album:       strPtr("OutRun"),
			playedAt:    t1,
			durationSec: intPtr(240),
		},
		listenSeed{
			artist:      "Daft Punk",
			trackTitle:  "Aerodynamic",
			album:       strPtr("Discovery"),
			playedAt:    t1.Add(5 * time.Minute),
			durationSec: intPtr(210),
		},
	)
	insertListens(t, ctx, tx, userID, rows)

	scope := utcScope(userID)
	evo, err := TasteEvolution(ctx, tx, scope, "month")
	if err != nil {
		t.Fatalf("TasteEvolution: %v", err)
	}
	if !reflect.DeepEqual(evo.Genres.Periods, []string{"2026-01-01", "2026-02-01"}) {
		t.Fatalf("Genres.Periods = %v", evo.Genres.Periods)
	}
	byGenre := map[string][]int{}
	for _, s := range evo.Genres.Series {
		byGenre[s.Name] = s.Values
	}
	if !reflect.DeepEqual(byGenre["synthwave"], []int{4, 1}) || !reflect.DeepEqual(byGenre["french house"], []int{0, 1}) {
		t.Fatalf("byGenre = %+v", byGenre)
	}
	byDecade := map[string][]int{}
	for _, s := range evo.Decades.Series {
		byDecade[s.Name] = s.Values
	}
	if !reflect.DeepEqual(byDecade["2010s"], []int{4, 1}) || !reflect.DeepEqual(byDecade["2000s"], []int{0, 1}) {
		t.Fatalf("byDecade = %+v", byDecade)
	}

	hab, err := ListeningHabits(ctx, tx, scope)
	if err != nil {
		t.Fatalf("ListeningHabits: %v", err)
	}
	if hab.SessionCount != 2 || hab.AvgSessionTracks != 3.0 || hab.AvgSessionMinutes <= 0 {
		t.Fatalf("hab summary = %+v", hab)
	}
	if len(hab.TopOpeners) == 0 || hab.TopOpeners[0] != (SessionOpener{Track: "Nightcall", Artist: "Kavinsky", Count: 2}) {
		t.Fatalf("TopOpeners = %+v", hab.TopOpeners)
	}
	if len(hab.RepeatStreaks) != 1 || hab.RepeatStreaks[0].Track != "Nightcall" || hab.RepeatStreaks[0].Count != 4 {
		t.Fatalf("RepeatStreaks = %+v", hab.RepeatStreaks)
	}
	wantDisc := []MonthlyDiscovery{
		{Month: "2026-01", NewListens: 4, TotalListens: 4, Rate: 1.0},
		{Month: "2026-02", NewListens: 1, TotalListens: 2, Rate: 0.5},
	}
	if !reflect.DeepEqual(hab.MonthlyDiscovery, wantDisc) {
		t.Fatalf("MonthlyDiscovery = %+v, want %+v", hab.MonthlyDiscovery, wantDisc)
	}
}

func TestTasteEvolutionGroupsOtherGenresAndEmptyUser(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	emptyID := addUser(t, ctx, tx, "empty")

	emptyEvo, err := TasteEvolution(ctx, tx, utcScope(emptyID), "year")
	if err != nil {
		t.Fatalf("TasteEvolution empty: %v", err)
	}
	if emptyEvo.Bucket != "year" || emptyEvo.Genres.Periods == nil || emptyEvo.Genres.Series == nil ||
		emptyEvo.Decades.Periods == nil || emptyEvo.Decades.Series == nil {
		t.Fatalf("emptyEvo = %+v", emptyEvo)
	}
	emptyHab, err := ListeningHabits(ctx, tx, utcScope(emptyID))
	if err != nil {
		t.Fatalf("ListeningHabits empty: %v", err)
	}
	if emptyHab.SessionCount != 0 || emptyHab.TopOpeners == nil || emptyHab.RepeatStreaks == nil || emptyHab.MonthlyDiscovery == nil {
		t.Fatalf("emptyHab = %+v", emptyHab)
	}

	userID := addUser(t, ctx, tx, "many")
	genresList := []string{"g1", "g2", "g3", "g4", "g5", "g6", "g7"}
	var rows []listenSeed
	for i, g := range genresList {
		artist := "Artist" + g
		insertArtistTags(t, ctx, tx, artist, []string{g})
		for j := 0; j < 8-i; j++ {
			rows = append(rows, listenSeed{
				artist:     artist,
				trackTitle: "t" + itoa(j),
				playedAt:   utc(2025, time.March, 1, i, j, 0),
			})
		}
	}
	insertListens(t, ctx, tx, userID, rows)

	evo, err := TasteEvolution(ctx, tx, utcScope(userID), "month")
	if err != nil {
		t.Fatalf("TasteEvolution many: %v", err)
	}
	if len(evo.Genres.Series) != 7 || evo.Genres.Series[6].Name != "other" || !reflect.DeepEqual(evo.Genres.Series[6].Values, []int{2}) {
		t.Fatalf("Genres.Series = %+v", evo.Genres.Series)
	}
}
