package stats

import (
	"context"
	"fmt"
	"math"
	"sort"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/spellings"
)

type ArtistItemKey struct {
	Artist string
	Item   string
}

type CompareListens struct {
	You     int `json:"you"`
	Partner int `json:"partner"`
}

type SharedArtist struct {
	Artist  string `json:"artist"`
	You     int    `json:"you"`
	Partner int    `json:"partner"`
}

type OnlyArtist struct {
	Artist string `json:"artist"`
	Count  int    `json:"count"`
}

type CompareResult struct {
	Overlap       *float64       `json:"overlap"`
	Listens       CompareListens `json:"listens"`
	SharedArtists int            `json:"shared_artists"`
	Shared        []SharedArtist `json:"shared"`
	OnlyYou       []OnlyArtist   `json:"only_you"`
	OnlyPartner   []OnlyArtist   `json:"only_partner"`
}

type SharedTrack struct {
	Track   string `json:"track"`
	Artist  string `json:"artist"`
	You     int    `json:"you"`
	Partner int    `json:"partner"`
}

type SharedAlbum struct {
	Album   string `json:"album"`
	Artist  string `json:"artist"`
	You     int    `json:"you"`
	Partner int    `json:"partner"`
}

type SharedGenre struct {
	Genre   string `json:"genre"`
	You     int    `json:"you"`
	Partner int    `json:"partner"`
}

func ArtistCounts(ctx context.Context, q db.Querier, scope Scope) (map[string]int, error) {
	var w db.WhereBuilder
	ApplyScope(&w, scope)
	rows, err := q.Query(ctx,
		`SELECT listens.artist, COUNT(*) FROM listens WHERE `+w.SQL()+` GROUP BY listens.artist`,
		w.Args()...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]int{}
	for rows.Next() {
		var artist string
		var n int
		if err := rows.Scan(&artist, &n); err != nil {
			return nil, err
		}
		out[artist] = n
	}
	return out, rows.Err()
}

