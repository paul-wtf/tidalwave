package httpapi

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func seedAccountData(t *testing.T, q db.Querier) (*auth.User, *auth.User) {
	t.Helper()
	alice := seedUser(t, q, "alice", nil)
	bob := seedUser(t, q, "bob", nil)

	insertListen(t, q, alice.ID, seedListenInput{
		Artist:      "Kavinsky",
		Track:       "Nightcall",
		Album:       strPtr("OutRun"),
		PlayedAt:    time.Date(2026, 10, 2, 20, 15, 0, 0, time.UTC),
		TrackMBID:   strPtr("11111111-1111-1111-1111-111111111111"),
		ArtistMBID:  strPtr("22222222-2222-2222-2222-222222222222"),
		AlbumMBID:   strPtr("33333333-3333-3333-3333-333333333333"),
		DurationSec: intPtr(258),
		Source:      "lastfm",
		Loved:       true,
	})
	insertListen(t, q, alice.ID, seedListenInput{
		Artist:    "Sigur Rós",
		ArtistRaw: "Sigur Ros",
		Track:     `Say "hi", twice`,
		PlayedAt:  time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC),
		Source:    "spotify",
	})
	insertListen(t, q, bob.ID, seedListenInput{
		Artist:   "Bob's band",
		Track:    "private",
		PlayedAt: time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC),
	})
	return alice, bob
}

func TestExportAuthAndValidation(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	alice, _ := seedAccountData(t, tx)

	if _, r, _ := doReq(t, srv, http.MethodGet, "/auth/export?format=csv", nil, nil, nil); r.StatusCode != http.StatusUnauthorized {
		t.Errorf("unauth export = %d, want 401", r.StatusCode)
	}
	headers := map[string]string{"Cookie": sessionCookieHeader(srv, alice.ID)}
	req, resp, _ := doReq(t, srv, http.MethodGet, "/auth/export?format=xml", nil, headers, nil)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("bad format = %d, want 422", resp.StatusCode)
	}
	testdb.ValidateResponse(t, req, resp)

	if _, r, _ := doReq(t, srv, http.MethodGet, "/auth/export?format=json&part=merges", nil, headers, nil); r.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("json+merges = %d, want 422", r.StatusCode)
	}
}

func TestExportCSVAndJSON(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	alice, _ := seedAccountData(t, tx)
	headers := map[string]string{"Cookie": sessionCookieHeader(srv, alice.ID)}

	_, csvResp, csvRaw := doReq(t, srv, http.MethodGet, "/auth/export?format=csv", nil, headers, nil)
	if csvResp.StatusCode != http.StatusOK {
		t.Fatalf("csv status = %d", csvResp.StatusCode)
	}
	if !strings.HasPrefix(csvResp.Header.Get("Content-Type"), "text/csv") {
		t.Errorf("content-type = %q", csvResp.Header.Get("Content-Type"))
	}
	if got := csvResp.Header.Get("Content-Disposition"); got != `attachment; filename="tidalwave-alice.csv"` {
		t.Errorf("content-disposition = %q", got)
	}
	rows, err := csv.NewReader(strings.NewReader(string(csvRaw))).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	wantRows := [][]string{
		{"played_at", "artist", "track", "album", "track_mbid", "artist_mbid", "album_mbid",
			"duration_sec", "artist_raw", "track_title_raw", "album_raw", "source", "loved"},
		{"2026-10-01T08:00:00+00:00", "Sigur Rós", `Say "hi", twice`, "", "", "", "", "",
			"Sigur Ros", `Say "hi", twice`, "", "spotify", "False"},
		{"2026-10-02T20:15:00+00:00", "Kavinsky", "Nightcall", "OutRun",
			"11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222",
			"33333333-3333-3333-3333-333333333333", "258", "Kavinsky", "Nightcall", "OutRun",
			"lastfm", "True"},
	}
	if !reflect.DeepEqual(rows, wantRows) {
		t.Fatalf("csv rows =\n%#v\nwant\n%#v", rows, wantRows)
	}

	req, jsonResp, jsonRaw := doReq(t, srv, http.MethodGet, "/auth/export?format=json", nil, headers, nil)
	if jsonResp.StatusCode != http.StatusOK {
		t.Fatalf("json status = %d", jsonResp.StatusCode)
	}
	testdb.ValidateResponse(t, req, jsonResp)
	if jsonResp.Header.Get("Content-Type") != "application/json" {
		t.Errorf("json content-type = %q", jsonResp.Header.Get("Content-Type"))
	}
	if got := jsonResp.Header.Get("Content-Disposition"); got != `attachment; filename="tidalwave-alice.json"` {
		t.Errorf("json content-disposition = %q", got)
	}
	body := decodeJSONMap(t, jsonRaw)
	listens, ok := body["listens"].([]any)
	if !ok || len(listens) != 2 {
		t.Fatalf("listens = %#v", body["listens"])
	}
	first := listens[0].(map[string]any)
	if first["played_at"] != "2026-10-01T08:00:00+00:00" || first["artist"] != "Sigur Rós" || first["album"] != nil || first["loved"] != false {
		t.Errorf("first listen = %#v", first)
	}
	second := listens[1].(map[string]any)
	if second["track"] != "Nightcall" || second["duration_sec"] != float64(258) || second["loved"] != true {
		t.Errorf("second listen = %#v", second)
	}
}

