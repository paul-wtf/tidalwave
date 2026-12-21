package stats

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

const (
	RediscoveryGap  = 180 * 24 * time.Hour
	OnThisDayTracks = 3
	SessionGap      = 30 * time.Minute
	HeatmapDays     = 365
	MilestoneStep   = 50_000
)

var MilestonesBase = []int{1_000, 5_000, 10_000, 25_000, 50_000, 100_000}

type NewArtist struct {
	Artist      string  `json:"artist"`
	FirstListen string  `json:"first_listen"`
	Listens     int     `json:"listens"`
	ImageURL    *string `json:"image_url"`
}

type NewTrack struct {
	Track       string `json:"track"`
	Artist      string `json:"artist"`
	FirstListen string `json:"first_listen"`
	Listens     int    `json:"listens"`
}

type Rediscovery struct {
	Artist         string `json:"artist"`
	PreviousListen string `json:"previous_listen"`
	GapDays        int    `json:"gap_days"`
	Listens        int    `json:"listens"`
}

type DiscoveriesResult struct {
	NewArtists     []NewArtist   `json:"new_artists"`
	NewTracksCount int           `json:"new_tracks_count"`
	NewTracks      []NewTrack    `json:"new_tracks"`
	Rediscoveries  []Rediscovery `json:"rediscoveries"`
}

type OnThisDayTrack struct {
	Track  string `json:"track"`
	Artist string `json:"artist"`
	Count  int    `json:"count"`
}

type OnThisDayYear struct {
	Year      int              `json:"year"`
	Date      string           `json:"date"`
	Listens   int              `json:"listens"`
	TopTracks []OnThisDayTrack `json:"top_tracks"`
}

type LongestStreak struct {
	Days  int    `json:"days"`
	Start string `json:"start"`
	End   string `json:"end"`
}

type CurrentStreak struct {
	Days  int    `json:"days"`
	Start string `json:"start"`
}

type BusiestDay struct {
	Date    string `json:"date"`
	Listens int    `json:"listens"`
}

type LongestSession struct {
	Start   string `json:"start"`
	Listens int    `json:"listens"`
	Seconds int    `json:"seconds"`
}

type RecordsResult struct {
	LongestStreak  *LongestStreak  `json:"longest_streak"`
	CurrentStreak  *CurrentStreak  `json:"current_streak"`
	BusiestDay     *BusiestDay     `json:"busiest_day"`
	LongestSession *LongestSession `json:"longest_session"`
}

type HeatmapDay struct {
	Date    string `json:"date"`
	Listens int    `json:"listens"`
}

type HeatmapResult struct {
	Start string       `json:"start"`
	End   string       `json:"end"`
	Days  []HeatmapDay `json:"days"`
}

type MilestoneReached struct {
	Count    int     `json:"count"`
	PlayedAt string  `json:"played_at"`
	Track    string  `json:"track"`
	Artist   string  `json:"artist"`
	Album    *string `json:"album"`
}

type MilestoneNext struct {
	Count     int `json:"count"`
	Remaining int `json:"remaining"`
}

type MilestonesResult struct {
	Total   int                `json:"total"`
	Reached []MilestoneReached `json:"reached"`
	Next    *MilestoneNext     `json:"next"`
}

func MilestoneThresholds(total int) []int {
	marks := append([]int(nil), MilestonesBase...)
	last := MilestonesBase[len(MilestonesBase)-1]
	if total < last {
		return marks
	}
	nextMark := last + MilestoneStep
	for nextMark <= total {
		marks = append(marks, nextMark)
		nextMark += MilestoneStep
	}
	marks = append(marks, nextMark)
	return marks
}

func boundedConds(w *db.WhereBuilder, scope Scope) string {
	conds := []string{"listens.user_id = " + w.Arg(scope.UserID)}
	if scope.Floor != nil {
		conds = append(conds, "listens.played_at >= "+w.Arg(*scope.Floor))
	}
	if scope.Ceiling != nil {
		conds = append(conds, "listens.played_at < "+w.Arg(*scope.Ceiling))
	}
	return strings.Join(conds, " AND ")
}

