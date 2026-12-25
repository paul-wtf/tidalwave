package stats

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

type ArtistDetail struct {
	Artist                 string   `json:"artist"`
	Listens                int      `json:"listens"`
	Seconds                int      `json:"seconds"`
	UnknownDurationListens int      `json:"unknown_duration_listens"`
	Rank                   *int     `json:"rank"`
	FirstListen            string   `json:"first_listen"`
	LastListen             string   `json:"last_listen"`
	ImageURL               *string  `json:"image_url"`
	Tags                   []string `json:"tags"`
	Hours                  []int    `json:"hours"`
	Weekdays               []int    `json:"weekdays"`
}

type AlbumDetail struct {
	Artist                 string  `json:"artist"`
	Album                  string  `json:"album"`
	Listens                int     `json:"listens"`
	Seconds                int     `json:"seconds"`
	UnknownDurationListens int     `json:"unknown_duration_listens"`
	FirstListen            string  `json:"first_listen"`
	LastListen             string  `json:"last_listen"`
	ImageURL               *string `json:"image_url"`
	Year                   *int    `json:"year"`
	TrackCount             *int    `json:"track_count"`
	Hours                  []int   `json:"hours"`
	Weekdays               []int   `json:"weekdays"`
}

type TrackAlbum struct {
	Album    string  `json:"album"`
	Listens  int     `json:"listens"`
	ImageURL *string `json:"image_url"`
}

type TrackDetail struct {
	Artist                 string       `json:"artist"`
	Track                  string       `json:"track"`
	Album                  *string      `json:"album"`
	Listens                int          `json:"listens"`
	Seconds                int          `json:"seconds"`
	UnknownDurationListens int          `json:"unknown_duration_listens"`
	FirstListen            string       `json:"first_listen"`
	LastListen             string       `json:"last_listen"`
	ImageURL               *string      `json:"image_url"`
	DurationSec            *int         `json:"duration_sec"`
	Loved                  bool         `json:"loved"`
	Albums                 []TrackAlbum `json:"albums"`
	Hours                  []int        `json:"hours"`
	Weekdays               []int        `json:"weekdays"`
}

func entityTotals(ctx context.Context, q db.Querier, scope Scope, artist, album, track *string) (int, int, int, error) {
	var w db.WhereBuilder
	ApplyScope(&w, scope)
	ApplyEntity(&w, artist, album, track, nil)
	sql := `SELECT
		COUNT(*),
		COALESCE(SUM(listens.duration_sec), 0),
		COUNT(*) FILTER (WHERE listens.duration_sec IS NULL)
	FROM listens
	WHERE ` + w.SQL()
	var listens, seconds, unknown int
	err := q.QueryRow(ctx, sql, w.Args()...).Scan(&listens, &seconds, &unknown)
	return listens, seconds, unknown, err
}

func entitySpan(ctx context.Context, q db.Querier, scope Scope, artist, album, track *string) (*string, *string, error) {
	var w db.WhereBuilder
	ApplyBounded(&w, scope)
	ApplyEntity(&w, artist, album, track, nil)
	sql := `SELECT MIN(listens.played_at), MAX(listens.played_at) FROM listens WHERE ` + w.SQL()
	var first, last *time.Time
	if err := q.QueryRow(ctx, sql, w.Args()...).Scan(&first, &last); err != nil {
		return nil, nil, err
	}
	if first == nil || last == nil {
		return nil, nil, nil
	}
	f := ISOIn(*first, scope.TZ)
	l := ISOIn(*last, scope.TZ)
	return &f, &l, nil
}

