package stats

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func seedWhens(t *testing.T, ctx context.Context, q db.Querier, userID int, whens []time.Time) {
	t.Helper()
	rows := make([]listenSeed, len(whens))
	for i, w := range whens {
		rows[i] = listenSeed{
			artist:     "A",
			trackTitle: "t" + string(rune('0'+i)),
			playedAt:   w,
		}
		if i >= 10 {
			rows[i].trackTitle = "t" + itoa(i)
		}
	}
	insertListens(t, ctx, q, userID, rows)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func TestNewArtistsFirstListenInsideRange(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "Old", trackTitle: "o", playedAt: utc(2024, time.January, 1, 0, 0, 0)},
		{artist: "Old", trackTitle: "o", playedAt: utc(2024, time.June, 10, 0, 0, 0)},
		{artist: "New", trackTitle: "n", playedAt: utc(2024, time.June, 5, 0, 0, 0)},
		{artist: "New", trackTitle: "n2", playedAt: utc(2024, time.June, 6, 0, 0, 0)},
		{artist: "New", trackTitle: "n", playedAt: utc(2024, time.June, 7, 0, 0, 0)},
	})

	scope := Scope{
		UserID: userID,
		TZ:     "UTC",
		Since:  timePtr(utc(2024, time.June, 1, 0, 0, 0)),
		Until:  timePtr(utc(2024, time.July, 1, 0, 0, 0)),
	}
	d, err := Discoveries(ctx, tx, scope, 20)
	if err != nil {
		t.Fatalf("Discoveries: %v", err)
	}

	wantArtists := []NewArtist{
		{Artist: "New", FirstListen: ISOFormat(utc(2024, time.June, 5, 0, 0, 0)), Listens: 3, ImageURL: nil},
	}
	if !reflect.DeepEqual(d.NewArtists, wantArtists) {
		t.Fatalf("NewArtists = %+v, want %+v", d.NewArtists, wantArtists)
	}
	if d.NewTracksCount != 2 {
		t.Fatalf("NewTracksCount = %d, want 2", d.NewTracksCount)
	}
	wantFirstTrack := NewTrack{
		Track:       "n",
		Artist:      "New",
		FirstListen: ISOFormat(utc(2024, time.June, 5, 0, 0, 0)),
		Listens:     2,
	}
	if len(d.NewTracks) != 2 || d.NewTracks[0] != wantFirstTrack || d.NewTracks[1].Track != "n2" {
		t.Fatalf("NewTracks = %+v", d.NewTracks)
	}
}

func TestDiscoveriesEmptyForAllTime(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", playedAt: utc(2024, time.January, 1, 0, 0, 0)},
	})

	d, err := Discoveries(ctx, tx, utcScope(userID), 20)
	if err != nil {
		t.Fatalf("Discoveries: %v", err)
	}
	want := DiscoveriesResult{
		NewArtists:     []NewArtist{},
		NewTracksCount: 0,
		NewTracks:      []NewTrack{},
		Rediscoveries:  []Rediscovery{},
	}
	if !reflect.DeepEqual(d, want) {
		t.Fatalf("got %+v, want %+v", d, want)
	}
}

func TestRediscoveryRequires180DayGap(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	since := utc(2024, time.July, 1, 0, 0, 0)
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "Gap179", trackTitle: "t", playedAt: since.Add(-179 * 24 * time.Hour)},
		{artist: "Gap179", trackTitle: "t", playedAt: since},
		{artist: "Gap180", trackTitle: "t", playedAt: since.Add(-180 * 24 * time.Hour)},
		{artist: "Gap180", trackTitle: "t", playedAt: since},
		{artist: "Gap180", trackTitle: "t", playedAt: since.Add(24 * time.Hour)},
	})

	scope := Scope{
		UserID: userID,
		TZ:     "UTC",
		Since:  timePtr(since),
		Until:  timePtr(utc(2024, time.August, 1, 0, 0, 0)),
	}
	d, err := Discoveries(ctx, tx, scope, 20)
	if err != nil {
		t.Fatalf("Discoveries: %v", err)
	}
	want := []Rediscovery{
		{
			Artist:         "Gap180",
			PreviousListen: ISOFormat(since.Add(-180 * 24 * time.Hour)),
			GapDays:        180,
			Listens:        2,
		},
	}
	if !reflect.DeepEqual(d.Rediscoveries, want) {
		t.Fatalf("Rediscoveries = %+v, want %+v", d.Rediscoveries, want)
	}
}

