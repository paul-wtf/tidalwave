package reports

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

var (
	monday8Berlin = time.Date(2026, 11, 9, 7, 0, 0, 0, time.UTC)
	weekStart     = time.Date(2026, 11, 1, 23, 0, 0, 0, time.UTC)
)

const testBaseURL = "https://tidalwave.example"

type seedListen struct {
	artist   string
	track    string
	album    *string
	playedAt time.Time
	duration *int
}

func atHours(hours float64, artist, track string) seedListen {
	return seedListen{
		artist:   artist,
		track:    track,
		playedAt: weekStart.Add(time.Duration(hours * float64(time.Hour))),
	}
}

func addTestUser(t *testing.T, q db.Querier, username string, tz *string, webhook *string) auth.User {
	t.Helper()
	var u auth.User
	err := q.QueryRow(context.Background(), `
		INSERT INTO users (username, timezone, discord_webhook_url)
		VALUES ($1, $2, $3)
		RETURNING id, username, tidal_user_id, is_admin, created_at, timezone, discord_webhook_url, weekly_report_week`,
		username, tz, webhook,
	).Scan(
		&u.ID, &u.Username, &u.TidalUserID, &u.IsAdmin,
		&u.CreatedAt, &u.Timezone, &u.DiscordWebhookURL, &u.WeeklyReportWeek,
	)
	if err != nil {
		t.Fatalf("insert user %s: %v", username, err)
	}
	return u
}

func loadWeeklyReportWeek(t *testing.T, q db.Querier, userID int) *time.Time {
	t.Helper()
	var d *time.Time
	if err := q.QueryRow(context.Background(), `SELECT weekly_report_week FROM users WHERE id = $1`, userID).Scan(&d); err != nil {
		t.Fatalf("load weekly_report_week: %v", err)
	}
	return d
}

func insertListens(t *testing.T, q db.Querier, userID int, items []seedListen) {
	t.Helper()
	for _, s := range items {
		_, err := q.Exec(context.Background(), `
			INSERT INTO listens (user_id, artist, artist_raw, track_title, track_title_raw, album, played_at, duration_sec, source)
			VALUES ($1, $2, $2, $3, $3, $4, $5, $6, 'scrobble')`,
			userID, s.artist, s.track, s.album, s.playedAt, s.duration,
		)
		if err != nil {
			t.Fatalf("insert listen: %v", err)
		}
	}
}

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

func seedWeek(t *testing.T, q db.Querier, userID int) {
	t.Helper()
	d240 := intPtr(240)
	d300 := intPtr(300)
	var items []seedListen
	for i := range 5 {
		l := atHours(float64(-1-i), "Kavinsky", "Nightcall")
		l.duration = d240
		items = append(items, l)
	}
	for _, l := range []seedListen{
		atHours(10, "Kavinsky", "Nightcall"),
		atHours(11, "Kavinsky", "Nightcall"),
		atHours(12, "Kavinsky", "Nightcall"),
		atHours(13, "Kavinsky", "Roadgame"),
	} {
		l.duration = d240
		items = append(items, l)
	}
	for _, l := range []seedListen{
		atHours(20, "Timecop1983", "On the Run"),
		atHours(21, "Timecop1983", "On the Run"),
	} {
		l.duration = d300
		items = append(items, l)
	}
	items = append(items, atHours(7*24+0.5, "Daft Punk", "Aerodynamic"))
	insertListens(t, q, userID, items)
}

func TestLastFullWeekIsMondayToMondayInUsersTimezone(t *testing.T) {
	since, until := LastFullWeek("Europe/Berlin", monday8Berlin)
	wantUntil := time.Date(2026, 11, 8, 23, 0, 0, 0, time.UTC)
	if !since.Equal(weekStart) || !until.Equal(wantUntil) {
		t.Fatalf("got (%v, %v), want (%v, %v)", since, until, weekStart, wantUntil)
	}
}

