# Redesign Stage 4 (Detail Pages, List Pages, Title Heads) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move the artist, album, track and genre pages and the three list pages onto the page head and the card-free body of Overview, give every remaining page a title head, and delete the components the redesign has replaced.

**Architecture:** The texts of these heads are pure functions in `lib/detailHead.ts`. `DetailHead.svelte` wraps `PageHead` for the four detail pages (cover, name, sentence, tags, first and last heard, platform links, cover tint) and replaces `DetailHeader.svelte`. The bodies reuse `RankList`, `Rhythm` and `RecentStrip` from stage 2. The pages keep their loading through `loadDetail` and lose the bucket switch.

**Tech Stack:** SvelteKit with Svelte 5 runes, TypeScript, vitest with Testing Library, Playwright. No backend change.

**Spec:** `docs/superpowers/specs/2026-12-25-redesign-design.md` (section "Detail and list pages", "Kept functions", stage 4 under "Stages"). Mockup: `docs/superpowers/specs/2026-12-25-redesign-mockups/pages.html#page=artist`.

**Branch:** `feat/redesign-detail-and-lists`, created from `master` after stage 3 is merged.

**Before starting:** check these names from stages 1 to 3 against `master`: `PageHead.svelte` and its props; `RankList`, `Rhythm`, `RecentStrip`, `AlbumWall`; `SentencePart`, `eyebrow`, `sentenceText` in `lib/overview.ts`; `ridgeSource` in `lib/periods.ts`; `selectedSpan` in `stores/shell.ts`; `rangeQuery`, `sharedQuery`; the `card` prop of `AlbumRuns`. Where a name differs, the code wins.

## Global Constraints

- No new dependencies. JetBrains Mono everywhere. Radii only from the tokens (8, 10, 16 px). No pill shapes: the 999 px radius of `.tag-pill` goes. No decorative borders, no second accent colour. Gradients only inside the page heads.
- Phone below 900 px, desktop from 900 px. Text aligns to a centred column of at most 1240 px.
- `prefers-reduced-motion` turns off every transition this stage adds.
- Phone, Latte and shared views work when the stage is done.
- Each page keeps the content it has today. Kept on purpose: the List/Race switch, sorting by listens or time, the collage dialog, platform links, genre tags, the tint from the cover.
- Removed on purpose: the day/week/month switch on the trend charts of detail and list pages.
- The bodies of Year, Compare, History, Import, Scrobbling, Spellings and Admin do not change; only their title block does.
- Fixtures and screenshots contain no real cover art.
- Everything committed is English. Conventional Commits. Code comments only where the code cannot say it.
- Commands use `pnpm`; where it is not on `PATH`, `corepack pnpm` or the binaries in `frontend/node_modules/.bin` do the same.

## Review Focus

1. A name of 70 characters without a space as the title of a detail page: it shrinks, wraps to two lines at most, breaks inside the word, and the page does not scroll sideways at 320 px. Tests in Task 1 and Task 3.
2. A subject without an image: the head has no image column and no broken image. Test in Task 2.
3. A cover whose colour cannot be read (a cross-origin image, a grey cover): the head keeps the mauve accent. Test in Task 2.
4. A subject without plays in the selected range: the sentence says so and the ridge is flat. Test in Task 1 and Task 3.
5. List pages sorted by time: values read as durations and the bars follow the seconds, not the play counts. Test in Task 5.

---

## File Structure

| File | Responsibility |
| --- | --- |
| `frontend/src/lib/detailHead.ts` | Sentences and title size for detail and list heads |
| `frontend/src/lib/components/DetailHead.svelte` | The head of artist, album, track and genre pages |
| `frontend/src/lib/components/FeaturedAlbum.svelte` | One large album tile with name and plays |

Deleted in Task 7: `DetailHeader.svelte`, `StatCard.svelte`, `AreaTrend.svelte`, `TopList.svelte`, `RecentList.svelte`, each with its test.

---

### Task 1: Head texts

**Files:**
- Create: `frontend/src/lib/detailHead.ts`, `frontend/src/lib/detailHead.test.ts`

**Interfaces:**
- Consumes: `SentencePart`, `sentenceText`; `formatCount`, `formatDuration`, `formatLongDate` from `format.ts`.
- Produces:

