<script lang="ts">
  import type { Milestones } from '#lib/api/client.ts';
  import { formatCount, formatLongDate } from '#lib/format.ts';
  import { artistHref, trackHref } from '#lib/links.ts';
  import SectionHead from './SectionHead.svelte';

  let { milestones, base = '', tz = 'UTC' }:
    { milestones: Milestones; base?: string; tz?: string | null } = $props();

  const titleId = $props.id();
  const next = $derived(milestones.next);
  const latest = $derived(milestones.reached.at(-1));
  const earlier = $derived(milestones.reached.slice(0, -1));
  const max = $derived(next?.count ?? latest?.count);
  const percent = (count: number, of: number) => Math.min(100, (count / of) * 100);
</script>

{#snippet entry(m: Milestones['reached'][number])}
  <span class="count">{formatCount(m.count)}th listen</span>
  <a class="track" href={trackHref(base, m.artist, m.track)}>{m.track}</a>
  <span class="detail">
    <a href={artistHref(base, m.artist)}>{m.artist}</a>
    <span class="date">{formatLongDate(m.played_at, tz)}</span>
  </span>
{/snippet}

<section>
  <SectionHead title="Milestones" level={3} id={titleId} />
  {#if max}
    {#if next}<p class="target">{formatCount(next.count)}</p>{/if}
    <div
      class="bar"
      role="progressbar"
      aria-labelledby={titleId}
      aria-valuemin="0"
      aria-valuemax={max}
      aria-valuenow={Math.min(milestones.total, max)}
    >
      <div class="fill" style="width: {percent(milestones.total, max)}%"></div>
      {#each milestones.reached as m (m.count)}
        <div class="mark" style="left: {percent(m.count, max)}%"></div>
      {/each}
    </div>
  {/if}
  {#if next}
    <p class="togo">
      {formatCount(next.remaining)} {next.remaining === 1 ? 'listen' : 'listens'} to go
    </p>
  {/if}
  {#if latest}
    <div class="latest">{@render entry(latest)}</div>
  {/if}
  {#if earlier.length > 0}
    <details>
      <summary>earlier milestones</summary>
      <ul>
        {#each earlier as m (m.count)}
          <li>{@render entry(m)}</li>
        {/each}
      </ul>
    </details>
  {/if}
</section>

<style>
  p {
    margin: 0;
  }
  .target {
    margin-bottom: 6px;
    text-align: right;
    color: var(--text-dim);
    font-size: 11px;
  }
  .bar {
    position: relative;
    height: 6px;
    overflow: hidden;
    border-radius: var(--r-xs);
    background: var(--surface0);
  }
  .fill {
    height: 100%;
    background: var(--accent);
  }
  .mark {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 2px;
    transform: translateX(-50%);
    background: var(--ground);
  }
  .togo {
    margin-top: 8px;
    color: var(--text-muted);
    font-size: 0.85rem;
  }
  .latest {
    margin-top: 1.1rem;
  }
  .count,
  .track {
    display: block;
  }
  .count {
    color: var(--text-muted);
    font-size: 0.85rem;
  }
  .track {
    color: var(--text);
    font-size: 1.15rem;
    overflow-wrap: anywhere;
  }
  .detail {
    display: flex;
    flex-wrap: wrap;
    gap: 0 0.6rem;
    color: var(--text-dim);
    font-size: 0.8rem;
  }
  .date {
    font-size: 0.75rem;
  }
  a {
    color: inherit;
    text-decoration: none;
  }
  a:hover {
    color: var(--accent-text);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  details {
    margin-top: 12px;
  }
  summary {
    cursor: pointer;
    color: var(--text-dim);
    font-size: 11px;
    line-height: 24px;
  }
  @media (hover: hover) {
    summary:hover {
      color: var(--accent-text);
      text-decoration: underline;
      text-underline-offset: 3px;
    }
  }
  @media (pointer: coarse) {
    details {
      margin-top: 8px;
    }
    summary {
      line-height: 32px;
    }
  }
  ul {
    list-style: none;
    margin: 8px 0 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr));
    gap: 1.25rem;
  }
</style>