func TestLastFullWeekFollowsDaylightSavingChanges(t *testing.T) {
	since, until := LastFullWeek("America/Los_Angeles", monday8Berlin)
	wantSince := time.Date(2026, 10, 26, 7, 0, 0, 0, time.UTC)
	wantUntil := time.Date(2026, 11, 2, 8, 0, 0, 0, time.UTC)
	if !since.Equal(wantSince) || !until.Equal(wantUntil) {
		t.Fatalf("got (%v, %v), want (%v, %v)", since, until, wantSince, wantUntil)
	}
}

func TestLastFullWeekInUTCMidWeek(t *testing.T) {
	since, until := LastFullWeek("UTC", time.Date(2026, 11, 12, 15, 0, 0, 0, time.UTC))
	wantSince := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	wantUntil := time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC)
	if !since.Equal(wantSince) || !until.Equal(wantUntil) {
		t.Fatalf("got (%v, %v), want (%v, %v)", since, until, wantSince, wantUntil)
	}
}

func TestTheEmbedSumsUpTheWeekAgainstTheOneBefore(t *testing.T) {
	tx := testdb.BeginTx(t, "reports")
	alice := addTestUser(t, tx, "alice", strPtr("Europe/Berlin"), nil)
	seedWeek(t, tx, alice.ID)

	embed, err := WeeklyEmbed(context.Background(), tx, alice, monday8Berlin, testBaseURL)
	if err != nil {
		t.Fatalf("WeeklyEmbed: %v", err)
	}
	if embed == nil {
		t.Fatal("expected embed, got nil")
	}
	if embed.Title != "Your week in music" {
		t.Fatalf("title = %q", embed.Title)
	}
	if embed.Description != "Nov 2 – 8, 2026" {
		t.Fatalf("description = %q", embed.Description)
	}
	if embed.URL != testBaseURL {
		t.Fatalf("url = %q", embed.URL)
	}
	if embed.Color != 0xC1C1C1 {
		t.Fatalf("color = %#X", embed.Color)
	}
	if embed.Timestamp != "2026-11-08T23:00:00+00:00" {
		t.Fatalf("timestamp = %q", embed.Timestamp)
	}
	if embed.Footer == nil || embed.Footer.Text != "tidalwave · week 45" {
		t.Fatalf("footer = %+v", embed.Footer)
	}
	gotFields := map[string]string{}
	for _, f := range embed.Fields {
		gotFields[f.Name] = f.Value
	}
	wantFields := map[string]string{
		"Listening time":  "26m (+30% on the week before)",
		"Listens":         "6 (+20% on the week before)",
		"Top artist":      "Kavinsky, 4 listens",
		"Top track":       "Nightcall by Kavinsky, 3 listens",
		"New discoveries": "Timecop1983",
	}
	if !reflect.DeepEqual(gotFields, wantFields) {
		t.Fatalf("fields = %#v, want %#v", gotFields, wantFields)
	}
}

func TestAWeekWithoutListensGetsNoEmbed(t *testing.T) {
	tx := testdb.BeginTx(t, "reports")
	alice := addTestUser(t, tx, "alice", nil, nil)
	insertListens(t, tx, alice.ID, []seedListen{atHours(-3, "Kavinsky", "Nightcall")})

	embed, err := WeeklyEmbed(context.Background(), tx, alice, monday8Berlin, testBaseURL)
	if err != nil {
		t.Fatalf("WeeklyEmbed: %v", err)
	}
	if embed != nil {
		t.Fatalf("expected nil embed, got %+v", embed)
	}
}

func TestFirstWeekAndUnknownDurationsReadPlainly(t *testing.T) {
	tx := testdb.BeginTx(t, "reports")
	alice := addTestUser(t, tx, "alice", strPtr("Europe/Berlin"), nil)
	items := []seedListen{
		atHours(1, "*NSYNC", "Bye Bye Bye"),
		atHours(1.5, "*NSYNC", "Bye Bye Bye"),
	}
	for i := range 7 {
		items = append(items, atHours(float64(2+i), fmt.Sprintf("Artist %d", i), "Song"))
	}
	insertListens(t, tx, alice.ID, items)

	embed, err := WeeklyEmbed(context.Background(), tx, alice, monday8Berlin, testBaseURL)
	if err != nil {
		t.Fatalf("WeeklyEmbed: %v", err)
	}
	if embed == nil {
		t.Fatal("expected embed, got nil")
	}
	fields := map[string]string{}
	for _, f := range embed.Fields {
		fields[f.Name] = f.Value
	}
	want := map[string]string{
		"Listening time":  "Not known yet",
		"Listens":         "9 (none the week before)",
		"Top artist":      `\*NSYNC, 2 listens`,
		"Top track":       `Bye Bye Bye by \*NSYNC, 2 listens`,
		"New discoveries": `\*NSYNC, Artist 0, Artist 1, Artist 2, Artist 3 and 3 more`,
	}
	if !reflect.DeepEqual(fields, want) {
		t.Fatalf("fields = %#v, want %#v", fields, want)
	}
}

