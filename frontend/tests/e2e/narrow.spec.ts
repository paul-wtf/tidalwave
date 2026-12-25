import { test, expect } from '@playwright/test';
import { signedIn, withInsights } from './fixtures';

for (const width of [320, 390]) {
  test(`Insights does not scroll sideways at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 });
    await signedIn(page);
    await withInsights(page);
    await page.goto('/insights');
    await expect(page.getByText('Lift Your Skinny Fists Like Antennas to Heaven')).toBeVisible();
    const sideways = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth
    );
    expect(sideways).toBe(0);
  });
}

test('long names and many months do not widen Insights at 320 px', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 844 });
  await signedIn(page);
  const long = 'Donaudampfschifffahrtsgesellschaftskapitänsmützenhalterung'.repeat(2);
  const first = '2026-10-02T12:00:00Z';
  await withInsights(page, {
    'on-this-day': [{ year: 2025, listens: 3, top_tracks: [{ track: long, artist: long, count: 3 }] }],
    discoveries: {
      new_artists: [{ artist: long, first_listen: first, listens: 4, image_url: null }],
      new_tracks_count: 1,
      new_tracks: [{ track: long, artist: long, first_listen: first, listens: 1 }],
      rediscoveries: [{ artist: long, previous_listen: first, gap_days: 400, listens: 2 }]
    },
    habits: {
      session_count: 123_456,
      avg_session_minutes: 1234.5,
      avg_session_tracks: 123.4,
      top_openers: [{ track: long, artist: long, count: 4 }],
      repeat_streaks: [{ track: long, artist: long, count: 3, started_at: first }],
      monthly_discovery: Array.from({ length: 120 }, (_, i) => ({
        month: `${2016 + Math.floor(i / 12)}-${String((i % 12) + 1).padStart(2, '0')}`,
        new_listens: 20, total_listens: 100, rate: 0.2
      }))
    }
  });
  await page.goto('/insights');
  await expect(page.getByRole('link', { name: long }).first()).toBeVisible();
  const sideways = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth
  );
  expect(sideways).toBe(0);
});

for (const width of [320, 390, 1280]) {
  test(`the tips of the heatmap and the hour grid move nothing at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 });
    await signedIn(page);
    await withInsights(page);
    await page.goto('/insights');
    const heatmap = page.getByRole('group', { name: 'Heatmap days' });
    const hours = page.getByRole('img', { name: 'Listens by weekday and hour of day' });
    for (const [grid, cell] of [[heatmap, 'a'], [hours, 'button']] as const) {
      const measure = () => grid.evaluate((el) => {
        const section = el.closest('section')!.getBoundingClientRect();
        return { grid: el.getBoundingClientRect().top - section.top, section: section.height };
      });
      const before = await measure();
      for (const show of ['hover', 'focus'] as const) {
        await grid.locator(cell).first()[show]();
        const section = page.locator('section').filter({ has: grid }).last();
        const tip = section.getByRole('status');
        await expect(tip).toBeVisible();
        expect(await measure()).toEqual(before);
        const box = (await tip.boundingBox())!;
        for (const text of await section.locator('h3, small').all()) {
          const other = (await text.boundingBox())!;
          expect(box.y >= other.y + other.height || box.x >= other.x + other.width).toBe(true);
        }
        await grid.locator(cell).first().blur();
        await page.mouse.move(0, 0);
        await expect(tip).toBeHidden();
      }
    }
  });
}

test('Overview does not scroll sideways at 320 and 390 px', async ({ page }) => {
  await signedIn(page);
  for (const width of [320, 390]) {
    await page.setViewportSize({ width, height: 844 });
    await page.goto('/');
    await expect(page.getByTestId('wall').getByRole('link')).toHaveCount(10);
    for (const metric of ['songs', 'time', 'artists']) {
      await page.getByRole('radio', { name: metric }).check();
      const sideways = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth
      );
      expect(sideways).toBe(0);
    }
  }
});

test('the hidden values of the chart take no room', async ({ page }) => {
  await signedIn(page);
  for (const width of [390, 1440]) {
    await page.setViewportSize({ width, height: 844 });
    await page.goto('/');
    const list = page.getByRole('list', { name: 'Values in the chart' });
    await expect(list.getByRole('listitem')).toHaveCount(30);
    const size = () => page.evaluate(() => {
      const { scrollWidth, scrollHeight } = document.documentElement;
      return [scrollWidth, scrollHeight, document.querySelector<HTMLElement>('.page-head')!.offsetHeight];
    });
    const before = await size();
    await list.evaluate((el) => el.remove());
    expect(await size()).toEqual(before);
  }
});