```ts
export function detailSentence(d: {
  listens: number; seconds: number; rank?: number | null; artists?: number;
}): SentencePart[];
export function listSentence(kind: 'artists' | 'tracks' | 'albums', count: number, top: string | null): SentencePart[];
export function titleSize(name: string): number;      // px: 84 up to 16 characters, one less per character, 40 from 60 characters on
export function heardLine(first: string, last: string, tz: string | null): string;   // 'first heard …  ·  last heard …'
```

- [ ] **Step 1: Write the failing tests**

```ts
it('tells plays, time and rank', () => {
  const parts = detailSentence({ listens: 409, seconds: 93600, rank: 1 });
  expect(sentenceText(parts)).toMatch(/^409 plays, .+ listened\. Number 1 in this range\.$/);
  expect(parts.filter((p) => p.strong).map((p) => p.text)).toEqual(['409 plays', 'Number 1']);
});
it('leaves out what it does not know', () => {
  expect(sentenceText(detailSentence({ listens: 409, seconds: 93600 }))).toMatch(/^409 plays, .+ listened\.$/);
  expect(sentenceText(detailSentence({ listens: 409, seconds: 0, rank: null }))).toBe('409 plays.');
  expect(sentenceText(detailSentence({ listens: 1, seconds: 0 }))).toBe('1 play.');
});
it('counts the artists of a genre', () => {
  expect(sentenceText(detailSentence({ listens: 312, seconds: 0, artists: 23 }))).toBe('312 plays. 23 artists.');
});
it('says so without plays', () => {
  expect(sentenceText(detailSentence({ listens: 0, seconds: 0, rank: null }))).toBe('No plays in this range.');
});
it('sums up a list', () => {
  expect(sentenceText(listSentence('artists', 95, 'Daft Punk'))).toBe('95 artists in this range. Most played: Daft Punk.');
  expect(sentenceText(listSentence('albums', 1, 'Discovery'))).toBe('1 album in this range. Most played: Discovery.');
  expect(sentenceText(listSentence('tracks', 0, null))).toBe('Nothing played in this range.');
});
it('shrinks long titles', () => {
  expect(titleSize('Daft Punk')).toBe(84);
  expect(titleSize('x'.repeat(16))).toBe(84);
  expect(titleSize('x'.repeat(38))).toBe(62);
  expect(titleSize('x'.repeat(70))).toBe(40);
});
```

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/detailHead.test.ts`
Expected: FAIL, module not found.

- [ ] **Step 3: Implement `detailHead.ts`**

`heardLine` formats both dates with `formatLongDate`, as the stat cards of `DetailHeader` do today.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib/detailHead.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/detailHead.ts frontend/src/lib/detailHead.test.ts
git commit -m "feat(frontend): texts for detail and list heads"
```

---

### Task 2: Detail head, featured album, small additions

**Files:**
- Create: `frontend/src/lib/components/DetailHead.svelte`, `DetailHead.test.ts`, `FeaturedAlbum.svelte`, `FeaturedAlbum.test.ts`
- Modify: `PageHead.svelte`, `PageHead.test.ts`, `RankList.svelte`, `RankList.test.ts`

**Interfaces:**
- Produces:

```ts
// PageHead.svelte gains
titleSize?: number;        // px for the h1 of a 'small' head; the title wraps to two lines at most and may break inside a word

// RankList.svelte gains
formatValue?: (n: number) => string;   // default formatCount
limit?: number;                         // rows shown before "show all (N)"; default: all

// DetailHead.svelte
let { kind, name, image, query, match, sentence, series = null, loading = false, first, last, tz = 'UTC', tags, facts }: {
  kind: 'artist' | 'album' | 'track' | 'genre';
  name: string;
  image?: string | null;                 // not passed for genres
  query?: string; match?: LinkhopMatchTarget;   // for the platform links; none for genres
  sentence: SentencePart[];
  series?: number[] | null;
  loading?: boolean;
  first?: string; last?: string; tz?: string | null;
  tags?: Snippet;                        // genre tags of an artist
  facts?: Snippet;                       // the line DetailHeader's `links` snippet carries today
} = $props();

// FeaturedAlbum.svelte
let { album, base = '' }: { album: AlbumCount; base?: string } = $props();
```

