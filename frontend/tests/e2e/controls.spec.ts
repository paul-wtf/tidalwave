import { test, expect } from '@playwright/test';
import { album, signedIn, titlePages, withDetail, withInsights, withTitlePage } from './fixtures';

for (const { name, path, bodies, shows } of titlePages) {
  test(`no control on the ${name} page has the look of the browser`, async ({ page }) => {
    await signedIn(page, { admin: true });
    await withTitlePage(page, { bodies, shows });
    await page.goto(path);
    await expect(page.getByText(shows, { exact: true }).first()).toBeVisible();
    const foreign = await page.locator('button, select, input:not([type=radio], [type=checkbox], [type=range])')
      .evaluateAll((all) => all.map((el) => {
        const { fontFamily, borderTopStyle } = getComputedStyle(el);
        return { control: el.outerHTML.slice(0, 80), fontFamily, borderTopStyle };
      }).filter((c) => !c.fontFamily.includes('JetBrains Mono') || ['outset', 'inset'].includes(c.borderTopStyle)));
    expect(foreign).toEqual([]);
  });
}

test('a platform link shows where the focus is', async ({ page }) => {
  await signedIn(page);
  await page.goto('/artists');
  await page.getByRole('link', { name: 'Kavinsky', exact: true }).focus();
  await page.keyboard.press('Tab');
  const link = page.getByRole('link', { name: /^Open “Kavinsky” on / }).first();
  await expect(link).toBeFocused();
  await expect(link).toHaveCSS('outline-style', 'solid');
  await expect(link).toHaveCSS('outline-width', '2px');
});

test('the underline on a recent card is not clipped away', async ({ page }) => {
  await signedIn(page);
  await page.goto('/');
  const name = page.locator('li a b').first();
  await name.hover();
  const hovered = await name.screenshot();
  await name.evaluate((el) => (el.style.textDecorationLine = 'none'));
  expect(hovered.equals(await name.screenshot())).toBe(false);
});

test.describe('on a touch screen', () => {
  test.use({ hasTouch: true, isMobile: true });

  test('no hover underline stays behind after a tap', async ({ page }) => {
    await signedIn(page);
    await withInsights(page);
    await page.goto('/insights');
    const summary = page.getByText('earlier milestones');
    await summary.tap();
    await expect(page.locator('details[open]', { has: summary })).toBeVisible();
    await expect(summary).toHaveCSS('text-decoration-line', 'none');
  });
});

test('a pressed button keeps its mark in forced colors', async ({ page }) => {
  await signedIn(page);
  await withInsights(page);
  await page.emulateMedia({ forcedColors: 'active' });
  await page.goto('/insights');
  const series = page.getByRole('group', { name: 'Series' }).getByRole('button', { name: 'post-rock' });
  await expect(series).toHaveCSS('outline-style', 'none');
  await series.click();
  for (const pressed of [
    series,
    page.getByRole('group', { name: 'Dimension' }).getByRole('button', { name: 'Genres' }),
    page.getByRole('group', { name: 'Granularity' }).getByRole('button', { pressed: true })
  ]) {
    await expect(pressed).toHaveCSS('outline-style', 'solid');
    await expect(pressed).toHaveCSS('outline-width', '2px');
  }
  await expect(page.getByRole('group', { name: 'Dimension' }).getByRole('button', { name: 'Decades' }))
    .toHaveCSS('outline-style', 'none');
});

for (const theme of ['mocha', 'latte']) {
  test(`links show hover without relying on color in ${theme}`, async ({ page }) => {
    await signedIn(page, { theme });
    await withDetail(page, album('Discovery'));
    for (const { path, link } of [
      { path: '/', link: page.getByRole('link', { name: 'Kavinsky', exact: true }).first() },
      { path: '/history', link: page.locator('a.artist').first() },
      { path: '/album?artist=Daft+Punk&album=Discovery', link: page.locator('.facts a') }
    ]) {
      await page.goto(path);
      await expect(link).toHaveCSS('text-decoration-line', 'none');
      await link.hover();
      await expect(link).toHaveCSS('text-decoration-line', 'underline');
    }
  });

  test(`a selected series stands out in the taste chart in ${theme}`, async ({ page }) => {
    const { glow, back, lit, plain, line } = theme === 'mocha'
      ? { glow: 'rgb(231, 138, 83)', back: 'rgb(34, 34, 34)', lit: 'rgb(0, 0, 0)',
          plain: 'rgb(193, 193, 193)', line: 'rgb(0, 0, 0)' }
      : { glow: 'rgb(168, 80, 28)', back: 'rgb(196, 196, 196)', lit: 'rgb(236, 236, 236)',
          plain: 'rgb(18, 18, 18)', line: 'rgb(230, 230, 230)' };
    const periods = ['2026-09-01', '2026-10-01'];
    const series = [{ name: 'post-rock', values: [40, 80] }, { name: 'ambient', values: [60, 70] }];
    await signedIn(page, { theme });
    await withInsights(page, {
      'taste-evolution': { bucket: 'month', genres: { periods, series }, decades: { periods, series: [] } }
    });
    await page.goto('/insights');
    await page.getByRole('group', { name: 'Series' }).getByRole('button', { name: 'ambient' }).click();
    const chart = page.getByRole('img', { name: 'Taste evolution stacked area chart' });
    const names = chart.locator('xpath=..').locator('[aria-hidden] span');
    await expect.soft(chart.locator('polygon').nth(1)).toHaveCSS('fill', glow);
    await expect.soft(chart.locator('polygon').nth(0)).toHaveCSS('fill', back);
    await expect.soft(names.filter({ hasText: 'ambient' })).toHaveCSS('color', lit);
    await expect.soft(names.filter({ hasText: 'post-rock' })).toHaveCSS('color', plain);
    await expect.soft(chart.locator('polyline')).toHaveCSS('stroke', line);
    await expect.soft(chart.locator('polyline')).toHaveCSS('stroke-width', '2px');
  });

  test(`a segment of the clock changes on hover in ${theme}`, async ({ page }) => {
    await signedIn(page, { theme });
    await page.goto('/');
    const segment = page.locator('.seg[data-hour="20"]');
    await segment.hover();
    await expect(segment).toHaveCSS('filter', theme === 'mocha' ? 'brightness(1.18)' : 'brightness(0.6)');
  });
}
