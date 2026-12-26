import type { Milestones, OnThisDayYear, Records, StatsParams } from '#lib/api/client.ts';
import { addDays, spanDays, type Span } from '#lib/days.ts';
import { formatCount, formatDuration, formatLocalDate } from '#lib/format.ts';
import { historyHref } from '#lib/links.ts';
import type { SentencePart } from '#lib/overview.ts';
import { spanText } from '#lib/strip.ts';

const HEATMAP_DAYS = 365;

const plural = (n: number, noun: string) => (n === 1 ? noun : `${noun}s`);
const counted = (n: number, noun: string) => `${formatCount(n)} ${plural(n, noun)}`;
/** A line may break after the dash of a span, but never inside a date. */
const datesText = (span: Span, today: string) => spanText(span, today).replace(/(?<!–) /g, '\u00a0');
const dayText = (day: string, today: string) => datesText({ from: day, to: day }, today);

export function streakStatement(records: Records): { statement: string; unit: string } | null {
  const { current_streak: current, longest_streak: longest } = records;
  if (current) {
    return { statement: formatCount(current.days), unit: `${plural(current.days, 'day')} in a row` };
  }
  if (!longest) return null;
  return { statement: formatCount(longest.days), unit: `${plural(longest.days, 'day')}, longest streak` };
}

export function recordsSentence(records: Records, base: string, today: string): SentencePart[] {
  const { longest_streak: longest, current_streak: current, busiest_day: busiest } = records;
  if (!busiest) return [{ text: 'Nothing played in this range.' }];
  const streak: SentencePart[] = longest && current
    ? [
        // The API counts the current streak beyond the start of the range, the longest only inside it.
        { text: current.days > longest.days ? 'Longest streak in this range ' : 'Longest streak ' },
        { text: counted(longest.days, 'day'), strong: true },
        { text: `, ${datesText({ from: longest.start, to: longest.end }, today)}. ` }
      ]
    : [];
  return [
    ...streak,
    { text: 'Busiest day ' },
    { text: dayText(busiest.date, today), href: historyHref(base, { date: busiest.date }) },
    { text: ' with ' },
    { text: counted(busiest.listens, 'listen'), strong: true },
    { text: '.' }
  ];
}

export function insightsMeta(
  records: Records, milestones: Milestones | null, base: string, tz: string | null, today: string
): SentencePart[][] {
  const meta: SentencePart[][] = [];
  const next = milestones?.next;
  if (next) {
    meta.push([
      { text: formatCount(next.remaining), strong: true },
      { text: ` ${plural(next.remaining, 'listen')} to ${formatCount(next.count)}` }
    ]);
  }
  const session = records.longest_session;
  if (session) {
    const day = formatLocalDate(session.start, tz);
    const duration: SentencePart[] = session.seconds > 0
      ? [{ text: ', ' }, { text: formatDuration(session.seconds), strong: true }]
      : [];
    meta.push([
      { text: 'longest session ' },
      { text: dayText(day, today), href: historyHref(base, { date: day, session: session.start }) },
      ...duration,
      { text: `, ${counted(session.listens, 'listen')}` }
    ]);
  }
  const streak = streakDates(records, today);
  if (streak) meta.push(streak);
  return meta;
}

function streakDates(records: Records, today: string): SentencePart[] | null {
  const { current_streak: current, longest_streak: longest } = records;
  if (current) {
    if (current.start === longest?.start) return null;
    return [{ text: 'streak since ' }, { text: dayText(current.start, today), strong: true }];
  }
  if (!longest) return null;
  const span = { from: longest.start, to: longest.end };
  return [{ text: 'streak ' }, { text: datesText(span, today), strong: true }];
}

export function latestOnThisDay(years: OnThisDayYear[]): OnThisDayYear | null {
  const played = years.filter((y) => y.listens > 0);
  return played.reduce<OnThisDayYear | null>((a, b) => (a && a.year > b.year ? a : b), null);
}

export function heatmapBounds(span: Span): StatsParams {
  return { start: addDays(span.to, 1 - HEATMAP_DAYS), end: addDays(span.to, 1) };
}

export function heatmapSelection(span: Span): Span | null {
  return spanDays(span) < HEATMAP_DAYS ? span : null;
}
