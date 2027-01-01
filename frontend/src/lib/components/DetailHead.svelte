<script lang="ts">
  import type { ComponentProps, Snippet } from 'svelte';
  import { coverAccent, extractCoverColor, type CoverColor } from '#lib/coverColor.ts';
  import type { Span } from '#lib/days.ts';
  import { heardLine, titleSize } from '#lib/detailHead.ts';
  import { eyebrow, type SentencePart } from '#lib/overview.ts';
  import type { LinkhopMatchTarget } from '#lib/platforms.ts';
  import { theme } from '#lib/stores/theme.ts';
  import Cover from './Cover.svelte';
  import PageHead from './PageHead.svelte';
  import PlatformLinks from './PlatformLinks.svelte';

  let {
    kind, name, image, query, match, span, today, sentence, note, series = null, tip, loading = false,
    first, last, tz = 'UTC', tags, facts
  }: {
    kind: 'artist' | 'album' | 'track' | 'genre';
    name: string;
    image?: string | null;
    query?: string;
    match?: LinkhopMatchTarget;
    span: Span | null;
    today: string;
    sentence: SentencePart[];
    note?: string | null;
    series?: number[] | null;
    tip?: ComponentProps<typeof PageHead>['tip'];
    loading?: boolean;
    first?: string;
    last?: string;
    tz?: string | null;
    tags?: Snippet;
    facts?: Snippet;
  } = $props();

  let color = $state<CoverColor | null>(null);

  $effect(() => {
    if (!image) {
      color = null;
      return;
    }
    let stale = false;
    extractCoverColor(image).then((found) => {
      if (!stale) color = found;
    });
    return () => {
      stale = true;
    };
  });
</script>

{#snippet cover()}
  <Cover src={image} alt="" size={136} />
{/snippet}

<PageHead
  size="small"
  height={372}
  eyebrow={eyebrow(kind, span, today)}
  title={name}
  titleSize={titleSize(name)}
  accent={color ? coverAccent(color, $theme) : undefined}
  image={image ? cover : undefined}
  {sentence}
  {series}
  {tip}
  {loading}
>
  {#if note}<p class="note">{note}</p>{/if}
  {#if tags}<div class="tags">{@render tags()}</div>{/if}
  {#if facts}<p class="facts">{@render facts()}</p>{/if}
  {#if first && last}<p class="heard">{heardLine(first, last, tz)}</p>{/if}
  {#if query}<div class="platforms"><PlatformLinks {query} {match} /></div>{/if}
</PageHead>

<style>
  .note,
  .facts,
  .heard {
    margin: 8px 0 0;
    font-size: 12px;
    overflow-wrap: anywhere;
  }
  .note,
  .heard {
    color: var(--text-dim);
  }
  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: 12px;
    font-size: 12px;
  }
  .tags :global(a) {
    padding: 3px 9px;
    border-radius: var(--r-xs);
    background: color-mix(in srgb, var(--base) 80%, transparent);
    color: var(--text-muted);
    overflow-wrap: anywhere;
    text-decoration: none;
  }
  .facts {
    color: var(--text-muted);
    font-size: 13.5px;
  }
  .facts :global(a) {
    color: inherit;
    text-decoration: none;
  }
  .tags :global(a:hover),
  .facts :global(a:hover) {
    color: var(--accent-text);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .platforms {
    display: flex;
    margin-top: 12px;
  }
</style>