func scopeConds(w *db.WhereBuilder, scope Scope) string {
	conds := []string{"listens.user_id = " + w.Arg(scope.UserID)}
	if scope.Since != nil {
		conds = append(conds, "listens.played_at >= "+w.Arg(*scope.Since))
	}
	if scope.Until != nil {
		conds = append(conds, "listens.played_at < "+w.Arg(*scope.Until))
	}
	return strings.Join(conds, " AND ")
}

func inRangeConds(w *db.WhereBuilder, col string, scope Scope) string {
	conds := []string{}
	if scope.Since != nil {
		conds = append(conds, col+" >= "+w.Arg(*scope.Since))
	}
	if scope.Until != nil {
		conds = append(conds, col+" < "+w.Arg(*scope.Until))
	}
	if len(conds) == 0 {
		return "TRUE"
	}
	return strings.Join(conds, " AND ")
}

func newArtists(ctx context.Context, q db.Querier, scope Scope, limit int) ([]NewArtist, error) {
	var w db.WhereBuilder
	boundedWhere := boundedConds(&w, scope)
	coverSQL := ArtistCoverSubquery(&w, scope, nil)
	mainWhere := scopeConds(&w, scope)
	rangeWhere := inRangeConds(&w, "first_seen.first", scope)
	limitArg := w.Arg(limit)

	sql := `WITH first_seen AS (
		SELECT listens.artist, MIN(listens.played_at) AS first
		FROM listens
		WHERE ` + boundedWhere + `
		GROUP BY listens.artist
	)
	SELECT listens.artist, first_seen.first, COUNT(*) AS n, cover.image_url
	FROM listens
	JOIN first_seen ON first_seen.artist = listens.artist
	LEFT OUTER JOIN (` + coverSQL + `) AS cover ON cover.artist = listens.artist
	WHERE ` + mainWhere + ` AND ` + rangeWhere + `
	GROUP BY listens.artist, first_seen.first, cover.image_url
	ORDER BY n DESC, listens.artist ASC
	LIMIT ` + limitArg

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []NewArtist{}
	for rows.Next() {
		var r NewArtist
		var first time.Time
		if err := rows.Scan(&r.Artist, &first, &r.Listens, &r.ImageURL); err != nil {
			return nil, err
		}
		r.FirstListen = ISOIn(first, scope.TZ)
		out = append(out, r)
	}
	return out, rows.Err()
}

func newTracks(ctx context.Context, q db.Querier, scope Scope, limit int) (int, []NewTrack, error) {
	var cw db.WhereBuilder
	cBounded := boundedConds(&cw, scope)
	cMain := scopeConds(&cw, scope)
	cRange := inRangeConds(&cw, "first_seen.first", scope)

	countSQL := `WITH first_seen AS (
		SELECT listens.artist, listens.track_title, MIN(listens.played_at) AS first
		FROM listens
		WHERE ` + cBounded + `
		GROUP BY listens.artist, listens.track_title
	),
	joined AS (
		SELECT listens.track_title, listens.artist, first_seen.first, COUNT(*) AS n
		FROM listens
		JOIN first_seen ON first_seen.artist = listens.artist AND first_seen.track_title = listens.track_title
		WHERE ` + cMain + ` AND ` + cRange + `
		GROUP BY listens.track_title, listens.artist, first_seen.first
	)
	SELECT COUNT(*) FROM joined`

	var total int
	if err := q.QueryRow(ctx, countSQL, cw.Args()...).Scan(&total); err != nil {
		return 0, nil, err
	}

	var w db.WhereBuilder
	boundedWhere := boundedConds(&w, scope)
	mainWhere := scopeConds(&w, scope)
	rangeWhere := inRangeConds(&w, "first_seen.first", scope)
	limitArg := w.Arg(limit)

	sql := `WITH first_seen AS (
		SELECT listens.artist, listens.track_title, MIN(listens.played_at) AS first
		FROM listens
		WHERE ` + boundedWhere + `
		GROUP BY listens.artist, listens.track_title
	)
	SELECT listens.track_title, listens.artist, first_seen.first, COUNT(*) AS n
	FROM listens
	JOIN first_seen ON first_seen.artist = listens.artist AND first_seen.track_title = listens.track_title
	WHERE ` + mainWhere + ` AND ` + rangeWhere + `
	GROUP BY listens.track_title, listens.artist, first_seen.first
	ORDER BY n DESC, listens.track_title ASC, listens.artist ASC
	LIMIT ` + limitArg

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()

	out := []NewTrack{}
	for rows.Next() {
		var r NewTrack
		var first time.Time
		if err := rows.Scan(&r.Track, &r.Artist, &first, &r.Listens); err != nil {
			return 0, nil, err
		}
		r.FirstListen = ISOIn(first, scope.TZ)
		out = append(out, r)
	}
	return total, out, rows.Err()
}

