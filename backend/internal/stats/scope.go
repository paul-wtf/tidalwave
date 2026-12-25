package stats

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

const GenreTags = 3

var ErrMixedRange = errors.New("Use either since/until or start/end")

type Scope struct {
	UserID            int
	TZ                string
	Since             *time.Time
	Until             *time.Time
	Floor             *time.Time
	Ceiling           *time.Time
	Shared            bool
	IncludeNowPlaying bool
}

func effectiveTZ(tz string) string {
	if tz == "" {
		return "UTC"
	}
	return tz
}

func loadLocation(tz string) *time.Location {
	if tz == "" || tz == "UTC" {
		return time.UTC
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.UTC
	}
	return loc
}

func awareUTC(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func ISOFormat(t time.Time) string {
	// Match Python datetime.isoformat(): omit fractional seconds when microsecond is 0, and format UTC as +00:00.
	if t.Truncate(time.Microsecond).Nanosecond() == 0 {
		return t.Format("2006-01-02T15:04:05-07:00")
	}
	return t.Format("2006-01-02T15:04:05.000000-07:00")
}

func ISOIn(t time.Time, tz string) string {
	return ISOFormat(t.In(loadLocation(tz)))
}

func NaiveISO(t time.Time) string {
	return t.Format("2006-01-02T15:04:05")
}

func LocalMidnight(day time.Time, tz string) time.Time {
	return startOfDay(day.Year(), day.Month(), day.Day(), loadLocation(tz))
}

func startOfDay(year int, month time.Month, day int, loc *time.Location) time.Time {
	start := time.Date(year, month, day, 0, 0, 0, 0, loc)
	// Where the clocks skip midnight, time.Date may return a time on the evening before.
	if start.Hour() >= 12 {
		_, start = start.ZoneBounds()
	}
	return start.UTC()
}

func ResolveRange(tz string, since, until, start, end *time.Time) (*time.Time, *time.Time, error) {
	if (start != nil || end != nil) && (since != nil || until != nil) {
		return nil, nil, ErrMixedRange
	}
	if start != nil || end != nil {
		var lo, hi *time.Time
		if start != nil {
			s := LocalMidnight(*start, tz)
			lo = &s
		}
		if end != nil {
			e := LocalMidnight(*end, tz)
			hi = &e
		}
		return lo, hi, nil
	}
	return awareUTC(since), awareUTC(until), nil
}

func Intersect(since, until, floor, ceiling *time.Time) (*time.Time, *time.Time) {
	var lo, hi *time.Time
	for _, v := range []*time.Time{since, floor} {
		if v == nil {
			continue
		}
		if lo == nil || v.After(*lo) {
			cp := *v
			lo = &cp
		}
	}
	for _, v := range []*time.Time{until, ceiling} {
		if v == nil {
			continue
		}
		if hi == nil || v.Before(*hi) {
			cp := *v
			hi = &cp
		}
	}
	return lo, hi
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func shiftBack(moment time.Time, tz string, unit string) time.Time {
	loc := loadLocation(tz)
	local := moment.In(loc)
	y, m, d := local.Date()
	hh, mm, ss := local.Clock()
	ns := local.Nanosecond()
	shifted := func(year int, month time.Month, day int) time.Time {
		if moment.Equal(startOfDay(y, m, d, loc)) {
			return startOfDay(year, month, day, loc)
		}
		return time.Date(year, month, day, hh, mm, ss, ns, loc).UTC()
	}
	if unit == "week" {
		return shifted(y, m, d-7)
	}
	months := 1
	if unit == "year" {
		months = 12
	}
	index := y*12 + int(m) - 1 - months
	year := index / 12
	rem := index % 12
	if rem < 0 {
		rem += 12
		year--
	}
	month := time.Month(rem + 1)
	if maxDay := daysInMonth(year, month); d > maxDay {
		d = maxDay
	}
	return shifted(year, month, d)
}

func PreviousRange(tz string, since time.Time, until *time.Time, calendar string, now time.Time) (time.Time, time.Time) {
	end := now
	if until != nil && until.Before(now) {
		end = *until
	}
	if calendar == "" {
		return since.Add(-end.Sub(since)).UTC(), since.UTC()
	}
	return shiftBack(since, tz, calendar), shiftBack(end, tz, calendar)
}

var rollingDays = map[string]int{
	"rolling_7d":   7,
	"rolling_30d":  30,
	"rolling_90d":  90,
	"rolling_365d": 365,
}

func MovingRangeStart(key, tz string, now time.Time) time.Time {
	loc := loadLocation(tz)
	today := now.In(loc)
	if days, ok := rollingDays[key]; ok {
		return startOfDay(today.Year(), today.Month(), today.Day()-(days-1), loc)
	}
	switch key {
	case "this_week":
		offset := (int(today.Weekday()) + 6) % 7
		return startOfDay(today.Year(), today.Month(), today.Day()-offset, loc)
	case "this_month":
		return startOfDay(today.Year(), today.Month(), 1, loc)
	default:
		return startOfDay(today.Year(), time.January, 1, loc)
	}
}

func LastFullWeek(tz string, now time.Time) (time.Time, time.Time) {
	until := MovingRangeStart("this_week", tz, now)
	return shiftBack(until, tz, "week"), until
}

func ShareBounds(rangeKey *string, rangeFrom, rangeTo *time.Time, tz string, now time.Time) (*time.Time, *time.Time) {
	if rangeKey != nil {
		if now.IsZero() {
			now = time.Now().UTC()
		}
		start := MovingRangeStart(*rangeKey, tz, now)
		return &start, nil
	}
	return awareUTC(rangeFrom), awareUTC(rangeTo)
}

func UserTZ(tz *string) string {
	if tz == nil || *tz == "" {
		return "UTC"
	}
	return *tz
}

func EscapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func ApplyScope(w *db.WhereBuilder, scope Scope) {
	w.Add("listens.user_id = ?", scope.UserID)
	if scope.Since != nil {
		w.Add("listens.played_at >= ?", *scope.Since)
	}
	if scope.Until != nil {
		w.Add("listens.played_at < ?", *scope.Until)
	}
}

func ApplyBounded(w *db.WhereBuilder, scope Scope) {
	w.Add("listens.user_id = ?", scope.UserID)
	if scope.Floor != nil {
		w.Add("listens.played_at >= ?", *scope.Floor)
	}
	if scope.Ceiling != nil {
		w.Add("listens.played_at < ?", *scope.Ceiling)
	}
}

func ApplyEntity(w *db.WhereBuilder, artist, album, track, genre *string) {
	if genre != nil {
		w.Add(
			fmt.Sprintf("EXISTS (SELECT 1 FROM artist_tags WHERE artist_tags.artist = listens.artist AND artist_tags.tags[1:%d] @> ARRAY[?]::text[])", GenreTags),
			*genre,
		)
	}
	if artist != nil {
		w.Add("listens.artist = ?", *artist)
	}
	if album != nil {
		w.Add("listens.album = ?", *album)
	}
	if track != nil {
		w.Add("listens.track_title = ?", *track)
	}
}

func ArtistCoverSubquery(w *db.WhereBuilder, scope Scope, artist *string) string {
	conds := []string{
		"album_art.image_url IS NOT NULL",
		"listens.user_id = " + w.Arg(scope.UserID),
	}
	if scope.Since != nil {
		conds = append(conds, "listens.played_at >= "+w.Arg(*scope.Since))
	}
	if scope.Until != nil {
		conds = append(conds, "listens.played_at < "+w.Arg(*scope.Until))
	}
	if artist != nil {
		conds = append(conds, "listens.artist = "+w.Arg(*artist))
	}
	return `SELECT ranked.artist, ranked.image_url FROM (
		SELECT per_album.artist, per_album.image_url,
		       ROW_NUMBER() OVER (PARTITION BY per_album.artist ORDER BY per_album.n DESC, per_album.album ASC) AS rn
		FROM (
			SELECT listens.artist, listens.album, album_art.image_url, COUNT(*) AS n
			FROM listens
			JOIN album_art ON album_art.artist = listens.artist AND album_art.album = listens.album
			WHERE ` + strings.Join(conds, " AND ") + `
			GROUP BY listens.artist, listens.album, album_art.image_url
		) AS per_album
	) AS ranked WHERE ranked.rn = 1`
}
