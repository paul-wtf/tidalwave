package enrich

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/paul-wtf/tidalwave/backend/internal/deezer"
	"github.com/paul-wtf/tidalwave/backend/internal/matching"
	"github.com/paul-wtf/tidalwave/backend/internal/musicbrainz"
)

var (
	_ RecordingSearch    = (*musicbrainz.MusicBrainzClient)(nil)
	_ ReleaseGroupSearch = (*musicbrainz.MusicBrainzClient)(nil)
	_ ArtistGenresClient = (*musicbrainz.MusicBrainzClient)(nil)
	_ TrackSearch        = (*deezer.DeezerClient)(nil)
	_ AlbumSearch        = (*deezer.DeezerClient)(nil)
)

func intPtr(v int) *int       { return &v }
func strPtr(v string) *string { return &v }

var testWanted = matching.WantedFor("Nova Rail", strPtr("Nova Rail"), "Glass Hour", strPtr("Glass Hour"))

type searchCall struct {
	artist string
	title  string
}

type fakeSearch struct {
	candidates []matching.TrackCandidate
	err        error
	calls      []searchCall
}

func (f *fakeSearch) SearchRecordings(_ context.Context, artist, title string) ([]matching.TrackCandidate, error) {
	return f.answer(artist, title)
}

func (f *fakeSearch) SearchTracks(_ context.Context, artist, title string) ([]matching.TrackCandidate, error) {
	return f.answer(artist, title)
}

func (f *fakeSearch) answer(artist, title string) ([]matching.TrackCandidate, error) {
	f.calls = append(f.calls, searchCall{artist: artist, title: title})
	if f.err != nil {
		return nil, f.err
	}
	return f.candidates, nil
}

func makeCand(opts ...func(*matching.TrackCandidate)) matching.TrackCandidate {
	c := matching.TrackCandidate{
		Title:       "Glass Hour",
		Artists:     []string{"Nova Rail"},
		Albums:      []string{"Glass Hour"},
		LengthSec:   intPtr(201),
		Score:       100,
		FullCredits: true,
	}
	for _, opt := range opts {
		opt(&c)
	}
	return c
}

func TestMusicBrainzAdapterUsesPickLength(t *testing.T) {
	client := &fakeSearch{
		candidates: []matching.TrackCandidate{
			makeCand(func(c *matching.TrackCandidate) {
				c.Artists = []string{"Somebody Else"}
				c.LengthSec = intPtr(999)
			}),
			makeCand(func(c *matching.TrackCandidate) {
				c.LengthSec = intPtr(201)
			}),
		},
	}

	got, err := NewMusicBrainzLengths(client).TrackLength(context.Background(), testWanted)
	if err != nil {
		t.Fatalf("TrackLength: %v", err)
	}
	if got == nil || *got != 201 {
		t.Fatalf("got %v, want 201", got)
	}
	wantCalls := []searchCall{{artist: "Nova Rail", title: "Glass Hour"}}
	if !reflect.DeepEqual(client.calls, wantCalls) {
		t.Errorf("calls = %+v, want %+v", client.calls, wantCalls)
	}
}

func TestMusicBrainzAdapterRateLimitIsUnavailable(t *testing.T) {
	client := &fakeSearch{err: musicbrainz.MusicBrainzRateLimited}
	_, err := NewMusicBrainzLengths(client).TrackLength(context.Background(), testWanted)
	if !errors.Is(err, ErrLookupUnavailable) {
		t.Fatalf("err = %v, want ErrLookupUnavailable", err)
	}
}

type busyFor struct {
	busyTitles map[string]bool
}

func (b *busyFor) SearchRecordings(_ context.Context, _, title string) ([]matching.TrackCandidate, error) {
	if b.busyTitles[title] {
		return nil, musicbrainz.MusicBrainzBusy
	}
	return []matching.TrackCandidate{
		makeCand(func(c *matching.TrackCandidate) { c.Title = title }),
	}, nil
}

func TestBusyMusicBrainzSkipsItemAndGoesOn(t *testing.T) {
	items := []matching.Wanted{
		matching.WantedFor("Nova Rail", strPtr("Nova Rail"), "One", nil),
		matching.WantedFor("Nova Rail", strPtr("Nova Rail"), "Two", nil),
		matching.WantedFor("Nova Rail", strPtr("Nova Rail"), "Three", nil),
	}
	type rec struct {
		title  string
		length *int
	}
	var recorded []rec
	lengths := NewMusicBrainzLengths(&busyFor{busyTitles: map[string]bool{"Two": true}})

	err := AskEach(context.Background(), "musicbrainz", items, lengths.TrackLength, func(_ context.Context, item matching.Wanted, length *int) error {
		recorded = append(recorded, rec{title: item.Title, length: length})
		return nil
	})
	if err != nil {
		t.Fatalf("AskEach: %v", err)
	}
	want := []rec{
		{title: "One", length: intPtr(201)},
		{title: "Three", length: intPtr(201)},
	}
	if !reflect.DeepEqual(recorded, want) {
		t.Fatalf("recorded = %+v, want %+v", recorded, want)
	}
}

