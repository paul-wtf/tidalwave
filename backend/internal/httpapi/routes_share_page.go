package httpapi

import (
	"context"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/stats"
)

const (
	shellTTL        = 60 * time.Second
	shellTimeout    = 5 * time.Second
	coverCandidates = 5
)

var movingLabels = map[string]string{
	"rolling_7d":   "Last 7 days",
	"rolling_30d":  "Last 30 days",
	"rolling_90d":  "Last 90 days",
	"rolling_365d": "Last 365 days",
	"this_week":    "This week",
	"this_month":   "This month",
	"this_year":    "This year",
}

type frontendShellCache struct {
	fetchedAt time.Time
	body      string
}

type shareRecord struct {
	UserID    int
	Label     *string
	RangeFrom *time.Time
	RangeTo   *time.Time
	RangeKey  *string
}

func (s *Server) frontendShell(ctx context.Context) (string, bool) {
	if s.Settings.FrontendURL == "" {
		return "", false
	}
	now := s.now()

	s.shellMu.Lock()
	cached := s.shellCache
	if cached != nil && now.Sub(cached.fetchedAt) < shellTTL {
		body := cached.body
		s.shellMu.Unlock()
		return body, true
	}
	s.shellMu.Unlock()

	reqCtx, cancel := context.WithTimeout(ctx, shellTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, strings.TrimRight(s.Settings.FrontendURL, "/")+"/index.html", nil)
	if err != nil {
		if cached != nil {
			return cached.body, true
		}
		return "", false
	}
	resp, err := s.HTTPClient.Do(req)
	if err != nil {
		if cached != nil {
			return cached.body, true
		}
		return "", false
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if cached != nil {
			return cached.body, true
		}
		return "", false
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		if cached != nil {
			return cached.body, true
		}
		return "", false
	}
	body := string(raw)

	s.shellMu.Lock()
	s.shellCache = &frontendShellCache{fetchedAt: s.now(), body: body}
	s.shellMu.Unlock()
	return body, true
}

func formatDay(moment time.Time, tz string) string {
	loc, err := time.LoadLocation(tz)
	if err != nil || loc == nil {
		loc = time.UTC
	}
	return moment.In(loc).Format("2 Jan 2006")
}

func shareRangeText(share shareRecord, tz string) string {
	if share.RangeKey != nil {
		if label, ok := movingLabels[*share.RangeKey]; ok {
			return label
		}
		return *share.RangeKey
	}
	var first, last string
	if share.RangeFrom != nil {
		first = formatDay(*share.RangeFrom, tz)
	}
	if share.RangeTo != nil {
		// range_to is exclusive, so the last day shown is the one just before it.
		last = formatDay(share.RangeTo.Add(-time.Microsecond), tz)
	}
	if first != "" && last != "" {
		return first + " to " + last
	}
	if first != "" {
		return "Since " + first
	}
	if last != "" {
		return "Until " + last
	}
	return "All time"
}