for (const [width, beside] of [[1300, false], [1440, true]] as const) {
  test(`the lists stand ${beside ? 'beside' : 'below'} the wall at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await signedIn(page);
    await page.goto('/');
    const tiles = page.getByTestId('wall').getByRole('link');
    const first = (await tiles.first().boundingBox())!;
    const corner = (await tiles.nth(6).boundingBox())!;
    const list = (await page.getByRole('heading', { name: 'Top artists' }).boundingBox())!;
    const right = corner.x + corner.width;
    expect(right - first.x).toBeCloseTo(738, 0);
    expect(list.x >= right).toBe(beside);
    expect(list.y >= corner.y + corner.height).toBe(!beside);
  });
}

test('the headline of Overview keeps clear of the moon and dims the line behind it', async ({ page }) => {
  await page.setViewportSize({ width: 1000, height: 800 });
  await signedIn(page);
  const long = 'Lift Your Skinny Fists Like Antennas to Heaven, and once more from the start';
  await page.route(/\/stats\/now-playing/, (r) =>
    r.fulfill({ json: { track: long, artist: long, image_url: null } }));
  await page.goto('/');
  for (const [range, flip] of [['30d', 'right'], ['90d', 'left']] as const) {
    await page.getByRole('button', { name: range, exact: true }).click();
    const head = page.locator('header.page-head');
    await expect(head).toHaveAttribute('data-flip', flip);
    await expect(head).toHaveAttribute('aria-busy', 'false');
    const box = async (selector: string) => (await head.locator(selector).boundingBox())!;
    const disc = await box('.disc');
    for (const row of ['.number', '.sentence', '.meta', '.now']) {
      const text = await box(row);
      if (flip === 'right') expect(text.x).toBeGreaterThan(disc.x + disc.width);
      else expect(text.x + text.width).toBeLessThan(disc.x);

      const ridge = await box('.ridge');
      const x = text.x + text.width / 2 - ridge.x;
      const y = text.y + text.height / 2 - ridge.y;
      const dimmed = await head.locator('mask g rect').evaluateAll((rects, at) =>
        rects.some((r) => (r as SVGRectElement).isPointInFill(new DOMPoint(at.x, at.y))), { x, y });
      expect(dimmed, row).toBe(true);
    }
  }
});

const PARTNER = 'abcdefghijklmno';
const comparison = {
  id: 1, partner: PARTNER, created_at: '2026-10-01T00:00:00Z', overlap: 0.63,
  listens: { you: 1688, partner: 602 }, shared_artists: 4,
  shared: [
    { artist: 'Daft Punk', you: 200, partner: 97 },
    { artist: 'Angus & Julia Stone', you: 253, partner: 69 },
    { artist: 'Godspeed You! Black Emperor', you: 50, partner: 94 },
    { artist: 'Kavinsky', you: 1114, partner: 1106 }
  ],
  only_you: [{ artist: 'Billy Joel', count: 12 }],
  only_partner: [{ artist: 'Sigur Rós', count: 7 }]
};

for (const { pointer, hasTouch, least } of [
  { pointer: 'fine', hasTouch: false, least: 24 },
  { pointer: 'coarse', hasTouch: true, least: 32 }
]) {
  test.describe(`${pointer} pointer`, () => {
    test.use({ hasTouch });

    test(`earlier milestones can be pressed on ${least} px of height`, async ({ page }) => {
      const reached = [500, 1000].map((count) => ({
        count, played_at: '2026-03-09T10:00:00Z', track: `Track ${count}`, artist: 'Daft Punk', album: null
      }));
      await signedIn(page);
      await withInsights(page, {
        milestones: { total: 1237, reached, next: { count: 2500, remaining: 1263 } }
      });
      await page.goto('/insights');
      const box = (await page.getByText('earlier milestones').boundingBox())!;
      expect(box.height).toBeGreaterThanOrEqual(least);
    });
  });
}

for (const width of [320, 390]) {
  test(`shared artists stay readable next to a long partner name at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 });
    await signedIn(page);
    await page.route('**/comparisons/1?*', (r) =>
      r.fulfill({ contentType: 'application/json', body: JSON.stringify(comparison) })
    );
    await page.route('**/comparisons/1', (r) =>
      r.fulfill({ contentType: 'application/json', body: JSON.stringify(comparison) })
    );
    await page.goto('/compare/1');
    await expect(page.getByRole('link', { name: 'Godspeed You! Black Emperor' })).toBeVisible();
    const names = await page.locator('.shared .name').evaluateAll((els) =>
      els.map((e) => Math.round(e.getBoundingClientRect().width))
    );
    for (const w of names) expect(w).toBeGreaterThanOrEqual(120);
    const sideways = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth
    );
    expect(sideways).toBe(0);
  });
}
