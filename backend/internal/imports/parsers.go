package imports

import (
	"archive/zip"
	"bufio"
	"bytes"
	"cmp"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MinPlayedMS    = 30_000
	EnoughPlayedMS = 240_000
)

var ignoredMembers = map[string]struct{}{
	"user.json":              {},
	"feedback.jsonl":         {},
	"pinned_recording.jsonl": {},
}

type ImportFileError struct {
	Message string
}

func (e *ImportFileError) Error() string {
	return e.Message
}

type Skip string

const (
	SkipNone     Skip = ""
	SkipNotMusic Skip = "not_music"
	SkipPrivate  Skip = "private"
	SkipUnknown  Skip = "unknown"
)

type Play struct {
	Source     string
	Artist     string
	Track      string
	Album      *string
	PlayedAt   time.Time
	PlayedMS   *int
	DurationMS *int
	TrackMBID  *string
	ArtistMBID *string
	AlbumMBID  *string
}

func IterJSON(r io.Reader) iter.Seq2[map[string]any, error] {
	return func(yield func(map[string]any, error) bool) {
		br := bufio.NewReader(r)
		for {
			b, err := br.Peek(1)
			if err != nil {
				if errors.Is(err, io.EOF) {
					return
				}
				var fileErr *ImportFileError
				if errors.As(err, &fileErr) {
					yield(nil, fileErr)
					return
				}
				yield(nil, &ImportFileError{Message: fmt.Sprintf("The file is not valid JSON (%v)", err)})
				return
			}
			if b[0] == ' ' || b[0] == '\t' || b[0] == '\r' || b[0] == '\n' {
				_, _ = br.ReadByte()
				continue
			}
			break
		}

		first, err := br.Peek(1)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return
			}
			yield(nil, wrapFileErr(err, "The file is not valid JSON"))
			return
		}

		dec := json.NewDecoder(br)
		dec.UseNumber()

		if first[0] == '[' {
			if _, err := dec.Token(); err != nil {
				yield(nil, wrapFileErr(err, "The file is not valid JSON"))
				return
			}
			for dec.More() {
				var v any
				if err := dec.Decode(&v); err != nil {
					yield(nil, wrapFileErr(err, "The file is not valid JSON"))
					return
				}
				obj, ok := v.(map[string]any)
				if !ok {
					yield(nil, &ImportFileError{Message: "The file does not hold listening history"})
					return
				}
				if !yield(obj, nil) {
					return
				}
			}
			tok, err := dec.Token()
			if err != nil {
				var fileErr *ImportFileError
				if errors.As(err, &fileErr) {
					yield(nil, fileErr)
					return
				}
				if errors.Is(err, io.EOF) {
					yield(nil, &ImportFileError{Message: "The file ends in the middle of the list"})
					return
				}
				yield(nil, &ImportFileError{Message: fmt.Sprintf("The file is not valid JSON (%v)", err)})
				return
			}
			if delim, ok := tok.(json.Delim); !ok || delim != ']' {
				yield(nil, &ImportFileError{Message: "The file ends in the middle of the list"})
				return
			}
			return
		}

		for {
			var v any
			err := dec.Decode(&v)
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				yield(nil, wrapFileErr(err, "The file is not valid JSON"))
				return
			}
			obj, ok := v.(map[string]any)
			if !ok {
				yield(nil, &ImportFileError{Message: "The file does not hold listening history"})
				return
			}
			if !yield(obj, nil) {
				return
			}
		}
	}
}

func wrapFileErr(err error, prefix string) error {
	var fileErr *ImportFileError
	if errors.As(err, &fileErr) {
		return fileErr
	}
	return &ImportFileError{Message: fmt.Sprintf("%s (%v)", prefix, err)}
}

type countedReader struct {
	r      io.Reader
	budget *int64
}

func (c *countedReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	*c.budget -= int64(n)
	if *c.budget < 0 {
		return 0, &ImportFileError{
			Message: "The archive unpacks to more than the import size allows; upload its history files one by one",
		}
	}
	return n, err
}

type utf8Reader struct {
	r       io.Reader
	started bool
	carry   []byte
	eof     bool
}