func TestShareFloorHidesEarlierListensFromDiscoveries(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "Early", trackTitle: "t", playedAt: utc(2023, time.January, 1, 0, 0, 0)},
		{artist: "Early", trackTitle: "t", playedAt: utc(2024, time.June, 5, 0, 0, 0)},
		{artist: "Early", trackTitle: "u", playedAt: utc(2023, time.January, 1, 0, 0, 0)},
		{artist: "Early", trackTitle: "u", playedAt: utc(2024, time.June, 6, 0, 0, 0)},
	})

	floor := utc(2024, time.June, 1, 0, 0, 0)
	ceiling := utc(2024, time.July, 1, 0, 0, 0)

	own, err := Discoveries(ctx, tx, Scope{UserID: userID, TZ: "UTC", Since: &floor, Until: &ceiling}, 20)
	if err != nil {
		t.Fatalf("Discoveries own: %v", err)
	}
	if len(own.NewArtists) != 0 || own.NewTracksCount != 0 || len(own.Rediscoveries) != 1 || own.Rediscoveries[0].Artist != "Early" {
		t.Fatalf("own = %+v", own)
	}

	shared, err := Discoveries(ctx, tx, Scope{
		UserID: userID, TZ: "UTC", Since: &floor, Until: &ceiling, Floor: &floor, Ceiling: &ceiling, Shared: true,
	}, 20)
	if err != nil {
		t.Fatalf("Discoveries shared: %v", err)
	}
	if len(shared.NewArtists) != 1 || shared.NewArtists[0].Artist != "Early" || shared.NewTracksCount != 2 || len(shared.Rediscoveries) != 0 {
		t.Fatalf("shared = %+v", shared)
	}
}

func TestOnThisDayGroupsPreviousYearsInUserTZ(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", playedAt: utc(2025, time.November, 5, 23, 30, 0)},
		{artist: "A", trackTitle: "t", playedAt: utc(2025, time.November, 6, 12, 0, 0)},
		{artist: "B", trackTitle: "u", playedAt: utc(2025, time.November, 6, 13, 0, 0)},
		{artist: "A", trackTitle: "t", playedAt: utc(2023, time.November, 6, 8, 0, 0)},
		{artist: "A", trackTitle: "t", playedAt: utc(2025, time.November, 5, 12, 0, 0)},
		{artist: "A", trackTitle: "t", playedAt: utc(2026, time.November, 6, 8, 0, 0)},
	})

	now := utc(2026, time.November, 6, 9, 0, 0)
	berlin, err := OnThisDay(ctx, tx, Scope{UserID: userID, TZ: "Europe/Berlin"}, &now)
	if err != nil {
		t.Fatalf("OnThisDay berlin: %v", err)
	}
	if len(berlin) != 2 || berlin[0].Year != 2025 || berlin[1].Year != 2023 {
		t.Fatalf("berlin years = %+v", berlin)
	}
	if berlin[0].Listens != 3 || len(berlin[0].TopTracks) != 2 ||
		berlin[0].TopTracks[0] != (OnThisDayTrack{Track: "t", Artist: "A", Count: 2}) {
		t.Fatalf("berlin[0] = %+v", berlin[0])
	}

	utcRes, err := OnThisDay(ctx, tx, utcScope(userID), &now)
	if err != nil {
		t.Fatalf("OnThisDay utc: %v", err)
	}
	if len(utcRes) != 2 || utcRes[0].Listens != 2 {
		t.Fatalf("utcRes = %+v", utcRes)
	}
}

