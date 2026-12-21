package stats

import (
	"context"
	"strings"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

const SearchLimit = 5

type SearchArtist struct {
	Artist   string  `json:"artist"`
	Count    int     `json:"count"`
	ImageURL *string `json:"image_url"`
}

type SearchAlbum struct {
	Album    string  `json:"album"`
	Artist   string  `json:"artist"`
	Count    int     `json:"count"`
	ImageURL *string `json:"image_url"`
}

type SearchTrack struct {
	Track  string `json:"track"`
	Artist string `json:"artist"`
	Count  int    `json:"count"`
}

type SearchResults struct {
	Artists []SearchArtist `json:"artists"`
	Albums  []SearchAlbum  `json:"albums"`
	Tracks  []SearchTrack  `json:"tracks"`
}

func inRangeFilter(w *db.WhereBuilder, scope Scope) string {
	var conds []string
	if scope.Since != nil {
		conds = append(conds, "listens.played_at >= "+w.Arg(*scope.Since))
	}
	if scope.Until != nil {
		conds = append(conds, "listens.played_at < "+w.Arg(*scope.Until))
	}
	if len(conds) == 0 {
		return "TRUE"
	}
	return strings.Join(conds, " AND ")
}

func Search(ctx context.Context, q db.Querier, scope Scope, query string) (SearchResults, error) {
	res := SearchResults{
		Artists: []SearchArtist{},
		Albums:  []SearchAlbum{},
		Tracks:  []SearchTrack{},
	}
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return res, nil
	}
	pattern := "%" + EscapeLike(trimmed) + "%"

	coverScope := scope
	coverScope.Since = scope.Floor
	coverScope.Until = scope.Ceiling

	{
		var w db.WhereBuilder
		inRange := inRangeFilter(&w, scope)
		coverSQL := ArtistCoverSubquery(&w, coverScope, nil)
		ApplyBounded(&w, scope)
		w.Add(`listens.artist ILIKE ? ESCAPE '\'`, pattern)
		limitArg := w.Arg(SearchLimit)

		sql := `SELECT listens.artist, COUNT(*) FILTER (WHERE ` + inRange + `) AS in_range, cover.image_url
			FROM listens
			LEFT OUTER JOIN (` + coverSQL + `) AS cover ON cover.artist = listens.artist
			WHERE ` + w.SQL() + `
			GROUP BY listens.artist, cover.image_url
			ORDER BY in_range DESC, COUNT(*) DESC, listens.artist ASC
			LIMIT ` + limitArg

		rows, err := q.Query(ctx, sql, w.Args()...)
		if err != nil {
			return SearchResults{}, err
		}
		for rows.Next() {
			var a SearchArtist
			if err := rows.Scan(&a.Artist, &a.Count, &a.ImageURL); err != nil {
				rows.Close()
				return SearchResults{}, err
			}
			res.Artists = append(res.Artists, a)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return SearchResults{}, err
		}
		rows.Close()
	}

	{
		var w db.WhereBuilder
		inRange := inRangeFilter(&w, scope)
		ApplyBounded(&w, scope)
		w.Add(`listens.album ILIKE ? ESCAPE '\'`, pattern)
		limitArg := w.Arg(SearchLimit)

		sql := `SELECT listens.album, listens.artist, COUNT(*) FILTER (WHERE ` + inRange + `) AS in_range, album_art.image_url
			FROM listens
			LEFT OUTER JOIN album_art ON album_art.artist = listens.artist AND album_art.album = listens.album
			WHERE ` + w.SQL() + `
			GROUP BY listens.album, listens.artist, album_art.image_url
			ORDER BY in_range DESC, COUNT(*) DESC, listens.album ASC, listens.artist ASC
			LIMIT ` + limitArg

		rows, err := q.Query(ctx, sql, w.Args()...)
		if err != nil {
			return SearchResults{}, err
		}
		for rows.Next() {
			var a SearchAlbum
			if err := rows.Scan(&a.Album, &a.Artist, &a.Count, &a.ImageURL); err != nil {
				rows.Close()
				return SearchResults{}, err
			}
			res.Albums = append(res.Albums, a)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return SearchResults{}, err
		}
		rows.Close()
	}

	{
		var w db.WhereBuilder
		inRange := inRangeFilter(&w, scope)
		ApplyBounded(&w, scope)
		w.Add(`listens.track_title ILIKE ? ESCAPE '\'`, pattern)
		limitArg := w.Arg(SearchLimit)

		sql := `SELECT listens.track_title, listens.artist, COUNT(*) FILTER (WHERE ` + inRange + `) AS in_range
			FROM listens
			WHERE ` + w.SQL() + `
			GROUP BY listens.track_title, listens.artist
			ORDER BY in_range DESC, COUNT(*) DESC, listens.track_title ASC, listens.artist ASC
			LIMIT ` + limitArg

		rows, err := q.Query(ctx, sql, w.Args()...)
		if err != nil {
			return SearchResults{}, err
		}
		for rows.Next() {
			var t SearchTrack
			if err := rows.Scan(&t.Track, &t.Artist, &t.Count); err != nil {
				rows.Close()
				return SearchResults{}, err
			}
			res.Tracks = append(res.Tracks, t)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return SearchResults{}, err
		}
		rows.Close()
	}

	return res, nil
}
