import { describe, expect, it } from 'vitest';
import { DATA_LINKS, currentSection, ownSections, sharedSections } from './sections';

const own = [...ownSections(true), ...DATA_LINKS];

describe('sections', () => {
  it.each([
    ['/', 'Overview'], ['/year/2025', 'Year'], ['/compare/invite/abc', 'Compare'],
    ['/artist', 'Artists'], ['/album', 'Albums'], ['/track', 'Tracks'],
    ['/genre', 'Insights'], ['/spellings', 'Spellings'], ['/admin', 'Admin']
  ])('%s belongs to %s', (path, label) => expect(currentSection(own, path)?.label).toBe(label));

  it('has no section for a page outside the rail', () => {
    expect(currentSection(own, '/nowhere')).toBeUndefined();
  });

  it('leaves Admin out for other users', () => {
    expect(ownSections(false).some((l) => l.label === 'Admin')).toBe(false);
  });

  it('builds the shared sections with the latest year', () => {
    expect(sharedSections('tok', 2026).map((l) => l.href)).toEqual([
      '/s/tok', '/s/tok/artists', '/s/tok/tracks', '/s/tok/albums', '/s/tok/insights',
      '/s/tok/history', '/s/tok/year/2026'
    ]);
    expect(currentSection(sharedSections('tok', 2026), '/s/tok/artist')?.label).toBe('Artists');
  });

  it('has no year in a shared view until one is known', () => {
    expect(sharedSections('tok', null).map((l) => l.href).at(-1)).toBe('/s/tok/history');
  });
});
