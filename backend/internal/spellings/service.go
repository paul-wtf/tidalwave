package spellings

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

const SuggestionLimit = 50

type MergeError struct {
	Message string
}

func (e *MergeError) Error() string {
	return e.Message
}

type ArtistCount struct {
	Artist  string `json:"artist"`
	Listens int    `json:"listens"`
}

type Merge struct {
	Canonical string        `json:"canonical"`
	Listens   int           `json:"listens"`
	Variants  []ArtistCount `json:"variants"`
}

type Suggestion struct {
	Names   []ArtistCount `json:"names"`
	Listens int           `json:"listens"`
}

type ScopedKey struct {
	Artist string
	Name   string
}

type ScopedNameCount struct {
	Name    string `json:"name"`
	Listens int    `json:"listens"`
}

type ScopedMerge struct {
	Artist    string            `json:"artist"`
	Canonical string            `json:"canonical"`
	Listens   int               `json:"listens"`
	Variants  []ScopedNameCount `json:"variants"`
}

type ScopedSuggestion struct {
	Artist  string            `json:"artist"`
	Names   []ScopedNameCount `json:"names"`
	Listens int               `json:"listens"`
}

func clean(names []string) []string {
	seen := make([]string, 0, len(names))
	set := make(map[string]struct{}, len(names))
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if _, ok := set[name]; ok {
			continue
		}
		set[name] = struct{}{}
		seen = append(seen, name)
	}
	return seen
}

