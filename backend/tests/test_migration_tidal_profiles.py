from test_migrations import _sql, scratch  # noqa: F401

BEFORE = "e7d3a1c95b20"


async def test_profiles_keep_their_name_and_lose_the_last_fm_state(scratch):  # noqa: F811
    conn, _ = scratch
    await conn.execute(_sql("upgrade", BEFORE))
    user_id = await conn.fetchval(
        "INSERT INTO users (lastfm_username, lastfm_session_key, disconnected)"
        " VALUES ('Listener', 'sk', true) RETURNING id"
    )
    await conn.execute("INSERT INTO allowlist_entries (lastfm_username) VALUES ('friend')")
    await conn.execute(
        "INSERT INTO sync_state (user_id, last_synced_at) VALUES ($1, now())", user_id
    )

    await conn.execute(_sql("upgrade", f"{BEFORE}:head"))

    row = await conn.fetchrow("SELECT * FROM users")
    assert row["username"] == "Listener"
    assert row["tidal_user_id"] is None
    assert "lastfm_session_key" not in row.keys() and "disconnected" not in row.keys()
    assert await conn.fetchval("SELECT count(*) FROM allowlist_entries") == 0
    await conn.execute("INSERT INTO allowlist_entries (email) VALUES ('a@b.test')")
    assert await conn.fetchval("SELECT to_regclass('sync_state')") is None

    await conn.execute("UPDATE users SET tidal_user_id = '42'")
    for statement in (
        "INSERT INTO users (username, tidal_user_id) VALUES ('other', '42')",
        "INSERT INTO users (username) VALUES ('LISTENER')",
        "INSERT INTO allowlist_entries (email) VALUES ('A@B.test')",
    ):
        try:
            await conn.execute(statement)
        except Exception as e:
            assert "unique" in str(e).lower() or "duplicate" in str(e).lower(), statement
        else:
            raise AssertionError(f"accepted: {statement}")

    await conn.execute(_sql("downgrade", f"head:{BEFORE}"))
    row = await conn.fetchrow("SELECT * FROM users")
    assert (row["lastfm_username"], row["lastfm_session_key"], row["disconnected"]) == (
        "Listener", "", False,
    )
    assert await conn.fetchval("SELECT count(*) FROM sync_state") == 0