func newUTF8Reader(r io.Reader) *utf8Reader {
	return &utf8Reader{r: r}
}

func (u *utf8Reader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		buf := make([]byte, len(u.carry)+len(p))
		copy(buf, u.carry)
		prefixLen := len(u.carry)
		u.carry = nil

		var n int
		var readErr error
		if !u.eof {
			n, readErr = u.r.Read(buf[prefixLen:])
			if errors.Is(readErr, io.EOF) {
				u.eof = true
				readErr = nil
			}
		}
		if readErr != nil {
			return 0, readErr
		}
		data := buf[:prefixLen+n]

		if !u.started {
			if len(data) < 3 && !u.eof {
				u.carry = append(u.carry[:0], data...)
				continue
			}
			u.started = true
			if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
				data = data[3:]
			}
		}

		if len(data) == 0 {
			if u.eof {
				return 0, io.EOF
			}
			continue
		}

		validEnd := 0
		for validEnd < len(data) {
			if data[validEnd] < utf8.RuneSelf {
				validEnd++
				continue
			}
			if !utf8.FullRune(data[validEnd:]) {
				if u.eof {
					return 0, &ImportFileError{Message: "The file is neither JSON, CSV, nor a zip archive"}
				}
				u.carry = append(u.carry[:0], data[validEnd:]...)
				break
			}
			r, size := utf8.DecodeRune(data[validEnd:])
			if r == utf8.RuneError && size == 1 {
				return 0, &ImportFileError{Message: "The file is neither JSON, CSV, nor a zip archive"}
			}
			validEnd += size
		}

		if validEnd == 0 {
			if u.eof {
				return 0, io.EOF
			}
			continue
		}

		out := data[:validEnd]
		if len(out) > len(p) {
			u.carry = append(append([]byte{}, out[len(p):]...), u.carry...)
			out = out[:len(p)]
		}
		copied := copy(p, out)
		return copied, nil
	}
}

func wantedMember(name string) bool {
	if strings.HasSuffix(name, "/") {
		return false
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == "__MACOSX" {
			return false
		}
	}
	base := path.Base(name)
	if _, ignored := ignoredMembers[base]; ignored || strings.HasPrefix(base, ".") {
		return false
	}
	switch strings.ToLower(path.Ext(base)) {
	case ".json", ".jsonl", ".csv":
	default:
		return false
	}
	return !strings.Contains(base, "Video")
}

func isCSVPath(name string) bool {
	return strings.ToLower(path.Ext(name)) == ".csv"
}

func looksLikeCSV(file *os.File) bool {
	pos, err := file.Seek(0, io.SeekCurrent)
	if err != nil {
		return false
	}
	buf := make([]byte, 256)
	n, _ := file.Read(buf)
	_, _ = file.Seek(pos, io.SeekStart)

	head := bytes.TrimLeft(buf[:n], " \t\n\r\v\f")
	if len(head) == 0 {
		return false
	}
	if head[0] == '{' || head[0] == '[' {
		return false
	}
	firstLine := head
	if idx := bytes.IndexAny(head, "\r\n"); idx >= 0 {
		firstLine = head[:idx]
	}
	return bytes.Contains(firstLine, []byte(","))
}

func iterCSV(r io.Reader) iter.Seq2[map[string]any, error] {
	return func(yield func(map[string]any, error) bool) {
		cr := csv.NewReader(r)
		cr.FieldsPerRecord = -1

		headers, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			yield(nil, wrapFileErr(err, "The file is not valid CSV"))
			return
		}
		if len(headers) == 0 {
			return
		}

		for {
			row, err := cr.Read()
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				yield(nil, wrapFileErr(err, "The file is not valid CSV"))
				return
			}
			rec := make(map[string]any, len(headers))
			nonEmpty := false
			for i, h := range headers {
				if i < len(row) {
					rec[h] = row[i]
					if strings.TrimSpace(row[i]) != "" {
						nonEmpty = true
					}
				} else {
					rec[h] = nil
				}
			}
			for i := len(headers); i < len(row); i++ {
				if strings.TrimSpace(row[i]) != "" {
					nonEmpty = true
				}
			}
			if nonEmpty {
				if !yield(rec, nil) {
					return
				}
			}
		}
	}
}

