package cli

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/config"
	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/deezer"
	"github.com/paul-wtf/tidalwave/backend/internal/enrich"
	"github.com/paul-wtf/tidalwave/backend/internal/ingest"
	"github.com/paul-wtf/tidalwave/backend/internal/musicbrainz"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func addUser(t *testing.T, q db.Querier, username string, tidalUserID *string) *auth.User {
	t.Helper()
	u, err := auth.CreateProfile(context.Background(), q, username, tidalUserID)
	if err != nil {
		t.Fatalf("CreateProfile(%q): %v", username, err)
	}
	return u
}

func loadTidalUserID(t *testing.T, q db.Querier, userID int) *string {
	t.Helper()
	var id *string
	if err := q.QueryRow(context.Background(), `SELECT tidal_user_id FROM users WHERE id = $1`, userID).Scan(&id); err != nil {
		t.Fatalf("load tidal_user_id: %v", err)
	}
	return id
}

func strPtr(s string) *string { return &s }

func TestLinkTidalConnectsAProfile(t *testing.T) {
	tx := testdb.BeginTx(t, "cli")
	user := addUser(t, tx, "oldtimer", nil)

	problem, err := LinkTidal(context.Background(), tx, "oldtimer", "42", false)
	if err != nil {
		t.Fatalf("LinkTidal: %v", err)
	}
	if problem != "" {
		t.Fatalf("problem = %q, want empty", problem)
	}
	got := loadTidalUserID(t, tx, user.ID)
	if got == nil || *got != "42" {
		t.Fatalf("tidal_user_id = %v, want 42", got)
	}
}

func TestLinkTidalFindsTheNameInAnyCase(t *testing.T) {
	tx := testdb.BeginTx(t, "cli")
	user := addUser(t, tx, "OldTimer", nil)

	problem, err := LinkTidal(context.Background(), tx, "oldtimer", "42", false)
	if err != nil || problem != "" {
		t.Fatalf("LinkTidal = (%q, %v), want empty nil", problem, err)
	}
	got := loadTidalUserID(t, tx, user.ID)
	if got == nil || *got != "42" {
		t.Fatalf("tidal_user_id = %v, want 42", got)
	}
}

func TestLinkTidalReplacesAnExistingLinkOnlyWhenAsked(t *testing.T) {
	tx := testdb.BeginTx(t, "cli")
	user := addUser(t, tx, "oldtimer", strPtr("41"))

	problem, err := LinkTidal(context.Background(), tx, "oldtimer", "42", false)
	if err != nil {
		t.Fatalf("LinkTidal: %v", err)
	}
	want := "oldtimer is already connected to Tidal user 41; pass --replace to change that"
	if problem != want {
		t.Fatalf("problem = %q, want %q", problem, want)
	}
	if got := loadTidalUserID(t, tx, user.ID); got == nil || *got != "41" {
		t.Fatalf("tidal_user_id = %v, want 41", got)
	}

	problem, err = LinkTidal(context.Background(), tx, "oldtimer", "42", true)
	if err != nil || problem != "" {
		t.Fatalf("LinkTidal(replace) = (%q, %v), want empty nil", problem, err)
	}
	if got := loadTidalUserID(t, tx, user.ID); got == nil || *got != "42" {
		t.Fatalf("tidal_user_id = %v, want 42", got)
	}
}

func TestLinkTidalRefusesUnknownNamesAndIDsInUse(t *testing.T) {
	tx := testdb.BeginTx(t, "cli")
	addUser(t, tx, "oldtimer", nil)
	other := addUser(t, tx, "other", strPtr("42"))

	_, err := tx.Exec(context.Background(), `
		INSERT INTO listens (user_id, artist, artist_raw, track_title, track_title_raw, played_at, source)
		VALUES ($1, 'A', 'A', 'T', 'T', $2, 'scrobble')`,
		other.ID, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("insert listen: %v", err)
	}

	problem, err := LinkTidal(context.Background(), tx, "nobody", "7", false)
	if err != nil {
		t.Fatalf("LinkTidal(nobody): %v", err)
	}
	if problem != "no profile is named 'nobody'" {
		t.Fatalf("problem = %q", problem)
	}

	problem, err = LinkTidal(context.Background(), tx, "oldtimer", "42", false)
	if err != nil {
		t.Fatalf("LinkTidal(in use): %v", err)
	}
	if problem != "Tidal user 42 belongs to another profile that has data" {
		t.Fatalf("problem = %q", problem)
	}
}