type recordedHook struct {
	mu       sync.Mutex
	calls    map[string][][]byte
	status   map[string][]int
	default_ int
}

func newRecordedHook() *recordedHook {
	return &recordedHook{
		calls:    map[string][][]byte{},
		status:   map[string][]int{},
		default_: http.StatusNoContent,
	}
}

func (h *recordedHook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	h.mu.Lock()
	h.calls[r.URL.Path] = append(h.calls[r.URL.Path], body)
	code := h.default_
	if queue := h.status[r.URL.Path]; len(queue) > 0 {
		code = queue[0]
		if len(queue) > 1 {
			h.status[r.URL.Path] = queue[1:]
		}
	}
	h.mu.Unlock()
	w.WriteHeader(code)
}

func assertDateEqual(t *testing.T, got *time.Time, want time.Time) {
	t.Helper()
	if got == nil {
		t.Fatalf("got nil date, want %s", want.Format("2006-01-02"))
	}
	if got.Format("2006-01-02") != want.Format("2006-01-02") {
		t.Fatalf("got date %s, want %s", got.Format("2006-01-02"), want.Format("2006-01-02"))
	}
}

func TestReportsGoToEveryWebhookAndOneFailureStopsNobody(t *testing.T) {
	tx := testdb.BeginTx(t, "reports")
	rec := newRecordedHook()
	rec.status["/bob"] = []int{http.StatusInternalServerError}
	rec.status["/alice"] = []int{http.StatusNoContent}
	rec.status["/carol"] = []int{http.StatusNoContent}
	srv := httptest.NewServer(rec)
	defer srv.Close()

	users := map[string]auth.User{}
	for _, name := range []string{"bob", "alice", "carol", "dave"} {
		var hook *string
		if name != "dave" {
			u := srv.URL + "/" + name
			hook = &u
		}
		users[name] = addTestUser(t, tx, name, nil, hook)
	}
	for _, name := range []string{"bob", "alice", "dave"} {
		insertListens(t, tx, users[name].ID, []seedListen{atHours(5, "Kavinsky", "Nightcall")})
	}

	report, err := SendWeeklyReports(context.Background(), tx, srv.Client(), monday8Berlin.Add(2*time.Hour), testBaseURL)
	if err != nil {
		t.Fatalf("SendWeeklyReports: %v", err)
	}
	wantReport := map[string]string{"bob": "failed", "alice": "sent", "carol": "empty"}
	if !reflect.DeepEqual(report, wantReport) {
		t.Fatalf("report = %#v, want %#v", report, wantReport)
	}
	if len(rec.calls["/bob"]) != 1 || len(rec.calls["/alice"]) != 1 || len(rec.calls["/carol"]) != 0 {
		t.Fatalf("unexpected call counts: bob=%d alice=%d carol=%d", len(rec.calls["/bob"]), len(rec.calls["/alice"]), len(rec.calls["/carol"]))
	}
	assertDateEqual(t, loadWeeklyReportWeek(t, tx, users["alice"].ID), time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC))
	if got := loadWeeklyReportWeek(t, tx, users["bob"].ID); got != nil {
		t.Fatalf("bob weekly_report_week = %v, want nil", got)
	}
	if got := loadWeeklyReportWeek(t, tx, users["carol"].ID); got != nil {
		t.Fatalf("carol weekly_report_week = %v, want nil", got)
	}

	var payload struct {
		Embeds []Embed `json:"embeds"`
	}
	if err := json.Unmarshal(rec.calls["/alice"][0], &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	wantListensField := EmbedField{Name: "Listens", Value: "1 (none the week before)", Inline: true}
	if payload.Embeds[0].Fields[1] != wantListensField {
		t.Fatalf("listens field = %+v, want %+v", payload.Embeds[0].Fields[1], wantListensField)
	}
	if payload.Embeds[0].Fields[3].Value != "Nightcall by Kavinsky, 1 listen" {
		t.Fatalf("top track = %q", payload.Embeds[0].Fields[3].Value)
	}
}

