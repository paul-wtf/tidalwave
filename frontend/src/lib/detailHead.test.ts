import { describe, expect, it } from 'vitest';
import { detailSentence, heardLine, listSentence, titleSize } from '#lib/detailHead.ts';
import { sentenceText } from '#lib/overview.ts';

describe('detailSentence', () => {
  it('tells plays, time and rank', () => {
    const parts = detailSentence({ listens: 409, seconds: 93600, rank: 1 });
    expect(sentenceText(parts)).toMatch(/^409 plays, .+ listened\. Number\u00a01 in this range\.$/);
    expect(parts.filter((p) => p.strong).map((p) => p.text)).toEqual(['409 plays', 'Number\u00a01']);
  });

  it('leaves out what it does not know', () => {
    expect(sentenceText(detailSentence({ listens: 409, seconds: 93600 }))).toMatch(/^409 plays, .+ listened\.$/);
    expect(sentenceText(detailSentence({ listens: 409, seconds: 0, rank: null }))).toBe('409 plays.');
    expect(sentenceText(detailSentence({ listens: 1, seconds: 0 }))).toBe('1 play.');
  });

  it('counts the artists of a genre', () => {
    expect(sentenceText(detailSentence({ listens: 312, seconds: 0, artists: 23 }))).toBe('312 plays. 23 artists.');
    expect(sentenceText(detailSentence({ listens: 312, seconds: 0, artists: 1 }))).toBe('312 plays. 1 artist.');
  });

  it('says so without plays', () => {
    expect(sentenceText(detailSentence({ listens: 0, seconds: 0, rank: null }))).toBe('No plays in this range.');
    expect(sentenceText(detailSentence({ listens: 0, seconds: 0, artists: 0 }))).toBe('No plays in this range.');
  });
});

describe('listSentence', () => {
  it('sums up a list', () => {
    expect(sentenceText(listSentence('artists', 95, 'Daft Punk', 'listens')))
      .toBe('95 artists in this range. Most played: Daft Punk.');
    expect(sentenceText(listSentence('albums', 1, 'Discovery', 'listens')))
      .toBe('1 album in this range. Most played: Discovery.');
    expect(sentenceText(listSentence('tracks', 0, null, 'listens'))).toBe('Nothing played in this range.');
  });

  it('names what took the most time', () => {
    expect(sentenceText(listSentence('artists', 95, 'Daft Punk', 'time')))
      .toBe('95 artists in this range. Most time: Daft Punk.');
  });

  it('counts without a name for the top', () => {
    expect(sentenceText(listSentence('albums', 3, null, 'time'))).toBe('3 albums in this range.');
  });
});

describe('titleSize', () => {
  it('shrinks long titles', () => {
    expect(titleSize('Daft Punk')).toBe(84);
    expect(titleSize('x'.repeat(16))).toBe(84);
    expect(titleSize('x'.repeat(38))).toBe(62);
    expect(titleSize('x'.repeat(70))).toBe(40);
  });
});

describe('heardLine', () => {
  const plain = (line: string) => line.replaceAll('\u00a0', ' ');

  it('gives both days in the timezone of the reader', () => {
    expect(plain(heardLine('2024-03-03T23:30:00Z', '2026-12-26T10:00:00Z', 'Europe/Berlin')))
      .toBe('first heard 4 Mar 2024 · last heard 26 Dec 2026');
  });

  it('takes the wall clock of a share as it is', () => {
    expect(plain(heardLine('2024-03-03T23:30:00', '2026-12-26T10:00:00', null)))
      .toBe('first heard 3 Mar 2024 · last heard 26 Dec 2026');
  });

  it('keeps each date in one piece', () => {
    expect(heardLine('2024-03-03T12:00:00Z', '2026-12-26T10:00:00Z', 'UTC').split(' '))
      .toEqual(['first', 'heard', '3\u00a0Mar\u00a02024', '·', 'last', 'heard', '26\u00a0Dec\u00a02026']);
  });
});
