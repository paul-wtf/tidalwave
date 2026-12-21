package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/config"
	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/deezer"
	"github.com/paul-wtf/tidalwave/backend/internal/enrich"
	"github.com/paul-wtf/tidalwave/backend/internal/ingest"
	"github.com/paul-wtf/tidalwave/backend/internal/musicbrainz"
	"github.com/paul-wtf/tidalwave/backend/internal/reports"
)

type Kind string

const (
	KindLengths Kind = "lengths"
	KindCovers  Kind = "covers"
	KindGenres  Kind = "genres"
	KindYears   Kind = "years"
)

var AllKinds = []Kind{KindLengths, KindCovers, KindGenres, KindYears}

type ExitError struct {
	Code    int
	Message string
}

func (e *ExitError) Error() string {
	return e.Message
}

type txBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

type namedSource interface {
	Name() string
}

func switchedOn[S namedSource](sources []S, settings config.Settings) []S {
	off := map[string]bool{}
	if settings.MusicBrainzBudget == 0 {
		off["musicbrainz"] = true
	}
	if settings.DeezerBudget == 0 {
		off["deezer"] = true
	}
	out := make([]S, 0, len(sources))
	for _, s := range sources {
		if !off[s.Name()] {
			out = append(out, s)
		}
	}
	return out
}

type enrichOps struct {
	newMBClient   func(httpClient *http.Client, baseURL string) *musicbrainz.MusicBrainzClient
	newDZClient   func(httpClient *http.Client, baseURL string) *deezer.DeezerClient
	fillDurations func(ctx context.Context, q db.Querier, sources []enrich.LengthSource, budgets map[string]int, userID *int) (int, error)
	fillCovers    func(ctx context.Context, q db.Querier, sources []enrich.CoverSource, budgets map[string]int) (int, error)
	fillTags      func(ctx context.Context, q db.Querier, sources []enrich.GenreSource, budgets map[string]int) (int, error)
	fillYears     func(ctx context.Context, q db.Querier, client ingest.ReleaseYearSource, maxAlbums *int) (int, error)
	onCommit      func()
}

var defaultOps = enrichOps{
	newMBClient: func(h *http.Client, u string) *musicbrainz.MusicBrainzClient {
		return musicbrainz.NewMusicBrainzClient(h, u)
	},
	newDZClient:   func(h *http.Client, u string) *deezer.DeezerClient { return deezer.NewDeezerClient(h, u) },
	fillDurations: ingest.FillMissingDurations,
	fillCovers:    ingest.FillMissingCovers,
	fillTags:      ingest.FillMissingArtistTags,
	fillYears:     ingest.FillMissingAlbumYears,
}

func withTx(ctx context.Context, q db.Querier, onCommit func(), fn func(db.Querier) error) error {
	if b, ok := q.(txBeginner); ok {
		tx, err := b.Begin(ctx)
		if err != nil {
			return err
		}
		if err := fn(tx); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		if onCommit != nil {
			onCommit()
		}
		return nil
	}
	if err := fn(q); err != nil {
		return err
	}
	if onCommit != nil {
		onCommit()
	}
	return nil
}

func runEnrich(
	ctx context.Context,
	q db.Querier,
	httpClient *http.Client,
	settings config.Settings,
	limited bool,
	kinds []Kind,
	userID *int,
	ops enrichOps,
) (map[Kind]int, error) {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	mb := ops.newMBClient(httpClient, settings.MusicBrainzURL)
	dz := ops.newDZClient(httpClient, settings.DeezerURL)

	var budgets map[string]int
	if limited {
		budgets = map[string]int{
			"musicbrainz": settings.MusicBrainzBudget,
			"deezer":      settings.DeezerBudget,
		}
	}

	done := map[Kind]int{}
	if slices.Contains(kinds, KindLengths) {
		sources := switchedOn([]enrich.LengthSource{
			enrich.NewMusicBrainzLengths(mb),
			enrich.NewDeezerLengths(dz),
		}, settings)
		err := withTx(ctx, q, ops.onCommit, func(tx db.Querier) error {
			n, err := ops.fillDurations(ctx, tx, sources, budgets, userID)
			if err != nil {
				return err
			}
			done[KindLengths] = n
			return nil
		})
		if err != nil {
			return done, err
		}
	}

	if slices.Contains(kinds, KindCovers) {
		sources := switchedOn([]enrich.CoverSource{
			enrich.NewMusicBrainzCovers(mb, httpClient),
			enrich.NewDeezerCovers(dz),
		}, settings)
		err := withTx(ctx, q, ops.onCommit, func(tx db.Querier) error {
			n, err := ops.fillCovers(ctx, tx, sources, budgets)
			if err != nil {
				return err
			}
			done[KindCovers] = n
			return nil
		})
		if err != nil {
			return done, err
		}
	}

	if slices.Contains(kinds, KindGenres) {
		// A MusicBrainz genre lookup takes at least two requests: the search and the
		// artist, plus a second search for a joined name like "A, B".
		var genreBudgets map[string]int
		if budgets != nil {
			genreBudgets = map[string]int{
				"musicbrainz": settings.MusicBrainzBudget / 2,
				"deezer":      budgets["deezer"],
			}
		}
		sources := switchedOn([]enrich.GenreSource{
			enrich.NewMusicBrainzGenres(mb),
		}, settings)
		err := withTx(ctx, q, ops.onCommit, func(tx db.Querier) error {
			n, err := ops.fillTags(ctx, tx, sources, genreBudgets)
			if err != nil {
				return err
			}
			done[KindGenres] = n
			return nil
		})
		if err != nil {
			return done, err
		}
	}

	if slices.Contains(kinds, KindYears) && settings.MusicBrainzBudget > 0 {
		var maxAlbums *int
		if limited {
			v := settings.MusicBrainzBudget
			maxAlbums = &v
		}
		err := withTx(ctx, q, ops.onCommit, func(tx db.Querier) error {
			n, err := ops.fillYears(ctx, tx, mb, maxAlbums)
			if err != nil {
				return err
			}
			done[KindYears] = n
			return nil
		})
		if err != nil {
			return done, err
		}
	}

	return done, nil
}

