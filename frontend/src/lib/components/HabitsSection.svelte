<script lang="ts">
  import type { Habits } from '#lib/api/client.ts';
  import { formatCount, formatLongDate } from '#lib/format.ts';
  import { artistHref, trackHref } from '#lib/links.ts';

  let { habits, base = '', tz = 'UTC' }: { habits: Habits; base?: string; tz?: string | null } =
    $props();
</script>

<section class="glass habits">
  <h2>Listening habits</h2>

  {#if habits.session_count === 0}
    <p class="empty">No listening sessions in this range yet.</p>
  {:else}
    <div class="metrics">
      <div class="metric">
        <span class="label">Sessions</span>
        <span class="val">{formatCount(habits.session_count)}</span>
      </div>
      <div class="metric">
        <span class="label">Avg session</span>
        <span class="val">{habits.avg_session_minutes} min</span>
      </div>
      <div class="metric">
        <span class="label">Avg tracks / session</span>
        <span class="val">{habits.avg_session_tracks}</span>
      </div>
    </div>

    <div class="cols">
      <div>
        <h3>Top session openers</h3>
        {#if habits.top_openers.length === 0}
          <p class="empty">None yet.</p>
        {:else}
          <ol class="list">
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
        <h3>On repeat</h3>
        {#if habits.repeat_streaks.length === 0}
          <p class="empty">No 3+ consecutive repeats in this range.</p>
        {:else}
          <ol class="list">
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

    {#if habits.monthly_discovery.length > 0}
      <div class="discovery">
        <h3>Monthly discovery rate</h3>
        <div class="bars" role="img" aria-label="Share of listens from new artists per month">
          {#each habits.monthly_discovery as m (m.month)}
            <div
              class="bar-col"
              title={`${m.month}: ${Math.round(m.rate * 100)}% new (${m.new_listens}/${m.total_listens})`}
            >
              <div class="bar-fill" style:height={`${Math.max(4, Math.round(m.rate * 100))}%`}></div>
            </div>
          {/each}
        </div>
        <div class="axis">
          <span>{habits.monthly_discovery[0].month}</span>
          <span>{habits.monthly_discovery[habits.monthly_discovery.length - 1].month}</span>
        </div>
      </div>
    {/if}
  {/if}
</section>

<style>
  .habits {
    padding: 1.4rem 1.5rem;
    display: flex;
    flex-direction: column;
    gap: 1.1rem;
  }
  h2 {
    font-size: 1.35rem;
    margin: 0;
  }
  h3 {
    font-size: 0.95rem;
    color: var(--text-muted);
    margin: 0 0 0.6rem;
    font-weight: 600;
  }
  .metrics {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
    gap: 0.8rem;
  }
  .metric {
    background: var(--surface0);
    border-radius: var(--r-md, 10px);
    padding: 0.75rem 0.9rem;
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
  }
  .label {
    font-size: 0.78rem;
    color: var(--text-dim);
  }
  .val {
    font-size: 1.25rem;
    font-weight: 700;
    font-family: var(--font-mono);
  }
  .cols {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(16rem, 1fr));
    gap: 1.25rem;
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
  }
  .list li {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 0.75rem;
    font-size: 0.9rem;
  }
  .item {
    min-width: 0;
  }
  .list a {
    color: var(--text);
    text-decoration: none;
  }
  .list a:hover {
    color: var(--accent-text);
  }
  .sub {
    color: var(--text-dim);
    font-size: 0.82rem;
  }
  .count {
    font-family: var(--font-mono);
    color: var(--accent-text);
    font-size: 0.82rem;
    flex-shrink: 0;
  }
  .bars {
    display: flex;
    align-items: flex-end;
    gap: 4px;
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
    background: var(--accent-text, var(--blue, #89b4fa));
    border-radius: 3px 3px 0 0;
  }
  .axis {
    display: flex;
    justify-content: space-between;
    font-size: 0.75rem;
    font-family: var(--font-mono);
    color: var(--text-dim);
    margin-top: 0.25rem;
  }
  .empty {
    color: var(--text-dim);
    margin: 0;
  }
</style>
