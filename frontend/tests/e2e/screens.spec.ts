import { test, expect } from '@playwright/test';
import { signedIn, withInsights, withOverview } from './fixtures';

test.skip(!process.env.SCREENS, 'set SCREENS to save screenshots');

const PAGES = [
  { name: 'overview', path: '/', shows: 'Big Jet Plane' },
  { name: 'insights', path: '/insights', shows: 'Nightcall' },
  { name: 'artists', path: '/artists', shows: 'Kavinsky' }
];
const SIZES = [{ width: 1440, height: 900 }, { width: 390, height: 844 }];

for (const { name, path, shows } of PAGES) for (const size of SIZES) for (const theme of ['mocha', 'latte']) {
  test(`${name} at ${size.width}px in ${theme}`, async ({ page }) => {
    await page.setViewportSize(size);
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await signedIn(page, { theme });
    await withOverview(page);
    await withInsights(page);
    await page.goto(path);
    await expect(page.getByRole('slider', { name: 'Selected range' })).toBeVisible();
    await expect(page.getByText(shows).first()).toBeVisible();
    await page.waitForLoadState('networkidle');
    await page.evaluate(() => document.fonts.ready);
    await page.screenshot({ path: `test-results/screens/frame-${name}-${size.width}-${theme}.png` });
  });
}
