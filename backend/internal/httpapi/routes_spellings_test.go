package httpapi

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/stats"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func TestSpellingsRequireLogin(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)

	for _, tc := range [][2]string{
		{http.MethodGet, "/merges"},
		{http.MethodPost, "/merges"},
		{http.MethodDelete, "/merges?canonical=x"},
		{http.MethodGet, "/merges/albums"},
		{http.MethodPost, "/merges/albums"},
		{http.MethodDelete, "/merges/albums?artist=a&canonical=x"},
		{http.MethodGet, "/merges/tracks"},
		{http.MethodPost, "/merges/tracks"},
		{http.MethodDelete, "/merges/tracks?artist=a&canonical=x"},
	} {
		resp := doJSONReq(t, srv, tc[0], tc[1], 0, map[string]any{}, false)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s = %d, want 401", tc[0], tc[1], resp.StatusCode)
		}
	}
}

func TestArtistMergesWorkflow(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)
	alice := seedSocialUser(t, tx, "alice", nil)
	bob := seedSocialUser(t, tx, "bob", nil)

	t0 := time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC)
	for i, a := range []string{"The National", "The National", "National", "Sigur Ros", "Sigur Rós"} {
		seedSocialListen(t, tx, alice, a, fmt.Sprintf("t%d", i), nil, t0.Add(time.Duration(i)*time.Minute))
	}

	ov := decodeJSON[artistMergesOverview](t, doJSONReq(t, srv, http.MethodGet, "/merges", alice, nil, true))
	if len(ov.Merges) != 0 || len(ov.Suggestions) != 2 {
		t.Fatalf("unexpected initial overview: %+v", ov)
	}
	if ov.Suggestions[0].Listens != 3 || ov.Suggestions[0].Names[0].Artist != "The National" {
		t.Fatalf("unexpected first suggestion: %+v", ov.Suggestions[0])
	}

	// Accept suggestion.
	createdResp := doJSONReq(t, srv, http.MethodPost, "/merges", alice, map[string]any{
		"canonical": "The National",
		"variants":  []string{"National"},
	}, true)
	if createdResp.StatusCode != http.StatusCreated {
		t.Fatalf("create merge status = %d, want 201", createdResp.StatusCode)
	}
	created := decodeJSON[artistMergesOverview](t, createdResp)
	if len(created.Merges) != 1 || created.Merges[0].Canonical != "The National" || created.Merges[0].Listens != 3 {
		t.Fatalf("unexpected created merges: %+v", created.Merges)
	}

	// Verify stats reflect merged artist.
	top, err := stats.TopArtists(t.Context(), tx, stats.Scope{UserID: alice, TZ: "UTC"}, 10, nil, stats.SortListens)
	if err != nil {
		t.Fatal(err)
	}
	if top[0].Artist != "The National" || top[0].Count != 3 {
		t.Fatalf("top artists after merge = %+v", top)
	}

	// Invalid merge returns 422.
	invalid := doJSONReq(t, srv, http.MethodPost, "/merges", alice, map[string]any{
		"canonical": "The National",
		"variants":  []string{"The National"},
	}, false)
	errBody := decodeJSON[ErrorBody](t, invalid)
	if invalid.StatusCode != http.StatusUnprocessableEntity || errBody.Detail != "Pick at least one other spelling" {
		t.Fatalf("invalid merge = %d %+v", invalid.StatusCode, errBody)
	}

	// Another user cannot undo Alice's merge.
	bobDel := doJSONReq(t, srv, http.MethodDelete, "/merges?canonical=The+National", bob, nil, false)
	bobDel.Body.Close()
	if bobDel.StatusCode != http.StatusNotFound {
		t.Fatalf("bob undo = %d, want 404", bobDel.StatusCode)
	}

	// Undo nonexistent merge returns 404.
	missing := doJSONReq(t, srv, http.MethodDelete, "/merges?canonical=Nobody", alice, nil, false)
	missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("missing undo = %d, want 404", missing.StatusCode)
	}

	// Merge a second variant then undo one variant, then all.
	seedSocialListen(t, tx, alice, "the national", "t9", nil, t0.Add(9*time.Minute))
	r2 := doJSONReq(t, srv, http.MethodPost, "/merges", alice, map[string]any{
		"canonical": "The National",
		"variants":  []string{"National", "the national"},
	}, true)
	r2.Body.Close()

	oneResp := doJSONReq(t, srv, http.MethodDelete, "/merges?canonical=The+National&variant=National", alice, nil, true)
	if oneResp.StatusCode != http.StatusOK {
		t.Fatalf("undo one = %d, want 200", oneResp.StatusCode)
	}
	one := decodeJSON[artistMergesOverview](t, oneResp)
	if len(one.Merges) != 1 || len(one.Merges[0].Variants) != 1 || one.Merges[0].Variants[0].Artist != "the national" {
		t.Fatalf("after undo one: %+v", one.Merges)
	}

	restResp := doJSONReq(t, srv, http.MethodDelete, "/merges?canonical=The+National", alice, nil, true)
	rest := decodeJSON[artistMergesOverview](t, restResp)
	if len(rest.Merges) != 0 {
		t.Fatalf("after undo all: %+v", rest.Merges)
	}
}

