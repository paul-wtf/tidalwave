import logging
from datetime import UTC, datetime

import respx

from seed import Scrobble, add_user, upsert_listens
from tidalwave import cli


def _scripts() -> dict[str, str]:
    import tomllib
    from pathlib import Path

    return tomllib.loads(
        (Path(__file__).parent.parent / "pyproject.toml").read_text()
    )["project"]["scripts"]


def test_enrich_cli_registered_and_poll_and_backfill_gone():
    assert callable(cli.enrich)
    scripts = _scripts()
    assert scripts["tidalwave-enrich"] == "tidalwave.cli:enrich"
    assert "tidalwave-poll" not in scripts
    assert "tidalwave-backfill" not in scripts
    assert not hasattr(cli, "poll")
    assert not hasattr(cli, "backfill")


def test_link_tidal_cli_registered():
    assert _scripts()["tidalwave-link-tidal"] == "tidalwave.cli:link_tidal"


async def test_link_tidal_connects_a_profile(db_session):
    user = await add_user(db_session, "oldtimer")
    assert await cli._link_tidal(db_session, "oldtimer", "42") is None
    assert user.tidal_user_id == "42"


async def test_link_tidal_finds_the_name_in_any_case(db_session):
    user = await add_user(db_session, "OldTimer")
    assert await cli._link_tidal(db_session, "oldtimer", "42") is None
    assert user.tidal_user_id == "42"


async def test_link_tidal_replaces_an_existing_link_only_when_asked(db_session):
    user = await add_user(db_session, "oldtimer", tidal_user_id="41")
    assert await cli._link_tidal(db_session, "oldtimer", "42") == (
        "oldtimer is already connected to Tidal user 41; pass --replace to change that"
    )
    assert user.tidal_user_id == "41"
    assert await cli._link_tidal(db_session, "oldtimer", "42", replace=True) is None
    assert user.tidal_user_id == "42"


async def test_link_tidal_refuses_unknown_names_and_ids_in_use(db_session):
    await add_user(db_session, "oldtimer")
    other = await add_user(db_session, "other", tidal_user_id="42")
    await upsert_listens(db_session, other.id, [
        Scrobble(artist="A", track_title="T", album=None, played_at=datetime(2026, 12, 1, tzinfo=UTC)),
    ])
    assert await cli._link_tidal(db_session, "nobody", "7") == "no profile is named 'nobody'"
    assert await cli._link_tidal(db_session, "oldtimer", "42") == (
        "Tidal user 42 belongs to another profile that has data"
    )


def test_backfill_covers_cli_registered():
    assert callable(cli.backfill_covers)
    assert _scripts()["tidalwave-backfill-covers"] == "tidalwave.cli:backfill_covers"


def test_backfill_tags_cli_registered():
    assert callable(cli.backfill_tags)
    assert _scripts()["tidalwave-backfill-tags"] == "tidalwave.cli:backfill_tags"


def test_backfill_years_cli_registered():
    assert callable(cli.backfill_years)
    assert _scripts()["tidalwave-backfill-years"] == "tidalwave.cli:backfill_years"


def test_weekly_report_cli_registered():
    assert callable(cli.weekly_report)
    assert _scripts()["tidalwave-weekly-report"] == "tidalwave.cli:weekly_report"


def test_backfill_enrichment_cli_registered():
    assert callable(cli.backfill_enrichment)
    assert _scripts()["tidalwave-backfill-enrichment"] == "tidalwave.cli:backfill_enrichment"


class _Session:
    def __init__(self, events):
        self.events = events

    async def commit(self):
        self.events.append("commit")

    async def __aenter__(self):
        return self

    async def __aexit__(self, *exc):
        return None


def _record_steps(monkeypatch, events):
    def step(name, result=0):
        async def run(session, sources, **kwargs):
            if name == "years":
                events.append(("years", sources._base, kwargs))
            else:
                events.append((name, [s.name for s in sources], kwargs))
            return result

        return run

    monkeypatch.setattr(cli, "make_engine", lambda settings: None)
    monkeypatch.setattr(cli, "make_session_factory", lambda engine: lambda: _Session(events))
    monkeypatch.setattr(cli, "fill_missing_durations", step("lengths"))
    monkeypatch.setattr(cli, "fill_missing_covers", step("covers"))
    monkeypatch.setattr(cli, "fill_missing_artist_tags", step("genres"))
    monkeypatch.setattr(cli, "fill_missing_album_years", step("years"))


async def test_enrich_runs_the_chains_in_order_and_commits_after_each(monkeypatch):
    events: list[object] = []
    monkeypatch.setenv("TIDALWAVE_MUSICBRAINZ_URL", "http://mirror.test/ws/2")
    monkeypatch.setenv("TIDALWAVE_MUSICBRAINZ_BUDGET", "7")
    _record_steps(monkeypatch, events)

    await cli._enrich_once()

    chain = ["musicbrainz", "deezer"]
    budgets = {"budgets": {"musicbrainz": 7, "deezer": 50}}
    assert events == [
        ("lengths", chain, {**budgets, "user_id": None}), "commit",
        ("covers", chain, budgets), "commit",
        ("genres", ["musicbrainz"], {"budgets": {"musicbrainz": 3, "deezer": 50}}), "commit",
        ("years", "http://mirror.test/ws/2", {"max_albums": 7}), "commit",
    ]


async def test_zero_budget_leaves_source_out(monkeypatch):
    events: list[object] = []
    monkeypatch.setenv("TIDALWAVE_DEEZER_BUDGET", "0")
    monkeypatch.setenv("TIDALWAVE_MUSICBRAINZ_BUDGET", "0")
    _record_steps(monkeypatch, events)

    await cli._enrich_once()

    assert [e[1] for e in events if isinstance(e, tuple) and e[0] != "years"] == [[], [], []]
    assert not any(isinstance(e, tuple) and e[0] == "years" for e in events)


async def test_backfill_enrichment_runs_without_budgets(monkeypatch):
    events: list[object] = []
    _record_steps(monkeypatch, events)

    await cli._backfill_enrichment()

    assert events[0] == (
        "lengths", ["musicbrainz", "deezer"], {"budgets": None, "user_id": None}
    )
    assert ("years", "https://musicbrainz.org/ws/2", {"max_albums": None}) in events


@respx.mock
async def test_enrich_keeps_request_urls_with_keys_out_of_the_log(monkeypatch, caplog):
    respx.get("https://lookup.test/").respond(json={})

    async def lengths(session, sources, **kwargs):
        await sources[0]._client._http.get(
            "https://lookup.test/", params={"api_key": "API-KEY-1", "sk": "SESSION-KEY-1"}
        )
        return 0

    async def nothing(session, sources, **kwargs):
        return 0

    monkeypatch.setattr(cli, "make_engine", lambda settings: None)
    monkeypatch.setattr(cli, "make_session_factory", lambda engine: lambda: _Session([]))
    monkeypatch.setattr(cli, "fill_missing_durations", lengths)
    for step in ("fill_missing_covers", "fill_missing_artist_tags", "fill_missing_album_years"):
        monkeypatch.setattr(cli, step, nothing)
    caplog.set_level(logging.INFO)

    await cli._enrich_once()

    assert "API-KEY-1" not in caplog.text
    assert "SESSION-KEY-1" not in caplog.text