`DetailHead` renders `PageHead` with `size="small"`, `height={372}`, the eyebrow `eyebrow(kind, $selectedSpan?.span, today)`, the name as title at `titleSize(name)`, a 136 px cover as `image` when there is one, and below the sentence, in this order: tags, facts, `heardLine`, platform links. The tint works as in `DetailHeader` (`extractCoverColor`, `coverAccent`, per theme) and is passed as `accent`; without a usable colour no `accent` is passed.

- [ ] **Step 1: Write the failing tests**

`DetailHead.test.ts` takes over the cases of `DetailHeader.test.ts` for the platform links and the tint, and adds:

- `'shows eyebrow, name, sentence and the dates'`: kind `artist`, name "Daft Punk": the eyebrow starts with "artist", the `h1` is the name, "first heard" and "last heard" are in the document.
- `'has no image column without an image'`: `image={null}` renders no `img` and no `.image` element; a genre head the same.
- `'keeps mauve when the cover has no usable colour'`: with `extractCoverColor` resolving to `null` (mock the module as the old test does), the header's style has no `--accent`.
- `'sizes a long name down'`: a name of 70 characters gives the `h1` a font size of `40px`.

`PageHead.test.ts`: `'applies the title size'`. `RankList.test.ts`: `'formats values with the given function'` (values 7200 and 3600 with `formatDuration` read as durations, bars 100 % and 50 %), and `'shows the rest behind show all'` (`limit={10}` with 25 items: ten rows, a button "show all (25)", then 25 rows).

`FeaturedAlbum.test.ts`: a 236 px cover, the album name, the artist and the plays, all inside one link to the album; a missing cover renders the placeholder.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/components/DetailHead.test.ts src/lib/components/FeaturedAlbum.test.ts src/lib/components/PageHead.test.ts src/lib/components/RankList.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement**

Sizes from `.head` and `.onealbum` in the mockup `pages.html`.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib/components && pnpm check`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/components
git commit -m "feat(frontend): detail head, featured album, rank list options"
```

---

### Task 3: Artist page

**Files:**
- Modify: `frontend/src/lib/components/ArtistPage.svelte`, `ArtistPage.test.ts`, `frontend/tests/e2e/fixtures.ts`, `narrow.spec.ts`, `screens.spec.ts`

**Interfaces:**
- Consumes: `DetailHead`, `FeaturedAlbum`, `RankList`, `Rhythm`, `RecentStrip`, `detailSentence`, `ridgeSource`.
- Produces: the artist page of the mockup. Requests as today, with `q.bucket` and without a bucket override.

Head: `kind="artist"`, sentence `detailSentence({ listens, seconds, rank })`, tags as links to the genre pages with the 8 px radius, no facts line. Series: listens per bucket from `metricsOverTime` with the artist filter; with `ridgeSource` `'clock'`, `detail.hours`.

Body: `RankList` "Top tracks" (ten rows) beside `FeaturedAlbum` for the first album and `RankList` "Top albums" for the others; `Rhythm` when the artist has timing data; `RecentStrip`.

- [ ] **Step 1: Write the failing tests**

In `ArtistPage.test.ts`:

- `'opens with name, plays and rank'`: `h1` "Daft Punk"; the sentence matches `/^409 plays, .+ Number 1 in this range\.$/` for a detail with 409 listens and rank 1.
- `'links the tags to their genre pages'`: each tag is a link built by `genreHref`, and no element has the class `tag-pill`.
- `'features the top album and lists the others'`: the first album is the featured tile, the second and third are rows.
- `'has no bucket switch'`: no button named Day, Week or Month.
- `'says so without plays in the range'`: listens 0 gives "No plays in this range.".
- The tests for "Nothing found", the load error and the narrowed shared range stay.