func rediscoveries(ctx context.Context, q db.Querier, scope Scope, limit int) ([]Rediscovery, error) {
	var w db.WhereBuilder
	curWhere := scopeConds(&w, scope)
	prevWhere := boundedConds(&w, scope)
	sinceArg := w.Arg(*scope.Since)
	limitArg := w.Arg(limit)

	sql := `WITH cur AS (
		SELECT listens.artist, MIN(listens.played_at) AS first, COUNT(*) AS n
		FROM listens
		WHERE ` + curWhere + `
		GROUP BY listens.artist
	),
	prev AS (
		SELECT listens.artist, MAX(listens.played_at) AS last
		FROM listens
		WHERE ` + prevWhere + ` AND listens.played_at < ` + sinceArg + `
		GROUP BY listens.artist
	)
	SELECT cur.artist, prev.last, cur.first, cur.n
	FROM cur
	JOIN prev ON prev.artist = cur.artist
	WHERE (cur.first - prev.last) >= INTERVAL '180 days'
	ORDER BY (cur.first - prev.last) DESC, cur.artist ASC
	LIMIT ` + limitArg

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Rediscovery{}
	for rows.Next() {
		var artist string
		var prevLast, curFirst time.Time
		var n int
		if err := rows.Scan(&artist, &prevLast, &curFirst, &n); err != nil {
			return nil, err
		}
		out = append(out, Rediscovery{
			Artist:         artist,
			PreviousListen: ISOIn(prevLast, scope.TZ),
			GapDays:        int(curFirst.Sub(prevLast) / (24 * time.Hour)),
			Listens:        n,
		})
	}
	return out, rows.Err()
}

func Discoveries(ctx context.Context, q db.Querier, scope Scope, limit int) (DiscoveriesResult, error) {
	if limit <= 0 {
		limit = 20
	}
	if scope.Since == nil {
		return DiscoveriesResult{
			NewArtists:     []NewArtist{},
			NewTracksCount: 0,
			NewTracks:      []NewTrack{},
			Rediscoveries:  []Rediscovery{},
		}, nil
	}
	count, tracks, err := newTracks(ctx, q, scope, limit)
	if err != nil {
		return DiscoveriesResult{}, err
	}
	artists, err := newArtists(ctx, q, scope, limit)
	if err != nil {
		return DiscoveriesResult{}, err
	}
	redisc, err := rediscoveries(ctx, q, scope, limit)
	if err != nil {
		return DiscoveriesResult{}, err
	}
	return DiscoveriesResult{
		NewArtists:     artists,
		NewTracksCount: count,
		NewTracks:      tracks,
		Rediscoveries:  redisc,
	}, nil
}