func TrackCounts(ctx context.Context, q db.Querier, scope Scope) (map[ArtistItemKey]int, error) {
	var w db.WhereBuilder
	ApplyScope(&w, scope)
	rows, err := q.Query(ctx,
		`SELECT listens.artist, listens.track_title, COUNT(*) FROM listens WHERE `+w.SQL()+` GROUP BY listens.artist, listens.track_title`,
		w.Args()...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[ArtistItemKey]int{}
	for rows.Next() {
		var artist, track string
		var n int
		if err := rows.Scan(&artist, &track, &n); err != nil {
			return nil, err
		}
		out[ArtistItemKey{Artist: artist, Item: track}] = n
	}
	return out, rows.Err()
}

func AlbumCounts(ctx context.Context, q db.Querier, scope Scope) (map[ArtistItemKey]int, error) {
	var w db.WhereBuilder
	ApplyScope(&w, scope)
	rows, err := q.Query(ctx,
		`SELECT listens.artist, listens.album, COUNT(*) FROM listens WHERE `+w.SQL()+` AND listens.album IS NOT NULL GROUP BY listens.artist, listens.album`,
		w.Args()...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[ArtistItemKey]int{}
	for rows.Next() {
		var artist string
		var album *string
		var n int
		if err := rows.Scan(&artist, &album, &n); err != nil {
			return nil, err
		}
		if album != nil {
			out[ArtistItemKey{Artist: artist, Item: *album}] = n
		}
	}
	return out, rows.Err()
}

func GenreCounts(ctx context.Context, q db.Querier, scope Scope) (map[string]int, error) {
	var w db.WhereBuilder
	ApplyScope(&w, scope)
	sql := fmt.Sprintf(`SELECT UNNEST(artist_tags.tags[1:%d]) AS genre, COUNT(*)
		FROM listens
		JOIN artist_tags ON artist_tags.artist = listens.artist
		WHERE %s AND cardinality(artist_tags.tags) > 0
		GROUP BY genre`, GenreTags, w.SQL())

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]int{}
	for rows.Next() {
		var genre string
		var n int
		if err := rows.Scan(&genre, &n); err != nil {
			return nil, err
		}
		if genre != "" {
			out[genre] = n
		}
	}
	return out, rows.Err()
}

type spellingEntry struct {
	name  string
	count int
}

type pairEntry struct {
	artist string
	item   string
	count  int
}

func bySpelling(counts map[string]int) map[string]spellingEntry {
	groups := map[string][]spellingEntry{}
	for artist, n := range counts {
		if n > 0 {
			k := spellings.SpellingKey(artist)
			groups[k] = append(groups[k], spellingEntry{name: artist, count: n})
		}
	}
	out := make(map[string]spellingEntry, len(groups))
	for k, entries := range groups {
		best := entries[0]
		total := 0
		for _, e := range entries {
			total += e.count
			if e.count > best.count || (e.count == best.count && e.name < best.name) {
				best = e
			}
		}
		out[k] = spellingEntry{name: best.name, count: total}
	}
	return out
}

func byPairKey(counts map[ArtistItemKey]int) map[ArtistItemKey]pairEntry {
	groups := map[ArtistItemKey][]pairEntry{}
	for k, n := range counts {
		if n > 0 {
			pk := ArtistItemKey{
				Artist: spellings.SpellingKey(k.Artist),
				Item:   spellings.TrackKey(k.Item),
			}
			groups[pk] = append(groups[pk], pairEntry{artist: k.Artist, item: k.Item, count: n})
		}
	}
	out := make(map[ArtistItemKey]pairEntry, len(groups))
	for pk, entries := range groups {
		best := entries[0]
		total := 0
		for _, e := range entries {
			total += e.count
			if e.count > best.count ||
				(e.count == best.count && (e.artist < best.artist || (e.artist == best.artist && e.item < best.item))) {
				best = e
			}
		}
		out[pk] = pairEntry{artist: best.artist, item: best.item, count: total}
	}
	return out
}

func onlySide(side, other map[string]spellingEntry, limit int) []OnlyArtist {
	rows := []OnlyArtist{}
	for k, e := range side {
		if _, ok := other[k]; !ok {
			rows = append(rows, OnlyArtist{Artist: e.name, Count: e.count})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Count != rows[j].Count {
			return rows[i].Count > rows[j].Count
		}
		return rows[i].Artist < rows[j].Artist
	})
	if limit >= 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows
}

func Compare(you, partner map[string]int, limit int) CompareResult {
	mine := bySpelling(you)
	theirs := bySpelling(partner)

	totalYou := 0
	for _, e := range mine {
		totalYou += e.count
	}
	totalPartner := 0
	for _, e := range theirs {
		totalPartner += e.count
	}

	common := []string{}
	for k := range mine {
		if _, ok := theirs[k]; ok {
			common = append(common, k)
		}
	}

	var overlap *float64
	shared := []SharedArtist{}
	if totalYou > 0 && totalPartner > 0 {
		commonShare := func(k string) float64 {
			return math.Min(float64(mine[k].count)/float64(totalYou), float64(theirs[k].count)/float64(totalPartner))
		}
		sum := 0.0
		for _, k := range common {
			sum += commonShare(k)
		}
		overlap = &sum

		sort.Slice(common, func(i, j int) bool {
			si, sj := commonShare(common[i]), commonShare(common[j])
			if si != sj {
				return si > sj
			}
			ci := mine[common[i]].count + theirs[common[i]].count
			cj := mine[common[j]].count + theirs[common[j]].count
			if ci != cj {
				return ci > cj
			}
			return mine[common[i]].name < mine[common[j]].name
		})
		n := len(common)
		if limit >= 0 && n > limit {
			n = limit
		}
		shared = make([]SharedArtist, n)
		for i := 0; i < n; i++ {
			k := common[i]
			shared[i] = SharedArtist{
				Artist:  mine[k].name,
				You:     mine[k].count,
				Partner: theirs[k].count,
			}
		}
	}

	return CompareResult{
		Overlap:       overlap,
		Listens:       CompareListens{You: totalYou, Partner: totalPartner},
		SharedArtists: len(common),
		Shared:        shared,
		OnlyYou:       onlySide(mine, theirs, limit),
		OnlyPartner:   onlySide(theirs, mine, limit),
	}
}

type rankedPair struct {
	artist  string
	item    string
	you     int
	partner int
}

func comparePairs(you, partner map[ArtistItemKey]int, limit int) []rankedPair {
	mine := byPairKey(you)
	theirs := byPairKey(partner)

	totalYou := 0
	for _, e := range mine {
		totalYou += e.count
	}
	totalPartner := 0
	for _, e := range theirs {
		totalPartner += e.count
	}
	if totalYou == 0 || totalPartner == 0 {
		return []rankedPair{}
	}

	common := []ArtistItemKey{}
	for k := range mine {
		if _, ok := theirs[k]; ok {
			common = append(common, k)
		}
	}

	commonShare := func(k ArtistItemKey) float64 {
		return math.Min(float64(mine[k].count)/float64(totalYou), float64(theirs[k].count)/float64(totalPartner))
	}
	sort.Slice(common, func(i, j int) bool {
		si, sj := commonShare(common[i]), commonShare(common[j])
		if si != sj {
			return si > sj
		}
		ci := mine[common[i]].count + theirs[common[i]].count
		cj := mine[common[j]].count + theirs[common[j]].count
		if ci != cj {
			return ci > cj
		}
		if mine[common[i]].item != mine[common[j]].item {
			return mine[common[i]].item < mine[common[j]].item
		}
		return mine[common[i]].artist < mine[common[j]].artist
	})

	n := len(common)
	if limit >= 0 && n > limit {
		n = limit
	}
	out := make([]rankedPair, n)
	for i := 0; i < n; i++ {
		k := common[i]
		out[i] = rankedPair{
			artist:  mine[k].artist,
			item:    mine[k].item,
			you:     mine[k].count,
			partner: theirs[k].count,
		}
	}
	return out
}

func CompareTracks(you, partner map[ArtistItemKey]int, limit int) []SharedTrack {
	pairs := comparePairs(you, partner, limit)
	out := make([]SharedTrack, len(pairs))
	for i, p := range pairs {
		out[i] = SharedTrack{Track: p.item, Artist: p.artist, You: p.you, Partner: p.partner}
	}
	return out
}

func CompareAlbums(you, partner map[ArtistItemKey]int, limit int) []SharedAlbum {
	pairs := comparePairs(you, partner, limit)
	out := make([]SharedAlbum, len(pairs))
	for i, p := range pairs {
		out[i] = SharedAlbum{Album: p.item, Artist: p.artist, You: p.you, Partner: p.partner}
	}
	return out
}

func CompareGenres(you, partner map[string]int, limit int) []SharedGenre {
	totalYou := 0
	for _, n := range you {
		totalYou += n
	}
	totalPartner := 0
	for _, n := range partner {
		totalPartner += n
	}
	if totalYou == 0 || totalPartner == 0 {
		return []SharedGenre{}
	}

	common := []string{}
	for g, ny := range you {
		if ny > 0 && partner[g] > 0 {
			common = append(common, g)
		}
	}
	commonShare := func(g string) float64 {
		return math.Min(float64(you[g])/float64(totalYou), float64(partner[g])/float64(totalPartner))
	}
	sort.Slice(common, func(i, j int) bool {
		si, sj := commonShare(common[i]), commonShare(common[j])
		if si != sj {
			return si > sj
		}
		ci := you[common[i]] + partner[common[i]]
		cj := you[common[j]] + partner[common[j]]
		if ci != cj {
			return ci > cj
		}
		return common[i] < common[j]
	})

	n := len(common)
	if limit >= 0 && n > limit {
		n = limit
	}
	out := make([]SharedGenre, n)
	for i := 0; i < n; i++ {
		g := common[i]
		out[i] = SharedGenre{Genre: g, You: you[g], Partner: partner[g]}
	}
	return out
}