func ReadRecords(filePath string, maxBytes int64) iter.Seq2[map[string]any, error] {
	return func(yield func(map[string]any, error) bool) {
		if archive, err := zip.OpenReader(filePath); err == nil {
			defer archive.Close()

			members := make([]*zip.File, 0, len(archive.File))
			for _, f := range archive.File {
				if wantedMember(f.Name) {
					members = append(members, f)
				}
			}
			if len(members) == 0 {
				yield(nil, &ImportFileError{Message: "The archive holds no listening history"})
				return
			}
			slices.SortFunc(members, func(a, b *zip.File) int {
				return cmp.Compare(a.Name, b.Name)
			})

			budget := maxBytes
			for _, f := range members {
				rc, err := f.Open()
				if err != nil {
					yield(nil, &ImportFileError{Message: fmt.Sprintf("Could not read archive entry (%v)", err)})
					return
				}
				counted := &countedReader{r: rc, budget: &budget}
				text := newUTF8Reader(counted)
				var seq iter.Seq2[map[string]any, error]
				if isCSVPath(f.Name) {
					seq = iterCSV(text)
				} else {
					seq = IterJSON(text)
				}
				stopped := false
				for rec, err := range seq {
					if !yield(rec, err) {
						stopped = true
						break
					}
					if err != nil {
						stopped = true
						break
					}
				}
				_ = rc.Close()
				if stopped {
					return
				}
			}
			return
		}

		file, err := os.Open(filePath)
		if err != nil {
			yield(nil, err)
			return
		}
		defer file.Close()

		var seq iter.Seq2[map[string]any, error]
		if isCSVPath(filePath) || looksLikeCSV(file) {
			seq = iterCSV(newUTF8Reader(file))
		} else {
			seq = IterJSON(newUTF8Reader(file))
		}
		for rec, err := range seq {
			if !yield(rec, err) {
				return
			}
			if err != nil {
				return
			}
		}
	}
}