func subscriber(t *testing.T, q db.Querier, tz, hookURL string, listens ...time.Time) auth.User {
	t.Helper()
	alice := addTestUser(t, q, "alice", strPtr(tz), strPtr(hookURL))
	items := make([]seedListen, len(listens))
	for i, at := range listens {
		items[i] = seedListen{artist: "Kavinsky", track: "Nightcall", playedAt: at}
	}
	insertListens(t, q, alice.ID, items)
	return alice
}

func TestTheReportGoesOutFromEightOnUsersMondayForTheWeekJustEnded(t *testing.T) {
	cases := []struct {
		name          string
		tz            string
		sevenOnMonday time.Time
		sundayEvening time.Time
		monday        time.Time
		label         string
	}{
		{
			name:          "utc-10",
			tz:            "Pacific/Honolulu",
			sevenOnMonday: time.Date(2026, 11, 9, 17, 0, 0, 0, time.UTC),
			sundayEvening: time.Date(2026, 11, 9, 6, 0, 0, 0, time.UTC),
			monday:        time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC),
			label:         "Nov 2 – 8, 2026",
		},
		{
			name:          "utc+0",
			tz:            "UTC",
			sevenOnMonday: time.Date(2026, 11, 9, 7, 0, 0, 0, time.UTC),
			sundayEvening: time.Date(2026, 11, 8, 20, 0, 0, 0, time.UTC),
			monday:        time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC),
			label:         "Nov 2 – 8, 2026",
		},
		{
			name:          "utc+14",
			tz:            "Pacific/Kiritimati",
			sevenOnMonday: time.Date(2026, 11, 8, 17, 0, 0, 0, time.UTC),
			sundayEvening: time.Date(2026, 11, 8, 6, 0, 0, 0, time.UTC),
			monday:        time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC),
			label:         "Nov 2 – 8, 2026",
		},
		{
			name:          "dst-change",
			tz:            "Europe/Berlin",
			sevenOnMonday: time.Date(2026, 10, 26, 6, 0, 0, 0, time.UTC),
			sundayEvening: time.Date(2026, 10, 25, 22, 30, 0, 0, time.UTC),
			monday:        time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC),
			label:         "Oct 19 – 25, 2026",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx := testdb.BeginTx(t, "reports")
			rec := newRecordedHook()
			srv := httptest.NewServer(rec)
			defer srv.Close()

			alice := subscriber(t, tx, tc.tz, srv.URL+"/hook", tc.sundayEvening)

			got, err := SendWeeklyReports(context.Background(), tx, srv.Client(), tc.sevenOnMonday.Add(59*time.Minute), testBaseURL)
			if err != nil {
				t.Fatalf("SendWeeklyReports before 8: %v", err)
			}
			if len(got) != 0 || len(rec.calls["/hook"]) != 0 {
				t.Fatalf("expected no send before 8:00, got %#v calls=%d", got, len(rec.calls["/hook"]))
			}
			if loadWeeklyReportWeek(t, tx, alice.ID) != nil {
				t.Fatal("expected nil weekly_report_week before 8:00")
			}

			got, err = SendWeeklyReports(context.Background(), tx, srv.Client(), tc.sevenOnMonday.Add(time.Hour), testBaseURL)
			if err != nil {
				t.Fatalf("SendWeeklyReports at 8: %v", err)
			}
			if !reflect.DeepEqual(got, map[string]string{"alice": "sent"}) {
				t.Fatalf("report = %#v, want sent", got)
			}
			var payload struct {
				Embeds []Embed `json:"embeds"`
			}
			if err := json.Unmarshal(rec.calls["/hook"][0], &payload); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if payload.Embeds[0].Description != tc.label {
				t.Fatalf("description = %q, want %q", payload.Embeds[0].Description, tc.label)
			}
			if payload.Embeds[0].Fields[1].Value != "1 (none the week before)" {
				t.Fatalf("listens = %q", payload.Embeds[0].Fields[1].Value)
			}
			assertDateEqual(t, loadWeeklyReportWeek(t, tx, alice.ID), tc.monday)
		})
	}
}