End to end: `fixtures.ts` gains `withArtist(page, name)`, answering the artist requests with twelve tracks and three albums without covers. `narrow.spec.ts` gains `'an artist page with a very long name does not scroll sideways at 320 and 390 px'`, with a name of 70 characters without a space. `screens.spec.ts` adds the artist page as `artist-…`.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/components/ArtistPage.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement**

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm check && pnpm test && pnpm test:e2e tests/e2e/narrow.spec.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -A frontend
git commit -m "feat(frontend): artist page with head and a body without cards"
```

---

### Task 4: Album, track and genre pages

**Files:**
- Modify: `AlbumPage.svelte`, `TrackPage.svelte`, `GenrePage.svelte` in `frontend/src/lib/components/`, and their tests

**Interfaces:**
- Consumes: as Task 3, and `AlbumRuns` with `card={false}`.
- Produces, per page:

| Page | Head | Body, in order |
| --- | --- | --- |
| Album | `kind="album"`; facts: artist link, year, track count; sentence without rank | `Rhythm` when timing data exists; `AlbumRuns` with `single` and `card={false}`; `RankList` "Tracks" with every track |
| Track | `kind="track"`; facts: artist link, album link, length, "Loved" | "Appears on" as a plain list when there is more than one album; `Rhythm` when timing data exists; `RecentStrip` |
| Genre | `kind="genre"`, no image, no platform links, no dates; sentence with `artists` | `RankList` "Top artists" with 44 px covers and every artist |

Series as on the artist page, with the album, track or genre filter. In clock mode the genre head has no ridge, since its detail has no hours. "Loved" keeps its look with a radius from the tokens.

- [ ] **Step 1: Write the failing tests**

One block per page test file:

- `'opens with the head'`: `h1` is the album, track or genre name; the sentence starts with the play count; for the genre it ends with "23 artists." for a detail with 23 artists.
- `'keeps its facts and links'`: album: artist link, year, "12 tracks"; track: artist link, album link, the length, "Loved" when set.
- `'keeps its body'`: album: the played-through runs and every track row; track: "Appears on" with two albums, and absent with one; genre: every artist row with a cover.
- `'has no bucket switch and no stat cards'`.
- The tests for "Nothing found", the load error and the narrowed shared range stay.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/components/AlbumPage.test.ts src/lib/components/TrackPage.test.ts src/lib/components/GenrePage.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement**

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm check && pnpm test`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -A frontend/src
git commit -m "feat(frontend): album, track and genre pages with head and a body without cards"
```

---

### Task 5: List pages

**Files:**
- Modify: `frontend/src/lib/components/TopPage.svelte`, `TopPage.test.ts`, `frontend/tests/e2e/screens.spec.ts`

**Interfaces:**
- Consumes: `PageHead`, `RankList`, `listSentence`, `ridgeSource`.
- Produces: Artists, Tracks and Albums with a head and rows with 44 px covers.

Loading: today's requests, plus `summary(q.params)` for the count. `metricsOverTime` supplies the ridge.

Head, `size="small"` and `height={350}`:

| Prop | Value |
| --- | --- |
| `eyebrow` | `eyebrow(kind, $selectedSpan?.span, today)` |
| `title` | "Artists", "Tracks" or "Albums" |
| `sentence` | `listSentence(kind, distinct count from the summary, label of the first item)` |
| `series` | all listens per bucket, whatever the kind; the 24 hours in clock mode |
| `tools` | the groups "View" (List, Race; artists only) and "Sort by" (Listens, Time), and the button "Collage" (albums only), with the roles, labels and disabled rule they have today |

Body: `RankList` with `cover={44}`, every item, and `formatValue={formatDuration}` when sorted by time; track rows have covers. In the race view `ArtistRace` takes the place of the list; the head stays.

- [ ] **Step 1: Write the failing tests**

- `'opens with the section name and a summary'`: for artists with a summary of 95 distinct artists and "Daft Punk" first: `h1` "Artists", sentence "95 artists in this range. Most played: Daft Punk.".
- `'keeps its controls in the head'`: the groups "View" and "Sort by" and, for albums, "Collage" are inside the `header`; "View" exists for artists only.
- `'sorts by time with durations'`: after choosing "Time" the list request has `sort=time`, the values read as durations, and the first bar is 100 % wide.
- `'shows the race in place of the list'`: after choosing "Race" the list rows are gone and the head is still there.
- `'has no bucket switch'`.
- `'says so when nothing was played'`.
- The tests for the collage dialog, the stale response, the shared bucket and the error message stay.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/components/TopPage.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement**

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm check && pnpm test`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -A frontend
git commit -m "feat(frontend): list pages with head and larger covers"
```

---

### Task 6: Title heads on the remaining pages

**Files:**
- Modify: `YearIndex.svelte`, `YearReview.svelte`, `ComparePage.svelte`, `CompareView.svelte`, `InviteAccept.svelte`, `HistoryPage.svelte`, `ImportPage.svelte`, `ScrobblingPage.svelte`, `SpellingsPage.svelte`, `AdminPage.svelte` in `frontend/src/lib/components/`, and their tests

**Interfaces:**
- Consumes: `PageHead` with `size="title"`.
- Produces: each page opens with `PageHead`, an eyebrow and the title it has today.

| Page | Eyebrow | Title |
| --- | --- | --- |
| Year index | `year` | "Year" |
| Year review | `year in review` | the year |
| Compare | `compare` | "Compare" |
| Comparison | `compare` | "You and {partner}" |
| Invite | `compare` | the heading of the current state, as today |
| History | `history` | "Listening history" |
| Import | `your data` | "Import older history" |
| Scrobbling | `your data` | "Scrobbling" |
| Spellings | `your data` | the heading it has today |
| Admin | `admin` | the heading it has today |

Text that sits directly under a page's `h1` today becomes the head's children. Nothing else on these pages moves. Where an `h1` is part of a designed intro (the year review), only eyebrow and title change.

- [ ] **Step 1: Write the failing tests**

In each page's test file, one test `'opens with a title head'`: exactly one `h1` with the text from the table, inside a `header.page-head`, and a `.eyebrow` with the text from the table. For the year index, which shows no `h1` today, the test asserts the new one.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/components`
Expected: the ten new tests FAIL.

