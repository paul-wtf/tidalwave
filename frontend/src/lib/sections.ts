export type RailLink = { href: string; label: string; section?: boolean };

export function ownSections(admin: boolean): RailLink[] {
  const links: RailLink[] = [
    { href: '/', label: 'Overview' },
    { href: '/artists', label: 'Artists' },
    { href: '/tracks', label: 'Tracks' },
    { href: '/albums', label: 'Albums' },
    { href: '/insights', label: 'Insights' },
    { href: '/year', label: 'Year', section: true },
    { href: '/compare', label: 'Compare', section: true },
    { href: '/history', label: 'History' }
  ];
  return admin ? [...links, { href: '/admin', label: 'Admin' }] : links;
}

export const DATA_LINKS: RailLink[] = [
  { href: '/import', label: 'Import' },
  { href: '/scrobbling', label: 'Scrobbling' },
  { href: '/spellings', label: 'Spellings' }
];

export const CHAPTERS = [
  { href: '#time', label: 'Time' },
  { href: '#taste', label: 'Taste' },
  { href: '#marks', label: 'Marks' }
];

export function sharedSections(token: string, latestYear: number | null): RailLink[] {
  const base = `/s/${token}`;
  const links: RailLink[] = [
    { href: base, label: 'Overview' },
    { href: `${base}/artists`, label: 'Artists' },
    { href: `${base}/tracks`, label: 'Tracks' },
    { href: `${base}/albums`, label: 'Albums' },
    { href: `${base}/insights`, label: 'Insights' },
    { href: `${base}/history`, label: 'History' }
  ];
  if (latestYear == null) return links;
  return [...links, { href: `${base}/year/${latestYear}`, label: String(latestYear), section: true }];
}

const LIST_OF: Record<string, string> = {
  artist: 'artists', album: 'albums', track: 'tracks', genre: 'insights'
};

export function currentSection(links: RailLink[], path: string): RailLink | undefined {
  const listed = path.replace(/\/(artist|album|track|genre)$/, (_, detail) => `/${LIST_OF[detail]}`);
  return links.find(
    (link) => listed === link.href || (link.section === true && listed.startsWith(`${link.href}/`))
  );
}