func logEnrichment(done map[Kind]int) {
	for _, kind := range AllKinds {
		if count := done[kind]; count > 0 {
			slog.Info("looked up", "kind", string(kind), "count", count)
		}
	}
}

func Enrich(ctx context.Context, q db.Querier, httpClient *http.Client, settings config.Settings) (map[Kind]int, error) {
	done, err := runEnrich(ctx, q, httpClient, settings, true, AllKinds, nil, defaultOps)
	if err != nil {
		return done, err
	}
	logEnrichment(done)
	return done, nil
}

func BackfillEnrichment(ctx context.Context, q db.Querier, httpClient *http.Client, settings config.Settings) (map[Kind]int, error) {
	done, err := runEnrich(ctx, q, httpClient, settings, false, AllKinds, nil, defaultOps)
	if err != nil {
		return done, err
	}
	logEnrichment(done)
	return done, nil
}

func BackfillDurations(ctx context.Context, q db.Querier, httpClient *http.Client, settings config.Settings, username *string) (map[Kind]int, error) {
	var userID *int
	if username != nil {
		var id int
		if err := q.QueryRow(ctx, `SELECT id FROM users WHERE username = $1`, *username).Scan(&id); err != nil {
			return nil, err
		}
		userID = &id
	}
	done, err := runEnrich(ctx, q, httpClient, settings, false, []Kind{KindLengths}, userID, defaultOps)
	if err != nil {
		return done, err
	}
	logEnrichment(done)
	return done, nil
}

func BackfillCovers(ctx context.Context, q db.Querier, httpClient *http.Client, settings config.Settings) (map[Kind]int, error) {
	done, err := runEnrich(ctx, q, httpClient, settings, false, []Kind{KindCovers}, nil, defaultOps)
	if err != nil {
		return done, err
	}
	logEnrichment(done)
	return done, nil
}

func BackfillTags(ctx context.Context, q db.Querier, httpClient *http.Client, settings config.Settings) (map[Kind]int, error) {
	done, err := runEnrich(ctx, q, httpClient, settings, false, []Kind{KindGenres}, nil, defaultOps)
	if err != nil {
		return done, err
	}
	logEnrichment(done)
	return done, nil
}

func BackfillYears(ctx context.Context, q db.Querier, httpClient *http.Client, settings config.Settings) (map[Kind]int, error) {
	done, err := runEnrich(ctx, q, httpClient, settings, false, []Kind{KindYears}, nil, defaultOps)
	if err != nil {
		return done, err
	}
	logEnrichment(done)
	return done, nil
}

func WeeklyReport(ctx context.Context, q db.Querier, httpClient *http.Client, settings config.Settings, now time.Time) (map[string]string, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	report, err := reports.SendWeeklyReports(ctx, q, httpClient, now, settings.PublicBaseURL)
	if err != nil {
		return nil, err
	}
	slog.Info("weekly report", "report", report)
	return report, nil
}