- [ ] **Step 3: Implement**

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm check && pnpm test && pnpm test:e2e`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -A frontend/src
git commit -m "feat(frontend): title heads on year, compare, history and data pages"
```

---

### Task 7: Remove what is no longer used

**Files:**
- Delete: `DetailHeader.svelte`, `StatCard.svelte`, `AreaTrend.svelte`, `TopList.svelte`, `RecentList.svelte` in `frontend/src/lib/components/`, each with its test
- Modify: `frontend/src/lib/theme/tokens.css`

- [ ] **Step 1: Confirm nothing imports them**

Run: `git grep -n "DetailHeader\|StatCard.svelte\|AreaTrend\|TopList\|RecentList" frontend/src`
Expected: only the five files themselves and their tests. If another file shows up, that page was missed in Tasks 3 to 6; finish it first. `StatCardDialog.svelte` and `lib/statCard.ts` are different things and stay.

- [ ] **Step 2: Delete the files and the dead styles**

In `tokens.css`, remove the `.dashboard` rules that no markup uses any more (check each of `.dashboard`, `.row`, `.tops`, `.charts`, `.stats`, `.trends` with `git grep` before removing it). `.glass` stays; the Year pages use it.

- [ ] **Step 3: Run everything**

Run: `cd frontend && pnpm check && pnpm test && pnpm build && pnpm test:e2e`
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add -A frontend
git commit -m "refactor(frontend): remove components the redesign replaced"
```

---

### Task 8: Check in the browser, screenshots, pull request

- [ ] **Step 1: Run the whole suite**

Run: `cd frontend && pnpm check && pnpm test && pnpm build && pnpm test:e2e && SCREENS=1 pnpm test:e2e tests/e2e/screens.spec.ts`
Expected: all PASS.

- [ ] **Step 2: Look at the result**

Compare the artist screenshots with the mockup. Then run against a backend with data and go through the spec's "Kept functions" list item by item, on desktop and at 390 px, in both themes and through a share link: every range, the stat card dialog, the collage, the race, both sort orders, search with `/`, the account panel with export and weekly report, now playing, the connect banner, the import note, platform links, genre tags, the Admin link. Open an artist, an album, a track and a genre with a long name and one without a cover.

- [ ] **Step 3: Open the pull request**

Push `feat/redesign-detail-and-lists` and open a pull request against `master`, titled `feat: redesign stage 4, detail and list pages`. The description names what changed for users, including the removed bucket switch, lists the deleted components, and carries the screenshots; if they cannot be uploaded with the tool at hand, say so and name the local path. Do not merge.
