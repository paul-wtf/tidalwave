<script lang="ts">
  import type { Discoveries, Habits } from '#lib/api/client.ts';
  import { formatCount, formatLocalDate } from '#lib/format.ts';
  import { artistHref, trackHref } from '#lib/links.ts';
  import Cover from './Cover.svelte';

  let { discoveries, base = '', tz = 'UTC', monthly = [], allTime = false }: {
    discoveries: Discoveries | null;
    base?: string;
    tz?: string | null;
    monthly?: Habits['monthly_discovery'];
    allTime?: boolean;
  } = $props();

  const SHORT = 5;
  // Holds the list that was opened, so that new data starts short again.
  let opened = $state.raw<Discoveries['new_tracks']>();
  const expanded = $derived(opened === discoveries?.new_tracks);

  const listens = (n: number) => `${formatCount(n)} ${n === 1 ? 'listen' : 'listens'}`;
</script>

<section>
  <h3>Discoveries</h3>

  {#if allTime}
    <p class="empty">Pick a range to see discoveries.</p>
  {:else if discoveries}
    <h4>New artists</h4>
    {#if discoveries.new_artists.length === 0}
      <p class="empty">No new artists in this range.</p>
    {:else}
      <ul class="portraits">
        {#each discoveries.new_artists as a (a.artist)}
          <li>
            <Cover src={a.image_url} alt="" size={64} />
            <a class="name" href={artistHref(base, a.artist)}>{a.artist}</a>
            <span class="meta">{listens(a.listens)}, first heard {formatLocalDate(a.first_listen, tz)}</span>
          </li>
        {/each}
      </ul>
    {/if}

    <h4>New tracks ({formatCount(discoveries.new_tracks_count)})</h4>
    {#if discoveries.new_tracks.length === 0}
      <p class="empty">No new tracks in this range.</p>
    {:else}
      <ul class="rows">
        {#each expanded ? discoveries.new_tracks : discoveries.new_tracks.slice(0, SHORT) as t (`${t.artist}\u0000${t.track}`)}
          <li>
            <a class="name" href={trackHref(base, t.artist, t.track)}>{t.track}</a>
            <a class="artist" href={artistHref(base, t.artist)}>{t.artist}</a>
            <span class="meta">{listens(t.listens)}, first heard {formatLocalDate(t.first_listen, tz)}</span>
          </li>
        {/each}
      </ul>
      {#if discoveries.new_tracks.length > SHORT}
        <button
          type="button"
          aria-expanded={expanded}
          onclick={() => (opened = expanded ? undefined : discoveries.new_tracks)}
        >
          {expanded ? 'show less' : `show all (${formatCount(discoveries.new_tracks.length)})`}
        </button>
      {/if}
    {/if}

    <h4>Rediscoveries</h4>
    {#if discoveries.rediscoveries.length === 0}
      <p class="empty">No rediscoveries in this range.</p>
    {:else}
      <ul class="rows">
        {#each discoveries.rediscoveries as r (r.artist)}
          <li>
            <a class="name" href={artistHref(base, r.artist)}>{r.artist}</a>
            <span class="meta">
              back after {formatCount(r.gap_days)} days, last heard {formatLocalDate(r.previous_listen, tz)},
              {listens(r.listens)}
            </span>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}

  {#if monthly.length > 0}
    <h4>Monthly discovery rate</h4>
    <!-- A fixed gap alone is wider than a phone after a few years of months. -->
    <div
      class="bars"
      role="img"
      aria-label="Share of listens from new artists per month"
      style:column-gap="min(4px, {50 / monthly.length}%)"
    >
      {#each monthly as m (m.month)}
        <div
          class="bar-col"
          title={`${m.month}: ${Math.round(m.rate * 100)}% new (${m.new_listens}/${m.total_listens})`}
        >
          <div class="bar-fill" style:height={`${Math.max(4, Math.round(m.rate * 100))}%`}></div>
        </div>
      {/each}
    </div>
    <div class="axis">
      <span>{monthly[0].month}</span>
      <span>{monthly[monthly.length - 1].month}</span>
    </div>
  {/if}
</section>

<style>
  h3 {
    margin: 0;
    font-size: 19px;
    letter-spacing: -0.02em;
  }
  h4 {
    margin: 1.2rem 0 0.5rem;
    color: var(--text-muted);
    font-size: 0.95rem;
    font-weight: 600;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .portraits {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(8rem, 1fr));
    gap: 14px;
  }
  .portraits li {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 0.25rem;
    min-width: 0;
    line-height: 1.35;
    overflow-wrap: anywhere;
  }
  .rows li {
    display: flex;
    flex-wrap: wrap;
    gap: 0 0.75rem;
    align-items: center;
    padding: 0.4rem 0.6rem;
    border-radius: var(--r-xs);
  }
  .rows li:nth-child(odd) {
    background: var(--mantle);
  }
  .rows a {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  a {
    color: inherit;
    text-decoration: none;
  }
  a:hover {
    color: var(--accent-text);
  }
  .artist {
    color: var(--text-muted);
    font-size: 0.85rem;
  }
  .meta {
    color: var(--text-dim);
    font-size: 0.75rem;
  }
  .rows .meta {
    margin-left: auto;
  }
  button {
    margin-top: 0.5rem;
    padding: 0.22rem 0.55rem;
    border: 0;
    border-radius: var(--r-xs);
    background: var(--surface0);
    color: var(--text);
    font: inherit;
    font-size: 0.75rem;
    cursor: pointer;
  }
  button:hover {
    color: var(--accent-text);
  }
  .bars {
    display: flex;
    align-items: flex-end;
    height: 72px;
  }
  .bar-col {
    flex: 1;
    height: 100%;
    display: flex;
    align-items: flex-end;
    background: var(--surface0);
    border-radius: 3px;
    overflow: hidden;
  }
  .bar-fill {
    width: 100%;
    background: var(--accent-text);
    border-radius: 3px 3px 0 0;
  }
  .axis {
    display: flex;
    justify-content: space-between;
    margin-top: 0.25rem;
    color: var(--text-dim);
    font-size: 0.75rem;
  }
  .empty {
    color: var(--text-dim);
    margin: 0;
  }
  h3 + .empty {
    margin-top: 14px;
  }
</style>