func TestARunHoursLateStillSendsOnceThatMonday(t *testing.T) {
	tx := testdb.BeginTx(t, "reports")
	rec := newRecordedHook()
	srv := httptest.NewServer(rec)
	defer srv.Close()

	alice := subscriber(t, tx, "Europe/Berlin", srv.URL+"/hook", time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC))

	got, err := SendWeeklyReports(context.Background(), tx, srv.Client(), time.Date(2026, 11, 9, 12, 5, 0, 0, time.UTC), testBaseURL)
	if err != nil || !reflect.DeepEqual(got, map[string]string{"alice": "sent"}) {
		t.Fatalf("first run = (%#v, %v)", got, err)
	}
	for _, hour := range []int{13, 14, 22} {
		got, err := SendWeeklyReports(context.Background(), tx, srv.Client(), time.Date(2026, 11, 9, hour, 5, 0, 0, time.UTC), testBaseURL)
		if err != nil || len(got) != 0 {
			t.Fatalf("hour %d = (%#v, %v), want empty", hour, got, err)
		}
	}
	if len(rec.calls["/hook"]) != 1 {
		t.Fatalf("call count = %d, want 1", len(rec.calls["/hook"]))
	}
	assertDateEqual(t, loadWeeklyReportWeek(t, tx, alice.ID), time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC))
}

func TestTwoRunsInTheSameHourSendOnce(t *testing.T) {
	tx := testdb.BeginTx(t, "reports")
	rec := newRecordedHook()
	srv := httptest.NewServer(rec)
	defer srv.Close()

	subscriber(t, tx, "Europe/Berlin", srv.URL+"/hook", time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC))

	got, err := SendWeeklyReports(context.Background(), tx, srv.Client(), time.Date(2026, 11, 9, 7, 5, 0, 0, time.UTC), testBaseURL)
	if err != nil || !reflect.DeepEqual(got, map[string]string{"alice": "sent"}) {
		t.Fatalf("first run = (%#v, %v)", got, err)
	}
	got, err = SendWeeklyReports(context.Background(), tx, srv.Client(), time.Date(2026, 11, 9, 7, 40, 0, 0, time.UTC), testBaseURL)
	if err != nil || len(got) != 0 {
		t.Fatalf("second run = (%#v, %v), want empty", got, err)
	}
	if len(rec.calls["/hook"]) != 1 {
		t.Fatalf("call count = %d, want 1", len(rec.calls["/hook"]))
	}
}

func TestAPostDiscordRefusedIsTriedAgainTheNextHour(t *testing.T) {
	tx := testdb.BeginTx(t, "reports")
	rec := newRecordedHook()
	rec.status["/hook"] = []int{http.StatusInternalServerError, http.StatusNoContent}
	srv := httptest.NewServer(rec)
	defer srv.Close()

	alice := subscriber(t, tx, "UTC", srv.URL+"/hook", time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC))

	got, err := SendWeeklyReports(context.Background(), tx, srv.Client(), time.Date(2026, 11, 9, 8, 5, 0, 0, time.UTC), testBaseURL)
	if err != nil || !reflect.DeepEqual(got, map[string]string{"alice": "failed"}) {
		t.Fatalf("first run = (%#v, %v)", got, err)
	}
	if loadWeeklyReportWeek(t, tx, alice.ID) != nil {
		t.Fatal("expected nil weekly_report_week after failure")
	}

	got, err = SendWeeklyReports(context.Background(), tx, srv.Client(), time.Date(2026, 11, 9, 9, 5, 0, 0, time.UTC), testBaseURL)
	if err != nil || !reflect.DeepEqual(got, map[string]string{"alice": "sent"}) {
		t.Fatalf("second run = (%#v, %v)", got, err)
	}
	if len(rec.calls["/hook"]) != 2 {
		t.Fatalf("call count = %d, want 2", len(rec.calls["/hook"]))
	}
	assertDateEqual(t, loadWeeklyReportWeek(t, tx, alice.ID), time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC))
}