func TestOnThisDayRespectsShareRange(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", playedAt: utc(2022, time.November, 6, 0, 0, 0)},
		{artist: "A", trackTitle: "t", playedAt: utc(2024, time.November, 6, 0, 0, 0)},
		{artist: "A", trackTitle: "t", playedAt: utc(2025, time.November, 6, 0, 0, 0)},
	})
	now := utc(2026, time.November, 6, 0, 0, 0)
	scope := Scope{
		UserID:  userID,
		TZ:      "UTC",
		Floor:   timePtr(utc(2024, time.January, 1, 0, 0, 0)),
		Ceiling: timePtr(utc(2025, time.January, 1, 0, 0, 0)),
		Shared:  true,
	}
	res, err := OnThisDay(ctx, tx, scope, &now)
	if err != nil {
		t.Fatalf("OnThisDay: %v", err)
	}
	if len(res) != 1 || res[0].Year != 2024 {
		t.Fatalf("res = %+v", res)
	}
}

func TestInsightsEmptyUserReturnsEmpty(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	scope := Scope{
		UserID: userID,
		TZ:     "UTC",
		Since:  timePtr(utc(2024, time.January, 1, 0, 0, 0)),
		Until:  timePtr(utc(2024, time.February, 1, 0, 0, 0)),
	}
	d, err := Discoveries(ctx, tx, scope, 20)
	if err != nil {
		t.Fatalf("Discoveries: %v", err)
	}
	wantD := DiscoveriesResult{
		NewArtists:    []NewArtist{},
		NewTracks:     []NewTrack{},
		Rediscoveries: []Rediscovery{},
	}
	if !reflect.DeepEqual(d, wantD) {
		t.Fatalf("d = %+v, want %+v", d, wantD)
	}
	now := utc(2026, time.November, 6, 0, 0, 0)
	otd, err := OnThisDay(ctx, tx, scope, &now)
	if err != nil {
		t.Fatalf("OnThisDay: %v", err)
	}
	if len(otd) != 0 || otd == nil {
		t.Fatalf("otd = %+v", otd)
	}
}

func TestLongestStreak(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	seedWhens(t, ctx, tx, userID, []time.Time{
		utc(2024, time.June, 1, 12, 0, 0),
		utc(2024, time.June, 1, 13, 0, 0),
		utc(2024, time.June, 2, 12, 0, 0),
		utc(2024, time.June, 4, 12, 0, 0),
		utc(2024, time.June, 5, 12, 0, 0),
		utc(2024, time.June, 6, 12, 0, 0),
		utc(2024, time.June, 8, 12, 0, 0),
	})
	now := utc(2025, time.January, 1, 0, 0, 0)
	r, err := Records(ctx, tx, utcScope(userID), &now)
	if err != nil {
		t.Fatalf("Records: %v", err)
	}
	want := &LongestStreak{Days: 3, Start: "2024-06-04", End: "2024-06-06"}
	if !reflect.DeepEqual(r.LongestStreak, want) {
		t.Fatalf("LongestStreak = %+v, want %+v", r.LongestStreak, want)
	}
}

func TestCurrentStreakMayEndYesterday(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	seedWhens(t, ctx, tx, userID, []time.Time{
		utc(2024, time.June, 3, 12, 0, 0),
		utc(2024, time.June, 4, 12, 0, 0),
		utc(2024, time.June, 5, 12, 0, 0),
	})
	now1 := utc(2024, time.June, 6, 9, 0, 0)
	r1, err := Records(ctx, tx, utcScope(userID), &now1)
	if err != nil {
		t.Fatalf("Records 1: %v", err)
	}
	want := &CurrentStreak{Days: 3, Start: "2024-06-03"}
	if !reflect.DeepEqual(r1.CurrentStreak, want) {
		t.Fatalf("CurrentStreak = %+v, want %+v", r1.CurrentStreak, want)
	}

	now2 := utc(2024, time.June, 7, 9, 0, 0)
	r2, err := Records(ctx, tx, utcScope(userID), &now2)
	if err != nil {
		t.Fatalf("Records 2: %v", err)
	}
	if r2.CurrentStreak != nil {
		t.Fatalf("CurrentStreak = %+v, want nil", r2.CurrentStreak)
	}
}

