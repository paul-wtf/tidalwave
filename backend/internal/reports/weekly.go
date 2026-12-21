package reports

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/stats"
)

const (
	accent           = 0xCBA6F7
	namedDiscoveries = 5
	// Only a first import brings more new artists into one week.
	discoveryCap = 500
	sendHour     = 8
)

var (
	months           = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	buildWeeklyEmbed = WeeklyEmbed
)

type EmbedFooter struct {
	Text string `json:"text"`
}

type EmbedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type Embed struct {
	Title       string       `json:"title"`
	Description string       `json:"description"`
	URL         string       `json:"url"`
	Color       int          `json:"color"`
	Timestamp   string       `json:"timestamp,omitempty"`
	Footer      *EmbedFooter `json:"footer,omitempty"`
	Fields      []EmbedField `json:"fields,omitempty"`
}

func LastFullWeek(tz string, now time.Time) (time.Time, time.Time) {
	return stats.LastFullWeek(tz, now)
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

func weekLabel(first, last time.Time) string {
	start := fmt.Sprintf("%s %d", months[first.Month()-1], first.Day())
	if first.Year() != last.Year() {
		start += fmt.Sprintf(", %d", first.Year())
	}
	var end string
	if first.Month() == last.Month() {
		end = fmt.Sprintf("%d", last.Day())
	} else {
		end = fmt.Sprintf("%s %d", months[last.Month()-1], last.Day())
	}
	return fmt.Sprintf("%s – %s, %d", start, end, last.Year())
}

func listensText(n int) string {
	if n == 1 {
		return "1 listen"
	}
	return fmt.Sprintf("%d listens", n)
}

func durationText(seconds int) string {
	totalMinutes := int(math.RoundToEven(float64(seconds) / 60.0))
	hours, minutes := totalMinutes/60, totalMinutes%60
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	return fmt.Sprintf("%dm", minutes)
}

func changeText(current, previous int) string {
	if previous == 0 {
		return "none the week before"
	}
	pct := int(math.RoundToEven(float64(current-previous) / float64(previous) * 100.0))
	if pct == 0 {
		return "same as the week before"
	}
	return fmt.Sprintf("%+d%% on the week before", pct)
}

func namesText(names []string, total int) string {
	if len(names) == 0 {
		return "None this week"
	}
	n := min(len(names), namedDiscoveries)
	shown := make([]string, n)
	for i := range n {
		shown[i] = Escape(names[i])
	}
	rest := total - len(shown)
	if rest > 0 {
		return fmt.Sprintf("%s and %d more", strings.Join(shown, ", "), rest)
	}
	if len(shown) == 1 {
		return shown[0]
	}
	return fmt.Sprintf("%s and %s", strings.Join(shown[:len(shown)-1], ", "), shown[len(shown)-1])
}

func WeeklyEmbed(ctx context.Context, q db.Querier, user auth.User, now time.Time, baseURL string) (*Embed, error) {
	tz := stats.UserTZ(user.Timezone)
	since, until := stats.LastFullWeek(tz, now)
	scope := stats.Scope{UserID: user.ID, TZ: tz, Since: &since, Until: &until}

	current, err := stats.SummaryStats(ctx, q, scope)
	if err != nil {
		return nil, err
	}
	if current.TotalListens == 0 {
		return nil, nil
	}

	lo, hi := stats.PreviousRange(tz, since, &until, "week", now)
	prevScope := scope
	prevScope.Since = &lo
	prevScope.Until = &hi
	previous, err := stats.SummaryStats(ctx, q, prevScope)
	if err != nil {
		return nil, err
	}

	artists, err := stats.TopArtists(ctx, q, scope, 1, nil, stats.SortListens)
	if err != nil {
		return nil, err
	}
	tracks, err := stats.TopTracks(ctx, q, scope, 1, nil, nil, nil, stats.SortListens)
	if err != nil {
		return nil, err
	}
	disc, err := stats.Discoveries(ctx, q, scope, discoveryCap)
	if err != nil {
		return nil, err
	}

	loc := loadLocation(tz)
	firstLocal := since.In(loc)
	first := time.Date(firstLocal.Year(), firstLocal.Month(), firstLocal.Day(), 0, 0, 0, 0, time.UTC)
	untilLocal := until.In(loc)
	last := time.Date(untilLocal.Year(), untilLocal.Month(), untilLocal.Day()-1, 0, 0, 0, 0, time.UTC)
	_, isoWeek := first.ISOWeek()

	timeVal := "Not known yet"
	if current.TotalSeconds > 0 {
		timeVal = fmt.Sprintf("%s (%s)", durationText(current.TotalSeconds), changeText(current.TotalSeconds, previous.TotalSeconds))
	}

	artist := artists[0]
	track := tracks[0]
	newNames := make([]string, len(disc.NewArtists))
	for i, a := range disc.NewArtists {
		newNames[i] = a.Artist
	}

	return &Embed{
		Title:       "Your week in music",
		Description: weekLabel(first, last),
		URL:         baseURL,
		Color:       accent,
		Timestamp:   stats.ISOFormat(until),
		Footer:      &EmbedFooter{Text: fmt.Sprintf("tidalwave · week %d", isoWeek)},
		Fields: []EmbedField{
			{
				Name:   "Listening time",
				Value:  timeVal,
				Inline: true,
			},
			{
				Name:   "Listens",
				Value:  fmt.Sprintf("%d (%s)", current.TotalListens, changeText(current.TotalListens, previous.TotalListens)),
				Inline: true,
			},
			{
				Name:   "Top artist",
				Value:  fmt.Sprintf("%s, %s", Escape(artist.Artist), listensText(artist.Count)),
				Inline: false,
			},
			{
				Name:   "Top track",
				Value:  fmt.Sprintf("%s by %s, %s", Escape(track.Track), Escape(track.Artist), listensText(track.Count)),
				Inline: false,
			},
			{
				Name:   "New discoveries",
				Value:  namesText(newNames, len(disc.NewArtists)),
				Inline: false,
			},
		},
	}, nil
}

func ConnectedEmbed(user auth.User, baseURL string) Embed {
	return Embed{
		Title:       "tidalwave is connected",
		Description: fmt.Sprintf("Weekly reports for %s arrive here on Monday mornings.", Escape(user.Username)),
		URL:         baseURL,
		Color:       accent,
	}
}

func DueWeek(user auth.User, now time.Time) *time.Time {
	tz := stats.UserTZ(user.Timezone)
	loc := loadLocation(tz)
	local := now.In(loc)
	if local.Weekday() != time.Monday || local.Hour() < sendHour {
		return nil
	}
	since, _ := stats.LastFullWeek(tz, now)
	sinceLocal := since.In(loc)
	week := time.Date(sinceLocal.Year(), sinceLocal.Month(), sinceLocal.Day(), 0, 0, 0, 0, time.UTC)
	if user.WeeklyReportWeek != nil {
		prev := time.Date(
			user.WeeklyReportWeek.Year(),
			user.WeeklyReportWeek.Month(),
			user.WeeklyReportWeek.Day(),
			0, 0, 0, 0, time.UTC,
		)
		if !prev.Before(week) {
			return nil
		}
	}
	return &week
}

type txBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

func buildEmbedIsolated(ctx context.Context, q db.Querier, user auth.User, now time.Time, baseURL string) (*Embed, error) {
	if b, ok := q.(txBeginner); ok {
		sub, err := b.Begin(ctx)
		if err != nil {
			return nil, err
		}
		embed, err := buildWeeklyEmbed(ctx, sub, user, now, baseURL)
		if err != nil {
			_ = sub.Rollback(ctx)
			return nil, err
		}
		if err := sub.Commit(ctx); err != nil {
			return nil, err
		}
		return embed, nil
	}
	return buildWeeklyEmbed(ctx, q, user, now, baseURL)
}

func SendWeeklyReports(
	ctx context.Context,
	q db.Querier,
	httpClient *http.Client,
	now time.Time,
	baseURL string,
) (map[string]string, error) {
	rows, err := q.Query(ctx, `
		SELECT id, username, tidal_user_id, is_admin, created_at, timezone, discord_webhook_url, weekly_report_week
		FROM users
		WHERE discord_webhook_url IS NOT NULL
		ORDER BY id`)
	if err != nil {
		return nil, err
	}
	var users []auth.User
	for rows.Next() {
		var u auth.User
		if err := rows.Scan(
			&u.ID, &u.Username, &u.TidalUserID, &u.IsAdmin,
			&u.CreatedAt, &u.Timezone, &u.DiscordWebhookURL, &u.WeeklyReportWeek,
		); err != nil {
			rows.Close()
			return nil, err
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	report := map[string]string{}
	for _, user := range users {
		week := DueWeek(user, now)
		if week == nil {
			continue
		}
		embed, err := buildEmbedIsolated(ctx, q, user, now, baseURL)
		if err != nil {
			slog.Error("weekly report failed", "user", user.Username, "err", err)
			report[user.Username] = "failed"
			continue
		}
		if embed == nil || user.DiscordWebhookURL == nil {
			report[user.Username] = "empty"
			continue
		}
		if err := Post(ctx, httpClient, *user.DiscordWebhookURL, embed); err != nil {
			var wf *WebhookFailed
			if errors.As(err, &wf) {
				slog.Warn("weekly report not delivered", "user", user.Username, "err", wf)
			} else {
				slog.Error("weekly report failed", "user", user.Username, "err", err)
			}
			report[user.Username] = "failed"
			continue
		}
		if _, err := q.Exec(ctx, `UPDATE users SET weekly_report_week = $1 WHERE id = $2`, *week, user.ID); err != nil {
			slog.Error("weekly report failed", "user", user.Username, "err", err)
			report[user.Username] = "failed"
			continue
		}
		report[user.Username] = "sent"
	}
	return report, nil
}
