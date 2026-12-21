package imports

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"os"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/spellings"
)

const (
	// Covers track length plus player clock drift while 1-to-1 matching keeps back-to-back repeats apart.
	DedupWindow = 10 * time.Minute
	BatchSize   = 2000
	StaleAfter  = 10 * time.Minute
	// Zips of JSON shrink to roughly a tenth; 20x leaves headroom.
	UnpackFactor = 20

	nothingFoundMsg = "No listens found. Upload Spotify's Extended streaming history " +
		"(Streaming_History_Audio_*.json or the zip), a ListenBrainz export, " +
		"Apple Music Play Activity CSV, or a Tidal GDPR export."
)

var ErrImportBusy = errors.New("an import is already running")

type Import struct {
	ID            int        `json:"id"`
	UserID        int        `json:"-"`
	Filename      string     `json:"filename"`
	Source        *string    `json:"source"`
	Status        string     `json:"status"`
	Error         *string    `json:"error"`
	Read          int        `json:"read"`
	Skipped       int        `json:"skipped"`
	TooShort      int        `json:"too_short"`
	Duplicates    int        `json:"duplicates"`
	Added         int        `json:"added"`
	FirstPlayedAt *time.Time `json:"first_played_at"`
	LastPlayedAt  *time.Time `json:"last_played_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"-"`
	FinishedAt    *time.Time `json:"finished_at"`
}

type SerializedImport struct {
	ID            int     `json:"id"`
	Filename      string  `json:"filename"`
	Source        *string `json:"source"`
	Status        string  `json:"status"`
	Error         *string `json:"error"`
	Read          int     `json:"read"`
	Skipped       int     `json:"skipped"`
	TooShort      int     `json:"too_short"`
	Duplicates    int     `json:"duplicates"`
	Added         int     `json:"added"`
	FirstPlayedAt *string `json:"first_played_at"`
	LastPlayedAt  *string `json:"last_played_at"`
	CreatedAt     string  `json:"created_at"`
	FinishedAt    *string `json:"finished_at"`
}

func formatISOIn(t time.Time, loc *time.Location) string {
	lt := t.In(loc)
	if lt.Nanosecond() == 0 {
		return lt.Format("2006-01-02T15:04:05-07:00")
	}
	return lt.Format("2006-01-02T15:04:05.000000-07:00")
}

func Serialize(imp Import, tz string) SerializedImport {
	loc, err := time.LoadLocation(tz)
	if err != nil || loc == nil {
		loc = time.UTC
	}
	when := func(t *time.Time) *string {
		if t == nil {
			return nil
		}
		s := formatISOIn(*t, loc)
		return &s
	}
	return SerializedImport{
		ID:            imp.ID,
		Filename:      imp.Filename,
		Source:        imp.Source,
		Status:        imp.Status,
		Error:         imp.Error,
		Read:          imp.Read,
		Skipped:       imp.Skipped,
		TooShort:      imp.TooShort,
		Duplicates:    imp.Duplicates,
		Added:         imp.Added,
		FirstPlayedAt: when(imp.FirstPlayedAt),
		LastPlayedAt:  when(imp.LastPlayedAt),
		CreatedAt:     formatISOIn(imp.CreatedAt, loc),
		FinishedAt:    when(imp.FinishedAt),
	}
}

const importColumns = `id, user_id, filename, source, status, error, read, skipped, too_short, duplicates, added, first_played_at, last_played_at, created_at, updated_at, finished_at`

func scanImport(row pgx.Row) (*Import, error) {
	var imp Import
	err := row.Scan(
		&imp.ID,
		&imp.UserID,
		&imp.Filename,
		&imp.Source,
		&imp.Status,
		&imp.Error,
		&imp.Read,
		&imp.Skipped,
		&imp.TooShort,
		&imp.Duplicates,
		&imp.Added,
		&imp.FirstPlayedAt,
		&imp.LastPlayedAt,
		&imp.CreatedAt,
		&imp.UpdatedAt,
		&imp.FinishedAt,
	)
	if err != nil {
		return nil, err
	}
	return &imp, nil
}

func expireStale(ctx context.Context, q db.Querier, userID int) error {
	now := time.Now().UTC()
	_, err := q.Exec(ctx, `
		UPDATE imports
		SET status = 'failed',
		    error = 'The import was interrupted',
		    finished_at = $1
		WHERE user_id = $2
		  AND status IN ('pending', 'running')
		  AND updated_at < $3`,
		now, userID, now.Add(-StaleAfter),
	)
	return err
}