func TestExportEmptyAndMultiBatch(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	empty := seedUser(t, tx, "empty", nil)
	headers := map[string]string{"Cookie": sessionCookieHeader(srv, empty.ID)}

	_, _, raw := doReq(t, srv, http.MethodGet, "/auth/export?format=json", nil, headers, nil)
	var doc map[string][]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal empty export: %v", err)
	}
	for _, k := range []string{"listens", "merges", "album_merges", "track_merges"} {
		if v, ok := doc[k]; !ok || v == nil || len(v) != 0 {
			t.Errorf("key %q = %#v, want empty non-nil slice", k, v)
		}
	}
	_, _, csvRaw := doReq(t, srv, http.MethodGet, "/auth/export?format=csv", nil, headers, nil)
	if lines := strings.Split(strings.TrimSpace(string(csvRaw)), "\n"); len(lines) != 1 {
		t.Errorf("empty csv lines = %d, want 1", len(lines))
	}

	origBatch := exportBatchSize
	exportBatchSize = 2
	t.Cleanup(func() { exportBatchSize = origBatch })

	many := seedUser(t, tx, "many", nil)
	for i := range 5 {
		insertListen(t, tx, many.ID, seedListenInput{
			Artist:   "A",
			Track:    "t" + string(rune('0'+i)),
			PlayedAt: time.Date(2026, 10, 1, 0, i, 0, 0, time.UTC),
		})
	}
	manyHeaders := map[string]string{"Cookie": sessionCookieHeader(srv, many.ID)}
	_, _, jRaw := doReq(t, srv, http.MethodGet, "/auth/export?format=json", nil, manyHeaders, nil)
	jListens := decodeJSONMap(t, jRaw)["listens"].([]any)
	if len(jListens) != 5 {
		t.Fatalf("multi-batch json listens = %d, want 5", len(jListens))
	}
	for i, item := range jListens {
		want := "t" + string(rune('0'+i))
		if item.(map[string]any)["track"] != want {
			t.Errorf("json[%d] = %v, want %s", i, item.(map[string]any)["track"], want)
		}
	}
	_, _, cRaw := doReq(t, srv, http.MethodGet, "/auth/export?format=csv", nil, manyHeaders, nil)
	cRows, _ := csv.NewReader(strings.NewReader(string(cRaw))).ReadAll()
	if len(cRows) != 6 {
		t.Fatalf("multi-batch csv rows = %d, want 6", len(cRows))
	}
	for i := range 5 {
		want := "t" + string(rune('0'+i))
		if cRows[i+1][2] != want {
			t.Errorf("csv[%d] = %q, want %q", i, cRows[i+1][2], want)
		}
	}
}

