from tidalwave.enrich.matching import (
    TrackCandidate,
    accepts,
    accepts_album,
    album_key,
    pick_length,
    title_key,
    wanted_for,
)

W = wanted_for(
    "Nova Rail, Kite Sun", "Nova Rail, Kite Sun", "Glass Hour (feat. Kite Sun)", "Glass Hour"
)


def c(**kw) -> TrackCandidate:
    values = {
        "title": "Glass Hour", "artists": ("Nova Rail",), "albums": ("Glass Hour",),
        "length_sec": 201, "score": 100, "full_credits": False,
    }
    values.update(kw)
    return TrackCandidate(**values)


def test_wanted_splits_and_deduplicates_artists():
    w = wanted_for("Nova Rail", "Nova Rail, Kite Sun", "Glass Hour", None)
    assert w.artist == "Nova Rail"
    assert w.artists == ("Nova Rail", "Kite Sun")


def test_feat_part_and_punctuation_are_ignored():
    assert accepts(W, c(title="Glass Hour!"))


def test_with_and_from_parts_are_ignored():
    assert title_key('Glass Hour (from the Series "Night Shift")') == title_key("Glass Hour")
    assert title_key("Glass Hour [with Kite Sun]") == title_key("Glass Hour")


def test_extended_mix_is_a_different_title():
    assert not accepts(W, c(title="Glass Hour (Extended Mix)"))


def test_unrelated_top_hit_is_rejected():
    assert not accepts(W, c(title="Paper Crown", artists=("Big Star Name",)))


def test_other_artist_with_same_title_is_rejected():
    assert not accepts(W, c(artists=("Somebody Else",)))


def test_same_named_artist_on_other_album_is_rejected():
    assert not accepts(W, c(albums=("Club Night Mix 2011",)))


def test_deluxe_edition_counts_as_same_album():
    assert accepts(W, c(albums=("Other Record", "Glass Hour (Deluxe Edition)")))
    assert album_key("Glass Hour [Remastered 2020]") == album_key("Glass Hour")


def test_length_outside_bounds_is_rejected():
    assert not accepts(W, c(length_sec=12))
    assert not accepts(W, c(length_sec=None))
    assert not accepts(W, c(length_sec=10801))
    assert accepts(W, c(length_sec=30))


def test_no_album_multi_artist_needs_full_credits():
    w = wanted_for("Nova Rail, Kite Sun", "Nova Rail, Kite Sun", "Glass Hour", None)
    assert not accepts(w, c(albums=(), full_credits=False))
    assert not accepts(w, c(albums=(), full_credits=True))
    assert accepts(w, c(albums=(), artists=("Nova Rail", "Kite Sun"), full_credits=True))


def test_no_album_single_artist_needs_no_album_match():
    w = wanted_for("Nova Rail", "Nova Rail", "Glass Hour", None)
    assert accepts(w, c(albums=("Anything",)))


def test_accents_and_scandinavian_letters_fold():
    w = wanted_for("Øland", "Øland", "Café", None)
    assert accepts(w, c(title="Cafe", artists=("Oland",), albums=()))


def test_pick_length_takes_most_common_among_accepted():
    found = pick_length(
        W, [c(length_sec=201, score=90), c(length_sec=200, score=99), c(length_sec=201, score=80)]
    )
    assert found == 201


def test_pick_length_tie_goes_to_best_score():
    assert pick_length(W, [c(length_sec=199, score=50), c(length_sec=205, score=99)]) == 205


def test_pick_length_only_looks_at_five_best():
    rejected = [c(title=f"Other {i}", score=100 - i) for i in range(5)]
    assert pick_length(W, [*rejected, c(score=1)]) is None


def test_pick_length_none_without_accepted_candidate():
    assert pick_length(W, [c(artists=("Somebody Else",))]) is None


def test_accepts_album_needs_title_and_artist():
    artists = W.artists
    assert accepts_album(artists, "Glass Hour", "Glass Hour (Deluxe)", ("Kite Sun",))
    assert not accepts_album(artists, "Glass Hour", "Glass Hour", ("Somebody Else",))
    assert not accepts_album(artists, "Glass Hour", "Paper Crown", ("Nova Rail",))