func TestCurrentStreakUsesUserTZ(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	seedWhens(t, ctx, tx, userID, []time.Time{
		utc(2024, time.June, 4, 12, 0, 0),
		utc(2024, time.June, 5, 12, 0, 0),
	})
	now := utc(2024, time.June, 6, 22, 30, 0)
	u, err := Records(ctx, tx, utcScope(userID), &now)
	if err != nil {
		t.Fatalf("Records utc: %v", err)
	}
	b, err := Records(ctx, tx, Scope{UserID: userID, TZ: "Europe/Berlin"}, &now)
	if err != nil {
		t.Fatalf("Records berlin: %v", err)
	}
	want := &CurrentStreak{Days: 2, Start: "2024-06-04"}
	if !reflect.DeepEqual(u.CurrentStreak, want) {
		t.Fatalf("utc CurrentStreak = %+v, want %+v", u.CurrentStreak, want)
	}
	if b.CurrentStreak != nil {
		t.Fatalf("berlin CurrentStreak = %+v, want nil", b.CurrentStreak)
	}
}

func TestCurrentStreakAbsentWhenRangeExcludesToday(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	seedWhens(t, ctx, tx, userID, []time.Time{
		utc(2024, time.June, 4, 12, 0, 0),
		utc(2024, time.June, 5, 12, 0, 0),
	})
	now := utc(2024, time.June, 6, 9, 0, 0)

	r1, err := Records(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2024, time.June, 1, 0, 0, 0)),
		Until: timePtr(utc(2024, time.June, 6, 0, 0, 0)),
	}, &now)
	if err != nil {
		t.Fatalf("Records 1: %v", err)
	}
	if r1.CurrentStreak != nil {
		t.Fatalf("r1.CurrentStreak = %+v, want nil", r1.CurrentStreak)
	}

	r2, err := Records(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2024, time.June, 1, 0, 0, 0)),
		Until: timePtr(utc(2024, time.June, 7, 0, 0, 0)),
	}, &now)
	if err != nil {
		t.Fatalf("Records 2: %v", err)
	}
	if r2.CurrentStreak == nil {
		t.Fatalf("r2.CurrentStreak = nil, want non-nil")
	}

	r3, err := Records(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2024, time.June, 7, 0, 0, 0)),
	}, &now)
	if err != nil {
		t.Fatalf("Records 3: %v", err)
	}
	if r3.CurrentStreak != nil {
		t.Fatalf("r3.CurrentStreak = %+v, want nil", r3.CurrentStreak)
	}
}

func TestCurrentStreakIsNotCutAtRangeStart(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	whens := make([]time.Time, 10)
	for d := 1; d <= 10; d++ {
		whens[d-1] = utc(2024, time.June, d, 12, 0, 0)
	}
	seedWhens(t, ctx, tx, userID, whens)
	now := utc(2024, time.June, 10, 15, 0, 0)
	r, err := Records(ctx, tx, Scope{
		UserID: userID, TZ: "UTC", Since: timePtr(utc(2024, time.June, 9, 0, 0, 0)),
	}, &now)
	if err != nil {
		t.Fatalf("Records: %v", err)
	}
	want := &CurrentStreak{Days: 10, Start: "2024-06-01"}
	if !reflect.DeepEqual(r.CurrentStreak, want) {
		t.Fatalf("CurrentStreak = %+v, want %+v", r.CurrentStreak, want)
	}
}