func AliasMap(ctx context.Context, q db.Querier, userID int) (map[string]string, error) {
	rows, err := q.Query(ctx, `SELECT variant, canonical FROM artist_merges WHERE user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	aliases := map[string]string{}
	for rows.Next() {
		var variant, canonical string
		if err := rows.Scan(&variant, &canonical); err != nil {
			return nil, err
		}
		aliases[variant] = canonical
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return aliases, nil
}

func MergeSpellings(ctx context.Context, q db.Querier, userID int, canonical string, variants []string) error {
	canonical = strings.TrimSpace(canonical)
	if canonical == "" {
		return &MergeError{Message: "The name to merge into is empty"}
	}
	cleaned := clean(variants)
	wanted := make([]string, 0, len(cleaned))
	wantedSet := make(map[string]struct{}, len(cleaned))
	for _, v := range cleaned {
		if v == canonical {
			continue
		}
		wanted = append(wanted, v)
		wantedSet[v] = struct{}{}
	}
	if len(wanted) == 0 {
		return &MergeError{Message: "Pick at least one other spelling"}
	}

	aliases, err := AliasMap(ctx, q, userID)
	if err != nil {
		return err
	}
	if target, ok := aliases[canonical]; ok {
		return &MergeError{Message: fmt.Sprintf("%s is itself merged into %s", canonical, target)}
	}

	moved := make([]string, len(wanted))
	copy(moved, wanted)
	for v, c := range aliases {
		if _, inWanted := wantedSet[c]; inWanted {
			if _, already := wantedSet[v]; !already {
				moved = append(moved, v)
			}
		}
	}

	if _, err := q.Exec(ctx,
		`DELETE FROM artist_merges WHERE user_id = $1 AND variant = ANY($2)`,
		userID, moved,
	); err != nil {
		return err
	}
	if _, err := q.Exec(ctx,
		`INSERT INTO artist_merges (user_id, variant, canonical)
		 SELECT $1, v, $2 FROM unnest($3::text[]) AS v`,
		userID, canonical, moved,
	); err != nil {
		return err
	}
	if _, err := q.Exec(ctx,
		`UPDATE listens SET artist = $1 WHERE user_id = $2 AND artist_raw = ANY($3)`,
		canonical, userID, moved,
	); err != nil {
		return err
	}
	return copyLookups(ctx, q, moved, canonical)
}

func copyLookups(ctx context.Context, q db.Querier, variants []string, canonical string) error {
	if _, err := q.Exec(ctx, `
		INSERT INTO album_art (artist, album, image_url)
		SELECT $1, album, MAX(image_url)
		FROM album_art
		WHERE artist = ANY($2)
		GROUP BY album
		ON CONFLICT ON CONSTRAINT uq_album_art
		DO UPDATE SET image_url = COALESCE(album_art.image_url, EXCLUDED.image_url)`,
		canonical, variants,
	); err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO album_years (artist, album, year)
		SELECT $1, album, MIN(year)
		FROM album_years
		WHERE artist = ANY($2)
		GROUP BY album
		ON CONFLICT ON CONSTRAINT uq_album_year
		DO UPDATE SET year = COALESCE(album_years.year, EXCLUDED.year)`,
		canonical, variants,
	); err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO track_durations (artist, track_title, duration_sec)
		SELECT $1, track_title, MAX(duration_sec)
		FROM track_durations
		WHERE artist = ANY($2)
		GROUP BY track_title
		ON CONFLICT ON CONSTRAINT uq_track_duration
		DO UPDATE SET duration_sec = COALESCE(track_durations.duration_sec, EXCLUDED.duration_sec)`,
		canonical, variants,
	); err != nil {
		return err
	}

	var tagged []string
	err := q.QueryRow(ctx, `
		SELECT tags
		FROM artist_tags
		WHERE artist = ANY($1) AND cardinality(tags) > 0
		ORDER BY cardinality(tags) DESC
		LIMIT 1`,
		variants,
	).Scan(&tagged)
	if err != nil {
		if db.IsNotFound(err) {
			return nil
		}
		return err
	}
	_, err = q.Exec(ctx, `
		INSERT INTO artist_tags (artist, tags)
		VALUES ($1, $2)
		ON CONFLICT ON CONSTRAINT uq_artist_tags
		DO UPDATE SET tags = EXCLUDED.tags
		WHERE cardinality(artist_tags.tags) = 0`,
		canonical, tagged,
	)
	return err
}

func Unmerge(ctx context.Context, q db.Querier, userID int, canonical string, variant *string) (int, error) {
	var (
		sql  string
		args []any
	)
	if variant != nil {
		sql = `DELETE FROM artist_merges WHERE user_id = $1 AND canonical = $2 AND variant = $3 RETURNING variant`
		args = []any{userID, canonical, *variant}
	} else {
		sql = `DELETE FROM artist_merges WHERE user_id = $1 AND canonical = $2 RETURNING variant`
		args = []any{userID, canonical}
	}

	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return 0, err
	}
	var removed []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return 0, err
		}
		removed = append(removed, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()

	if len(removed) > 0 {
		if _, err := q.Exec(ctx,
			`UPDATE listens SET artist = artist_raw WHERE user_id = $1 AND artist_raw = ANY($2) AND artist = $3`,
			userID, removed, canonical,
		); err != nil {
			return 0, err
		}
	}
	return len(removed), nil
}

func listensByRaw(ctx context.Context, q db.Querier, userID int) (map[string]int, error) {
	rows, err := q.Query(ctx,
		`SELECT artist_raw, COUNT(*) FROM listens WHERE user_id = $1 GROUP BY artist_raw`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[string]int{}
	for rows.Next() {
		var raw string
		var n int
		if err := rows.Scan(&raw, &n); err != nil {
			return nil, err
		}
		counts[raw] = n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return counts, nil
}

func ListMerges(ctx context.Context, q db.Querier, userID int) ([]Merge, error) {
	aliases, err := AliasMap(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	if len(aliases) == 0 {
		return []Merge{}, nil
	}
	counts, err := listensByRaw(ctx, q, userID)
	if err != nil {
		return nil, err
	}

	groups := map[string][]string{}
	for variant, canonical := range aliases {
		groups[canonical] = append(groups[canonical], variant)
	}

	merges := make([]Merge, 0, len(groups))
	for canonical, variants := range groups {
		slices.SortFunc(variants, func(a, b string) int {
			if c := cmp.Compare(counts[b], counts[a]); c != 0 {
				return c
			}
			return cmp.Compare(a, b)
		})
		own := 0
		if _, isAlias := aliases[canonical]; !isAlias {
			own = counts[canonical]
		}
		total := own
		ranked := make([]ArtistCount, 0, len(variants))
		for _, v := range variants {
			n := counts[v]
			total += n
			ranked = append(ranked, ArtistCount{Artist: v, Listens: n})
		}
		merges = append(merges, Merge{
			Canonical: canonical,
			Listens:   total,
			Variants:  ranked,
		})
	}
	slices.SortFunc(merges, func(a, b Merge) int {
		if c := cmp.Compare(b.Listens, a.Listens); c != 0 {
			return c
		}
		return cmp.Compare(a.Canonical, b.Canonical)
	})
	return merges, nil
}

func Suggestions(ctx context.Context, q db.Querier, userID int, limit int) ([]Suggestion, error) {
	if limit <= 0 {
		limit = SuggestionLimit
	}
	rows, err := q.Query(ctx,
		`SELECT artist, COUNT(*) FROM listens WHERE user_id = $1 GROUP BY artist`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	groups := map[string][]ArtistCount{}
	for rows.Next() {
		var artist string
		var listens int
		if err := rows.Scan(&artist, &listens); err != nil {
			return nil, err
		}
		key := SpellingKey(artist)
		groups[key] = append(groups[key], ArtistCount{Artist: artist, Listens: listens})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	found := []Suggestion{}
	for _, names := range groups {
		if len(names) < 2 {
			continue
		}
		slices.SortFunc(names, func(a, b ArtistCount) int {
			if c := cmp.Compare(b.Listens, a.Listens); c != 0 {
				return c
			}
			return cmp.Compare(a.Artist, b.Artist)
		})
		total := 0
		for _, n := range names {
			total += n.Listens
		}
		found = append(found, Suggestion{Names: names, Listens: total})
	}
	slices.SortFunc(found, func(a, b Suggestion) int {
		if c := cmp.Compare(b.Listens, a.Listens); c != 0 {
			return c
		}
		return cmp.Compare(a.Names[0].Artist, b.Names[0].Artist)
	})
	if len(found) > limit {
		found = found[:limit]
	}
	return found, nil
}

func AlbumAliasMap(ctx context.Context, q db.Querier, userID int) (map[ScopedKey]string, error) {
	rows, err := q.Query(ctx,
		`SELECT artist, variant, canonical FROM album_merges WHERE user_id = $1`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	aliases := map[ScopedKey]string{}
	for rows.Next() {
		var artist, variant, canonical string
		if err := rows.Scan(&artist, &variant, &canonical); err != nil {
			return nil, err
		}
		aliases[ScopedKey{Artist: artist, Name: variant}] = canonical
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return aliases, nil
}

func TrackAliasMap(ctx context.Context, q db.Querier, userID int) (map[ScopedKey]string, error) {
	rows, err := q.Query(ctx,
		`SELECT artist, variant, canonical FROM track_merges WHERE user_id = $1`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	aliases := map[ScopedKey]string{}
	for rows.Next() {
		var artist, variant, canonical string
		if err := rows.Scan(&artist, &variant, &canonical); err != nil {
			return nil, err
		}
		aliases[ScopedKey{Artist: artist, Name: variant}] = canonical
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return aliases, nil
}

func MergeAlbums(ctx context.Context, q db.Querier, userID int, artist, canonical string, variants []string) error {
	artist = strings.TrimSpace(artist)
	canonical = strings.TrimSpace(canonical)
	if artist == "" || canonical == "" {
		return &MergeError{Message: "Artist and target album name are required"}
	}
	cleaned := clean(variants)
	wanted := make([]string, 0, len(cleaned))
	wantedSet := make(map[string]struct{}, len(cleaned))
	for _, v := range cleaned {
		if v == canonical {
			continue
		}
		wanted = append(wanted, v)
		wantedSet[v] = struct{}{}
	}
	if len(wanted) == 0 {
		return &MergeError{Message: "Pick at least one album edition to merge"}
	}

	aliases, err := AlbumAliasMap(ctx, q, userID)
	if err != nil {
		return err
	}
	if target, ok := aliases[ScopedKey{Artist: artist, Name: canonical}]; ok {
		return &MergeError{Message: fmt.Sprintf("%s is itself merged into %s", canonical, target)}
	}

	moved := make([]string, len(wanted))
	copy(moved, wanted)
	for k, c := range aliases {
		if k.Artist == artist {
			if _, inWanted := wantedSet[c]; inWanted {
				if _, already := wantedSet[k.Name]; !already {
					moved = append(moved, k.Name)
				}
			}
		}
	}

	if _, err := q.Exec(ctx,
		`DELETE FROM album_merges WHERE user_id = $1 AND artist = $2 AND variant = ANY($3)`,
		userID, artist, moved,
	); err != nil {
		return err
	}
	if _, err := q.Exec(ctx,
		`INSERT INTO album_merges (user_id, artist, variant, canonical)
		 SELECT $1, $2, v, $3 FROM unnest($4::text[]) AS v`,
		userID, artist, canonical, moved,
	); err != nil {
		return err
	}
	if _, err := q.Exec(ctx,
		`UPDATE listens SET album = $1 WHERE user_id = $2 AND artist = $3 AND album_raw = ANY($4)`,
		canonical, userID, artist, moved,
	); err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO album_art (artist, album, image_url, mbid, track_count)
		SELECT $1, $2, MAX(image_url), MAX(mbid), MAX(track_count)
		FROM album_art
		WHERE artist = $1 AND album = ANY($3)
		ON CONFLICT ON CONSTRAINT uq_album_art
		DO UPDATE SET
			image_url = COALESCE(album_art.image_url, EXCLUDED.image_url),
			mbid = COALESCE(album_art.mbid, EXCLUDED.mbid),
			track_count = COALESCE(album_art.track_count, EXCLUDED.track_count)`,
		artist, canonical, moved,
	); err != nil {
		return err
	}
	_, err = q.Exec(ctx, `
		INSERT INTO album_years (artist, album, year)
		SELECT $1, $2, MIN(year)
		FROM album_years
		WHERE artist = $1 AND album = ANY($3)
		ON CONFLICT ON CONSTRAINT uq_album_year
		DO UPDATE SET year = COALESCE(album_years.year, EXCLUDED.year)`,
		artist, canonical, moved,
	)
	return err
}