func ActiveImport(ctx context.Context, q db.Querier, userID int) (*Import, error) {
	if err := expireStale(ctx, q, userID); err != nil {
		return nil, err
	}
	imp, err := scanImport(q.QueryRow(ctx,
		`SELECT `+importColumns+` FROM imports WHERE user_id = $1 AND status IN ('pending', 'running')`,
		userID,
	))
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return imp, nil
}

func CreateImport(ctx context.Context, q db.Querier, userID int, filename string) (*Import, error) {
	active, err := ActiveImport(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	if active != nil {
		return nil, ErrImportBusy
	}

	const insertSQL = `
		INSERT INTO imports (user_id, filename, status, read, skipped, too_short, duplicates, added)
		VALUES ($1, $2, 'pending', 0, 0, 0, 0, 0)
		RETURNING ` + importColumns

	var imp *Import
	if tx, ok := q.(pgx.Tx); ok {
		sp, err := tx.Begin(ctx)
		if err != nil {
			return nil, err
		}
		imp, err = scanImport(sp.QueryRow(ctx, insertSQL, userID, filename))
		if err != nil {
			_ = sp.Rollback(ctx)
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return nil, ErrImportBusy
			}
			return nil, err
		}
		if err := sp.Commit(ctx); err != nil {
			return nil, err
		}
		return imp, nil
	}

	imp, err = scanImport(q.QueryRow(ctx, insertSQL, userID, filename))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrImportBusy
		}
		return nil, err
	}
	return imp, nil
}