func albumArtRow(ctx context.Context, q db.Querier, artist string, album *string) (*string, *int, error) {
	if album == nil {
		return nil, nil, nil
	}
	var imageURL *string
	var trackCount *int
	err := q.QueryRow(
		ctx,
		`SELECT image_url, track_count FROM album_art WHERE artist = $1 AND album = $2`,
		artist, *album,
	).Scan(&imageURL, &trackCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	return imageURL, trackCount, err
}

func GetArtistDetail(ctx context.Context, q db.Querier, scope Scope, artist string) (*ArtistDetail, error) {
	first, last, err := entitySpan(ctx, q, scope, &artist, nil, nil)
	if err != nil || first == nil {
		return nil, err
	}
	listens, seconds, unknown, err := entityTotals(ctx, q, scope, &artist, nil, nil)
	if err != nil {
		return nil, err
	}

	var rank *int
	if listens > 0 {
		var w db.WhereBuilder
		ApplyScope(&w, scope)
		listensArg := w.Arg(listens)
		artistArg := w.Arg(artist)
		sql := `SELECT COUNT(*) FROM (
			SELECT listens.artist, COUNT(*) AS n
			FROM listens
			WHERE ` + w.SQL() + `
			GROUP BY listens.artist
		) AS counts
		WHERE counts.n > ` + listensArg + ` OR (counts.n = ` + listensArg + ` AND counts.artist < ` + artistArg + `)`
		var ahead int
		if err := q.QueryRow(ctx, sql, w.Args()...).Scan(&ahead); err != nil {
			return nil, err
		}
		r := ahead + 1
		rank = &r
	}

	var coverW db.WhereBuilder
	coverSQL := ArtistCoverSubquery(&coverW, scope, &artist)
	var imageURL *string
	err = q.QueryRow(ctx, `SELECT image_url FROM (`+coverSQL+`) AS cover`, coverW.Args()...).Scan(&imageURL)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	tags := []string{}
	var rawTags []string
	err = q.QueryRow(ctx, `SELECT tags FROM artist_tags WHERE artist = $1`, artist).Scan(&rawTags)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if len(rawTags) > 5 {
		rawTags = rawTags[:5]
	}
	if len(rawTags) > 0 {
		tags = rawTags
	}

	hours, err := ListeningClock(ctx, q, scope, &artist, nil, nil)
	if err != nil {
		return nil, err
	}
	weekdays, err := ListeningWeekday(ctx, q, scope, &artist, nil, nil)
	if err != nil {
		return nil, err
	}

	return &ArtistDetail{
		Artist:                 artist,
		Listens:                listens,
		Seconds:                seconds,
		UnknownDurationListens: unknown,
		Rank:                   rank,
		FirstListen:            *first,
		LastListen:             *last,
		ImageURL:               imageURL,
		Tags:                   tags,
		Hours:                  hours,
		Weekdays:               weekdays,
	}, nil
}

func GetAlbumDetail(ctx context.Context, q db.Querier, scope Scope, artist, album string) (*AlbumDetail, error) {
	first, last, err := entitySpan(ctx, q, scope, &artist, &album, nil)
	if err != nil || first == nil {
		return nil, err
	}
	listens, seconds, unknown, err := entityTotals(ctx, q, scope, &artist, &album, nil)
	if err != nil {
		return nil, err
	}
	imageURL, trackCount, err := albumArtRow(ctx, q, artist, &album)
	if err != nil {
		return nil, err
	}

	var year *int
	err = q.QueryRow(ctx, `SELECT year FROM album_years WHERE artist = $1 AND album = $2`, artist, album).Scan(&year)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	hours, err := ListeningClock(ctx, q, scope, &artist, &album, nil)
	if err != nil {
		return nil, err
	}
	weekdays, err := ListeningWeekday(ctx, q, scope, &artist, &album, nil)
	if err != nil {
		return nil, err
	}

	return &AlbumDetail{
		Artist:                 artist,
		Album:                  album,
		Listens:                listens,
		Seconds:                seconds,
		UnknownDurationListens: unknown,
		FirstListen:            *first,
		LastListen:             *last,
		ImageURL:               imageURL,
		Year:                   year,
		TrackCount:             trackCount,
		Hours:                  hours,
		Weekdays:               weekdays,
	}, nil
}

func queryTrackAlbums(ctx context.Context, q db.Querier, scope Scope, artist, track string, bounded bool) ([]TrackAlbum, error) {
	var w db.WhereBuilder
	if bounded {
		ApplyBounded(&w, scope)
	} else {
		ApplyScope(&w, scope)
	}
	ApplyEntity(&w, &artist, nil, &track, nil)
	w.Add("listens.album IS NOT NULL")

	sql := `SELECT listens.album, COUNT(*) AS cnt, album_art.image_url
		FROM listens
		LEFT OUTER JOIN album_art ON album_art.artist = listens.artist AND album_art.album = listens.album
		WHERE ` + w.SQL() + `
		GROUP BY listens.album, album_art.image_url
		ORDER BY cnt DESC, listens.album ASC`

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []TrackAlbum{}
	for rows.Next() {
		var ta TrackAlbum
		if err := rows.Scan(&ta.Album, &ta.Listens, &ta.ImageURL); err != nil {
			return nil, err
		}
		out = append(out, ta)
	}
	return out, rows.Err()
}

func GetTrackDetail(ctx context.Context, q db.Querier, scope Scope, artist, track string) (*TrackDetail, error) {
	first, last, err := entitySpan(ctx, q, scope, &artist, nil, &track)
	if err != nil || first == nil {
		return nil, err
	}
	listens, seconds, unknown, err := entityTotals(ctx, q, scope, &artist, nil, &track)
	if err != nil {
		return nil, err
	}

	albums, err := queryTrackAlbums(ctx, q, scope, artist, track, false)
	if err != nil {
		return nil, err
	}
	if len(albums) == 0 {
		albums, err = queryTrackAlbums(ctx, q, scope, artist, track, true)
		if err != nil {
			return nil, err
		}
	}

	var album *string
	var imageURL *string
	if len(albums) > 0 {
		a := albums[0].Album
		album = &a
	}
	for _, a := range albums {
		if a.ImageURL != nil {
			imageURL = a.ImageURL
			break
		}
	}

	var durationSec *int
	err = q.QueryRow(
		ctx,
		`SELECT duration_sec FROM track_durations WHERE artist = $1 AND track_title = $2`,
		artist, track,
	).Scan(&durationSec)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if durationSec == nil {
		var w db.WhereBuilder
		ApplyBounded(&w, scope)
		ApplyEntity(&w, &artist, nil, &track, nil)
		if err := q.QueryRow(ctx, `SELECT MAX(listens.duration_sec) FROM listens WHERE `+w.SQL(), w.Args()...).Scan(&durationSec); err != nil {
			return nil, err
		}
	}

	var loved bool
	{
		var w db.WhereBuilder
		ApplyBounded(&w, scope)
		ApplyEntity(&w, &artist, nil, &track, nil)
		if err := q.QueryRow(ctx, `SELECT COALESCE(BOOL_OR(listens.loved), false) FROM listens WHERE `+w.SQL(), w.Args()...).Scan(&loved); err != nil {
			return nil, err
		}
	}

	hours, err := ListeningClock(ctx, q, scope, &artist, nil, &track)
	if err != nil {
		return nil, err
	}
	weekdays, err := ListeningWeekday(ctx, q, scope, &artist, nil, &track)
	if err != nil {
		return nil, err
	}

	return &TrackDetail{
		Artist:                 artist,
		Track:                  track,
		Album:                  album,
		Listens:                listens,
		Seconds:                seconds,
		UnknownDurationListens: unknown,
		FirstListen:            *first,
		LastListen:             *last,
		ImageURL:               imageURL,
		DurationSec:            durationSec,
		Loved:                  loved,
		Albums:                 albums,
		Hours:                  hours,
		Weekdays:               weekdays,
	}, nil
}