func TestOnlyMondaysSendAndTheNextMondaySendsTheNextWeek(t *testing.T) {
	tx := testdb.BeginTx(t, "reports")
	rec := newRecordedHook()
	srv := httptest.NewServer(rec)
	defer srv.Close()

	alice := subscriber(
		t, tx, "UTC", srv.URL+"/hook",
		time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC),
	)

	got, err := SendWeeklyReports(context.Background(), tx, srv.Client(), time.Date(2026, 11, 10, 9, 5, 0, 0, time.UTC), testBaseURL)
	if err != nil || len(got) != 0 {
		t.Fatalf("tuesday = (%#v, %v)", got, err)
	}
	got, err = SendWeeklyReports(context.Background(), tx, srv.Client(), time.Date(2026, 11, 15, 9, 5, 0, 0, time.UTC), testBaseURL)
	if err != nil || len(got) != 0 {
		t.Fatalf("sunday = (%#v, %v)", got, err)
	}
	if len(rec.calls["/hook"]) != 0 {
		t.Fatalf("expected 0 calls, got %d", len(rec.calls["/hook"]))
	}

	got, err = SendWeeklyReports(context.Background(), tx, srv.Client(), time.Date(2026, 11, 16, 8, 5, 0, 0, time.UTC), testBaseURL)
	if err != nil || !reflect.DeepEqual(got, map[string]string{"alice": "sent"}) {
		t.Fatalf("next monday = (%#v, %v)", got, err)
	}
	assertDateEqual(t, loadWeeklyReportWeek(t, tx, alice.ID), time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC))
}

func TestADatabaseErrorForOneUserSparesTheUsersAfterIt(t *testing.T) {
	tx := testdb.BeginTx(t, "reports")
	rec := newRecordedHook()
	srv := httptest.NewServer(rec)
	defer srv.Close()

	users := map[string]auth.User{}
	for _, name := range []string{"alice", "bob", "carol"} {
		u := addTestUser(t, tx, name, strPtr("UTC"), strPtr(srv.URL+"/"+name))
		insertListens(t, tx, u.ID, []seedListen{
			{artist: "Kavinsky", track: "Nightcall", playedAt: time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)},
		})
		users[name] = u
	}

	orig := buildWeeklyEmbed
	t.Cleanup(func() { buildWeeklyEmbed = orig })
	buildWeeklyEmbed = func(ctx context.Context, q db.Querier, user auth.User, now time.Time, baseURL string) (*Embed, error) {
		if user.Username == "bob" {
			var v int
			return nil, q.QueryRow(ctx, `SELECT 1 / 0`).Scan(&v)
		}
		return orig(ctx, q, user, now, baseURL)
	}

	report, err := SendWeeklyReports(context.Background(), tx, srv.Client(), time.Date(2026, 11, 9, 9, 5, 0, 0, time.UTC), testBaseURL)
	if err != nil {
		t.Fatalf("SendWeeklyReports: %v", err)
	}
	want := map[string]string{"alice": "sent", "bob": "failed", "carol": "sent"}
	if !reflect.DeepEqual(report, want) {
		t.Fatalf("report = %#v, want %#v", report, want)
	}
	if len(rec.calls["/alice"]) != 1 || len(rec.calls["/bob"]) != 0 || len(rec.calls["/carol"]) != 1 {
		t.Fatalf("calls: alice=%d bob=%d carol=%d", len(rec.calls["/alice"]), len(rec.calls["/bob"]), len(rec.calls["/carol"]))
	}
	assertDateEqual(t, loadWeeklyReportWeek(t, tx, users["alice"].ID), time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC))
	if loadWeeklyReportWeek(t, tx, users["bob"].ID) != nil {
		t.Fatal("expected nil weekly_report_week for bob")
	}
	assertDateEqual(t, loadWeeklyReportWeek(t, tx, users["carol"].ID), time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC))
}