func TestMusicBrainzBusyThreeTimesInARowEndsTheRun(t *testing.T) {
	items := []matching.Wanted{
		matching.WantedFor("Nova Rail", strPtr("Nova Rail"), "A", nil),
		matching.WantedFor("Nova Rail", strPtr("Nova Rail"), "B", nil),
		matching.WantedFor("Nova Rail", strPtr("Nova Rail"), "C", nil),
		matching.WantedFor("Nova Rail", strPtr("Nova Rail"), "D", nil),
	}
	var recorded []string
	lengths := NewMusicBrainzLengths(&busyFor{busyTitles: map[string]bool{"A": true, "B": true, "C": true}})

	err := AskEach(context.Background(), "musicbrainz", items, lengths.TrackLength, func(_ context.Context, item matching.Wanted, _ *int) error {
		recorded = append(recorded, item.Title)
		return nil
	})
	if err != nil {
		t.Fatalf("AskEach: %v", err)
	}
	if len(recorded) != 0 {
		t.Fatalf("recorded = %+v, want empty", recorded)
	}
}

type fakeAlbums struct {
	groups []musicbrainz.ReleaseGroupHit
	albums []deezer.AlbumHit
	err    error
}

func (f *fakeAlbums) SearchReleaseGroups(_ context.Context, _, _ string) ([]musicbrainz.ReleaseGroupHit, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.groups, nil
}

func (f *fakeAlbums) SearchAlbums(_ context.Context, _, _ string) ([]deezer.AlbumHit, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.albums, nil
}