func LinkTidal(ctx context.Context, q db.Querier, username, tidalUserID string, replace bool) (string, error) {
	var user auth.User
	err := q.QueryRow(ctx, `
		SELECT id, username, tidal_user_id, is_admin, created_at, timezone, discord_webhook_url, weekly_report_week
		FROM users
		WHERE lower(username) = $1`, strings.ToLower(username),
	).Scan(
		&user.ID, &user.Username, &user.TidalUserID, &user.IsAdmin,
		&user.CreatedAt, &user.Timezone, &user.DiscordWebhookURL, &user.WeeklyReportWeek,
	)
	if err != nil {
		if db.IsNotFound(err) {
			return fmt.Sprintf("no profile is named '%s'", username), nil
		}
		return "", err
	}
	if user.TidalUserID != nil && *user.TidalUserID != tidalUserID && !replace {
		return fmt.Sprintf(
			"%s is already connected to Tidal user %s; pass --replace to change that",
			user.Username, *user.TidalUserID,
		), nil
	}
	if err := auth.AttachTidal(ctx, q, &user, tidalUserID); err != nil {
		if errors.Is(err, auth.ErrTidalIDInUse) {
			return fmt.Sprintf("Tidal user %s belongs to another profile that has data", tidalUserID), nil
		}
		return "", err
	}
	return "", nil
}

func parseNoArgs(cmd string, args []string) error {
	if len(args) > 0 {
		return &ExitError{Code: 2, Message: fmt.Sprintf("%s: unexpected arguments: %s", cmd, strings.Join(args, " "))}
	}
	return nil
}

func parseOptionalUsername(args []string) (*string, error) {
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			return nil, &ExitError{Code: 2, Message: fmt.Sprintf("backfill-durations: unknown flag %s", a)}
		}
	}
	if len(args) > 1 {
		return nil, &ExitError{Code: 2, Message: fmt.Sprintf("backfill-durations: expected at most 1 argument, got %d", len(args))}
	}
	if len(args) == 1 {
		u := args[0]
		return &u, nil
	}
	return nil, nil
}

func parseLinkTidalArgs(args []string) (username, tidalUserID string, replace bool, err error) {
	var pos []string
	flagsDone := false
	for _, a := range args {
		if !flagsDone && a == "--" {
			flagsDone = true
			continue
		}
		if !flagsDone && strings.HasPrefix(a, "-") {
			if a == "--replace" || a == "-replace" {
				replace = true
				continue
			}
			return "", "", false, &ExitError{Code: 2, Message: fmt.Sprintf("link-tidal: unknown flag %s", a)}
		}
		pos = append(pos, a)
	}
	if len(pos) != 2 {
		return "", "", false, &ExitError{Code: 2, Message: "usage: tidalwave link-tidal <username> <tidal_user_id> [--replace]"}
	}
	return pos[0], pos[1], replace, nil
}

func RunSubcommand(
	ctx context.Context,
	cmd string,
	args []string,
	q db.Querier,
	httpClient *http.Client,
	settings config.Settings,
	stdout, stderr io.Writer,
) error {
	switch cmd {
	case "enrich":
		if err := parseNoArgs(cmd, args); err != nil {
			return err
		}
		_, err := Enrich(ctx, q, httpClient, settings)
		return err
	case "backfill-enrichment":
		if err := parseNoArgs(cmd, args); err != nil {
			return err
		}
		_, err := BackfillEnrichment(ctx, q, httpClient, settings)
		return err
	case "backfill-durations":
		username, err := parseOptionalUsername(args)
		if err != nil {
			return err
		}
		_, err = BackfillDurations(ctx, q, httpClient, settings, username)
		return err
	case "backfill-covers":
		if err := parseNoArgs(cmd, args); err != nil {
			return err
		}
		_, err := BackfillCovers(ctx, q, httpClient, settings)
		return err
	case "backfill-tags":
		if err := parseNoArgs(cmd, args); err != nil {
			return err
		}
		_, err := BackfillTags(ctx, q, httpClient, settings)
		return err
	case "backfill-years":
		if err := parseNoArgs(cmd, args); err != nil {
			return err
		}
		_, err := BackfillYears(ctx, q, httpClient, settings)
		return err
	case "weekly-report":
		if err := parseNoArgs(cmd, args); err != nil {
			return err
		}
		_, err := WeeklyReport(ctx, q, httpClient, settings, time.Now().UTC())
		return err
	case "link-tidal":
		username, tidalUserID, replace, err := parseLinkTidalArgs(args)
		if err != nil {
			return err
		}
		var problem string
		err = withTx(ctx, q, nil, func(tx db.Querier) error {
			var linkErr error
			problem, linkErr = LinkTidal(ctx, tx, username, tidalUserID, replace)
			return linkErr
		})
		if err != nil {
			return err
		}
		if problem != "" {
			return &ExitError{Code: 1, Message: fmt.Sprintf("tidalwave-link-tidal: %s", problem)}
		}
		fmt.Fprintf(stdout, "%s now signs in with Tidal user %s\n", username, tidalUserID)
		return nil
	default:
		return fmt.Errorf("unknown subcommand %q", cmd)
	}
}