func formatWithCommas(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
	}
	for i := rem; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func (s *Server) previewTags(ctx context.Context, share shareRecord, owner *auth.User, pageURL string) (string, string, error) {
	tz := owner.TimezoneOrUTC()
	floor, ceiling := stats.ShareBounds(share.RangeKey, share.RangeFrom, share.RangeTo, tz, s.now().UTC())
	scope := stats.Scope{
		UserID:  share.UserID,
		TZ:      tz,
		Since:   floor,
		Until:   ceiling,
		Floor:   floor,
		Ceiling: ceiling,
		Shared:  true,
	}

	listens, err := stats.TotalListens(ctx, s.DB, scope)
	if err != nil {
		return "", "", err
	}
	artists, err := stats.TopArtists(ctx, s.DB, scope, 1, nil, stats.SortListens)
	if err != nil {
		return "", "", err
	}
	albums, err := stats.TopAlbums(ctx, s.DB, scope, coverCandidates, nil, nil, nil, stats.SortListens)
	if err != nil {
		return "", "", err
	}

	title := owner.Username + "'s listening"
	if share.Label != nil && *share.Label != "" {
		title += " · " + *share.Label
	}

	listenWord := "listens"
	if listens == 1 {
		listenWord = "listen"
	}
	descParts := []string{
		shareRangeText(share, tz),
		fmt.Sprintf("%s %s", formatWithCommas(listens), listenWord),
	}
	if len(artists) > 0 {
		descParts = append(descParts, "Top artist: "+artists[0].Artist)
	}

	type metaTag struct {
		property string
		content  string
	}
	tags := []metaTag{
		{"og:site_name", "tidalwave"},
		{"og:type", "website"},
		{"og:title", title},
		{"og:description", strings.Join(descParts, " · ")},
		{"og:url", pageURL},
	}
	for _, a := range albums {
		if a.ImageURL != nil && *a.ImageURL != "" {
			tags = append(tags, metaTag{"og:image", *a.ImageURL})
			break
		}
	}

	var b strings.Builder
	for _, t := range tags {
		b.WriteString(`<meta property="`)
		b.WriteString(t.property)
		b.WriteString(`" content="`)
		b.WriteString(html.EscapeString(t.content))
		b.WriteString(`" />`)
	}
	b.WriteString(`<meta name="twitter:card" content="summary" />`)
	return html.EscapeString(title), b.String(), nil
}

func forwardTarget(token, rest, rawQuery string) string {
	target := "/?share=" + url.PathEscape(token)
	if rest != "" {
		target += "&page=" + url.PathEscape(rest)
	}
	if rawQuery != "" {
		target += "&" + rawQuery
	}
	return html.EscapeString(target)
}

func fallbackPage(tags, title, target string) string {
	return `<!doctype html><html lang="en"><head><meta charset="utf-8" />` +
		`<title>` + title + `</title>` + tags +
		`<meta http-equiv="refresh" content="0; url=` + target + `" /></head>` +
		`<body><a href="` + target + `">tidalwave</a></body></html>`
}

func writeHTMLPage(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func (s *Server) handleSharePage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	token := r.PathValue("token")
	rest := r.PathValue("rest")

	shell, hasShell := s.frontendShell(ctx)
	target := forwardTarget(token, rest, r.URL.RawQuery)
	plain := shell
	if !hasShell {
		plain = fallbackPage("", "tidalwave", target)
	}

	var share shareRecord
	err := s.DB.QueryRow(ctx, `
		SELECT user_id, label, range_from, range_to, range_key
		FROM shares
		WHERE share_token = $1 AND revoked_at IS NULL`,
		token,
	).Scan(&share.UserID, &share.Label, &share.RangeFrom, &share.RangeTo, &share.RangeKey)
	if err != nil {
		if db.IsNotFound(err) {
			writeHTMLPage(w, http.StatusNotFound, plain)
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	owner, err := auth.LoadUserByID(ctx, s.DB, share.UserID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if owner == nil {
		writeHTMLPage(w, http.StatusNotFound, plain)
		return
	}

	pageURL := strings.TrimRight(s.Settings.PublicBaseURL, "/") + r.URL.Path
	if r.URL.RawQuery != "" {
		pageURL += "?" + r.URL.RawQuery
	}

	title, tags, err := s.previewTags(ctx, share, owner, pageURL)
	if err != nil {
		slog.Error("share preview failed", "err", err)
		writeHTMLPage(w, http.StatusOK, plain)
		return
	}

	fullTitle := title + " · tidalwave"
	if !hasShell {
		writeHTMLPage(w, http.StatusOK, fallbackPage(tags, fullTitle, target))
		return
	}
	page := strings.Replace(shell, "<title>tidalwave</title>", "<title>"+fullTitle+"</title>", 1)
	page = strings.Replace(page, "</head>", tags+"</head>", 1)
	writeHTMLPage(w, http.StatusOK, page)
}
