package httpapi

import (
	"context"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

const (
	testIndexHTML = `<!doctype html><html lang="en"><head><meta charset="utf-8" /><title>tidalwave</title>` +
		`<link href="/_app/immutable/entry/start.js" rel="modulepreload"></head>` +
		`<body><div id="app" style="display: contents"></div></body></html>`
	testShareToken = "TTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTT"
)

func seedOctoberShare(t *testing.T, q db.Querier, label *string, rangeFrom, rangeTo *time.Time, rangeKey *string, revokedAt *time.Time) int {
	t.Helper()
	alice := seedSocialUser(t, q, "alice", nil)
	outrun := "OutRun"
	discovery := "Discovery"
	hidden := "Hidden Album"
	seedSocialListen(t, q, alice, "Kavinsky", "Nightcall", &outrun, time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC))
	seedSocialListen(t, q, alice, "Kavinsky", "Roadgame", &outrun, time.Date(2026, 10, 3, 12, 0, 0, 0, time.UTC))
	seedSocialListen(t, q, alice, "Daft Punk", "Aerodynamic", &discovery, time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC))
	for i := 0; i < 5; i++ {
		seedSocialListen(t, q, alice, "Secret Band", "hidden "+string(rune('0'+i)), &hidden, time.Date(2026, 9, 1, i, 0, 0, 0, time.UTC))
	}
	_, err := q.Exec(context.Background(), `
		INSERT INTO album_art (artist, album, image_url) VALUES
		('Kavinsky', 'OutRun', 'https://img.test/outrun.jpg?a=1&b=2'),
		('Secret Band', 'Hidden Album', 'https://img.test/hidden.jpg')`)
	if err != nil {
		t.Fatalf("insert album_art: %v", err)
	}
	_, err = q.Exec(context.Background(), `
		INSERT INTO shares (share_token, user_id, label, range_from, range_to, range_key, revoked_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		testShareToken, alice, label, rangeFrom, rangeTo, rangeKey, revokedAt,
	)
	if err != nil {
		t.Fatalf("insert share: %v", err)
	}
	return alice
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(raw)
}

func TestSharePageFrontendShellAndPreviewTags(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	fe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, testIndexHTML)
	}))
	defer fe.Close()

	srv := newSocialServer(t, tx, map[string]string{
		"TIDALWAVE_FRONTEND_URL":    fe.URL,
		"TIDALWAVE_PUBLIC_BASE_URL": "https://tidalwave.example",
	}, fe.Client())

	lbl := `Trip "2026" <b>`
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	seedOctoberShare(t, tx, &lbl, &from, &to, nil, nil)

	resp := socialReq(t, srv, http.MethodGet, "/s/"+testShareToken, 0, nil, "", false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("content-type = %q", resp.Header.Get("Content-Type"))
	}
	if resp.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("cache-control = %q", resp.Header.Get("Cache-Control"))
	}

	body := readBody(t, resp)
	if !strings.Contains(body, `<div id="app" style="display: contents"></div>`) {
		t.Fatalf("missing shell app div")
	}
	escapedTitle := html.EscapeString(`alice's listening · Trip "2026" <b>`)
	if !strings.Contains(body, "<title>"+escapedTitle+" · tidalwave</title>") {
		t.Fatalf("missing escaped title in %s", body)
	}
	if strings.Contains(body, "<title>tidalwave</title>") {
		t.Fatalf("unreplaced default title")
	}
	for _, want := range []string{
		`<meta property="og:title" content="` + escapedTitle + `" />`,
		`<meta property="og:description" content="1 Oct 2026 to 31 Oct 2026 · 3 listens · Top artist: Kavinsky" />`,
		`<meta property="og:image" content="https://img.test/outrun.jpg?a=1&amp;b=2" />`,
		`<meta property="og:url" content="https://tidalwave.example/s/` + testShareToken + `" />`,
		`<meta property="og:site_name" content="tidalwave" />`,
		`<meta property="og:type" content="website" />`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in body", want)
		}
	}
	if strings.Index(body, "og:title") >= strings.Index(body, "</head>") {
		t.Errorf("og:title not before </head>")
	}
	if strings.Contains(body, "Secret Band") || strings.Contains(strings.ToLower(body), "hidden") || strings.Contains(body, "8 listens") {
		t.Errorf("leaked data outside share range")
	}
}