func OnThisDay(ctx context.Context, q db.Querier, scope Scope, now *time.Time) ([]OnThisDayYear, error) {
	ref := time.Now().UTC()
	if now != nil {
		ref = *now
	}
	today := ref.In(loadLocation(scope.TZ))

	var w db.WhereBuilder
	tzArg := w.Arg(effectiveTZ(scope.TZ))
	ApplyBounded(&w, scope)
	localExpr := `timezone(` + tzArg + `, listens.played_at)`
	monthArg := w.Arg(int(today.Month()))
	dayArg := w.Arg(today.Day())
	yearArg := w.Arg(today.Year())

	sql := `SELECT EXTRACT(year FROM ` + localExpr + `)::int AS y, listens.track_title, listens.artist, COUNT(*)
		FROM listens
		WHERE ` + w.SQL() + `
		  AND EXTRACT(month FROM ` + localExpr + `)::int = ` + monthArg + `
		  AND EXTRACT(day FROM ` + localExpr + `)::int = ` + dayArg + `
		  AND EXTRACT(year FROM ` + localExpr + `)::int < ` + yearArg + `
		GROUP BY y, listens.track_title, listens.artist`

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byYear := map[int]*OnThisDayYear{}
	for rows.Next() {
		var y, n int
		var track, artist string
		if err := rows.Scan(&y, &track, &artist, &n); err != nil {
			return nil, err
		}
		entry, ok := byYear[y]
		if !ok {
			entry = &OnThisDayYear{
				Year:      y,
				Date:      time.Date(y, today.Month(), today.Day(), 0, 0, 0, 0, time.UTC).Format("2006-01-02"),
				TopTracks: []OnThisDayTrack{},
			}
			byYear[y] = entry
		}
		entry.Listens += n
		entry.TopTracks = append(entry.TopTracks, OnThisDayTrack{Track: track, Artist: artist, Count: n})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	yearKeys := make([]int, 0, len(byYear))
	for y := range byYear {
		yearKeys = append(yearKeys, y)
	}
	sort.Slice(yearKeys, func(i, j int) bool { return yearKeys[i] > yearKeys[j] })

	result := []OnThisDayYear{}
	for _, y := range yearKeys {
		entry := byYear[y]
		sort.Slice(entry.TopTracks, func(i, j int) bool {
			if entry.TopTracks[i].Count != entry.TopTracks[j].Count {
				return entry.TopTracks[i].Count > entry.TopTracks[j].Count
			}
			if entry.TopTracks[i].Track != entry.TopTracks[j].Track {
				return entry.TopTracks[i].Track < entry.TopTracks[j].Track
			}
			return entry.TopTracks[i].Artist < entry.TopTracks[j].Artist
		})
		if len(entry.TopTracks) > OnThisDayTracks {
			entry.TopTracks = entry.TopTracks[:OnThisDayTracks]
		}
		result = append(result, *entry)
	}
	return result, nil
}

func islandsCTE(w *db.WhereBuilder, scope Scope, boundOnly bool) string {
	tzArg := w.Arg(effectiveTZ(scope.TZ))
	var where string
	if boundOnly {
		where = boundedConds(w, scope)
	} else {
		where = scopeConds(w, scope)
	}
	return `WITH days AS (
		SELECT DISTINCT (timezone(` + tzArg + `, listens.played_at))::date AS day
		FROM listens
		WHERE ` + where + `
	),
	keyed AS (
		SELECT day, (day - (ROW_NUMBER() OVER (ORDER BY day))::int) AS key
		FROM days
	),
	islands AS (
		SELECT COUNT(*) AS days, MIN(day) AS start_day, MAX(day) AS end_day
		FROM keyed
		GROUP BY key
	)`
}

func longestStreak(ctx context.Context, q db.Querier, scope Scope) (*LongestStreak, error) {
	var w db.WhereBuilder
	cte := islandsCTE(&w, scope, false)
	sql := cte + ` SELECT days, start_day, end_day FROM islands ORDER BY days DESC, start_day ASC LIMIT 1`

	var days int
	var startDay, endDay time.Time
	err := q.QueryRow(ctx, sql, w.Args()...).Scan(&days, &startDay, &endDay)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &LongestStreak{
		Days:  days,
		Start: startDay.Format("2006-01-02"),
		End:   endDay.Format("2006-01-02"),
	}, nil
}

func currentStreak(ctx context.Context, q db.Querier, scope Scope, now time.Time) (*CurrentStreak, error) {
	if (scope.Until != nil && !scope.Until.After(now)) || (scope.Since != nil && scope.Since.After(now)) {
		return nil, nil
	}
	todayLocal := now.In(loadLocation(scope.TZ))
	yesterday := time.Date(todayLocal.Year(), todayLocal.Month(), todayLocal.Day()-1, 0, 0, 0, 0, time.UTC)

	var w db.WhereBuilder
	cte := islandsCTE(&w, scope, true)
	sql := cte + ` SELECT days, start_day, end_day FROM islands ORDER BY end_day DESC LIMIT 1`

	var days int
	var startDay, endDay time.Time
	err := q.QueryRow(ctx, sql, w.Args()...).Scan(&days, &startDay, &endDay)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if endDay.Before(yesterday) {
		return nil, nil
	}
	return &CurrentStreak{
		Days:  days,
		Start: startDay.Format("2006-01-02"),
	}, nil
}

func busiestDay(ctx context.Context, q db.Querier, scope Scope) (*BusiestDay, error) {
	var w db.WhereBuilder
	tzArg := w.Arg(effectiveTZ(scope.TZ))
	ApplyScope(&w, scope)

	dayExpr := `(timezone(` + tzArg + `, listens.played_at))::date`
	sql := `SELECT ` + dayExpr + ` AS day, COUNT(*) AS n
		FROM listens
		WHERE ` + w.SQL() + `
		GROUP BY day
		ORDER BY n DESC, day ASC
		LIMIT 1`

	var day time.Time
	var n int
	err := q.QueryRow(ctx, sql, w.Args()...).Scan(&day, &n)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &BusiestDay{Date: day.Format("2006-01-02"), Listens: n}, nil
}

func longestSession(ctx context.Context, q db.Querier, scope Scope) (*LongestSession, error) {
	var w db.WhereBuilder
	where := scopeConds(&w, scope)

	sql := `WITH gapped AS (
		SELECT listens.played_at, listens.duration_sec,
		       LAG(listens.played_at) OVER (ORDER BY listens.played_at) AS prev
		FROM listens
		WHERE ` + where + `
	),
	numbered AS (
		SELECT played_at, duration_sec,
		       SUM(COALESCE((played_at - prev) > INTERVAL '30 minutes', TRUE)::int)
		           OVER (ORDER BY played_at) AS sid
		FROM gapped
	)
	SELECT MIN(played_at) AS start_at, COUNT(*) AS n, COALESCE(SUM(duration_sec), 0) AS seconds
	FROM numbered
	GROUP BY sid
	ORDER BY n DESC, start_at ASC
	LIMIT 1`

	var startAt time.Time
	var n, seconds int
	err := q.QueryRow(ctx, sql, w.Args()...).Scan(&startAt, &n, &seconds)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &LongestSession{
		Start:   ISOIn(startAt, scope.TZ),
		Listens: n,
		Seconds: seconds,
	}, nil
}

func Records(ctx context.Context, q db.Querier, scope Scope, now *time.Time) (RecordsResult, error) {
	ref := time.Now().UTC()
	if now != nil {
		ref = *now
	}
	longest, err := longestStreak(ctx, q, scope)
	if err != nil {
		return RecordsResult{}, err
	}
	current, err := currentStreak(ctx, q, scope, ref)
	if err != nil {
		return RecordsResult{}, err
	}
	busiest, err := busiestDay(ctx, q, scope)
	if err != nil {
		return RecordsResult{}, err
	}
	session, err := longestSession(ctx, q, scope)
	if err != nil {
		return RecordsResult{}, err
	}
	return RecordsResult{
		LongestStreak:  longest,
		CurrentStreak:  current,
		BusiestDay:     busiest,
		LongestSession: session,
	}, nil
}

func heatmapWindow(scope Scope, now time.Time) (time.Time, time.Time) {
	loc := loadLocation(scope.TZ)
	endInstant := now
	if scope.Until != nil {
		endInstant = scope.Until.Add(-time.Microsecond)
	}
	endLocal := endInstant.In(loc)
	end := time.Date(endLocal.Year(), endLocal.Month(), endLocal.Day(), 0, 0, 0, 0, time.UTC)
	if scope.Since != nil {
		sinceLocal := scope.Since.In(loc)
		start := time.Date(sinceLocal.Year(), sinceLocal.Month(), sinceLocal.Day(), 0, 0, 0, 0, time.UTC)
		if start.After(end) {
			start = end
		}
		if int(end.Sub(start)/(24*time.Hour))+1 <= 366 {
			return start, end
		}
	}
	return end.AddDate(0, 0, -(HeatmapDays - 1)), end
}

func Heatmap(ctx context.Context, q db.Querier, scope Scope, now *time.Time) (HeatmapResult, error) {
	ref := time.Now().UTC()
	if now != nil {
		ref = *now
	}
	start, end := heatmapWindow(scope, ref)

	var w db.WhereBuilder
	tzArg := w.Arg(effectiveTZ(scope.TZ))
	ApplyScope(&w, scope)
	dayExpr := `(timezone(` + tzArg + `, listens.played_at))::date`
	startArg := w.Arg(start)
	endArg := w.Arg(end)

	sql := `SELECT ` + dayExpr + ` AS day, COUNT(*) AS n
		FROM listens
		WHERE ` + w.SQL() + ` AND ` + dayExpr + ` >= ` + startArg + ` AND ` + dayExpr + ` <= ` + endArg + `
		GROUP BY day
		ORDER BY day ASC`

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return HeatmapResult{}, err
	}
	defer rows.Close()

	days := []HeatmapDay{}
	for rows.Next() {
		var d time.Time
		var n int
		if err := rows.Scan(&d, &n); err != nil {
			return HeatmapResult{}, err
		}
		days = append(days, HeatmapDay{Date: d.Format("2006-01-02"), Listens: n})
	}
	if err := rows.Err(); err != nil {
		return HeatmapResult{}, err
	}
	return HeatmapResult{
		Start: start.Format("2006-01-02"),
		End:   end.Format("2006-01-02"),
		Days:  days,
	}, nil
}