func TestCurrentStreakInShareStopsAtShareFloor(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	whens := make([]time.Time, 10)
	for d := 1; d <= 10; d++ {
		whens[d-1] = utc(2024, time.June, d, 12, 0, 0)
	}
	seedWhens(t, ctx, tx, userID, whens)
	now := utc(2024, time.June, 10, 15, 0, 0)
	floor := utc(2024, time.June, 8, 0, 0, 0)
	r, err := Records(ctx, tx, Scope{
		UserID: userID, TZ: "UTC", Since: &floor, Floor: &floor, Shared: true,
	}, &now)
	if err != nil {
		t.Fatalf("Records: %v", err)
	}
	want := &CurrentStreak{Days: 3, Start: "2024-06-08"}
	if !reflect.DeepEqual(r.CurrentStreak, want) {
		t.Fatalf("CurrentStreak = %+v, want %+v", r.CurrentStreak, want)
	}
}

func TestBusiestDayInUserTZ(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	seedWhens(t, ctx, tx, userID, []time.Time{
		utc(2024, time.June, 1, 12, 0, 0),
		utc(2024, time.June, 2, 21, 30, 0),
		utc(2024, time.June, 2, 22, 30, 0),
		utc(2024, time.June, 2, 23, 30, 0),
	})
	now := utc(2025, time.January, 1, 0, 0, 0)
	u, err := Records(ctx, tx, utcScope(userID), &now)
	if err != nil {
		t.Fatalf("Records utc: %v", err)
	}
	if !reflect.DeepEqual(u.BusiestDay, &BusiestDay{Date: "2024-06-02", Listens: 3}) {
		t.Fatalf("utc BusiestDay = %+v", u.BusiestDay)
	}
	b, err := Records(ctx, tx, Scope{UserID: userID, TZ: "Europe/Berlin"}, &now)
	if err != nil {
		t.Fatalf("Records berlin: %v", err)
	}
	if !reflect.DeepEqual(b.BusiestDay, &BusiestDay{Date: "2024-06-03", Listens: 2}) {
		t.Fatalf("berlin BusiestDay = %+v", b.BusiestDay)
	}
}

