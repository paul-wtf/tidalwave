import json
from datetime import UTC, datetime

from tidalwave.imports.parsers import Play, Skip, parse_record, read_records


def test_apple_music_csv_parsing(tmp_path):
    csv_file = tmp_path / "Apple Music Play Activity.csv"
    csv_file.write_text(
        "Artist Name,Song Name,Album Name,Media Type,Event Start Timestamp,"
        "Play Duration Milliseconds,Media Duration In Milliseconds\n"
        "Kavinsky,Nightcall,OutRun,AUDIO,2026-05-01T18:30:00Z,257000,258000\n"
        "Show,Trailer,,VIDEO,2026-05-01T19:00:00Z,40000,40000\n",
        encoding="utf-8",
    )
    records = list(read_records(csv_file, max_bytes=1024 * 1024))
    assert len(records) == 2
    first = parse_record(records[0])
    assert isinstance(first, Play)
    assert first.source == "apple_music"
    assert first.artist == "Kavinsky"
    assert first.track == "Nightcall"
    assert first.album == "OutRun"
    assert first.played_at == datetime(2026, 5, 1, 18, 30, 0, tzinfo=UTC)
    assert first.played_ms == 257000
    assert first.duration_ms == 258000
    assert parse_record(records[1]) is Skip.NOT_MUSIC


def test_tidal_gdpr_json_and_csv_parsing(tmp_path):
    json_file = tmp_path / "tidal_history.json"
    json_file.write_text(
        json.dumps([
            {
                "artistName": "Daft Punk",
                "trackName": "Aerodynamic",
                "albumName": "Discovery",
                "playedAt": "2026-06-02T20:00:00Z",
                "playDuration": 210,
                "duration": 212,
            }
        ]),
        encoding="utf-8",
    )
    records = list(read_records(json_file, max_bytes=1024 * 1024))
    parsed = parse_record(records[0])
    assert isinstance(parsed, Play)
    assert parsed.source == "tidal"
    assert parsed.artist == "Daft Punk"
    assert parsed.track == "Aerodynamic"
    assert parsed.album == "Discovery"
    assert parsed.played_ms == 210_000
    assert parsed.duration_ms == 212_000

    csv_file = tmp_path / "tidal_streams.csv"
    csv_file.write_text(
        "Artist,Title,Album,Date,Duration\n"
        "Kavinsky,Odd Look,OutRun,2026-06-03T10:15:00Z,250\n",
        encoding="utf-8",
    )
    csv_records = list(read_records(csv_file, max_bytes=1024 * 1024))
    csv_play = parse_record(csv_records[0])
    assert isinstance(csv_play, Play)
    assert csv_play.source == "tidal"
    assert csv_play.track == "Odd Look"