func UnmergeAlbum(ctx context.Context, q db.Querier, userID int, artist, canonical string, variant *string) (int, error) {
	var (
		sql  string
		args []any
	)
	if variant != nil {
		sql = `DELETE FROM album_merges WHERE user_id = $1 AND artist = $2 AND canonical = $3 AND variant = $4 RETURNING variant`
		args = []any{userID, artist, canonical, *variant}
	} else {
		sql = `DELETE FROM album_merges WHERE user_id = $1 AND artist = $2 AND canonical = $3 RETURNING variant`
		args = []any{userID, artist, canonical}
	}

	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return 0, err
	}
	var removed []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return 0, err
		}
		removed = append(removed, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()

	if len(removed) > 0 {
		if _, err := q.Exec(ctx,
			`UPDATE listens SET album = album_raw WHERE user_id = $1 AND artist = $2 AND album_raw = ANY($3) AND album = $4`,
			userID, artist, removed, canonical,
		); err != nil {
			return 0, err
		}
	}
	return len(removed), nil
}

func ListAlbumMerges(ctx context.Context, q db.Querier, userID int) ([]ScopedMerge, error) {
	aliases, err := AlbumAliasMap(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	if len(aliases) == 0 {
		return []ScopedMerge{}, nil
	}

	rows, err := q.Query(ctx,
		`SELECT artist, album_raw, COUNT(*) FROM listens WHERE user_id = $1 AND album_raw IS NOT NULL GROUP BY artist, album_raw`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[ScopedKey]int{}
	for rows.Next() {
		var artist, album string
		var n int
		if err := rows.Scan(&artist, &album, &n); err != nil {
			return nil, err
		}
		counts[ScopedKey{Artist: artist, Name: album}] = n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return buildScopedMerges(aliases, counts), nil
}

func AlbumSuggestions(ctx context.Context, q db.Querier, userID int, limit int) ([]ScopedSuggestion, error) {
	if limit <= 0 {
		limit = SuggestionLimit
	}
	rows, err := q.Query(ctx,
		`SELECT artist, album, COUNT(*) FROM listens WHERE user_id = $1 AND album IS NOT NULL GROUP BY artist, album`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	groups := map[ScopedKey][]ScopedNameCount{}
	for rows.Next() {
		var artist, album string
		var listens int
		if err := rows.Scan(&artist, &album, &listens); err != nil {
			return nil, err
		}
		key := ScopedKey{Artist: artist, Name: TrackKey(album)}
		groups[key] = append(groups[key], ScopedNameCount{Name: album, Listens: listens})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return buildScopedSuggestions(groups, limit), nil
}

func MergeTracks(ctx context.Context, q db.Querier, userID int, artist, canonical string, variants []string) error {
	artist = strings.TrimSpace(artist)
	canonical = strings.TrimSpace(canonical)
	if artist == "" || canonical == "" {
		return &MergeError{Message: "Artist and target track title are required"}
	}
	cleaned := clean(variants)
	wanted := make([]string, 0, len(cleaned))
	wantedSet := make(map[string]struct{}, len(cleaned))
	for _, v := range cleaned {
		if v == canonical {
			continue
		}
		wanted = append(wanted, v)
		wantedSet[v] = struct{}{}
	}
	if len(wanted) == 0 {
		return &MergeError{Message: "Pick at least one track edition to merge"}
	}

	aliases, err := TrackAliasMap(ctx, q, userID)
	if err != nil {
		return err
	}
	if target, ok := aliases[ScopedKey{Artist: artist, Name: canonical}]; ok {
		return &MergeError{Message: fmt.Sprintf("%s is itself merged into %s", canonical, target)}
	}

	moved := make([]string, len(wanted))
	copy(moved, wanted)
	for k, c := range aliases {
		if k.Artist == artist {
			if _, inWanted := wantedSet[c]; inWanted {
				if _, already := wantedSet[k.Name]; !already {
					moved = append(moved, k.Name)
				}
			}
		}
	}

	if _, err := q.Exec(ctx,
		`DELETE FROM track_merges WHERE user_id = $1 AND artist = $2 AND variant = ANY($3)`,
		userID, artist, moved,
	); err != nil {
		return err
	}
	if _, err := q.Exec(ctx,
		`INSERT INTO track_merges (user_id, artist, variant, canonical)
		 SELECT $1, $2, v, $3 FROM unnest($4::text[]) AS v`,
		userID, artist, canonical, moved,
	); err != nil {
		return err
	}
	if _, err := q.Exec(ctx,
		`UPDATE listens SET track_title = $1 WHERE user_id = $2 AND artist = $3 AND track_title_raw = ANY($4)`,
		canonical, userID, artist, moved,
	); err != nil {
		return err
	}
	_, err = q.Exec(ctx, `
		INSERT INTO track_durations (artist, track_title, duration_sec)
		SELECT $1, $2, MAX(duration_sec)
		FROM track_durations
		WHERE artist = $1 AND track_title = ANY($3)
		ON CONFLICT ON CONSTRAINT uq_track_duration
		DO UPDATE SET duration_sec = COALESCE(track_durations.duration_sec, EXCLUDED.duration_sec)`,
		artist, canonical, moved,
	)
	return err
}

func UnmergeTrack(ctx context.Context, q db.Querier, userID int, artist, canonical string, variant *string) (int, error) {
	var (
		sql  string
		args []any
	)
	if variant != nil {
		sql = `DELETE FROM track_merges WHERE user_id = $1 AND artist = $2 AND canonical = $3 AND variant = $4 RETURNING variant`
		args = []any{userID, artist, canonical, *variant}
	} else {
		sql = `DELETE FROM track_merges WHERE user_id = $1 AND artist = $2 AND canonical = $3 RETURNING variant`
		args = []any{userID, artist, canonical}
	}

	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return 0, err
	}
	var removed []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return 0, err
		}
		removed = append(removed, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()

	if len(removed) > 0 {
		if _, err := q.Exec(ctx,
			`UPDATE listens SET track_title = track_title_raw WHERE user_id = $1 AND artist = $2 AND track_title_raw = ANY($3) AND track_title = $4`,
			userID, artist, removed, canonical,
		); err != nil {
			return 0, err
		}
	}
	return len(removed), nil
}

func ListTrackMerges(ctx context.Context, q db.Querier, userID int) ([]ScopedMerge, error) {
	aliases, err := TrackAliasMap(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	if len(aliases) == 0 {
		return []ScopedMerge{}, nil
	}

	rows, err := q.Query(ctx,
		`SELECT artist, track_title_raw, COUNT(*) FROM listens WHERE user_id = $1 GROUP BY artist, track_title_raw`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[ScopedKey]int{}
	for rows.Next() {
		var artist, title string
		var n int
		if err := rows.Scan(&artist, &title, &n); err != nil {
			return nil, err
		}
		counts[ScopedKey{Artist: artist, Name: title}] = n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return buildScopedMerges(aliases, counts), nil
}

func TrackSuggestions(ctx context.Context, q db.Querier, userID int, limit int) ([]ScopedSuggestion, error) {
	if limit <= 0 {
		limit = SuggestionLimit
	}
	rows, err := q.Query(ctx,
		`SELECT artist, track_title, COUNT(*) FROM listens WHERE user_id = $1 GROUP BY artist, track_title`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	groups := map[ScopedKey][]ScopedNameCount{}
	for rows.Next() {
		var artist, title string
		var listens int
		if err := rows.Scan(&artist, &title, &listens); err != nil {
			return nil, err
		}
		key := ScopedKey{Artist: artist, Name: TrackKey(title)}
		groups[key] = append(groups[key], ScopedNameCount{Name: title, Listens: listens})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return buildScopedSuggestions(groups, limit), nil
}

func buildScopedMerges(aliases map[ScopedKey]string, counts map[ScopedKey]int) []ScopedMerge {
	groups := map[ScopedKey][]string{}
	for k, canonical := range aliases {
		gk := ScopedKey{Artist: k.Artist, Name: canonical}
		groups[gk] = append(groups[gk], k.Name)
	}

	merges := make([]ScopedMerge, 0, len(groups))
	for gk, variants := range groups {
		slices.SortFunc(variants, func(a, b string) int {
			ca := counts[ScopedKey{Artist: gk.Artist, Name: a}]
			cb := counts[ScopedKey{Artist: gk.Artist, Name: b}]
			if c := cmp.Compare(cb, ca); c != 0 {
				return c
			}
			return cmp.Compare(a, b)
		})
		own := 0
		if _, isAlias := aliases[gk]; !isAlias {
			own = counts[gk]
		}
		total := own
		ranked := make([]ScopedNameCount, 0, len(variants))
		for _, v := range variants {
			n := counts[ScopedKey{Artist: gk.Artist, Name: v}]
			total += n
			ranked = append(ranked, ScopedNameCount{Name: v, Listens: n})
		}
		merges = append(merges, ScopedMerge{
			Artist:    gk.Artist,
			Canonical: gk.Name,
			Listens:   total,
			Variants:  ranked,
		})
	}
	slices.SortFunc(merges, func(a, b ScopedMerge) int {
		if c := cmp.Compare(b.Listens, a.Listens); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Artist, b.Artist); c != 0 {
			return c
		}
		return cmp.Compare(a.Canonical, b.Canonical)
	})
	return merges
}

func buildScopedSuggestions(groups map[ScopedKey][]ScopedNameCount, limit int) []ScopedSuggestion {
	found := []ScopedSuggestion{}
	for gk, names := range groups {
		if len(names) < 2 {
			continue
		}
		slices.SortFunc(names, func(a, b ScopedNameCount) int {
			if c := cmp.Compare(b.Listens, a.Listens); c != 0 {
				return c
			}
			if c := cmp.Compare(utf8.RuneCountInString(a.Name), utf8.RuneCountInString(b.Name)); c != 0 {
				return c
			}
			return cmp.Compare(a.Name, b.Name)
		})
		total := 0
		for _, n := range names {
			total += n.Listens
		}
		found = append(found, ScopedSuggestion{
			Artist:  gk.Artist,
			Names:   names,
			Listens: total,
		})
	}
	slices.SortFunc(found, func(a, b ScopedSuggestion) int {
		if c := cmp.Compare(b.Listens, a.Listens); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Artist, b.Artist); c != 0 {
			return c
		}
		return cmp.Compare(a.Names[0].Name, b.Names[0].Name)
	})
	if len(found) > limit {
		found = found[:limit]
	}
	return found
}
