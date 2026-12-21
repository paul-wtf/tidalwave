package scrobble

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/spellings"
)

const (
	MaxImport      = 1000
	MaxLengthSec   = 3 * 60 * 60
	EarliestListen = int64(1033410600) // ListenBrainz lower bound (2002-10-01)
	ClockSkewSec   = int64(24 * 60 * 60)
)

type ListenType string

const (
	ListenTypeSingle     ListenType = "single"
	ListenTypePlayingNow ListenType = "playing_now"
	ListenTypeImport     ListenType = "import"
)

type SubmissionError struct {
	Message string
}

func (e *SubmissionError) Error() string {
	return e.Message
}

type SubmittedListen struct {
	Artist      string
	Track       string
	Album       *string
	ListenedAt  *time.Time
	DurationSec *int
	TrackMBID   *string
	AlbumMBID   *string
	ArtistMBID  *string
}

type Submission struct {
	ListenType ListenType
	Listens    []SubmittedListen
}

func textField(v any) *string {
	s, ok := v.(string)
	if !ok {
		return nil
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func numberField(v any) (float64, bool) {
	num, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := num.Float64()
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func parseLength(info map[string]any) *int {
	var seconds float64
	hasSeconds := false
	if ms, ok := numberField(info["duration_ms"]); ok {
		seconds = math.Floor(ms / 1000.0)
		hasSeconds = true
	} else if raw, ok := numberField(info["duration"]); ok {
		seconds = math.Trunc(raw)
		hasSeconds = true
	}
	if !hasSeconds || seconds < 1 || seconds > float64(MaxLengthSec) {
		return nil
	}
	val := int(seconds)
	return &val
}

func isIntegerLiteral(s string) bool {
	if s == "" {
		return false
	}
	start := 0
	if s[0] == '-' {
		if len(s) == 1 {
			return false
		}
		start = 1
	}
	for i := start; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func parseListen(raw any, kind ListenType) (SubmittedListen, error) {
	item, _ := raw.(map[string]any)
	meta, _ := item["track_metadata"].(map[string]any)

	artist := textField(meta["artist_name"])
	track := textField(meta["track_name"])
	if artist == nil || track == nil {
		return SubmittedListen{}, &SubmissionError{
			Message: "track_metadata.artist_name and track_metadata.track_name are required.",
		}
	}

	var listenedAt *time.Time
	stamp := item["listened_at"]
	if kind == ListenTypePlayingNow {
		if stamp != nil {
			return SubmittedListen{}, &SubmissionError{Message: "playing_now must not carry listened_at."}
		}
	} else {
		if stamp == nil {
			return SubmittedListen{}, &SubmissionError{Message: "listened_at is required for single and import."}
		}
		num, ok := stamp.(json.Number)
		if !ok || !isIntegerLiteral(num.String()) {
			return SubmittedListen{}, &SubmissionError{Message: "listened_at must be an integer timestamp."}
		}
		sec, err := strconv.ParseInt(num.String(), 10, 64)
		if err != nil {
			if errors.Is(err, strconv.ErrRange) {
				return SubmittedListen{}, &SubmissionError{Message: "listened_at must lie between 2002-10-01 and now."}
			}
			return SubmittedListen{}, &SubmissionError{Message: "listened_at must be an integer timestamp."}
		}
		maxStamp := nowFunc().Unix() + ClockSkewSec
		if sec < EarliestListen || sec > maxStamp {
			return SubmittedListen{}, &SubmissionError{Message: "listened_at must lie between 2002-10-01 and now."}
		}
		ts := time.Unix(sec, 0).UTC()
		listenedAt = &ts
	}

	info, _ := meta["additional_info"].(map[string]any)
	var artistMBID *string
	if mbids, ok := info["artist_mbids"].([]any); ok && len(mbids) > 0 {
		artistMBID = textField(mbids[0])
	}

	return SubmittedListen{
		Artist:      *artist,
		Track:       *track,
		Album:       textField(meta["release_name"]),
		ListenedAt:  listenedAt,
		DurationSec: parseLength(info),
		TrackMBID:   textField(info["track_mbid"]),
		AlbumMBID:   textField(info["release_mbid"]),
		ArtistMBID:  artistMBID,
	}, nil
}

func ParseSubmission(raw []byte) (Submission, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var body any
	if err := dec.Decode(&body); err != nil {
		return Submission{}, &SubmissionError{Message: "Invalid JSON document submitted."}
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return Submission{}, &SubmissionError{Message: "Invalid JSON document submitted."}
	}
	return ParseSubmissionValue(body)
}

func ParseSubmissionValue(body any) (Submission, error) {
	doc, ok := body.(map[string]any)
	if !ok {
		return Submission{}, &SubmissionError{Message: "Invalid JSON document submitted."}
	}
	lt, ok := doc["listen_type"].(string)
	if !ok || (lt != string(ListenTypeSingle) && lt != string(ListenTypePlayingNow) && lt != string(ListenTypeImport)) {
		return Submission{}, &SubmissionError{Message: "listen_type must be one of single, playing_now, import."}
	}
	kind := ListenType(lt)

	payload, ok := doc["payload"].([]any)
	if !ok || len(payload) == 0 {
		return Submission{}, &SubmissionError{Message: "payload must be a non-empty list."}
	}
	if kind != ListenTypeImport && len(payload) != 1 {
		return Submission{}, &SubmissionError{Message: "single and playing_now take exactly one listen."}
	}
	if len(payload) > MaxImport {
		return Submission{}, &SubmissionError{Message: "import takes at most 1000 listens."}
	}

	listens := make([]SubmittedListen, 0, len(payload))
	for _, item := range payload {
		l, err := parseListen(item, kind)
		if err != nil {
			return Submission{}, err
		}
		listens = append(listens, l)
	}
	return Submission{ListenType: kind, Listens: listens}, nil
}

type namedListen struct {
	listen SubmittedListen
	artist string
	album  *string
	track  string
}

func StoreListens(ctx context.Context, q db.Querier, userID, tokenID int, listens []SubmittedListen) (int, error) {
	aliases, err := spellings.AliasMap(ctx, q, userID)
	if err != nil {
		return 0, err
	}
	albumAliases, err := spellings.AlbumAliasMap(ctx, q, userID)
	if err != nil {
		return 0, err
	}
	trackAliases, err := spellings.TrackAliasMap(ctx, q, userID)
	if err != nil {
		return 0, err
	}

	named := make([]namedListen, 0, len(listens))
	playKeys := make([]PlayKey, 0, len(listens))
	for _, l := range listens {
		if l.ListenedAt == nil {
			continue
		}
		artist := l.Artist
		if canonical, ok := aliases[artist]; ok {
			artist = canonical
		}
		var album *string
		if l.Album != nil {
			a := *l.Album
			if canonical, ok := albumAliases[spellings.ScopedKey{Artist: artist, Name: a}]; ok {
				a = canonical
			}
			album = &a
		}
		track := l.Track
		if canonical, ok := trackAliases[spellings.ScopedKey{Artist: artist, Name: track}]; ok {
			track = canonical
		}
		named = append(named, namedListen{listen: l, artist: artist, album: album, track: track})
		playKeys = append(playKeys, PlayKey{
			ArtistRaw: l.Artist,
			Artist:    artist,
			Track:     l.Track,
			PlayedAt:  *l.ListenedAt,
		})
	}

	known, err := Covered(ctx, q, userID, playKeys, CoveredOptions{SkipTokenID: &tokenID})
	if err != nil {
		return 0, err
	}

	toInsert := make([]namedListen, 0, len(named))
	for i, entry := range named {
		if _, skip := known[i]; !skip {
			toInsert = append(toInsert, entry)
		}
	}

	inserted := 0
	const insertChunk = 1000
	for start := 0; start < len(toInsert); start += insertChunk {
		chunk := toInsert[start:min(start+insertChunk, len(toInsert))]
		var b strings.Builder
		b.WriteString(`INSERT INTO listens (
			user_id, track_title, track_title_raw, artist, artist_raw, album, album_raw,
			played_at, track_mbid, artist_mbid, album_mbid, duration_sec, source, scrobble_token_id
		) VALUES `)
		args := make([]any, 0, len(chunk)*14)
		for i, entry := range chunk {
			if i > 0 {
				b.WriteString(", ")
			}
			base := i * 14
			fmt.Fprintf(&b, "($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
				base+1, base+2, base+3, base+4, base+5, base+6, base+7,
				base+8, base+9, base+10, base+11, base+12, base+13, base+14)
			args = append(args,
				userID,
				entry.track,
				entry.listen.Track,
				entry.artist,
				entry.listen.Artist,
				entry.album,
				entry.listen.Album,
				*entry.listen.ListenedAt,
				entry.listen.TrackMBID,
				entry.listen.ArtistMBID,
				entry.listen.AlbumMBID,
				entry.listen.DurationSec,
				"scrobble",
				tokenID,
			)
		}
		b.WriteString(" ON CONFLICT ON CONSTRAINT uq_listen_dedup DO NOTHING RETURNING id")

		rows, err := q.Query(ctx, b.String(), args...)
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			var id int
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return 0, err
			}
			inserted++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return 0, err
		}
		rows.Close()
	}

	for _, entry := range named {
		if entry.listen.DurationSec != nil {
			if err := rememberLength(ctx, q, entry.artist, entry.track, *entry.listen.DurationSec); err != nil {
				return 0, err
			}
		}
	}

	if err := MarkUsed(ctx, q, tokenID); err != nil {
		return 0, err
	}
	return inserted, nil
}

func rememberLength(ctx context.Context, q db.Querier, artist, track string, length int) error {
	_, err := q.Exec(ctx, `
		INSERT INTO track_durations (artist, track_title, duration_sec)
		VALUES ($1, $2, $3)
		ON CONFLICT ON CONSTRAINT uq_track_duration
		DO UPDATE SET duration_sec = COALESCE(track_durations.duration_sec, EXCLUDED.duration_sec)`,
		artist, track, length,
	)
	return err
}