func Milestones(ctx context.Context, q db.Querier, scope Scope, thresholds []int) (MilestonesResult, error) {
	var cw db.WhereBuilder
	ApplyBounded(&cw, scope)
	var total int
	if err := q.QueryRow(ctx, `SELECT COUNT(*) FROM listens WHERE `+cw.SQL(), cw.Args()...).Scan(&total); err != nil {
		return MilestonesResult{}, err
	}

	marks := thresholds
	if marks == nil {
		marks = MilestoneThresholds(total)
	}

	reached := []MilestoneReached{}
	if len(marks) > 0 {
		var w db.WhereBuilder
		where := boundedConds(&w, scope)
		marksArg := w.Arg(marks)

		sql := `WITH numbered AS (
			SELECT listens.played_at, listens.track_title, listens.artist, listens.album,
			       ROW_NUMBER() OVER (ORDER BY listens.played_at, listens.id) AS n
			FROM listens
			WHERE ` + where + `
		)
		SELECT n, played_at, track_title, artist, album
		FROM numbered
		WHERE n = ANY(` + marksArg + `)
		ORDER BY n ASC`

		rows, err := q.Query(ctx, sql, w.Args()...)
		if err != nil {
			return MilestonesResult{}, err
		}
		defer rows.Close()

		for rows.Next() {
			var r MilestoneReached
			var playedAt time.Time
			if err := rows.Scan(&r.Count, &playedAt, &r.Track, &r.Artist, &r.Album); err != nil {
				return MilestonesResult{}, err
			}
			r.PlayedAt = ISOIn(playedAt, scope.TZ)
			reached = append(reached, r)
		}
		if err := rows.Err(); err != nil {
			return MilestonesResult{}, err
		}
	}

	var next *MilestoneNext
	for _, count := range marks {
		if count > total {
			next = &MilestoneNext{Count: count, Remaining: count - total}
			break
		}
	}

	return MilestonesResult{
		Total:   total,
		Reached: reached,
		Next:    next,
	}, nil
}
