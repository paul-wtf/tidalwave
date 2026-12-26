import { test, expect } from '@playwright/test';
import {
  album, artist, genre, signedIn, titlePages, track, withDetail, withInsights, withTitlePage
} from './fixtures';

test.skip(!process.env.SCREENS, 'set SCREENS to save screenshots');

type Bodies = Record<string, unknown>;
const PAGES: { name: string; path: string; shows: string; detail?: Bodies; bodies?: Bodies }[] = [
  { name: 'overview', path: '/', shows: 'Big Jet Plane' },
  { name: 'insights', path: '/insights', shows: 'Nightcall' },
  { name: 'artists', path: '/artists', shows: 'Kavinsky' },
  { name: 'tracks', path: '/tracks', shows: 'Nightcall' },
  { name: 'albums', path: '/albums', shows: 'OutRun' },
  { name: 'artist', path: '/artist?artist=Daft+Punk', shows: 'Homework', detail: artist('Daft Punk') },
  { name: 'album', path: '/album?artist=Daft+Punk&album=Discovery', shows: 'Nightcall', detail: album('Discovery') },
  { name: 'track', path: '/track?artist=Daft+Punk&track=Aerodynamic', shows: 'Alive 2007', detail: track('Aerodynamic') },
  { name: 'genre', path: '/genre?genre=electronic', shows: 'Artist 100', detail: genre('electronic') },
  ...titlePages.map((page) => ({ ...page, name: page.name.replace(' ', '-') }))
];
const SIZES = [{ width: 1440, height: 900 }, { width: 390, height: 844 }];

for (const { name, path, shows, detail, bodies } of PAGES) for (const size of SIZES) for (const theme of ['mocha', 'latte']) {
  test(`${name} at ${size.width}px in ${theme}`, async ({ page }) => {
    await page.setViewportSize(size);
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await signedIn(page, { theme, admin: name === 'admin' });
    await withInsights(page);
    if (detail) await withDetail(page, detail);
    if (bodies) await withTitlePage(page, { bodies, shows });
    await page.goto(path);
    await expect(page.getByRole('slider', { name: 'Selected range' })).toBeVisible();
    await expect(page.getByText(shows).first()).toBeVisible();
    await page.waitForLoadState('networkidle');
    await page.evaluate(() => document.fonts.ready);
    const file = `test-results/screens/${name}-${size.width}-${theme}`;
    await page.screenshot({ path: `${file}.png` });
    if (name !== 'insights') return;
    // The frame is fixed and would lie over a chapter that is taller than the window.
    await page.setViewportSize({ ...size, height: 3000 });
    for (const chapter of ['time', 'taste', 'marks']) {
      await page.locator(`#${chapter}`).screenshot({ path: `${file}-${chapter}.png` });
    }
  });
}
