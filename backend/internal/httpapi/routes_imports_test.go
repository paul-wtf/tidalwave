package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/paul-wtf/tidalwave/backend/internal/imports"
	"github.com/paul-wtf/tidalwave/backend/internal/stats"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func importsFixtureDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate caller")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "tests", "fixtures", "imports")
}

func readSpotifyFixture(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(importsFixtureDir(t), "Streaming_History_Audio_2021_0.json"))
	if err != nil {
		t.Fatalf("read spotify fixture: %v", err)
	}
	return raw
}

func buildListenBrainzZip(t *testing.T) []byte {
	t.Helper()
	root := filepath.Join(importsFixtureDir(t), "listenbrainz")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		w, err := zw.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	})
	if err != nil {
		t.Fatalf("walk listenbrainz fixture: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func newImportTestServer(t *testing.T, extra map[string]string) (*Server, *pgxpool.Pool, string) {
	t.Helper()
	pool, _ := testdb.OpenPool(t, socialPkgKey)
	dir := t.TempDir()
	cfg := map[string]string{"TIDALWAVE_IMPORT_DIR": dir}
	for k, v := range extra {
		cfg[k] = v
	}
	srv := newSocialServer(t, pool, cfg, nil)
	srv.RunImportFunc = func(importID int, path string, maxBytes int64) {
		imports.RunImport(context.Background(), pool, importID, path, maxBytes)
	}
	return srv, pool, dir
}

func seedPoolSocialUser(t *testing.T, pool *pgxpool.Pool, prefix string) int {
	t.Helper()
	id, _ := seedUniqueSocialUser(t, pool, prefix, nil)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, id)
	})
	return id
}

func uploadImport(t *testing.T, srv *Server, userID int, name string, data []byte, validate bool) *http.Response {
	t.Helper()
	return socialReq(t, srv, http.MethodPost, "/imports?filename="+name, userID, bytes.NewReader(data), "application/octet-stream", validate)
}

func TestImportsNeedALogin(t *testing.T) {
	srv, _, _ := newImportTestServer(t, nil)
	for _, tc := range [][2]string{
		{http.MethodGet, "/imports"},
		{http.MethodPost, "/imports?filename=a.json"},
		{http.MethodDelete, "/imports/1"},
	} {
		resp := socialReq(t, srv, tc[0], tc[1], 0, bytes.NewReader([]byte("[]")), "", false)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s = %d, want 401", tc[0], tc[1], resp.StatusCode)
		}
	}
}

func TestImportUploadSpotifyDuplicatesAndUndo(t *testing.T) {
	srv, pool, dir := newImportTestServer(t, nil)
	alice := seedPoolSocialUser(t, pool, "alice")
	bob := seedPoolSocialUser(t, pool, "bob")
	spotify := readSpotifyFixture(t)

	resp := uploadImport(t, srv, alice, "Streaming_History_Audio_2021_0.json", spotify, true)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("upload status = %d, want 202", resp.StatusCode)
	}
	started := decodeJSON[imports.SerializedImport](t, resp)
	if started.Status != "pending" || started.Filename != "Streaming_History_Audio_2021_0.json" {
		t.Fatalf("started = %+v", started)
	}

	doneResp := doJSONReq(t, srv, http.MethodGet, fmt.Sprintf("/imports/%d", started.ID), alice, nil, true)
	if doneResp.StatusCode != http.StatusOK {
		t.Fatalf("get import = %d, want 200", doneResp.StatusCode)
	}
	done := decodeJSON[imports.SerializedImport](t, doneResp)
	if done.Status != "done" || done.Read != 8 || done.Skipped != 3 || done.TooShort != 1 || done.Duplicates != 0 || done.Added != 4 {
		t.Fatalf("done = %+v", done)
	}
	if done.FirstPlayedAt == nil || *done.FirstPlayedAt != "2021-04-15T18:00:00+00:00" {
		t.Fatalf("first_played_at = %v", done.FirstPlayedAt)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("temp dir not cleaned: %v (%v)", entries, err)
	}

	// Second upload adds 0 and counts 4 duplicates.
	again := decodeJSON[imports.SerializedImport](t, uploadImport(t, srv, alice, "Streaming_History_Audio_2021_0.json", spotify, true))
	againDone := decodeJSON[imports.SerializedImport](t, doJSONReq(t, srv, http.MethodGet, fmt.Sprintf("/imports/%d", again.ID), alice, nil, true))
	if againDone.Added != 0 || againDone.Duplicates != 4 {
		t.Fatalf("second upload = %+v", againDone)
	}

	// Another user cannot view or undo Alice's import.
	r := doJSONReq(t, srv, http.MethodGet, fmt.Sprintf("/imports/%d", started.ID), bob, nil, false)
	r.Body.Close()
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("bob get = %d, want 404", r.StatusCode)
	}
	r = doJSONReq(t, srv, http.MethodDelete, fmt.Sprintf("/imports/%d", started.ID), bob, nil, false)
	r.Body.Close()
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("bob undo = %d, want 404", r.StatusCode)
	}

	// Undo removes listens.
	undoneResp := doJSONReq(t, srv, http.MethodDelete, fmt.Sprintf("/imports/%d", started.ID), alice, nil, true)
	if undoneResp.StatusCode != http.StatusOK {
		t.Fatalf("undo = %d, want 200", undoneResp.StatusCode)
	}
	undone := decodeJSON[imports.SerializedImport](t, undoneResp)
	if undone.Status != "undone" {
		t.Fatalf("undo status = %q", undone.Status)
	}
	top, err := stats.TopArtists(context.Background(), pool, stats.Scope{UserID: alice, TZ: "UTC"}, 10, nil, stats.SortListens)
	if err != nil || len(top) != 0 {
		t.Fatalf("top after undo = %+v (err=%v)", top, err)
	}
}