func TestSharePageRangeLabelsAndEmptyAndCoverFallback(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	fe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, testIndexHTML)
	}))
	defer fe.Close()

	srv := newSocialServer(t, tx, map[string]string{
		"TIDALWAVE_FRONTEND_URL":    fe.URL,
		"TIDALWAVE_PUBLIC_BASE_URL": "https://tidalwave.example",
	}, fe.Client())

	berlin := "Europe/Berlin"
	alice := seedSocialUser(t, tx, "alice", &berlin)
	now := time.Now().UTC()
	seedSocialListen(t, tx, alice, "Recent", "a", nil, now.Add(-48*time.Hour))
	seedSocialListen(t, tx, alice, "Old", "b", nil, now.Add(-400*24*time.Hour))
	seedSocialListen(t, tx, alice, "Old", "c", nil, now.Add(-401*24*time.Hour))

	r30 := "rolling_30d"
	r90 := "rolling_90d"
	thisYear := "this_year"
	since := time.Date(2026, 9, 30, 22, 0, 0, 0, time.UTC)
	until := time.Date(2026, 10, 31, 23, 0, 0, 0, time.UTC)
	emptyFrom := time.Date(2019, 12, 31, 23, 0, 0, 0, time.UTC)
	emptyTo := time.Date(2020, 1, 31, 23, 0, 0, 0, time.UTC)

	insertShare := func(tok string, rf, rt *time.Time, rk *string) {
		_, err := tx.Exec(context.Background(),
			`INSERT INTO shares (share_token, user_id, range_from, range_to, range_key) VALUES ($1, $2, $3, $4, $5)`,
			tok, alice, rf, rt, rk)
		if err != nil {
			t.Fatal(err)
		}
	}
	insertShare("AAA", nil, nil, nil)
	insertShare("BBB", nil, nil, &r30)
	insertShare("CCC", nil, nil, &thisYear)
	insertShare("DDD", &since, nil, nil)
	insertShare("EEE", nil, &until, nil)
	insertShare("FFF", &emptyFrom, &emptyTo, nil)
	insertShare("GGG", nil, nil, &r90)

	extractDesc := func(tok string) string {
		body := readBody(t, socialReq(t, srv, http.MethodGet, "/s/"+tok, 0, nil, "", false))
		const marker = `og:description" content="`
		i := strings.Index(body, marker)
		if i < 0 {
			t.Fatalf("no description in %s", body)
		}
		rest := body[i+len(marker):]
		return rest[:strings.IndexByte(rest, '"')]
	}

	if got := extractDesc("AAA"); got != "All time · 3 listens · Top artist: Old" {
		t.Errorf("AAA = %q", got)
	}
	if got := extractDesc("BBB"); got != "Last 30 days · 1 listen · Top artist: Recent" {
		t.Errorf("BBB = %q", got)
	}
	if got := extractDesc("GGG"); got != "Last 90 days · 1 listen · Top artist: Recent" {
		t.Errorf("GGG = %q", got)
	}
	if got := extractDesc("CCC"); !strings.HasPrefix(got, "This year · ") {
		t.Errorf("CCC = %q", got)
	}
	if got := extractDesc("DDD"); !strings.HasPrefix(got, "Since 1 Oct 2026 · ") {
		t.Errorf("DDD = %q", got)
	}
	if got := extractDesc("EEE"); !strings.HasPrefix(got, "Until 31 Oct 2026 · ") {
		t.Errorf("EEE = %q", got)
	}
	emptyBody := readBody(t, socialReq(t, srv, http.MethodGet, "/s/FFF", 0, nil, "", false))
	if !strings.Contains(emptyBody, `content="1 Jan 2020 to 31 Jan 2020 · 0 listens" />`) || strings.Contains(emptyBody, "og:image") || strings.Contains(emptyBody, "Top artist") {
		t.Errorf("empty share body = %s", emptyBody)
	}

	// Cover selection skips albums without image_url.
	bob := seedSocialUser(t, tx, "bob", nil)
	coverless := "Coverless"
	covered := "Covered"
	seedSocialListen(t, tx, bob, "A", "1", &coverless, time.Date(2026, 10, 2, 1, 0, 0, 0, time.UTC))
	seedSocialListen(t, tx, bob, "A", "2", &coverless, time.Date(2026, 10, 2, 2, 0, 0, 0, time.UTC))
	seedSocialListen(t, tx, bob, "B", "3", &covered, time.Date(2026, 10, 2, 3, 0, 0, 0, time.UTC))
	_, err := tx.Exec(context.Background(), `
		INSERT INTO album_art (artist, album, image_url) VALUES
		('A', 'Coverless', NULL),
		('B', 'Covered', 'https://img.test/covered.jpg')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(context.Background(), `INSERT INTO shares (share_token, user_id) VALUES ('COV', $1)`, bob)
	if err != nil {
		t.Fatal(err)
	}
	covBody := readBody(t, socialReq(t, srv, http.MethodGet, "/s/COV", 0, nil, "", false))
	if !strings.Contains(covBody, `<meta property="og:image" content="https://img.test/covered.jpg" />`) {
		t.Errorf("missing fallback cover in %s", covBody)
	}
}

func TestSharePageSubpathsRevokedCacheAndFallback(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	var calls atomic.Int32
	var fail atomic.Bool
	fe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if fail.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = io.WriteString(w, testIndexHTML)
	}))
	defer fe.Close()

	srv := newSocialServer(t, tx, map[string]string{
		"TIDALWAVE_FRONTEND_URL":    fe.URL,
		"TIDALWAVE_PUBLIC_BASE_URL": "https://tidalwave.example",
	}, fe.Client())
	now := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	srv.nowFunc = func() time.Time { return now }

	lbl := "October"
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	seedOctoberShare(t, tx, &lbl, &from, &to, nil, nil)

	// Subpaths get the same shell and og:url.
	subBody := readBody(t, socialReq(t, srv, http.MethodGet, "/s/"+testShareToken+"/artist?artist=Daft+Punk", 0, nil, "", false))
	if !strings.Contains(subBody, `<meta property="og:url" content="https://tidalwave.example/s/`+testShareToken+`/artist?artist=Daft+Punk" />`) {
		t.Fatalf("subpath og:url mismatch: %s", subBody)
	}

	// Fresh cache avoids re-fetching within 60s.
	now = now.Add(59 * time.Second)
	socialReq(t, srv, http.MethodGet, "/s/"+testShareToken+"/artists", 0, nil, "", false).Body.Close()
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}

	// Expired cache refetches.
	now = now.Add(2 * time.Second)
	socialReq(t, srv, http.MethodGet, "/s/"+testShareToken, 0, nil, "", false).Body.Close()
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2", calls.Load())
	}

	// Stale shell is served when frontend returns 502.
	fail.Store(true)
	now = now.Add(120 * time.Second)
	staleBody := readBody(t, socialReq(t, srv, http.MethodGet, "/s/"+testShareToken, 0, nil, "", false))
	if !strings.Contains(staleBody, `<div id="app" style="display: contents"></div>`) || !strings.Contains(staleBody, `property="og:title"`) {
		t.Fatalf("expected stale shell with tags: %s", staleBody)
	}

	// Unknown token gets 404 with plain shell.
	unknown := socialReq(t, srv, http.MethodGet, "/s/nothere", 0, nil, "", false)
	unknownBody := readBody(t, unknown)
	if unknown.StatusCode != http.StatusNotFound || unknownBody != testIndexHTML {
		t.Fatalf("unknown status=%d body=%q", unknown.StatusCode, unknownBody)
	}

	// Without a configured frontend, nothing is fetched and fallback redirects.
	srvNoFE := newSocialServer(t, tx, map[string]string{
		"TIDALWAVE_FRONTEND_URL":    "",
		"TIDALWAVE_PUBLIC_BASE_URL": "https://tidalwave.example",
	}, fe.Client())
	beforeCalls := calls.Load()
	fbResp := socialReq(t, srvNoFE, http.MethodGet, "/s/"+testShareToken+"/artist?artist=Daft+Punk&x=1", 0, nil, "", false)
	fbBody := readBody(t, fbResp)
	if fbResp.StatusCode != http.StatusOK || calls.Load() != beforeCalls {
		t.Fatalf("no-frontend status=%d calls delta=%d", fbResp.StatusCode, calls.Load()-beforeCalls)
	}
	if !strings.Contains(fbBody, `url=/?share=`+testShareToken+`&amp;page=artist&amp;artist=Daft+Punk&amp;x=1"`) {
		t.Fatalf("fallback redirect missing: %s", fbBody)
	}

	fbUnknown := socialReq(t, srvNoFE, http.MethodGet, "/s/nothere", 0, nil, "", false)
	fbUnknownBody := readBody(t, fbUnknown)
	if fbUnknown.StatusCode != http.StatusNotFound || strings.Contains(fbUnknownBody, "og:title") || !strings.Contains(fbUnknownBody, `url=/?share=nothere"`) {
		t.Fatalf("fallback unknown status=%d body=%s", fbUnknown.StatusCode, fbUnknownBody)
	}
}