func TestAlbumAndTrackMergesRoutes(t *testing.T) {
	tx := testdb.BeginTx(t, socialPkgKey)
	srv := newSocialServer(t, tx, nil, nil)
	alice := seedSocialUser(t, tx, "alice", nil)

	t0 := time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC)
	alb1 := "OK Computer"
	alb2 := "OK Computer (Remastered)"
	seedSocialListen(t, tx, alice, "Radiohead", "Airbag", &alb1, t0)
	seedSocialListen(t, tx, alice, "Radiohead", "Airbag (Remastered)", &alb2, t0.Add(time.Minute))

	// Albums
	albOv := decodeJSON[scopedMergesOverview](t, doJSONReq(t, srv, http.MethodGet, "/merges/albums", alice, nil, true))
	if len(albOv.Suggestions) != 1 {
		t.Fatalf("album suggestions = %+v", albOv.Suggestions)
	}
	albCreated := doJSONReq(t, srv, http.MethodPost, "/merges/albums", alice, map[string]any{
		"artist":    "Radiohead",
		"canonical": alb1,
		"variants":  []string{alb2},
	}, true)
	if albCreated.StatusCode != http.StatusCreated {
		t.Fatalf("album merge create = %d, want 201", albCreated.StatusCode)
	}
	albAfter := decodeJSON[scopedMergesOverview](t, albCreated)
	if len(albAfter.Merges) != 1 || albAfter.Merges[0].Canonical != alb1 {
		t.Fatalf("album merges = %+v", albAfter.Merges)
	}
	albDel := doJSONReq(t, srv, http.MethodDelete, "/merges/albums?artist=Radiohead&canonical=OK+Computer", alice, nil, true)
	if albDel.StatusCode != http.StatusOK {
		t.Fatalf("album unmerge = %d, want 200", albDel.StatusCode)
	}
	albDel.Body.Close()

	// Tracks
	trkOv := decodeJSON[scopedMergesOverview](t, doJSONReq(t, srv, http.MethodGet, "/merges/tracks", alice, nil, true))
	if len(trkOv.Suggestions) != 1 {
		t.Fatalf("track suggestions = %+v", trkOv.Suggestions)
	}
	trkCreated := doJSONReq(t, srv, http.MethodPost, "/merges/tracks", alice, map[string]any{
		"artist":    "Radiohead",
		"canonical": "Airbag",
		"variants":  []string{"Airbag (Remastered)"},
	}, true)
	if trkCreated.StatusCode != http.StatusCreated {
		t.Fatalf("track merge create = %d, want 201", trkCreated.StatusCode)
	}
	trkAfter := decodeJSON[scopedMergesOverview](t, trkCreated)
	if len(trkAfter.Merges) != 1 || trkAfter.Merges[0].Canonical != "Airbag" {
		t.Fatalf("track merges = %+v", trkAfter.Merges)
	}
	trkDel := doJSONReq(t, srv, http.MethodDelete, "/merges/tracks?artist=Radiohead&canonical=Airbag", alice, nil, true)
	if trkDel.StatusCode != http.StatusOK {
		t.Fatalf("track unmerge = %d, want 200", trkDel.StatusCode)
	}
	trkDel.Body.Close()
}
