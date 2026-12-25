package stats

import (
	"errors"
	"testing"
	"time"
)

func TestResolveRangeLocalMidnightsAcrossDST(t *testing.T) {
	start := utc(2026, time.October, 1, 0, 0, 0)
	end := utc(2026, time.November, 1, 0, 0, 0)
	lo, hi, err := ResolveRange("Europe/Berlin", nil, nil, &start, &end)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantLo := utc(2026, time.September, 30, 22, 0, 0)
	wantHi := utc(2026, time.October, 31, 23, 0, 0)
	if lo == nil || !lo.Equal(wantLo) || hi == nil || !hi.Equal(wantHi) {
		t.Fatalf("got (%v, %v), want (%v, %v)", lo, hi, wantLo, wantHi)
	}
}

func TestResolveRangePassesInstantsThrough(t *testing.T) {
	since := utc(2026, time.January, 1, 0, 0, 0)
	until := utc(2026, time.February, 1, 0, 0, 0)
	lo, hi, err := ResolveRange("Europe/Berlin", &since, &until, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if lo == nil || !lo.Equal(since) || hi == nil || !hi.Equal(until) {
		t.Fatalf("got (%v, %v), want (%v, %v)", lo, hi, since, until)
	}
	lo, hi, err = ResolveRange("UTC", nil, nil, nil, nil)
	if err != nil || lo != nil || hi != nil {
		t.Fatalf("got (%v, %v, %v), want (nil, nil, nil)", lo, hi, err)
	}
}

func TestResolveRangeRejectsMixedForms(t *testing.T) {
	since := utc(2026, time.January, 1, 0, 0, 0)
	start := utc(2026, time.January, 1, 0, 0, 0)
	_, _, err := ResolveRange("UTC", &since, nil, &start, nil)
	if !errors.Is(err, ErrMixedRange) {
		t.Fatalf("got err %v, want ErrMixedRange", err)
	}
}

func TestIntersectNeverWidens(t *testing.T) {
	floor := utc(2026, time.January, 1, 0, 0, 0)
	ceiling := utc(2026, time.February, 1, 0, 0, 0)
	wideLo := utc(2025, time.June, 1, 0, 0, 0)
	wideHi := utc(2027, time.January, 1, 0, 0, 0)

	lo, hi := Intersect(&wideLo, &wideHi, &floor, &ceiling)
	if !lo.Equal(floor) || !hi.Equal(ceiling) {
		t.Fatalf("got (%v, %v), want (%v, %v)", lo, hi, floor, ceiling)
	}
	lo, hi = Intersect(nil, nil, &floor, &ceiling)
	if !lo.Equal(floor) || !hi.Equal(ceiling) {
		t.Fatalf("got (%v, %v), want (%v, %v)", lo, hi, floor, ceiling)
	}
	lo, hi = Intersect(&wideLo, &wideHi, nil, nil)
	if !lo.Equal(wideLo) || !hi.Equal(wideHi) {
		t.Fatalf("got (%v, %v), want (%v, %v)", lo, hi, wideLo, wideHi)
	}
}

func TestPreviousRangeRolling(t *testing.T) {
	since := utc(2026, time.October, 7, 0, 0, 0)
	until := utc(2026, time.October, 17, 0, 0, 0)
	now := utc(2026, time.November, 6, 12, 0, 0)

	lo, hi := PreviousRange("Europe/Berlin", since, &until, "", now)
	if !lo.Equal(utc(2026, time.September, 27, 0, 0, 0)) || !hi.Equal(since) {
		t.Fatalf("got (%v, %v)", lo, hi)
	}

	since2 := utc(2026, time.November, 1, 0, 0, 0)
	lo, hi = PreviousRange("Europe/Berlin", since2, nil, "", now)
	if !lo.Equal(utc(2026, time.October, 26, 12, 0, 0)) || !hi.Equal(since2) {
		t.Fatalf("got (%v, %v)", lo, hi)
	}
}

func TestPreviousRangeThisMonthSameElapsedSpan(t *testing.T) {
	since := utc(2026, time.October, 31, 23, 0, 0)
	now := utc(2026, time.November, 6, 12, 0, 0)
	lo, hi := PreviousRange("Europe/Berlin", since, nil, "month", now)
	wantLo := utc(2026, time.September, 30, 22, 0, 0)
	wantHi := utc(2026, time.October, 6, 11, 0, 0)
	if !lo.Equal(wantLo) || !hi.Equal(wantHi) {
		t.Fatalf("got (%v, %v), want (%v, %v)", lo, hi, wantLo, wantHi)
	}
}

func TestPreviousRangeCompletedMonth(t *testing.T) {
	since := utc(2026, time.September, 30, 22, 0, 0)
	until := utc(2026, time.October, 31, 23, 0, 0)
	lo, hi := PreviousRange("Europe/Berlin", since, &until, "month", utc(2026, time.November, 6, 0, 0, 0))
	wantLo := utc(2026, time.August, 31, 22, 0, 0)
	wantHi := utc(2026, time.September, 30, 22, 0, 0)
	if !lo.Equal(wantLo) || !hi.Equal(wantHi) {
		t.Fatalf("got (%v, %v), want (%v, %v)", lo, hi, wantLo, wantHi)
	}
}

func TestPreviousRangeClampsMonthEnd(t *testing.T) {
	since := utc(2026, time.March, 30, 22, 0, 0)
	until := utc(2026, time.April, 30, 22, 0, 0)
	lo, hi := PreviousRange("Europe/Berlin", since, &until, "month", utc(2026, time.May, 1, 0, 0, 0))
	wantLo := utc(2026, time.February, 27, 23, 0, 0)
	wantHi := utc(2026, time.March, 31, 22, 0, 0)
	if !lo.Equal(wantLo) || !hi.Equal(wantHi) {
		t.Fatalf("got (%v, %v), want (%v, %v)", lo, hi, wantLo, wantHi)
	}
}

func TestPreviousRangeInProgressMonthWithFutureUntil(t *testing.T) {
	since := utc(2026, time.October, 31, 23, 0, 0)
	until := utc(2026, time.November, 30, 23, 0, 0)
	now := utc(2026, time.November, 6, 12, 0, 0)
	lo, hi := PreviousRange("Europe/Berlin", since, &until, "month", now)
	wantLo := utc(2026, time.September, 30, 22, 0, 0)
	wantHi := utc(2026, time.October, 6, 11, 0, 0)
	if !lo.Equal(wantLo) || !hi.Equal(wantHi) {
		t.Fatalf("got (%v, %v), want (%v, %v)", lo, hi, wantLo, wantHi)
	}
}

func TestPreviousRangeRollingWithFutureUntil(t *testing.T) {
	since := utc(2026, time.November, 1, 0, 0, 0)
	until := utc(2026, time.December, 1, 0, 0, 0)
	now := utc(2026, time.November, 6, 0, 0, 0)
	lo, hi := PreviousRange("UTC", since, &until, "", now)
	if !lo.Equal(utc(2026, time.October, 27, 0, 0, 0)) || !hi.Equal(since) {
		t.Fatalf("got (%v, %v)", lo, hi)
	}
}

func TestPreviousRangeWeek(t *testing.T) {
	since := utc(2026, time.November, 2, 23, 0, 0)
	until := utc(2026, time.November, 9, 23, 0, 0)
	lo, hi := PreviousRange("Europe/Berlin", since, &until, "week", utc(2026, time.December, 1, 0, 0, 0))
	wantLo := utc(2026, time.October, 26, 23, 0, 0)
	wantHi := utc(2026, time.November, 2, 23, 0, 0)
	if !lo.Equal(wantLo) || !hi.Equal(wantHi) {
		t.Fatalf("got (%v, %v), want (%v, %v)", lo, hi, wantLo, wantHi)
	}
}

func TestPreviousRangeYearClampsLeapDay(t *testing.T) {
	since := utc(2024, time.February, 29, 0, 0, 0)
	until := utc(2024, time.March, 31, 0, 0, 0)
	lo, hi := PreviousRange("UTC", since, &until, "year", utc(2025, time.January, 1, 0, 0, 0))
	wantLo := utc(2023, time.February, 28, 0, 0, 0)
	wantHi := utc(2023, time.March, 31, 0, 0, 0)
	if !lo.Equal(wantLo) || !hi.Equal(wantHi) {
		t.Fatalf("got (%v, %v), want (%v, %v)", lo, hi, wantLo, wantHi)
	}
}

func TestMovingRollingRangesStartAtLocalMidnight(t *testing.T) {
	now := utc(2026, time.November, 12, 9, 30, 0)
	cases := []struct {
		key, tz string
		now     time.Time
		want    time.Time
	}{
		{"rolling_7d", "Europe/Berlin", now, utc(2026, time.November, 5, 23, 0, 0)},
		{"rolling_30d", "Europe/Berlin", now, utc(2026, time.October, 13, 22, 0, 0)},
		{"rolling_90d", "Europe/Berlin", now, utc(2026, time.August, 14, 22, 0, 0)},
		{"rolling_365d", "Europe/Berlin", now, utc(2025, time.November, 12, 23, 0, 0)},
		{"rolling_7d", "UTC", now, utc(2026, time.November, 6, 0, 0, 0)},
		{"rolling_7d", "Europe/Berlin", utc(2026, time.November, 12, 23, 30, 0), utc(2026, time.November, 6, 23, 0, 0)},
	}
	for _, c := range cases {
		if got := MovingRangeStart(c.key, c.tz, c.now); !got.Equal(c.want) {
			t.Errorf("%s in %s at %s: got %s, want %s", c.key, c.tz, c.now, got, c.want)
		}
	}
}

func TestMovingCalendarRangesStartAtLocalMidnight(t *testing.T) {
	now := utc(2026, time.November, 11, 23, 30, 0)
	if got := MovingRangeStart("this_week", "Europe/Berlin", now); !got.Equal(utc(2026, time.November, 8, 23, 0, 0)) {
		t.Fatalf("this_week berlin: got %v", got)
	}
	if got := MovingRangeStart("this_month", "Europe/Berlin", now); !got.Equal(utc(2026, time.October, 31, 23, 0, 0)) {
		t.Fatalf("this_month berlin: got %v", got)
	}
	if got := MovingRangeStart("this_year", "Europe/Berlin", now); !got.Equal(utc(2025, time.December, 31, 23, 0, 0)) {
		t.Fatalf("this_year berlin: got %v", got)
	}
	if got := MovingRangeStart("this_week", "UTC", now); !got.Equal(utc(2026, time.November, 9, 0, 0, 0)) {
		t.Fatalf("this_week utc: got %v", got)
	}
}

func TestLocalMidnightWhereTheClocksSkipIt(t *testing.T) {
	cases := []struct {
		tz        string
		day, want time.Time
	}{
		{"America/Santiago", utc(2026, time.September, 6, 0, 0, 0), utc(2026, time.September, 6, 4, 0, 0)},
		{"America/Santiago", utc(2026, time.September, 7, 0, 0, 0), utc(2026, time.September, 7, 3, 0, 0)},
		{"America/Argentina/Catamarca", utc(1991, time.October, 20, 0, 0, 0), utc(1991, time.October, 20, 4, 0, 0)},
		{"Africa/Cairo", utc(2026, time.April, 24, 0, 0, 0), utc(2026, time.April, 23, 22, 0, 0)},
		{"Europe/Berlin", utc(2026, time.September, 6, 0, 0, 0), utc(2026, time.September, 5, 22, 0, 0)},
	}
	for _, c := range cases {
		if got := LocalMidnight(c.day, c.tz); !got.Equal(c.want) {
			t.Errorf("%s on %s: got %s, want %s", c.tz, c.day.Format(time.DateOnly), got, c.want)
		}
	}
}

func TestMovingRangesStartAfterASkippedMidnight(t *testing.T) {
	santiago := utc(2026, time.September, 6, 4, 0, 0)
	cases := []struct {
		key, tz   string
		now, want time.Time
	}{
		{"rolling_7d", "America/Santiago", utc(2026, time.September, 12, 15, 0, 0), santiago},
		{"rolling_30d", "America/Santiago", utc(2026, time.October, 5, 15, 0, 0), santiago},
		{"rolling_90d", "America/Santiago", utc(2026, time.December, 4, 15, 0, 0), santiago},
		{"rolling_365d", "America/Santiago", utc(2027, time.September, 5, 15, 0, 0), santiago},
		{"this_week", "America/Asuncion", utc(1992, time.October, 8, 15, 0, 0), utc(1992, time.October, 5, 4, 0, 0)},
		{"this_month", "America/Asuncion", utc(2023, time.October, 10, 15, 0, 0), utc(2023, time.October, 1, 4, 0, 0)},
		{"this_year", "America/Lima", utc(1994, time.February, 10, 15, 0, 0), utc(1994, time.January, 1, 5, 0, 0)},
	}
	for _, c := range cases {
		if got := MovingRangeStart(c.key, c.tz, c.now); !got.Equal(c.want) {
			t.Errorf("%s in %s: got %s, want %s", c.key, c.tz, got, c.want)
		}
	}
}

func TestPreviousPeriodsKeepWholeDaysAroundASkippedMidnight(t *testing.T) {
	const tz = "America/Asuncion"
	skipped := utc(1992, time.October, 5, 4, 0, 0)
	lo, hi := LastFullWeek(tz, utc(1992, time.October, 8, 15, 0, 0))
	if want := utc(1992, time.September, 28, 4, 0, 0); !lo.Equal(want) || !hi.Equal(skipped) {
		t.Errorf("week before the skip: got (%s, %s), want (%s, %s)", lo, hi, want, skipped)
	}
	lo, hi = LastFullWeek(tz, utc(1992, time.October, 14, 15, 0, 0))
	if want := utc(1992, time.October, 12, 3, 0, 0); !lo.Equal(skipped) || !hi.Equal(want) {
		t.Errorf("week after the skip: got (%s, %s), want (%s, %s)", lo, hi, skipped, want)
	}

	november, december := utc(2023, time.November, 1, 3, 0, 0), utc(2023, time.December, 1, 3, 0, 0)
	lo, hi = PreviousRange(tz, november, &december, "month", utc(2023, time.December, 10, 0, 0, 0))
	if want := utc(2023, time.October, 1, 4, 0, 0); !lo.Equal(want) || !hi.Equal(november) {
		t.Errorf("previous month: got (%s, %s), want (%s, %s)", lo, hi, want, november)
	}
}

func TestISOFormattingAndLastFullWeekAndShareBounds(t *testing.T) {
	exact := time.Date(2024, time.July, 10, 23, 30, 0, 0, time.UTC)
	if got := ISOIn(exact, "UTC"); got != "2024-07-10T23:30:00+00:00" {
		t.Fatalf("ISOIn UTC: got %q", got)
	}
	if got := ISOIn(exact, ""); got != "2024-07-10T23:30:00+00:00" {
		t.Fatalf("ISOIn empty tz: got %q", got)
	}
	if got := ISOIn(exact, "Europe/Berlin"); got != "2024-07-11T01:30:00+02:00" {
		t.Fatalf("ISOIn Berlin: got %q", got)
	}

	withMicros := time.Date(2024, time.July, 10, 23, 30, 0, 123456000, time.UTC)
	if got := ISOFormat(withMicros); got != "2024-07-10T23:30:00.123456+00:00" {
		t.Fatalf("ISOFormat micros: got %q", got)
	}
	if got := NaiveISO(exact); got != "2024-07-10T23:30:00" {
		t.Fatalf("NaiveISO: got %q", got)
	}

	now := utc(2026, time.November, 11, 23, 30, 0)
	lo, hi := LastFullWeek("Europe/Berlin", now)
	if !lo.Equal(utc(2026, time.November, 1, 23, 0, 0)) || !hi.Equal(utc(2026, time.November, 8, 23, 0, 0)) {
		t.Fatalf("LastFullWeek: got (%v, %v)", lo, hi)
	}

	key := "rolling_7d"
	sLo, sHi := ShareBounds(&key, nil, nil, "UTC", now)
	if sLo == nil || !sLo.Equal(utc(2026, time.November, 5, 0, 0, 0)) || sHi != nil {
		t.Fatalf("ShareBounds moving: got (%v, %v)", sLo, sHi)
	}
	from := utc(2026, time.January, 1, 0, 0, 0)
	to := utc(2026, time.February, 1, 0, 0, 0)
	sLo, sHi = ShareBounds(nil, &from, &to, "UTC", now)
	if !sLo.Equal(from) || !sHi.Equal(to) {
		t.Fatalf("ShareBounds fixed: got (%v, %v)", sLo, sHi)
	}
}