func TestLongestSessionBreaksAfter30Minutes(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	firstStart := utc(2024, time.June, 1, 10, 0, 0)
	var whens []time.Time
	for i := 0; i < 4; i++ {
		whens = append(whens, firstStart.Add(time.Duration(30*i)*time.Minute))
	}
	secondStart := utc(2024, time.June, 1, 20, 0, 0)
	for i := 0; i < 5; i++ {
		whens = append(whens, secondStart.Add(time.Duration(31*i)*time.Minute))
	}
	seedWhens(t, ctx, tx, userID, whens)
	if _, err := tx.Exec(ctx, `UPDATE listens SET duration_sec = 100 WHERE user_id = $1 AND track_title = 't0'`, userID); err != nil {
		t.Fatalf("update t0: %v", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE listens SET duration_sec = 50 WHERE user_id = $1 AND track_title = 't2'`, userID); err != nil {
		t.Fatalf("update t2: %v", err)
	}

	now := utc(2025, time.January, 1, 0, 0, 0)
	r, err := Records(ctx, tx, utcScope(userID), &now)
	if err != nil {
		t.Fatalf("Records 1: %v", err)
	}
	want := &LongestSession{Start: ISOFormat(firstStart), Listens: 4, Seconds: 150}
	if !reflect.DeepEqual(r.LongestSession, want) {
		t.Fatalf("LongestSession = %+v, want %+v", r.LongestSession, want)
	}

	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t_extra", playedAt: whens[3].Add(30 * time.Minute)},
	})
	r2, err := Records(ctx, tx, utcScope(userID), &now)
	if err != nil {
		t.Fatalf("Records 2: %v", err)
	}
	if r2.LongestSession == nil || r2.LongestSession.Listens != 5 {
		t.Fatalf("LongestSession = %+v, want 5 listens", r2.LongestSession)
	}
}

func TestStreakAcrossMonthBoundaryAndDSTInBerlin(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	seedWhens(t, ctx, tx, userID, []time.Time{
		utc(2024, time.March, 30, 12, 0, 0),
		utc(2024, time.March, 31, 12, 0, 0),
		utc(2024, time.April, 1, 12, 0, 0),
	})
	now := utc(2025, time.January, 1, 0, 0, 0)
	r, err := Records(ctx, tx, Scope{UserID: userID, TZ: "Europe/Berlin"}, &now)
	if err != nil {
		t.Fatalf("Records: %v", err)
	}
	want := &LongestStreak{Days: 3, Start: "2024-03-30", End: "2024-04-01"}
	if !reflect.DeepEqual(r.LongestStreak, want) {
		t.Fatalf("LongestStreak = %+v, want %+v", r.LongestStreak, want)
	}
}

func TestHeatmap366DayBoundary(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	now := utc(2025, time.June, 1, 0, 0, 0)

	h1, err := Heatmap(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2024, time.January, 1, 0, 0, 0)),
		Until: timePtr(utc(2025, time.January, 1, 0, 0, 0)),
	}, &now)
	if err != nil {
		t.Fatalf("Heatmap 1: %v", err)
	}
	if h1.Start != "2024-01-01" || h1.End != "2024-12-31" {
		t.Fatalf("h1 = (%s, %s), want (2024-01-01, 2024-12-31)", h1.Start, h1.End)
	}

	h2, err := Heatmap(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2024, time.January, 1, 0, 0, 0)),
		Until: timePtr(utc(2025, time.January, 2, 0, 0, 0)),
	}, &now)
	if err != nil {
		t.Fatalf("Heatmap 2: %v", err)
	}
	if h2.Start != "2024-01-03" || h2.End != "2025-01-01" {
		t.Fatalf("h2 = (%s, %s), want (2024-01-03, 2025-01-01)", h2.Start, h2.End)
	}
}

func TestHeatmapFutureSinceIsEmptyWindow(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	now := utc(2025, time.June, 1, 0, 0, 0)

	h, err := Heatmap(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2025, time.June, 10, 0, 0, 0)),
	}, &now)
	if err != nil {
		t.Fatalf("Heatmap: %v", err)
	}
	if h.Start != "2025-06-01" || h.End != "2025-06-01" || len(h.Days) != 0 {
		t.Fatalf("h = %+v", h)
	}
}

func TestHeatmapWindowCapsAt365Days(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	seedWhens(t, ctx, tx, userID, []time.Time{
		utc(2023, time.January, 1, 12, 0, 0),
		utc(2024, time.January, 1, 12, 0, 0),
		utc(2024, time.January, 1, 13, 0, 0),
	})
	now := utc(2024, time.June, 1, 9, 0, 0)

	h1, err := Heatmap(ctx, tx, utcScope(userID), &now)
	if err != nil {
		t.Fatalf("Heatmap 1: %v", err)
	}
	if h1.Start != "2023-06-03" || h1.End != "2024-06-01" ||
		!reflect.DeepEqual(h1.Days, []HeatmapDay{{Date: "2024-01-01", Listens: 2}}) {
		t.Fatalf("h1 = %+v", h1)
	}

	h2, err := Heatmap(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2024, time.January, 1, 0, 0, 0)),
		Until: timePtr(utc(2024, time.February, 1, 0, 0, 0)),
	}, &now)
	if err != nil {
		t.Fatalf("Heatmap 2: %v", err)
	}
	if h2.Start != "2024-01-01" || h2.End != "2024-01-31" {
		t.Fatalf("h2 = (%s, %s)", h2.Start, h2.End)
	}

	h3, err := Heatmap(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2022, time.January, 1, 0, 0, 0)),
		Until: timePtr(utc(2024, time.February, 1, 0, 0, 0)),
	}, &now)
	if err != nil {
		t.Fatalf("Heatmap 3: %v", err)
	}
	if h3.Start != "2023-02-01" || h3.End != "2024-01-31" {
		t.Fatalf("h3 = (%s, %s)", h3.Start, h3.End)
	}
}

func TestRecordsEmptyUser(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	now := utc(2024, time.June, 1, 0, 0, 0)

	r, err := Records(ctx, tx, utcScope(userID), &now)
	if err != nil {
		t.Fatalf("Records: %v", err)
	}
	if r != (RecordsResult{}) {
		t.Fatalf("r = %+v, want all nil", r)
	}
	h, err := Heatmap(ctx, tx, utcScope(userID), &now)
	if err != nil {
		t.Fatalf("Heatmap: %v", err)
	}
	if len(h.Days) != 0 || h.Days == nil {
		t.Fatalf("h.Days = %+v", h.Days)
	}
}

func TestDiscoveryAndSessionInstantsCarryOwnerOffset(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	seedWhens(t, ctx, tx, userID, []time.Time{
		utc(2024, time.January, 10, 23, 30, 0),
		utc(2024, time.July, 10, 23, 30, 0),
	})
	scope := Scope{
		UserID: userID, TZ: "Europe/Berlin",
		Since: timePtr(utc(2024, time.January, 1, 0, 0, 0)),
		Until: timePtr(utc(2025, time.January, 1, 0, 0, 0)),
	}
	d, err := Discoveries(ctx, tx, scope, 20)
	if err != nil {
		t.Fatalf("Discoveries: %v", err)
	}
	if d.NewArtists[0].FirstListen != "2024-01-11T00:30:00+01:00" {
		t.Fatalf("NewArtists[0].FirstListen = %q", d.NewArtists[0].FirstListen)
	}
	if !strings.HasSuffix(d.NewTracks[0].FirstListen, "+01:00") {
		t.Fatalf("NewTracks[0].FirstListen = %q", d.NewTracks[0].FirstListen)
	}
	now := utc(2025, time.January, 1, 0, 0, 0)
	r, err := Records(ctx, tx, scope, &now)
	if err != nil {
		t.Fatalf("Records: %v", err)
	}
	if r.LongestSession.Start != "2024-01-11T00:30:00+01:00" {
		t.Fatalf("LongestSession.Start = %q", r.LongestSession.Start)
	}
}

func TestRediscoveryPreviousListenCarriesOwnerOffset(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	since := utc(2024, time.July, 1, 0, 0, 0)
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "Gap", trackTitle: "t", playedAt: utc(2023, time.December, 1, 23, 30, 0)},
		{artist: "Gap", trackTitle: "t", playedAt: since},
	})
	d, err := Discoveries(ctx, tx, Scope{
		UserID: userID, TZ: "Europe/Berlin",
		Since: &since, Until: timePtr(utc(2024, time.August, 1, 0, 0, 0)),
	}, 20)
	if err != nil {
		t.Fatalf("Discoveries: %v", err)
	}
	if d.Rediscoveries[0].PreviousListen != "2023-12-02T00:30:00+01:00" {
		t.Fatalf("PreviousListen = %q", d.Rediscoveries[0].PreviousListen)
	}
}

func TestMilestonesNameTheListenThatReachedEachCount(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	rows := make([]listenSeed, 6)
	for i := 0; i < 6; i++ {
		var alb *string
		if i == 1 {
			alb = strPtr("Rec")
		}
		rows[i] = listenSeed{
			artist:     "A",
			trackTitle: "t" + itoa(i),
			album:      alb,
			playedAt:   utc(2024, time.January, 1+i, 0, 0, 0),
		}
	}
	insertListens(t, ctx, tx, userID, rows)

	m, err := Milestones(ctx, tx, utcScope(userID), []int{2, 5, 10})
	if err != nil {
		t.Fatalf("Milestones: %v", err)
	}
	want := MilestonesResult{
		Total: 6,
		Reached: []MilestoneReached{
			{Count: 2, PlayedAt: ISOFormat(utc(2024, time.January, 2, 0, 0, 0)), Track: "t1", Artist: "A", Album: strPtr("Rec")},
			{Count: 5, PlayedAt: ISOFormat(utc(2024, time.January, 5, 0, 0, 0)), Track: "t4", Artist: "A", Album: nil},
		},
		Next: &MilestoneNext{Count: 10, Remaining: 4},
	}
	if !reflect.DeepEqual(m, want) {
		t.Fatalf("got %+v, want %+v", m, want)
	}
}

func TestMilestonesIgnoreSelectedRangeAndUseOwnerOffset(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	seedWhens(t, ctx, tx, userID, []time.Time{
		utc(2024, time.January, 10, 23, 30, 0),
		utc(2024, time.July, 10, 23, 30, 0),
	})
	scope := Scope{
		UserID: userID, TZ: "Europe/Berlin",
		Since: timePtr(utc(2024, time.July, 1, 0, 0, 0)),
		Until: timePtr(utc(2024, time.August, 1, 0, 0, 0)),
	}
	m, err := Milestones(ctx, tx, scope, []int{1, 2})
	if err != nil {
		t.Fatalf("Milestones: %v", err)
	}
	if m.Total != 2 || m.Next != nil {
		t.Fatalf("m = %+v", m)
	}
	if len(m.Reached) != 2 ||
		m.Reached[0].PlayedAt != "2024-01-11T00:30:00+01:00" ||
		m.Reached[1].PlayedAt != "2024-07-11T01:30:00+02:00" {
		t.Fatalf("Reached = %+v", m.Reached)
	}
}

func TestMilestonesInShareCountOnlyInsideShareRange(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	whens := make([]time.Time, 10)
	for d := 1; d <= 10; d++ {
		whens[d-1] = utc(2024, time.June, d, 12, 0, 0)
	}
	seedWhens(t, ctx, tx, userID, whens)
	scope := Scope{
		UserID:  userID,
		TZ:      "UTC",
		Floor:   timePtr(utc(2024, time.June, 4, 0, 0, 0)),
		Ceiling: timePtr(utc(2024, time.June, 8, 0, 0, 0)),
		Shared:  true,
	}
	m, err := Milestones(ctx, tx, scope, []int{2, 5})
	if err != nil {
		t.Fatalf("Milestones: %v", err)
	}
	if m.Total != 4 || len(m.Reached) != 1 || m.Reached[0].Count != 2 || m.Reached[0].Track != "t4" {
		t.Fatalf("m = %+v", m)
	}
	if !reflect.DeepEqual(m.Next, &MilestoneNext{Count: 5, Remaining: 1}) {
		t.Fatalf("Next = %+v", m.Next)
	}
}

func TestMilestonesEmptyUser(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	m, err := Milestones(ctx, tx, utcScope(userID), nil)
	if err != nil {
		t.Fatalf("Milestones: %v", err)
	}
	want := MilestonesResult{
		Total:   0,
		Reached: []MilestoneReached{},
		Next:    &MilestoneNext{Count: 1000, Remaining: 1000},
	}
	if !reflect.DeepEqual(m, want) {
		t.Fatalf("got %+v, want %+v", m, want)
	}
}

func TestMilestoneThresholdsContinueAbove100k(t *testing.T) {
	cases := []struct {
		total int
		want  []int
	}{
		{0, []int{1_000, 5_000, 10_000, 25_000, 50_000, 100_000}},
		{99_999, []int{1_000, 5_000, 10_000, 25_000, 50_000, 100_000}},
		{100_000, []int{1_000, 5_000, 10_000, 25_000, 50_000, 100_000, 150_000}},
		{160_000, []int{1_000, 5_000, 10_000, 25_000, 50_000, 100_000, 150_000, 200_000}},
	}
	for _, tc := range cases {
		if got := MilestoneThresholds(tc.total); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("MilestoneThresholds(%d) = %v, want %v", tc.total, got, tc.want)
		}
	}
}