func TestLinkTidalSubcommandFlagsAndOutput(t *testing.T) {
	tx := testdb.BeginTx(t, "cli")
	addUser(t, tx, "oldtimer", strPtr("41"))
	settings, _ := config.LoadFrom(func(string) (string, bool) { return "", false })

	var stdout, stderr bytes.Buffer
	err := RunSubcommand(context.Background(), "link-tidal", []string{"oldtimer", "42"}, tx, nil, settings, &stdout, &stderr)
	var exitErr *ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 1 {
		t.Fatalf("expected ExitError(1), got %v", err)
	}
	if exitErr.Message != "tidalwave-link-tidal: oldtimer is already connected to Tidal user 41; pass --replace to change that" {
		t.Fatalf("message = %q", exitErr.Message)
	}

	stdout.Reset()
	err = RunSubcommand(context.Background(), "link-tidal", []string{"oldtimer", "42", "--replace"}, tx, nil, settings, &stdout, &stderr)
	if err != nil {
		t.Fatalf("RunSubcommand --replace: %v", err)
	}
	if stdout.String() != "oldtimer now signs in with Tidal user 42\n" {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

type stepEvent struct {
	name      string
	sources   []string
	budgets   map[string]int
	userID    *int
	mbURL     string
	maxAlbums *int
}

func recordingOps(events *[]any) enrichOps {
	var lastMBURL string
	return enrichOps{
		newMBClient: func(h *http.Client, u string) *musicbrainz.MusicBrainzClient {
			lastMBURL = u
			return musicbrainz.NewMusicBrainzClient(h, u)
		},
		newDZClient: func(h *http.Client, u string) *deezer.DeezerClient {
			return deezer.NewDeezerClient(h, u)
		},
		fillDurations: func(_ context.Context, _ db.Querier, sources []enrich.LengthSource, budgets map[string]int, userID *int) (int, error) {
			names := make([]string, len(sources))
			for i, s := range sources {
				names[i] = s.Name()
			}
			*events = append(*events, stepEvent{name: "lengths", sources: names, budgets: budgets, userID: userID})
			return 0, nil
		},
		fillCovers: func(_ context.Context, _ db.Querier, sources []enrich.CoverSource, budgets map[string]int) (int, error) {
			names := make([]string, len(sources))
			for i, s := range sources {
				names[i] = s.Name()
			}
			*events = append(*events, stepEvent{name: "covers", sources: names, budgets: budgets})
			return 0, nil
		},
		fillTags: func(_ context.Context, _ db.Querier, sources []enrich.GenreSource, budgets map[string]int) (int, error) {
			names := make([]string, len(sources))
			for i, s := range sources {
				names[i] = s.Name()
			}
			*events = append(*events, stepEvent{name: "genres", sources: names, budgets: budgets})
			return 0, nil
		},
		fillYears: func(_ context.Context, _ db.Querier, _ ingest.ReleaseYearSource, maxAlbums *int) (int, error) {
			*events = append(*events, stepEvent{name: "years", mbURL: lastMBURL, maxAlbums: maxAlbums})
			return 0, nil
		},
		onCommit: func() {
			*events = append(*events, "commit")
		},
	}
}

func TestEnrichRunsTheChainsInOrderAndCommitsAfterEach(t *testing.T) {
	settings, err := config.LoadFrom(func(k string) (string, bool) {
		switch k {
		case "TIDALWAVE_MUSICBRAINZ_URL":
			return "http://mirror.test/ws/2", true
		case "TIDALWAVE_MUSICBRAINZ_BUDGET":
			return "7", true
		default:
			return "", false
		}
	})
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}

	var events []any
	_, err = runEnrich(context.Background(), nil, nil, settings, true, AllKinds, nil, recordingOps(&events))
	if err != nil {
		t.Fatalf("runEnrich: %v", err)
	}

	seven := 7
	chain := []string{"musicbrainz", "deezer"}
	budgets := map[string]int{"musicbrainz": 7, "deezer": 50}
	want := []any{
		stepEvent{name: "lengths", sources: chain, budgets: budgets, userID: nil},
		"commit",
		stepEvent{name: "covers", sources: chain, budgets: budgets},
		"commit",
		stepEvent{name: "genres", sources: []string{"musicbrainz"}, budgets: map[string]int{"musicbrainz": 3, "deezer": 50}},
		"commit",
		stepEvent{name: "years", mbURL: "http://mirror.test/ws/2", maxAlbums: &seven},
		"commit",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events =\n%#v\nwant =\n%#v", events, want)
	}
}

func TestZeroBudgetLeavesSourceOut(t *testing.T) {
	settings, err := config.LoadFrom(func(k string) (string, bool) {
		switch k {
		case "TIDALWAVE_DEEZER_BUDGET", "TIDALWAVE_MUSICBRAINZ_BUDGET":
			return "0", true
		default:
			return "", false
		}
	})
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}

	var events []any
	_, err = runEnrich(context.Background(), nil, nil, settings, true, AllKinds, nil, recordingOps(&events))
	if err != nil {
		t.Fatalf("runEnrich: %v", err)
	}

	var nonYears [][]string
	for _, ev := range events {
		se, ok := ev.(stepEvent)
		if !ok {
			continue
		}
		if se.name == "years" {
			t.Fatal("years should not run when musicbrainz budget is 0")
		}
		nonYears = append(nonYears, se.sources)
	}
	want := [][]string{{}, {}, {}}
	if !reflect.DeepEqual(nonYears, want) {
		t.Fatalf("sources = %#v, want %#v", nonYears, want)
	}
}