func TestExportMergesJSONAndCSV(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	alice, bob := seedAccountData(t, tx)
	ctx := context.Background()

	insertMerge := func(uid int, variant, canonical string, at time.Time) {
		if _, err := tx.Exec(ctx, `
			INSERT INTO artist_merges (user_id, variant, canonical, created_at)
			VALUES ($1, $2, $3, $4)`, uid, variant, canonical, at); err != nil {
			t.Fatalf("insert merge: %v", err)
		}
	}
	insertMerge(alice.ID, "Sigur Ros", "Sigur Rós", time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC))
	insertMerge(alice.ID, "Kavinksy", "Kavinsky", time.Date(2026, 10, 6, 9, 0, 0, 0, time.UTC))
	insertMerge(bob.ID, "Bobs band", "Bob's band", time.Date(2026, 10, 6, 9, 0, 0, 0, time.UTC))

	headers := map[string]string{"Cookie": sessionCookieHeader(srv, alice.ID)}
	_, _, jRaw := doReq(t, srv, http.MethodGet, "/auth/export?format=json", nil, headers, nil)
	body := decodeJSONMap(t, jRaw)
	merges := body["merges"].([]any)
	if len(merges) != 2 {
		t.Fatalf("merges len = %d, want 2", len(merges))
	}
	m0 := merges[0].(map[string]any)
	m1 := merges[1].(map[string]any)
	if m0["variant"] != "Kavinksy" || m0["canonical"] != "Kavinsky" || m0["merged_at"] != "2026-10-06T09:00:00+00:00" {
		t.Errorf("merge[0] = %#v", m0)
	}
	if m1["variant"] != "Sigur Ros" || m1["canonical"] != "Sigur Rós" || m1["merged_at"] != "2026-10-05T09:00:00+00:00" {
		t.Errorf("merge[1] = %#v", m1)
	}

	_, mResp, mRaw := doReq(t, srv, http.MethodGet, "/auth/export?format=csv&part=merges", nil, headers, nil)
	if mResp.StatusCode != http.StatusOK {
		t.Fatalf("merges csv status = %d", mResp.StatusCode)
	}
	if got := mResp.Header.Get("Content-Disposition"); got != `attachment; filename="tidalwave-alice-merges.csv"` {
		t.Errorf("content-disposition = %q", got)
	}
	rows, err := csv.NewReader(strings.NewReader(string(mRaw))).ReadAll()
	if err != nil {
		t.Fatalf("parse merges csv: %v", err)
	}
	want := [][]string{
		{"variant", "canonical", "merged_at"},
		{"Kavinksy", "Kavinsky", "2026-10-06T09:00:00+00:00"},
		{"Sigur Ros", "Sigur Rós", "2026-10-05T09:00:00+00:00"},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("merges csv = %#v, want %#v", rows, want)
	}
}

func TestDeleteAccountRemovesOnlyOwnData(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	alice, bob := seedAccountData(t, tx)
	ctx := context.Background()

	if _, err := srv.DB.Exec(ctx, `INSERT INTO shares (share_token, user_id) VALUES ($1, $2), ($3, $4)`,
		strings.Repeat("A", 43), alice.ID, strings.Repeat("B", 43), bob.ID); err != nil {
		t.Fatalf("insert shares: %v", err)
	}
	if _, err := srv.DB.Exec(ctx, `INSERT INTO album_art (artist, album, image_url) VALUES ('Kavinsky', 'OutRun', 'https://img/outrun.jpg')`); err != nil {
		t.Fatalf("insert album_art: %v", err)
	}
	if _, err := srv.DB.Exec(ctx, `INSERT INTO track_durations (artist, track_title, duration_sec) VALUES ('Kavinsky', 'Nightcall', 258)`); err != nil {
		t.Fatalf("insert track_durations: %v", err)
	}

	if _, r, _ := doReq(t, srv, http.MethodDelete, "/auth/me", nil, nil, nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth delete = %d, want 401", r.StatusCode)
	}

	aliceHeaders := map[string]string{"Cookie": sessionCookieHeader(srv, alice.ID)}
	req, resp, _ := doReq(t, srv, http.MethodDelete, "/auth/me", nil, aliceHeaders, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", resp.StatusCode)
	}
	testdb.ValidateResponse(t, req, resp)
	if !cookieCleared(resp, auth.CookieName) {
		t.Errorf("expected session cookie cleared")
	}

	var count int
	_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE id = $1`, alice.ID).Scan(&count)
	if count != 0 {
		t.Errorf("alice still in users")
	}
	_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM listens WHERE user_id = $1`, alice.ID).Scan(&count)
	if count != 0 {
		t.Errorf("alice listens not deleted")
	}
	_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM listens WHERE user_id = $1`, bob.ID).Scan(&count)
	if count != 1 {
		t.Errorf("bob listens = %d, want 1", count)
	}
	_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM shares WHERE user_id = $1`, bob.ID).Scan(&count)
	if count != 1 {
		t.Errorf("bob shares = %d, want 1", count)
	}
	_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM album_art`).Scan(&count)
	if count != 1 {
		t.Errorf("album_art = %d, want 1", count)
	}
	_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM track_durations`).Scan(&count)
	if count != 1 {
		t.Errorf("track_durations = %d, want 1", count)
	}

	if _, r, _ := doReq(t, srv, http.MethodGet, "/auth/me", nil, aliceHeaders, nil); r.StatusCode != http.StatusUnauthorized {
		t.Errorf("deleted user /auth/me = %d, want 401", r.StatusCode)
	}
}
