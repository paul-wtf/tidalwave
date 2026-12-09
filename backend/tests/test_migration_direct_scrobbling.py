from test_migrations import _sql, scratch  # noqa: F401


async def test_existing_lookup_rows_count_as_asked_of_lastfm(scratch):  # noqa: F811
    conn, _ = scratch
    await conn.execute(_sql("upgrade", "d4e81a3c9f02"))
    await conn.execute(
        "INSERT INTO track_durations (artist, track_title, duration_sec) VALUES ('A', 'T', NULL)"
    )
    await conn.execute("INSERT INTO album_art (artist, album, image_url) VALUES ('A', 'B', NULL)")
    await conn.execute("INSERT INTO artist_tags (artist, tags) VALUES ('A', '{}')")

    await conn.execute(_sql("upgrade", "d4e81a3c9f02:e7d3a1c95b20"))

    for table in ("track_durations", "album_art", "artist_tags"):
        assert await conn.fetchval(f"SELECT sources_asked FROM {table}") == ["lastfm"], table
    await conn.execute("INSERT INTO artist_tags (artist, tags) VALUES ('C', '{}')")
    assert await conn.fetchval("SELECT sources_asked FROM artist_tags WHERE artist = 'C'") == []
