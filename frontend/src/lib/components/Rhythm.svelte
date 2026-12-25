<script lang="ts">
  import { hourText, quietStretch, WEEKDAYS } from '#lib/overview.ts';
  import { peakIndex } from '#lib/ridge.ts';
  import ListeningClock from './ListeningClock.svelte';
  import WeekdayChart from './WeekdayChart.svelte';

  let { hours, days, tz = 'UTC' }: { hours: number[]; days: number[]; tz?: string | null } = $props();

  const peakHour = $derived(peakIndex(hours));
  const peakDay = $derived(peakIndex(days));
  const quiet = $derived(quietStretch(hours));
</script>

<section>
  <h2>Rhythm</h2>
  <div class="rhythm">
    <ListeningClock {hours} {tz} bare />
    <WeekdayChart {days} bare />
    {#if peakHour !== null}
      <div class="facts">
        <span>Peak hour <b class="accent">{hourText(peakHour)}</b></span>
        {#if peakDay !== null}<span>Busiest weekday <b>{WEEKDAYS[peakDay]}</b></span>{/if}
        <span>Quietest <b class="accent">{hourText(quiet)} – {hourText((quiet + 3) % 24)}</b></span>
      </div>
    {/if}
  </div>
</section>

<style>
  section {
    container-type: inline-size;
    /* size containment would otherwise make the section 0 px wide in an auto-sized column */
    contain-intrinsic-inline-size: 738px;
    min-width: 0;
  }
  h2 {
    margin-bottom: 14px;
    font-size: 19px;
    letter-spacing: -0.02em;
  }
  .rhythm {
    display: grid;
    grid-template-columns: 200px minmax(0, 1fr) 300px;
    gap: 44px;
    align-items: center;
  }
  .facts {
    display: flex;
    flex-direction: column;
    gap: 9px;
    color: var(--text-muted);
    font-size: 13.5px;
  }
  b {
    color: var(--text);
    font-weight: 650;
  }
  b.accent {
    color: var(--accent-text);
  }
  /* below this the weekday bars are too narrow beside the facts */
  @container (max-width: 820px) {
    .rhythm {
      grid-template-columns: 200px minmax(0, 1fr);
      gap: 24px 32px;
    }
    .facts {
      grid-column: 1 / -1;
    }
  }
  @container (max-width: 420px) {
    .rhythm {
      grid-template-columns: 150px minmax(0, 1fr);
      gap: 20px;
    }
  }
</style>