func TestImportListenBrainzZipAndListOrder(t *testing.T) {
	srv, pool, _ := newImportTestServer(t, nil)
	alice := seedPoolSocialUser(t, pool, "alice")

	lbResp := uploadImport(t, srv, alice, "listenbrainz_listener.zip", buildListenBrainzZip(t), true)
	lbStarted := decodeJSON[imports.SerializedImport](t, lbResp)
	lbDone := decodeJSON[imports.SerializedImport](t, doJSONReq(t, srv, http.MethodGet, fmt.Sprintf("/imports/%d", lbStarted.ID), alice, nil, true))
	if lbDone.Source == nil || *lbDone.Source != "listenbrainz" || lbDone.Added != 3 {
		t.Fatalf("listenbrainz done = %+v", lbDone)
	}

	badStarted := decodeJSON[imports.SerializedImport](t, uploadImport(t, srv, alice, "b.json", []byte("nonsense"), true))

	listed := decodeJSON[[]imports.SerializedImport](t, doJSONReq(t, srv, http.MethodGet, "/imports", alice, nil, true))
	if len(listed) != 2 || listed[0].ID != badStarted.ID || listed[1].ID != lbStarted.ID {
		t.Fatalf("listed order = %+v", listed)
	}
	if listed[0].Status != "failed" || listed[0].Error == nil || *listed[0].Error == "" {
		t.Fatalf("expected failed import with error: %+v", listed[0])
	}
}

type chunkedReader struct {
	chunks int
	chunk  []byte
}

func (c *chunkedReader) Read(p []byte) (int, error) {
	if c.chunks <= 0 {
		return 0, io.EOF
	}
	c.chunks--
	n := copy(p, c.chunk)
	return n, nil
}

func TestImportSizeLimitEmptyAndBusy(t *testing.T) {
	srv, pool, dir := newImportTestServer(t, map[string]string{
		"TIDALWAVE_IMPORT_MAX_BYTES": "100",
	})
	alice := seedPoolSocialUser(t, pool, "alice")

	// Declared Content-Length over limit -> 413.
	oversized := append(append([]byte("["), bytes.Repeat([]byte(" "), 200)...), ']')
	sized := uploadImport(t, srv, alice, "big.json", oversized, false)
	sized.Body.Close()
	if sized.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("sized over limit = %d, want 413", sized.StatusCode)
	}

	// Streamed without Content-Length over limit -> 413 and partial file cleaned up.
	req := httptest.NewRequest(http.MethodPost, "http://test/imports?filename=x.json", &chunkedReader{chunks: 10, chunk: bytes.Repeat([]byte(" "), 50)})
	req.ContentLength = -1
	req.AddCookie(authCookieFor(srv, alice))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("streamed over limit = %d, want 413", rec.Code)
	}

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("partial file left behind: %v (%v)", entries, err)
	}

	// Empty upload -> 422.
	empty := uploadImport(t, srv, alice, "empty.json", nil, false)
	empty.Body.Close()
	if empty.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("empty upload = %d, want 422", empty.StatusCode)
	}

	// Active import blocks second upload (409) and undo (409).
	running, err := imports.CreateImport(context.Background(), pool, alice, "running.json")
	if err != nil {
		t.Fatal(err)
	}
	busy := uploadImport(t, srv, alice, "next.json", []byte("[]"), false)
	busy.Body.Close()
	if busy.StatusCode != http.StatusConflict {
		t.Fatalf("busy upload = %d, want 409", busy.StatusCode)
	}
	undoBusy := doJSONReq(t, srv, http.MethodDelete, fmt.Sprintf("/imports/%d", running.ID), alice, nil, false)
	undoBusy.Body.Close()
	if undoBusy.StatusCode != http.StatusConflict {
		t.Fatalf("undo running = %d, want 409", undoBusy.StatusCode)
	}
}
