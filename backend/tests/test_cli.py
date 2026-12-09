import logging

import respx

from tidalwave import cli


def test_cli_exposes_poll_and_backfill_entrypoints():
    assert callable(cli.poll)
    assert callable(cli.backfill)


def _scripts() -> dict[str, str]:
    import tomllib
    from pathlib import Path

    return tomllib.loads(
        (Path(__file__).parent.parent / "pyproject.toml").read_text()
    )["project"]["scripts"]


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


def _record_steps(monkeypatch, events, report=None):
    def step(name, result=0):
        async def run(session, sources, **kwargs):
            if name == "poll":
                events.append("poll")
                return report or {}
            if name == "years":
                events.append(("years", sources._base, kwargs))
            else:
                events.append((name, [s.name for s in sources], kwargs))
            return result

        return run

    monkeypatch.setattr(cli, "make_engine", lambda settings: None)
    monkeypatch.setattr(cli, "make_session_factory", lambda engine: lambda: _Session(events))
    monkeypatch.setattr(cli, "poll_all_users", step("poll"))
    monkeypatch.setattr(cli, "fill_missing_durations", step("lengths"))
    monkeypatch.setattr(cli, "fill_missing_covers", step("covers"))
    monkeypatch.setattr(cli, "fill_missing_artist_tags", step("genres"))
    monkeypatch.setattr(cli, "fill_missing_album_years", step("years"))


async def test_poll_runs_the_chains_in_order_and_commits_after_each(monkeypatch):
    events: list[object] = []
    monkeypatch.setenv("TIDALWAVE_MUSICBRAINZ_URL", "http://mirror.test/ws/2")
    monkeypatch.setenv("TIDALWAVE_MUSICBRAINZ_BUDGET", "7")
    _record_steps(monkeypatch, events)

    await cli._poll()

    chain = ["lastfm", "musicbrainz", "deezer"]
    budgets = {"budgets": {"lastfm": 50, "musicbrainz": 7, "deezer": 100}}
    assert events == [
        "poll", "commit",
        ("lengths", chain, {**budgets, "user_id": None}), "commit",
        ("covers", chain, budgets), "commit",
        ("genres", ["lastfm", "musicbrainz"],
         {"budgets": {"lastfm": 50, "musicbrainz": 3, "deezer": 100}}), "commit",
        ("years", "http://mirror.test/ws/2", {"max_albums": 7}), "commit",
    ]


async def test_zero_budget_leaves_source_out(monkeypatch):
    events: list[object] = []
    monkeypatch.setenv("TIDALWAVE_DEEZER_BUDGET", "0")
    monkeypatch.setenv("TIDALWAVE_MUSICBRAINZ_BUDGET", "0")
    _record_steps(monkeypatch, events)

    await cli._poll()

    assert [e[1] for e in events if isinstance(e, tuple) and e[0] != "years"] == [
        ["lastfm"], ["lastfm"], ["lastfm"],
    ]
    assert not any(isinstance(e, tuple) and e[0] == "years" for e in events)


async def test_unavailable_lastfm_is_left_out_of_enrichment(monkeypatch):
    events: list[object] = []
    _record_steps(monkeypatch, events, report={"a": "unavailable", "b": "unavailable"})

    await cli._poll()

    assert events[2] == (
        "lengths", ["musicbrainz", "deezer"],
        {"budgets": {"lastfm": 50, "musicbrainz": 20, "deezer": 100}, "user_id": None},
    )


async def test_backfill_enrichment_runs_without_budgets(monkeypatch):
    events: list[object] = []
    _record_steps(monkeypatch, events)

    await cli._backfill_enrichment()

    assert events[0] == (
        "lengths", ["lastfm", "musicbrainz", "deezer"], {"budgets": None, "user_id": None}
    )
    assert ("years", "https://musicbrainz.org/ws/2", {"max_albums": None}) in events


@respx.mock
async def test_poll_keeps_request_urls_with_keys_out_of_the_log(monkeypatch, caplog):
    respx.get("https://ws.audioscrobbler.com/2.0/").respond(json={})

    class Session:
        async def commit(self):
            pass

        async def __aenter__(self):
            return self

        async def __aexit__(self, *exc):
            return None

    async def poll(session, client, **kwargs):
        await client._http.get(
            "https://ws.audioscrobbler.com/2.0/", params={"api_key": "API-KEY-1", "sk": "SESSION-KEY-1"}
        )
        return {"alice": 1}

    async def nothing(session, client, **kwargs):
        return 0

    monkeypatch.setattr(cli, "make_engine", lambda settings: None)
    monkeypatch.setattr(cli, "make_session_factory", lambda engine: Session)
    monkeypatch.setattr(cli, "poll_all_users", poll)
    for step in ("fill_missing_durations", "fill_missing_covers", "fill_missing_artist_tags",
                 "fill_missing_album_years"):
        monkeypatch.setattr(cli, step, nothing)
    caplog.set_level(logging.INFO)

    await cli._poll()

    assert "poll report: {'alice': 1}" in caplog.text
    assert "API-KEY-1" not in caplog.text
    assert "SESSION-KEY-1" not in caplog.text