func ListImports(ctx context.Context, q db.Querier, userID int) ([]Import, error) {
	if err := expireStale(ctx, q, userID); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx,
		`SELECT `+importColumns+` FROM imports WHERE user_id = $1 ORDER BY created_at DESC, id DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []Import{}
	for rows.Next() {
		imp, err := scanImport(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, *imp)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func GetImport(ctx context.Context, q db.Querier, userID, importID int) (*Import, error) {
	if err := expireStale(ctx, q, userID); err != nil {
		return nil, err
	}
	imp, err := scanImport(q.QueryRow(ctx,
		`SELECT `+importColumns+` FROM imports WHERE id = $1 AND user_id = $2`,
		importID, userID,
	))
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return imp, nil
}

func UndoImport(ctx context.Context, q db.Querier, userID, importID int) (*Import, error) {
	imp, err := scanImport(q.QueryRow(ctx,
		`SELECT `+importColumns+` FROM imports WHERE id = $1 AND user_id = $2`,
		importID, userID,
	))
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	if imp.Status == "pending" || imp.Status == "running" {
		return nil, ErrImportBusy
	}
	if _, err := q.Exec(ctx,
		`DELETE FROM listens WHERE user_id = $1 AND import_id = $2`,
		userID, importID,
	); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	return scanImport(q.QueryRow(ctx,
		`UPDATE imports SET status = 'undone', updated_at = $1 WHERE id = $2 AND user_id = $3 RETURNING `+importColumns,
		now, importID, userID,
	))
}

func getImportByID(ctx context.Context, q db.Querier, importID int) (*Import, error) {
	imp, err := scanImport(q.QueryRow(ctx,
		`SELECT `+importColumns+` FROM imports WHERE id = $1`,
		importID,
	))
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return imp, nil
}

func persistImport(ctx context.Context, q db.Querier, imp *Import) error {
	_, err := q.Exec(ctx, `
		UPDATE imports
		SET source = $1,
		    status = $2,
		    error = $3,
		    read = $4,
		    skipped = $5,
		    too_short = $6,
		    duplicates = $7,
		    added = $8,
		    first_played_at = $9,
		    last_played_at = $10,
		    updated_at = $11,
		    finished_at = $12
		WHERE id = $13`,
		imp.Source,
		imp.Status,
		imp.Error,
		imp.Read,
		imp.Skipped,
		imp.TooShort,
		imp.Duplicates,
		imp.Added,
		imp.FirstPlayedAt,
		imp.LastPlayedAt,
		imp.UpdatedAt,
		imp.FinishedAt,
		imp.ID,
	)
	return err
}

func knownDurations(ctx context.Context, q db.Querier, pairs map[spellings.ScopedKey]struct{}) (map[spellings.ScopedKey]int, error) {
	if len(pairs) == 0 {
		return map[spellings.ScopedKey]int{}, nil
	}
	artists := make([]string, 0, len(pairs))
	tracks := make([]string, 0, len(pairs))
	for k := range pairs {
		artists = append(artists, k.Artist)
		tracks = append(tracks, k.Name)
	}
	rows, err := q.Query(ctx, `
		SELECT td.artist, td.track_title, td.duration_sec
		FROM track_durations td
		JOIN unnest($1::text[], $2::text[]) AS p(artist, track_title)
		  ON td.artist = p.artist AND td.track_title = p.track_title
		WHERE td.duration_sec IS NOT NULL`,
		artists, tracks,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[spellings.ScopedKey]int{}
	for rows.Next() {
		var artist, title string
		var dur int
		if err := rows.Scan(&artist, &title, &dur); err != nil {
			return nil, err
		}
		out[spellings.ScopedKey{Artist: artist, Name: title}] = dur
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

type keptPlay struct {
	play       Play
	canonical  string
	durationMS *int
}

type dupCandidate struct {
	diff     time.Duration
	idx      int
	listenID int
}

func findDuplicates(ctx context.Context, q db.Querier, imp *Import, plays []keptPlay, matched map[int]struct{}) (map[int]struct{}, error) {
	idxs := make([]int, len(plays))
	times := make([]time.Time, len(plays))
	for i, kp := range plays {
		idxs[i] = i
		times[i] = kp.play.PlayedAt
	}

	rows, err := q.Query(ctx, `
		SELECT p.i, l.id, l.artist, l.artist_raw, l.track_title, l.played_at
		FROM unnest($1::int[], $2::timestamptz[]) AS p(i, t)
		JOIN listens l
		  ON l.user_id = $3
		 AND l.played_at >= p.t - $4::interval
		 AND l.played_at <= p.t + $4::interval
		WHERE l.import_id IS NULL OR l.import_id <> $5`,
		idxs, times, imp.UserID, DedupWindow, imp.ID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pairs []dupCandidate
	for rows.Next() {
		var i, listenID int
		var artist, artistRaw, title string
		var playedAt time.Time
		if err := rows.Scan(&i, &listenID, &artist, &artistRaw, &title, &playedAt); err != nil {
			return nil, err
		}
		if _, already := matched[listenID]; already {
			continue
		}
		kp := plays[i]
		if spellings.TrackKey(title) != spellings.TrackKey(kp.play.Track) {
			continue
		}
		k1a, k1b := spellings.SpellingKey(artist), spellings.SpellingKey(artistRaw)
		k2a, k2b := spellings.SpellingKey(kp.play.Artist), spellings.SpellingKey(kp.canonical)
		if k1a != k2a && k1a != k2b && k1b != k2a && k1b != k2b {
			continue
		}
		diff := playedAt.Sub(kp.play.PlayedAt)
		if diff < 0 {
			diff = -diff
		}
		pairs = append(pairs, dupCandidate{diff: diff, idx: i, listenID: listenID})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	slices.SortFunc(pairs, func(a, b dupCandidate) int {
		if c := cmp.Compare(a.diff, b.diff); c != 0 {
			return c
		}
		if c := cmp.Compare(a.idx, b.idx); c != 0 {
			return c
		}
		return cmp.Compare(a.listenID, b.listenID)
	})

	found := map[int]struct{}{}
	for _, p := range pairs {
		if _, ok := found[p.idx]; ok {
			continue
		}
		if _, ok := matched[p.listenID]; ok {
			continue
		}
		found[p.idx] = struct{}{}
		matched[p.listenID] = struct{}{}
	}
	return found, nil
}

func storeBatch(ctx context.Context, q db.Querier, imp *Import, plays []Play, matched map[int]struct{}) error {
	aliases, err := spellings.AliasMap(ctx, q, imp.UserID)
	if err != nil {
		return err
	}
	albumAliases, err := spellings.AlbumAliasMap(ctx, q, imp.UserID)
	if err != nil {
		return err
	}
	trackAliases, err := spellings.TrackAliasMap(ctx, q, imp.UserID)
	if err != nil {
		return err
	}

	canonicals := make([]string, len(plays))
	needDur := map[spellings.ScopedKey]struct{}{}
	for i, p := range plays {
		canonical := p.Artist
		if c, ok := aliases[p.Artist]; ok {
			canonical = c
		}
		canonicals[i] = canonical
		if p.DurationMS == nil {
			ct := p.Track
			if mapped, ok := trackAliases[spellings.ScopedKey{Artist: canonical, Name: p.Track}]; ok {
				ct = mapped
			}
			needDur[spellings.ScopedKey{Artist: canonical, Name: ct}] = struct{}{}
		}
	}

	durations, err := knownDurations(ctx, q, needDur)
	if err != nil {
		return err
	}

	kept := make([]keptPlay, 0, len(plays))
	for i, p := range plays {
		canonical := canonicals[i]
		length := p.DurationMS
		ct := p.Track
		if mapped, ok := trackAliases[spellings.ScopedKey{Artist: canonical, Name: p.Track}]; ok {
			ct = mapped
		}
		if length == nil {
			if sec, ok := durations[spellings.ScopedKey{Artist: canonical, Name: ct}]; ok {
				ms := sec * 1000
				length = &ms
			}
		}
		if Scrobblable(p, length) {
			kept = append(kept, keptPlay{play: p, canonical: canonical, durationMS: length})
		} else {
			imp.TooShort++
		}
	}
	if len(kept) == 0 {
		return nil
	}

	known, err := findDuplicates(ctx, q, imp, kept, matched)
	if err != nil {
		return err
	}
	imp.Duplicates += len(known)

	count := len(kept) - len(known)
	if count == 0 {
		return nil
	}

	trackTitles := make([]string, 0, count)
	trackTitlesRaw := make([]string, 0, count)
	artists := make([]string, 0, count)
	artistsRaw := make([]string, 0, count)
	albums := make([]*string, 0, count)
	albumsRaw := make([]*string, 0, count)
	playedAts := make([]time.Time, 0, count)
	trackMBIDs := make([]*string, 0, count)
	artistMBIDs := make([]*string, 0, count)
	albumMBIDs := make([]*string, 0, count)
	durationSecs := make([]*int, 0, count)
	sources := make([]string, 0, count)

	for i, kp := range kept {
		if _, dup := known[i]; dup {
			continue
		}
		ct := kp.play.Track
		if mapped, ok := trackAliases[spellings.ScopedKey{Artist: kp.canonical, Name: kp.play.Track}]; ok {
			ct = mapped
		}
		var album *string
		if kp.play.Album != nil {
			a := *kp.play.Album
			if mapped, ok := albumAliases[spellings.ScopedKey{Artist: kp.canonical, Name: a}]; ok {
				a = mapped
			}
			album = &a
		}
		var durSec *int
		if kp.durationMS != nil {
			s := *kp.durationMS / 1000
			durSec = &s
		}

		trackTitles = append(trackTitles, ct)
		trackTitlesRaw = append(trackTitlesRaw, kp.play.Track)
		artists = append(artists, kp.canonical)
		artistsRaw = append(artistsRaw, kp.play.Artist)
		albums = append(albums, album)
		albumsRaw = append(albumsRaw, kp.play.Album)
		playedAts = append(playedAts, kp.play.PlayedAt)
		trackMBIDs = append(trackMBIDs, kp.play.TrackMBID)
		artistMBIDs = append(artistMBIDs, kp.play.ArtistMBID)
		albumMBIDs = append(albumMBIDs, kp.play.AlbumMBID)
		durationSecs = append(durationSecs, durSec)
		sources = append(sources, kp.play.Source)
	}

	rows, err := q.Query(ctx, `
		INSERT INTO listens (
			user_id, track_title, track_title_raw, artist, artist_raw,
			album, album_raw, played_at, track_mbid, artist_mbid, album_mbid,
			duration_sec, source, import_id
		)
		SELECT
			$1, track_title, track_title_raw, artist, artist_raw,
			album, album_raw, played_at, track_mbid, artist_mbid, album_mbid,
			duration_sec, source, $2
		FROM unnest(
			$3::text[], $4::text[], $5::text[], $6::text[],
			$7::text[], $8::text[], $9::timestamptz[], $10::varchar(36)[],
			$11::varchar(36)[], $12::varchar(36)[], $13::int[], $14::varchar(16)[]
		) AS t(
			track_title, track_title_raw, artist, artist_raw,
			album, album_raw, played_at, track_mbid,
			artist_mbid, album_mbid, duration_sec, source
		)
		ON CONFLICT ON CONSTRAINT uq_listen_dedup DO NOTHING
		RETURNING played_at`,
		imp.UserID, imp.ID,
		trackTitles, trackTitlesRaw, artists, artistsRaw,
		albums, albumsRaw, playedAts, trackMBIDs,
		artistMBIDs, albumMBIDs, durationSecs, sources,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	var inserted []time.Time
	for rows.Next() {
		var ts time.Time
		if err := rows.Scan(&ts); err != nil {
			return err
		}
		inserted = append(inserted, ts)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	imp.Duplicates += count - len(inserted)
	imp.Added += len(inserted)
	if len(inserted) > 0 {
		first, last := inserted[0], inserted[0]
		for _, ts := range inserted[1:] {
			if ts.Before(first) {
				first = ts
			}
			if ts.After(last) {
				last = ts
			}
		}
		if imp.FirstPlayedAt == nil || first.Before(*imp.FirstPlayedAt) {
			t := first
			imp.FirstPlayedAt = &t
		}
		if imp.LastPlayedAt == nil || last.After(*imp.LastPlayedAt) {
			t := last
			imp.LastPlayedAt = &t
		}
	}
	return nil
}

func flushBatch(ctx context.Context, pool *pgxpool.Pool, imp *Import, batch []Play, matched map[int]struct{}) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := storeBatch(ctx, tx, imp, batch, matched); err != nil {
		return err
	}
	imp.UpdatedAt = time.Now().UTC()
	if err := persistImport(ctx, tx, imp); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func consume(ctx context.Context, pool *pgxpool.Pool, imp *Import, filePath string, maxBytes int64) error {
	matched := map[int]struct{}{}
	batch := make([]Play, 0, BatchSize)

	for record, err := range ReadRecords(filePath, maxBytes*UnpackFactor) {
		if err != nil {
			if len(batch) > 0 {
				if flushErr := flushBatch(ctx, pool, imp, batch, matched); flushErr != nil {
					return flushErr
				}
			}
			return err
		}
		imp.Read++
		play, skip := ParseRecord(record)
		if skip != SkipNone {
			imp.Skipped++
			continue
		}
		if imp.Source == nil {
			s := play.Source
			imp.Source = &s
		}
		batch = append(batch, *play)
		if len(batch) >= BatchSize {
			if err := flushBatch(ctx, pool, imp, batch, matched); err != nil {
				return err
			}
			batch = batch[:0]
		}
	}
	if len(batch) > 0 {
		if err := flushBatch(ctx, pool, imp, batch, matched); err != nil {
			return err
		}
	}
	if imp.Source == nil {
		return &ImportFileError{Message: nothingFoundMsg}
	}
	return nil
}

func RunImport(ctx context.Context, pool *pgxpool.Pool, importID int, path string, maxBytes int64) {
	defer func() {
		_ = os.Remove(path)
	}()

	imp, err := getImportByID(ctx, pool, importID)
	if err != nil {
		slog.Error("could not load import", "import_id", importID, "err", err)
		return
	}
	if imp == nil {
		return
	}

	imp.Status = "running"
	imp.UpdatedAt = time.Now().UTC()
	if err := persistImport(ctx, pool, imp); err != nil {
		slog.Error("could not mark import running", "import_id", importID, "err", err)
		return
	}

	if err := consume(ctx, pool, imp, path, maxBytes); err != nil {
		var fileErr *ImportFileError
		if errors.As(err, &fileErr) {
			imp.Status = "failed"
			msg := fileErr.Error()
			imp.Error = &msg
		} else {
			slog.Error("import failed", "import_id", importID, "err", err)
			reloaded, reloadErr := getImportByID(ctx, pool, importID)
			if reloadErr != nil || reloaded == nil {
				slog.Error("could not reload import after failure", "import_id", importID, "err", reloadErr)
				return
			}
			imp = reloaded
			imp.Status = "failed"
			msg := "The import stopped on an unexpected error"
			imp.Error = &msg
		}
	} else {
		imp.Status = "done"
	}

	now := time.Now().UTC()
	imp.FinishedAt = &now
	imp.UpdatedAt = now
	if err := persistImport(ctx, pool, imp); err != nil {
		slog.Error("could not record outcome of import", "import_id", importID, "err", err)
	}
}
