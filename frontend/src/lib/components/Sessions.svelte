<script lang="ts">
  import type { Habits } from '#lib/api/client.ts';
  import { formatCount, formatLongDate } from '#lib/format.ts';
  import { artistHref, trackHref } from '#lib/links.ts';
  import SectionHead from './SectionHead.svelte';

  let { habits, base = '', tz = 'UTC' }: { habits: Habits; base?: string; tz?: string | null } =
    $props();
</script>

<section>
  <SectionHead title="Sessions" level={3} />

  {#if habits.session_count === 0}
    <p class="empty">No listening sessions in this range yet.</p>
  {:else}
    <div class="metrics">
      <div>
        <span class="val">{formatCount(habits.session_count)}</span>
        <span class="label">sessions</span>
      </div>
      <div>
        <span class="val">{habits.avg_session_minutes} min</span>
        <span class="label">average length</span>
      </div>
      <div>
        <span class="val">{habits.avg_session_tracks}</span>
        <span class="label">tracks per session</span>
      </div>
    </div>

    <div class="cols">
      <div>
        <h4>Top session openers</h4>
        {#if habits.top_openers.length === 0}
          <p class="empty">None yet.</p>
        {:else}
          <ol>
            {#each habits.top_openers as o (`${o.artist}-${o.track}`)}
              <li>
                <span class="item">
                  <a href={trackHref(base, o.artist, o.track)}>{o.track}</a>
                  <span class="sub">
                    — <a href={artistHref(base, o.artist)}>{o.artist}</a>
                  </span>
                </span>
                <span class="count">{o.count}×</span>
              </li>
            {/each}
          </ol>
        {/if}
      </div>

      <div>
        <h4>On repeat</h4>
        {#if habits.repeat_streaks.length === 0}
          <p class="empty">No 3+ consecutive repeats in this range.</p>
        {:else}
          <ol>
            {#each habits.repeat_streaks as r (`${r.artist}-${r.track}-${r.started_at}`)}
              <li>
                <span class="item">
                  <a href={trackHref(base, r.artist, r.track)}>{r.track}</a>
                  <span class="sub">
                    — {r.artist} · {formatLongDate(r.started_at, tz)}
                  </span>
                </span>
                <span class="count">{r.count}×</span>
              </li>
            {/each}
          </ol>
        {/if}
      </div>
    </div>
  {/if}
</section>

<style>
  h4 {
    margin: 0 0 0.6rem;
    color: var(--text-muted);
    font-size: 0.95rem;
    font-weight: 600;
  }
  .metrics {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 14px 24px;
    margin-bottom: 18px;
  }
  .val {
    display: block;
    font-size: 26px;
    font-weight: 750;
    letter-spacing: -0.03em;
    line-height: 1.1;
  }
  .label {
    display: block;
    color: var(--text-muted);
    font-size: 11px;
  }
  .cols {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(16rem, 100%), 1fr));
    gap: 1.25rem;
  }
  ol {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
  }
  li {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 0.75rem;
    font-size: 0.9rem;
  }
  .item {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  a {
    color: var(--text);
    text-decoration: none;
  }
  a:hover {
    color: var(--accent-text);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .sub {
    color: var(--text-dim);
    font-size: 0.82rem;
  }
  .count {
    flex-shrink: 0;
    color: var(--accent-text);
    font-size: 0.82rem;
  }
  .empty {
    color: var(--text-dim);
    margin: 0;
  }
</style>