func TestBackfillEnrichmentRunsWithoutBudgets(t *testing.T) {
	settings, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}

	var events []any
	_, err = runEnrich(context.Background(), nil, nil, settings, false, AllKinds, nil, recordingOps(&events))
	if err != nil {
		t.Fatalf("runEnrich: %v", err)
	}

	wantFirst := stepEvent{name: "lengths", sources: []string{"musicbrainz", "deezer"}, budgets: nil, userID: nil}
	if !reflect.DeepEqual(events[0], wantFirst) {
		t.Fatalf("first event = %#v, want %#v", events[0], wantFirst)
	}
	wantYears := stepEvent{name: "years", mbURL: "https://musicbrainz.org/ws/2", maxAlbums: nil}
	foundYears := false
	for _, ev := range events {
		if reflect.DeepEqual(ev, wantYears) {
			foundYears = true
			break
		}
	}
	if !foundYears {
		t.Fatalf("expected years event %#v in %#v", wantYears, events)
	}
}

func TestEnrichKeepsRequestURLsWithKeysOutOfTheLog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	var logBuf bytes.Buffer
	prevLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(prevLogger) })

	ops := enrichOps{
		newMBClient: defaultOps.newMBClient,
		newDZClient: defaultOps.newDZClient,
		fillDurations: func(ctx context.Context, _ db.Querier, _ []enrich.LengthSource, _ map[string]int, _ *int) (int, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/?api_key=API-KEY-1&sk=SESSION-KEY-1", nil)
			if err != nil {
				return 0, err
			}
			resp, err := srv.Client().Do(req)
			if err != nil {
				return 0, err
			}
			resp.Body.Close()
			return 0, nil
		},
		fillCovers: func(context.Context, db.Querier, []enrich.CoverSource, map[string]int) (int, error) { return 0, nil },
		fillTags:   func(context.Context, db.Querier, []enrich.GenreSource, map[string]int) (int, error) { return 0, nil },
		fillYears:  func(context.Context, db.Querier, ingest.ReleaseYearSource, *int) (int, error) { return 0, nil },
	}

	settings, _ := config.LoadFrom(func(string) (string, bool) { return "", false })
	if _, err := runEnrich(context.Background(), nil, srv.Client(), settings, true, AllKinds, nil, ops); err != nil {
		t.Fatalf("runEnrich: %v", err)
	}

	logged := logBuf.String()
	if strings.Contains(logged, "API-KEY-1") || strings.Contains(logged, "SESSION-KEY-1") {
		t.Fatalf("secrets leaked in log: %q", logged)
	}
}

func TestSubcommandsRegisteredAndPollBackfillGone(t *testing.T) {
	tx := testdb.BeginTx(t, "cli")
	settings, _ := config.LoadFrom(func(k string) (string, bool) {
		switch k {
		case "TIDALWAVE_MUSICBRAINZ_BUDGET", "TIDALWAVE_DEEZER_BUDGET":
			return "0", true
		default:
			return "", false
		}
	})

	for _, cmd := range []string{
		"enrich",
		"backfill-enrichment",
		"backfill-durations",
		"backfill-covers",
		"backfill-tags",
		"backfill-years",
		"weekly-report",
	} {
		var stdout, stderr bytes.Buffer
		if err := RunSubcommand(context.Background(), cmd, nil, tx, nil, settings, &stdout, &stderr); err != nil {
			t.Fatalf("subcommand %q failed: %v", cmd, err)
		}
	}

	for _, removed := range []string{"poll", "backfill"} {
		var stdout, stderr bytes.Buffer
		err := RunSubcommand(context.Background(), removed, nil, tx, nil, settings, &stdout, &stderr)
		if err == nil || !strings.Contains(err.Error(), "unknown subcommand") {
			t.Fatalf("removed subcommand %q: got %v, want unknown subcommand error", removed, err)
		}
	}
}