func textOrNone(value any) *string {
	s, ok := value.(string)
	if !ok {
		return nil
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func intOrNone(value any) *int {
	switch v := value.(type) {
	case bool, nil:
		return nil
	case int:
		return &v
	case int64:
		i := int(v)
		return &i
	case float64:
		i := int(v)
		return &i
	case json.Number:
		if i64, err := strconv.ParseInt(string(v), 10, 64); err == nil {
			i := int(i64)
			return &i
		}
		if f, err := strconv.ParseFloat(string(v), 64); err == nil {
			i := int(f)
			return &i
		}
		return nil
	default:
		return nil
	}
}

func intFromStr(value any) *int {
	if i := intOrNone(value); i != nil {
		return i
	}
	s, ok := value.(string)
	if !ok {
		return nil
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	if i64, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		i := int(i64)
		return &i
	}
	if f, err := strconv.ParseFloat(trimmed, 64); err == nil {
		i := int(f)
		return &i
	}
	return nil
}

func isTruthy(v any) bool {
	if v == nil {
		return false
	}
	switch x := v.(type) {
	case string:
		return x != ""
	case bool:
		return x
	case int:
		return x != 0
	case int64:
		return x != 0
	case float64:
		return x != 0
	case json.Number:
		if i, err := strconv.ParseInt(string(x), 10, 64); err == nil {
			return i != 0
		}
		if f, err := strconv.ParseFloat(string(x), 64); err == nil {
			return f != 0
		}
		return string(x) != ""
	case []any:
		return len(x) > 0
	case []string:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	default:
		return true
	}
}

func firstTruthy(vals ...any) any {
	for _, v := range vals {
		if isTruthy(v) {
			return v
		}
	}
	return nil
}

var isoLayoutsWithTZ = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05.999999999-0700",
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999-0700",
}

var isoLayoutsNaive = []string{
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02",
}

func parseISO8601(s string) (time.Time, bool) {
	for _, layout := range isoLayoutsWithTZ {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	for _, layout := range isoLayoutsNaive {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func truncateSubsecond(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), u.Hour(), u.Minute(), u.Second(), 0, time.UTC)
}

func listenedAt(value any) *time.Time {
	if seconds := intOrNone(value); seconds != nil {
		t := time.Unix(int64(*seconds), 0).UTC()
		return &t
	}
	if s, ok := value.(string); ok {
		if t, ok := parseISO8601(s); ok {
			return &t
		}
	}
	return nil
}

func parseSpotify(record map[string]any) (*Play, Skip) {
	track := textOrNone(record["master_metadata_track_name"])
	artist := textOrNone(record["master_metadata_album_artist_name"])
	msPlayed := intOrNone(record["ms_played"])
	if track == nil || artist == nil || msPlayed == nil {
		return nil, SkipNotMusic
	}
	if incog, ok := record["incognito_mode"].(bool); ok && incog {
		return nil, SkipPrivate
	}
	tsStr := fmt.Sprint(record["ts"])
	ended, ok := parseISO8601(tsStr)
	if !ok {
		return nil, SkipUnknown
	}
	playedAt := truncateSubsecond(ended.Add(-time.Duration(*msPlayed) * time.Millisecond))
	return &Play{
		Source:   "spotify",
		Artist:   *artist,
		Track:    *track,
		Album:    textOrNone(record["master_metadata_album_album_name"]),
		PlayedAt: playedAt,
		PlayedMS: msPlayed,
	}, SkipNone
}

func msField(info map[string]any, key string) *int {
	if ms := intOrNone(info[key+"_ms"]); ms != nil {
		return ms
	}
	if sec := intOrNone(info[key]); sec != nil {
		ms := *sec * 1000
		return &ms
	}
	return nil
}

func parseMBID(value any) *string {
	switch v := value.(type) {
	case []any:
		if len(v) > 0 {
			value = v[0]
		} else {
			value = nil
		}
	case []string:
		if len(v) > 0 {
			value = v[0]
		} else {
			value = nil
		}
	}
	text := textOrNone(value)
	if text != nil && utf8.RuneCountInString(*text) == 36 {
		return text
	}
	return nil
}

func parseListenBrainz(record map[string]any) (*Play, Skip) {
	meta, ok := record["track_metadata"].(map[string]any)
	if !ok || meta == nil {
		return nil, SkipNotMusic
	}
	artist := textOrNone(meta["artist_name"])
	track := textOrNone(meta["track_name"])
	playedAt := listenedAt(record["listened_at"])
	if artist == nil || track == nil {
		return nil, SkipNotMusic
	}
	if playedAt == nil {
		return nil, SkipUnknown
	}

	var info map[string]any
	if raw := meta["additional_info"]; raw == nil {
		info = map[string]any{}
	} else if m, ok := raw.(map[string]any); ok {
		info = m
	} else {
		return nil, SkipUnknown
	}

	var mapping map[string]any
	if raw := meta["mbid_mapping"]; raw == nil {
		mapping = map[string]any{}
	} else if m, ok := raw.(map[string]any); ok {
		mapping = m
	} else {
		return nil, SkipUnknown
	}

	return &Play{
		Source:     "listenbrainz",
		Artist:     *artist,
		Track:      *track,
		Album:      textOrNone(meta["release_name"]),
		PlayedAt:   *playedAt,
		PlayedMS:   msField(info, "duration_played"),
		DurationMS: msField(info, "duration"),
		TrackMBID:  parseMBID(firstTruthy(info["recording_mbid"], mapping["recording_mbid"])),
		ArtistMBID: parseMBID(firstTruthy(info["artist_mbids"], mapping["artist_mbids"])),
		AlbumMBID:  parseMBID(firstTruthy(info["release_mbid"], mapping["release_mbid"])),
	}, SkipNone
}

func parseAppleMusic(record map[string]any) (*Play, Skip) {
	if mt := textOrNone(record["Media Type"]); mt != nil {
		switch strings.ToUpper(*mt) {
		case "AUDIO", "SONG", "MUSIC":
		default:
			return nil, SkipNotMusic
		}
	}
	artist := textOrNone(record["Artist Name"])
	track := textOrNone(firstTruthy(record["Song Name"], record["Content Name"], record["Track Description"]))
	if artist == nil || track == nil {
		return nil, SkipNotMusic
	}
	tsRaw := textOrNone(firstTruthy(record["Event Start Timestamp"], record["Event End Timestamp"]))
	if tsRaw == nil {
		return nil, SkipUnknown
	}
	playedAt := listenedAt(*tsRaw)
	if playedAt == nil {
		return nil, SkipUnknown
	}
	return &Play{
		Source:     "apple_music",
		Artist:     *artist,
		Track:      *track,
		Album:      textOrNone(firstTruthy(record["Album Name"], record["Container Name"])),
		PlayedAt:   truncateSubsecond(*playedAt),
		PlayedMS:   intFromStr(record["Play Duration Milliseconds"]),
		DurationMS: intFromStr(record["Media Duration In Milliseconds"]),
	}, SkipNone
}

func parseTidal(record map[string]any) (*Play, Skip) {
	artist := textOrNone(firstTruthy(record["artistName"], record["artist"], record["Artist"]))
	track := textOrNone(firstTruthy(record["trackName"], record["track"], record["title"], record["Title"]))
	if artist == nil || track == nil {
		return nil, SkipNotMusic
	}
	tsRaw := firstTruthy(
		record["playedAt"],
		record["timestamp"],
		record["eventTimestamp"],
		record["date"],
		record["Date"],
	)
	playedAt := listenedAt(tsRaw)
	if playedAt == nil {
		return nil, SkipUnknown
	}
	playedMS := intFromStr(firstTruthy(record["playDurationMs"], record["msPlayed"]))
	if playedMS == nil {
		if playedSec := intFromStr(firstTruthy(record["playDuration"], record["durationPlayed"])); playedSec != nil {
			ms := *playedSec * 1000
			playedMS = &ms
		}
	}
	durMS := intFromStr(record["durationMs"])
	if durMS == nil {
		if durSec := intFromStr(firstTruthy(record["duration"], record["Duration"])); durSec != nil {
			ms := *durSec * 1000
			durMS = &ms
		}
	}
	return &Play{
		Source:     "tidal",
		Artist:     *artist,
		Track:      *track,
		Album:      textOrNone(firstTruthy(record["albumName"], record["album"], record["Album"])),
		PlayedAt:   truncateSubsecond(*playedAt),
		PlayedMS:   playedMS,
		DurationMS: durMS,
	}, SkipNone
}

func hasKey(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}

func hasAnyKey(m map[string]any, keys ...string) bool {
	for _, k := range keys {
		if _, ok := m[k]; ok {
			return true
		}
	}
	return false
}

func ParseRecord(record map[string]any) (*Play, Skip) {
	if hasKey(record, "ts") && hasKey(record, "ms_played") {
		return parseSpotify(record)
	}
	if hasKey(record, "listened_at") && hasKey(record, "track_metadata") {
		return parseListenBrainz(record)
	}
	if hasKey(record, "Artist Name") &&
		hasAnyKey(record, "Event Start Timestamp", "Event End Timestamp", "Play Duration Milliseconds") {
		return parseAppleMusic(record)
	}
	if hasAnyKey(record, "artistName", "artist", "Artist") &&
		hasAnyKey(record, "trackName", "track", "title", "Title") &&
		hasAnyKey(record, "playedAt", "timestamp", "eventTimestamp", "date", "Date") {
		return parseTidal(record)
	}
	return nil, SkipUnknown
}

func Scrobblable(play Play, durationMS *int) bool {
	if durationMS != nil && *durationMS < MinPlayedMS {
		return false
	}
	if play.PlayedMS == nil {
		return true
	}
	if *play.PlayedMS < MinPlayedMS {
		return false
	}
	if durationMS == nil {
		return true
	}
	threshold := min(float64(*durationMS)/2.0, float64(EnoughPlayedMS))
	return float64(*play.PlayedMS) >= threshold
}