func TestMusicBrainzCoversTakeCAAFrontOfMatchingGroup(t *testing.T) {
	archiveSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead || r.URL.Path != "/front.jpg" {
			t.Errorf("unexpected archive request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer archiveSrv.Close()

	caaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead || r.URL.Path != "/release-group/rg-good/front-250" {
			t.Errorf("unexpected CAA request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Location", archiveSrv.URL+"/front.jpg")
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	defer caaSrv.Close()

	groups := []musicbrainz.ReleaseGroupHit{
		{ID: "rg-bad", Title: "One", Artists: []string{"Somebody Else"}, ReleaseID: strPtr("r0")},
		{ID: "rg-good", Title: "One (Deluxe)", Artists: []string{"B"}, ReleaseID: strPtr("r1")},
	}
	covers := NewMusicBrainzCovers(&fakeAlbums{groups: groups}, caaSrv.Client(), WithCAAURL(caaSrv.URL))

	found, err := covers.AlbumCover(context.Background(), "A", strPtr("A, B"), "One")
	if err != nil {
		t.Fatalf("AlbumCover: %v", err)
	}
	want := &matching.AlbumInfo{
		ImageURL: strPtr(caaSrv.URL + "/release-group/rg-good/front-250"),
		MBID:     strPtr("r1"),
	}
	if !reflect.DeepEqual(found, want) {
		t.Fatalf("found = %+v, want %+v", found, want)
	}
}

func TestMusicBrainzCoversWithoutCAAImageStillGiveRelease(t *testing.T) {
	caaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead || r.URL.Path != "/release-group/rg/front-250" {
			t.Errorf("unexpected CAA request %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer caaSrv.Close()

	groups := []musicbrainz.ReleaseGroupHit{
		{ID: "rg", Title: "One", Artists: []string{"A"}, ReleaseID: strPtr("r1")},
	}
	covers := NewMusicBrainzCovers(&fakeAlbums{groups: groups}, caaSrv.Client(), WithCAAURL(caaSrv.URL))

	found, err := covers.AlbumCover(context.Background(), "A", nil, "One")
	if err != nil {
		t.Fatalf("AlbumCover: %v", err)
	}
	want := &matching.AlbumInfo{ImageURL: nil, MBID: strPtr("r1")}
	if !reflect.DeepEqual(found, want) {
		t.Fatalf("found = %+v, want %+v", found, want)
	}
}

func TestMusicBrainzCoversNoneWithoutMatchAndRateLimitUnavailable(t *testing.T) {
	covers := NewMusicBrainzCovers(&fakeAlbums{}, &http.Client{})
	found, err := covers.AlbumCover(context.Background(), "A", nil, "One")
	if err != nil {
		t.Fatalf("AlbumCover: %v", err)
	}
	if found != nil {
		t.Fatalf("found = %+v, want nil", found)
	}

	limited := NewMusicBrainzCovers(&fakeAlbums{err: musicbrainz.MusicBrainzRateLimited}, &http.Client{})
	_, err = limited.AlbumCover(context.Background(), "A", nil, "One")
	if !errors.Is(err, ErrLookupUnavailable) {
		t.Fatalf("err = %v, want ErrLookupUnavailable", err)
	}
}

func TestDeezerCoversTakeFirstMatchingAlbum(t *testing.T) {
	albums := []deezer.AlbumHit{
		{Title: "One", Artist: "Somebody Else", CoverURL: strPtr("https://dz/x.jpg")},
		{Title: "One", Artist: "A", CoverURL: strPtr("https://dz/one.jpg")},
	}

	found, err := NewDeezerCovers(&fakeAlbums{albums: albums}).AlbumCover(context.Background(), "A", nil, "One")
	if err != nil {
		t.Fatalf("AlbumCover: %v", err)
	}
	want := &matching.AlbumInfo{ImageURL: strPtr("https://dz/one.jpg")}
	if !reflect.DeepEqual(found, want) {
		t.Fatalf("found = %+v, want %+v", found, want)
	}

	none, err := NewDeezerCovers(&fakeAlbums{albums: albums[:1]}).AlbumCover(context.Background(), "A", nil, "One")
	if err != nil {
		t.Fatalf("AlbumCover: %v", err)
	}
	if none != nil {
		t.Fatalf("none = %+v, want nil", none)
	}
}

type fakeGenresClient struct {
	data  map[string][]matching.WeightedTag
	calls []string
}

func (f *fakeGenresClient) ArtistGenres(_ context.Context, name string) ([]matching.WeightedTag, bool, error) {
	f.calls = append(f.calls, name)
	tags, ok := f.data[name]
	if !ok {
		return nil, false, nil
	}
	return tags, true, nil
}

func TestMusicBrainzGenresUseFirstOfJoinedArtists(t *testing.T) {
	client := &fakeGenresClient{
		data: map[string][]matching.WeightedTag{
			"Nova Rail": {
				{Name: "Hardstyle", Weight: 100},
				{Name: "edm", Weight: 10},
			},
		},
	}
	genres := NewMusicBrainzGenres(client)

	got, err := genres.ArtistGenres(context.Background(), "Nova Rail, Kite Sun")
	if err != nil {
		t.Fatalf("ArtistGenres: %v", err)
	}
	if !reflect.DeepEqual(got, []string{"hardstyle"}) {
		t.Fatalf("got = %v, want [hardstyle]", got)
	}
	if !reflect.DeepEqual(client.calls, []string{"Nova Rail, Kite Sun", "Nova Rail"}) {
		t.Errorf("calls = %v, want [Nova Rail, Kite Sun, Nova Rail]", client.calls)
	}

	client.calls = nil
	got, err = genres.ArtistGenres(context.Background(), "Unknown")
	if err != nil {
		t.Fatalf("ArtistGenres: %v", err)
	}
	if got != nil {
		t.Fatalf("got = %v, want nil", got)
	}
	if !reflect.DeepEqual(client.calls, []string{"Unknown"}) {
		t.Errorf("calls = %v, want [Unknown]", client.calls)
	}
}

func TestMusicBrainzGenresPreferArtistWhoseNameHasComma(t *testing.T) {
	client := &fakeGenresClient{
		data: map[string][]matching.WeightedTag{
			"Earth, Wind & Fire": {{Name: "funk", Weight: 100}},
			"Earth":              {{Name: "drone", Weight: 100}},
		},
	}
	got, err := NewMusicBrainzGenres(client).ArtistGenres(context.Background(), "Earth, Wind & Fire")
	if err != nil {
		t.Fatalf("ArtistGenres: %v", err)
	}
	if !reflect.DeepEqual(got, []string{"funk"}) {
		t.Fatalf("got = %v, want [funk]", got)
	}
}

func TestDeezerAdapterUsesPickLengthAndRateLimit(t *testing.T) {
	client := &fakeSearch{
		candidates: []matching.TrackCandidate{
			makeCand(func(c *matching.TrackCandidate) {
				c.FullCredits = false
				c.LengthSec = intPtr(205)
			}),
		},
	}
	got, err := NewDeezerLengths(client).TrackLength(context.Background(), testWanted)
	if err != nil {
		t.Fatalf("TrackLength: %v", err)
	}
	if got == nil || *got != 205 {
		t.Fatalf("got %v, want 205", got)
	}

	limited := &fakeSearch{err: deezer.DeezerRateLimited}
	_, err = NewDeezerLengths(limited).TrackLength(context.Background(), testWanted)
	if !errors.Is(err, ErrLookupUnavailable) {
		t.Fatalf("err = %v, want ErrLookupUnavailable", err)
	}
}
