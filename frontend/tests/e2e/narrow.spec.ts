import { test, expect, type Page } from '@playwright/test';
import {
  album, artist, comparison, contrast, genre, listens, LONG, shared, signedIn, titlePages, track, withArtist, withDetail,
  withInsights, withTitlePage
} from './fixtures';

for (const theme of ['mocha', 'latte']) {
  test(`the month names of the time strip are readable in ${theme}`, async ({ page }) => {
    await signedIn(page, { theme });
    await page.goto('/');
    const month = page.locator('.labels span:not(.year)').first();
    await expect(month).toBeVisible();
    // nothing behind the labels is opaque, the strip gets --mantle from the shell
    expect(await contrast(month, '--mantle')).toBeGreaterThanOrEqual(4.5);
  });

  // The labels lie on the strip or on the area, and the bracket, which comes later, tints both.
  test(`the years of the history row are readable on all they lie on in ${theme}`, async ({ page }) => {
    await signedIn(page, { theme });
    await page.goto('/');
    await expect(page.locator('.history .bracket')).toBeVisible();
    const ratios = await page.locator('.history span').first().evaluate((label) => {
      const paint = document.createElement('canvas').getContext('2d', { willReadFrequently: true })!;
      const style = (selector: string) => getComputedStyle(document.querySelector(selector)!);
      const ground = style('.tide').backgroundColor;
      const area = style('.history svg').fill;
      const tint = style('.history .bracket').backgroundColor;
      const luminance = (layers: string[]) => {
        for (const layer of layers) {
          paint.fillStyle = layer;
          paint.fillRect(0, 0, 1, 1);
        }
        const [x, y, z] = [...paint.getImageData(0, 0, 1, 1).data].slice(0, 3)
          .map((v) => (v <= 10 ? v / 3294.6 : ((v / 255 + 0.055) / 1.055) ** 2.4));
        return 0.2126 * x + 0.7152 * y + 0.0722 * z;
      };
      const { color } = getComputedStyle(label);
      return Object.fromEntries([
        ['ground', [ground], []], ['area', [ground, area], []],
        ['ground under the bracket', [ground], [tint]], ['area under the bracket', [ground, area], [tint]]
      ].map(([name, under, over]) => {
        const [dark, light] = [
          luminance([...under, ...over] as string[]), luminance([...under as string[], color, ...over as string[]])
        ].sort((a, b) => a - b);
        return [name as string, (light + 0.05) / (dark + 0.05)];
      }));
    });
    for (const [name, ratio] of Object.entries(ratios)) {
      expect.soft(ratio, name).toBeGreaterThanOrEqual(4.5);
    }
  });

  test(`the search key and the selected result are readable in ${theme}`, async ({ page }) => {
    await signedIn(page, { theme });
    await page.route(/\/stats\/search\?/, (r) => r.fulfill({
      json: { artists: [], albums: [{ album: 'Discovery', artist: 'Daft Punk', count: 12, image_url: null }], tracks: [] }
    }));
    await page.goto('/');
    expect.soft(await contrast(page.locator('.search kbd').first()), 'kbd').toBeGreaterThanOrEqual(4.5);
    await page.getByRole('combobox', { name: 'Search' }).fill('disco');
    const selected = page.getByRole('option', { selected: true });
    await expect(selected).toBeVisible();
    for (const part of ['.label', '.sub', '.count']) {
      expect.soft(await contrast(selected.locator(part)), part).toBeGreaterThanOrEqual(4.5);
    }
  });
}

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
    'album-runs': {
      total: 1,
      runs: [{ artist: long, album: long, started_at: first, tracks: 12, listens: 12, seconds: 60, image_url: null }]
    },
    'taste-evolution': {
      bucket: 'month',
      genres: { periods: ['2026-09-01', '2026-10-01'], series: [{ name: long, values: [40, 80] }] },
      decades: { periods: [], series: [] }
    },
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

  // The body hides what sticks out, so the width of the page alone proves little.
  await expect(page.getByRole('group', { name: 'Series' }).getByRole('button', { name: long })).toBeVisible();
  const out = await page.locator('.page-head a, [aria-label="Series"] button, #marks li a').evaluateAll((els) =>
    els.filter((el) => el.getBoundingClientRect().right > innerWidth - 6 - 18 + 0.5).map((el) => el.className));
  expect(out).toEqual([]);
  const aside = (await page.getByRole('link', { name: /on this day/ }).boundingBox())!;
  const meta = (await page.locator('.page-head .meta').boundingBox())!;
  expect(aside.y).toBeGreaterThanOrEqual(meta.y + meta.height);
});

for (const [width, days] of [[320, 1], [390, 1], [900, 365], [1100, 1], [1440, 365]] as const) {
  test(`the text of the Insights head stays above the ridge at ${width}px, ${days} days`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 });
    await signedIn(page);
    const long = 'Lift Your Skinny Fists Like Antennas to Heaven, and once more from the start';
    await withInsights(page, {
      'on-this-day': [{ year: 2025, listens: 3, top_tracks: [{ track: long, artist: long, count: 3 }] }],
      records: {
        longest_streak: { days: 7, start: '2025-12-19', end: '2025-12-25' },
        current_streak: { days, start: '2024-11-30' },
        busiest_day: { date: '2025-12-20', listens: 143 },
        longest_session: { start: '2025-12-20T18:02:00+01:00', listens: 61, seconds: 13400 }
      }
    });
    await page.goto('/insights');
    await expect(page.getByRole('link', { name: /on this day/ })).toBeVisible();
    await expect(page.locator('.page-head path.front')).toBeVisible();
    const box = async (selector: string) => (await page.locator(`.page-head ${selector}`).boundingBox())!;
    const [text, ridge] = [await box('.meta'), await box('path.front')];
    const [aside, number] = [await box('.aside a'), await box('.statement')];
    expect(text.y + text.height).toBeLessThanOrEqual(ridge.y);
    expect(aside.y + aside.height).toBeLessThanOrEqual(ridge.y);
    expect(number.y).toBeLessThan(110);
    if (width >= 900) expect(number.x + number.width).toBeLessThanOrEqual(aside.x);
  });
}

test('the heatmap shows the selected days first where the year does not fit', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signedIn(page);
  await withInsights(page);
  await page.goto('/insights');
  const days = page.getByRole('group', { name: 'Heatmap days' });
  const box = (await days.boundingBox())!;
  const last = (await days.locator('a').last().boundingBox())!;
  expect(last.x + last.width).toBeLessThanOrEqual(box.x + box.width);
  expect(last.x).toBeGreaterThan(box.x + box.width / 2);
});

test('no date in the Insights head breaks across two lines', async ({ page }) => {
  await signedIn(page);
  await withInsights(page);
  await page.goto('/insights');
  const dates = page.locator('.page-head :is(.sentence, .meta) a');
  await expect(dates).toHaveText([/^Aug\s14/, /^Aug\s14/]);
  for (let width = 320; width <= 1200; width += 20) {
    await page.setViewportSize({ width, height: 844 });
    const lines = await dates.evaluateAll((els) => els.map((el) => el.getClientRects().length));
    expect(lines, `${width}px`).toEqual([1, 1]);
  }
});

for (const width of [390, 1440]) {
  test(`the taste chart fills its column at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 });
    await signedIn(page);
    await withInsights(page);
    await page.goto('/insights');
    const chart = page.getByRole('img', { name: 'Taste evolution stacked area chart' });
    const box = (await chart.boundingBox())!;
    const area = (await chart.locator('polygon').boundingBox())!;
    expect(area.x).toBeCloseTo(box.x, 0);
    expect(area.width).toBeCloseTo(box.width, 0);
    // The one area ends at the peak, 12px from either edge.
    expect(area.height).toBeCloseTo(200 - 24, 0);
  });
}

for (const width of [320, 1440]) {
  test(`the middle label of the taste chart stands under its period at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 });
    await signedIn(page);
    const series = [{ name: 'post-rock', values: [40, 80, 60, 20] }];
    const periods = ['2026-07-01', '2026-08-01', '2026-09-01', '2026-10-01'];
    await withInsights(page, {
      'taste-evolution': { bucket: 'month', genres: { periods, series }, decades: { periods, series } }
    });
    await page.goto('/insights');
    const image = page.getByRole('img', { name: 'Taste evolution stacked area chart' });
    const chart = (await image.boundingBox())!;
    const axis = image.locator('+ .axis');
    const label = async (text: string) => (await axis.getByText(text).boundingBox())!;
    const [first, third, last] = [await label('2026-07'), await label('2026-09'), await label('2026-10')];
    expect(Math.abs(third.x + third.width / 2 - (chart.x + (chart.width * 2) / 3))).toBeLessThan(1);
    expect(third.x - (first.x + first.width)).toBeGreaterThan(8);
    expect(last.x - (third.x + third.width)).toBeGreaterThan(8);
    expect(Math.abs(third.y - last.y)).toBeLessThan(1);
  });

  test(`the names of the taste chart stand on their areas at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 });
    await signedIn(page);
    const series = [
      { name: 'post-rock', values: [40, 80, 60, 20] },
      { name: 'folk', values: [1, 2, 1, 1] },
      { name: 'synthwave', values: [30, 40, 50, 60] }
    ];
    const periods = ['2026-07-01', '2026-08-01', '2026-09-01', '2026-10-01'];
    await withInsights(page, {
      'taste-evolution': { bucket: 'month', genres: { periods, series }, decades: { periods, series } }
    });
    await page.goto('/insights');
    const image = page.getByRole('img', { name: 'Taste evolution stacked area chart' });
    const names = page.locator('.names span');
    await expect(names).toHaveText(['post-rock', 'synthwave']);
    await expect(page.getByRole('group', { name: 'Series' }).getByRole('button'))
      .toHaveText(['post-rock', 'folk', 'synthwave']);

    const chart = (await image.boundingBox())!;
    const [low, high] = [(await names.nth(0).boundingBox())!, (await names.nth(1).boundingBox())!];
    for (const name of [low, high]) {
      expect(name.x).toBeGreaterThanOrEqual(chart.x - 0.5);
      expect(name.x + name.width).toBeLessThanOrEqual(chart.x + chart.width + 0.5);
      expect(name.y).toBeGreaterThanOrEqual(chart.y);
      expect(name.y + name.height).toBeLessThanOrEqual(chart.y + chart.height);
    }
    expect(high.y + high.height).toBeLessThanOrEqual(low.y);
    const sideways = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth
    );
    expect(sideways).toBe(0);
  });

  test(`a Japanese name of the taste chart stays inside its area at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 });
    await signedIn(page);
    const series = [
      { name: 'post-rock', values: [30, 40, 60, 80] },
      { name: '日本の伝統音楽', values: [80, 60, 40, 30] }
    ];
    const periods = ['2026-07-01', '2026-08-01', '2026-09-01', '2026-10-01'];
    await withInsights(page, {
      'taste-evolution': { bucket: 'month', genres: { periods, series }, decades: { periods, series } }
    });
    await page.goto('/insights');
    const name = page.locator('.names span', { hasText: '日本の伝統音楽' });
    await expect(name).toBeVisible();
    const area = page.getByRole('img', { name: 'Taste evolution stacked area chart' }).locator('polygon').nth(1);
    const { x, y, width: w, height: h } = (await name.boundingBox())!;
    const corners = [[x + 0.5, y + 0.5], [x + w - 0.5, y + 0.5], [x + 0.5, y + h - 0.5], [x + w - 0.5, y + h - 0.5]];
    const inside = await area.evaluate((el: SVGPolygonElement, corners) => {
      const toChart = el.getScreenCTM()!.inverse();
      return corners.map(([x, y]) => el.isPointInFill(new DOMPoint(x, y).matrixTransform(toChart)));
    }, corners);
    expect(inside).toEqual([true, true, true, true]);
  });
}

for (const theme of ['mocha', 'latte']) {
  test(`the active buttons of the taste chapter are readable and look alike in ${theme}`, async ({ page }) => {
    await signedIn(page, { theme });
    await withInsights(page);
    await page.goto('/insights');
    const pressed = page.locator('#taste').getByRole('button', { pressed: true });
    await expect(pressed).toHaveText(['Listens', 'Genres', 'Monthly']);
    const looks = [];
    for (const button of await pressed.all()) {
      expect(await contrast(button)).toBeGreaterThan(4.5);
      looks.push(await button.evaluate((el) => {
        const { color, backgroundColor, fontSize, fontWeight, height } = getComputedStyle(el);
        return { color, backgroundColor, fontSize, fontWeight, height };
      }));
    }
    expect(looks[1]).toEqual(looks[0]);
    expect(looks[2]).toEqual(looks[0]);
  });
}

for (const width of [320, 1280]) {
  test(`the runs of one album show the whole date beside the size at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 });
    await signedIn(page);
    await withDetail(page, album('Discovery'));
    await page.goto('/album?artist=Daft+Punk&album=Discovery');
    const block = page.locator('section', { has: page.getByRole('heading', { name: 'Played through 8 times' }) });
    await expect(block.locator('li')).toHaveCount(5);
    await page.evaluate(() => document.fonts.ready);
    const rows = await block.locator('li').evaluateAll((items) => items.map((li) => {
      const [date, size] = [...li.children];
      const [row, left, right] = [li, date, size].map((el) => el.getBoundingClientRect());
      return {
        cut: date.scrollWidth > date.clientWidth,
        beside: left.right < right.left && right.top < left.bottom && left.top < right.bottom,
        atTheEnd: Math.abs(row.right - parseFloat(getComputedStyle(li).paddingRight) - right.right) < 1
      };
    }));
    for (const row of rows) expect(row).toEqual({ cut: false, beside: true, atTheEnd: true });
  });
}

for (const theme of ['mocha', 'latte']) {
  test(`"Loved" is readable on the plain and the tinted head in ${theme}`, async ({ page }) => {
    await signedIn(page, { theme });
    const bodies = track('Aerodynamic');
    const seen = new Set<string>();
    for (const fill of [null, 'gold', 'teal', 'crimson', 'blue']) {
      const image = fill && `data:image/svg+xml,${encodeURIComponent(
        `<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32"><rect width="32" height="32" fill="${fill}"/></svg>`
      )}`;
      await withDetail(page, { track: { ...(bodies.track as object), image_url: image }, recent: bodies.recent });
      await page.goto('/track?artist=Daft+Punk&track=Aerodynamic');
      const loved = page.getByText('Loved', { exact: true });
      await expect(loved).toBeVisible();
      if (fill) await expect(page.locator('.page-head')).toHaveAttribute('style', /--accent:/);
      for (const end of ['--hero-top', '--hero-bottom'] as const) {
        expect(await contrast(loved, end), `${fill} on ${end}`).toBeGreaterThan(4.5);
      }
      seen.add(await loved.evaluate((el) => getComputedStyle(el).color));
    }
    expect(seen.size).toBe(5);
  });
}

test('the bars of a rank list grow with a wide column and stay small on Overview', async ({ page }) => {
  await signedIn(page);
  await withDetail(page, { ...album('Discovery'), ...genre('electronic') });
  const bars = async (path: string, width: number) => {
    await page.setViewportSize({ width, height: 900 });
    await page.goto(path);
    await expect(page.locator('ol .bar').first()).toBeVisible();
    return page.locator('ol .bar').evaluateAll((all) => all.map((bar) => {
      const list = bar.closest('ol')!.getBoundingClientRect().width;
      return { list, bar: bar.getBoundingClientRect().width };
    }));
  };
  for (const path of ['/genre?genre=electronic', '/album?artist=Daft+Punk&album=Discovery']) {
    for (const width of [1240, 1920]) {
      for (const { list, bar } of await bars(path, width)) expect(bar / list).toBeCloseTo(0.3, 2);
    }
    for (const { bar } of await bars(path, 900)) expect(bar).toBe(64);
  }
  for (const width of [900, 1240, 1300, 1440, 1920]) {
    for (const { bar } of await bars('/', width)) expect(bar).toBeLessThanOrEqual(64);
  }
});

test('Recent has twelve tiles in a row from 880 px of its own width on, else six', async ({ page }) => {
  await signedIn(page);
  await withDetail(page, track('Aerodynamic'));
  const strip = page.locator('section', { has: page.getByRole('heading', { name: 'Recent' }) }).last();
  const rows = async (width: number) => {
    await page.setViewportSize({ width, height: 900 });
    return strip.locator('ul').evaluate((ul) => {
      const count = new Map<number, number>();
      for (const { top } of [...ul.children].map((li) => li.getBoundingClientRect())) {
        count.set(top, (count.get(top) ?? 0) + 1);
      }
      return { room: ul.getBoundingClientRect().width, tiles: [...count.values()] };
    });
  };
  for (const [path, one, two] of [
    ['/', [12], [6, 6]],
    ['/track?artist=Daft+Punk&track=Aerodynamic', [12, 8], [6, 6, 6, 2]]
  ] as const) {
    await page.goto(path);
    await expect(strip.locator('li').first()).toBeVisible();
    expect((await rows(900)).tiles).toEqual(two);
    expect((await rows(1240)).tiles).toEqual(one);
    for (let width = 900; width <= 1920; width += 17) {
      const { room, tiles } = await rows(width);
      expect(tiles, `${width}px`).toEqual(room >= 880 ? one : two);
    }
  }
});

for (const theme of ['mocha', 'latte']) {
  test(`on this day in the head stays readable under pointer and focus in ${theme}`, async ({ page }) => {
    await signedIn(page, { theme });
    await withInsights(page);
    await page.goto('/insights');
    const link = page.getByRole('link', { name: /on this day/ });
    const rest = await link.evaluate((el) => getComputedStyle(el).backgroundColor);
    const readable = async () => {
      await expect(link).not.toHaveCSS('background-color', rest);
      for (const text of await link.locator('> *').all()) expect(await contrast(text)).toBeGreaterThan(4.5);
    };
    await link.hover();
    await readable();
    await page.mouse.move(0, 0);
    await expect(link).toHaveCSS('background-color', rest);
    await page.keyboard.press('Tab');
    await link.focus();
    await readable();
  });
}

test('played-through albums have readable names at 320 px', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 844 });
  await signedIn(page);
  await withInsights(page);
  await page.goto('/insights');
  const names = page.locator('#marks li a');
  await expect(names.getByText(/^Lift Your Skinny Fists/)).toBeVisible();
  const cut = await names.evaluateAll((els) =>
    els.filter((el) => el.scrollWidth > el.clientWidth).map((el) => el.textContent));
  expect(cut).toEqual([]);
});

for (const width of [320, 390, 1280]) {
  test(`the tips of the heatmap and the hour grid move nothing at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 });
    await signedIn(page);
    await withInsights(page);
    await page.goto('/insights');
    await expect(page.getByText('bright cells lie inside the selected range')).toBeVisible();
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

test('an artist page with a very long name does not scroll sideways at 320 and 390 px', async ({ page }) => {
  await signedIn(page);
  await withArtist(page, LONG);
  for (const width of [320, 390]) {
    await page.setViewportSize({ width, height: 844 });
    await page.goto(`/artist?artist=${LONG}`);
    await expect(page.getByRole('heading', { level: 1, name: LONG })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Recent' })).toBeVisible();
    const sideways = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth
    );
    expect(sideways).toBe(0);
    const outside = await page.locator('.page-head :is(h1, p, a), .page-body :is(h2, .tile, .count)').evaluateAll(
      (all) => all.filter((el) => el.getBoundingClientRect().right > innerWidth).map((el) => el.textContent)
    );
    expect(outside).toEqual([]);
  }
});

for (const [kind, last, bodies] of [
  ['album', 'Tracks', album(LONG, LONG)], ['track', 'Recent', track(LONG, LONG)], ['genre', 'Top artists', genre(LONG)]
] as const) {
  test(`the ${kind} page with very long names does not scroll sideways at 320 and 390 px`, async ({ page }) => {
    await signedIn(page);
    await withDetail(page, bodies);
    for (const width of [320, 390]) {
      await page.setViewportSize({ width, height: 844 });
      await page.goto(`/${kind}?${new URLSearchParams({ artist: LONG, [kind]: LONG })}`);
      await expect(page.getByRole('heading', { level: 1, name: LONG })).toBeVisible();
      await expect(page.getByRole('heading', { name: last })).toBeVisible();
      const sideways = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth
      );
      expect(sideways).toBe(0);
      const outside = await page
        .locator('.page-head :is(h1, p, a), .page-body :is(h2, .name, .meta, .count, section:not(:last-child) li a)')
        .evaluateAll((all) =>
          all.filter((el) => el.getBoundingClientRect().right > innerWidth - 18).map((el) => el.textContent));
      expect(outside).toEqual([]);
    }
  });
}

for (const kind of ['artists', 'tracks', 'albums']) for (const width of [320, 390]) {
  test(`the ${kind} list fits, with tools in reach, at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 });
    await signedIn(page);
    const top = { artist: LONG, track: LONG, album: LONG, count: 12, seconds: 5400, image_url: null };
    await withDetail(page, { [`top-${kind}`]: [top] });
    await page.goto(`/${kind}`);
    const fits = async () => {
      const sideways = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth
      );
      expect(sideways).toBe(0);
      const outside = await page
        .locator('.page-head :is(h1, p, button), .page-body :is(h2, .name, .links a, .count, .date, input)')
        .evaluateAll((all) =>
          all.filter((el) => el.getBoundingClientRect().right > innerWidth - 18).map((el) => el.textContent));
      expect(outside).toEqual([]);
    };
    await expect(page.locator('.page-body .count')).toHaveText('12');
    await fits();

    const box = async (selector: string) => (await page.locator(`.page-head ${selector}`).boundingBox())!;
    const [sentence, tools, ridge] = [await box('.sentence'), await box('.tools'), await box('.ridge path.front')];
    expect(tools.y).toBeGreaterThanOrEqual(sentence.y + sentence.height);
    expect(tools.y + tools.height).toBeLessThanOrEqual(ridge.y);
    for (const tool of await page.locator('.page-head').getByRole('button').all()) {
      expect((await tool.boundingBox())!.height).toBeGreaterThanOrEqual(24);
    }

    await page.getByRole('button', { name: 'Time', exact: true }).click();
    await expect(page.locator('.page-body .count')).toHaveText('1h 30m');
    await fits();
    if (kind === 'albums') {
      await page.getByRole('button', { name: 'Collage' }).click();
      await expect(page.getByRole('dialog', { name: 'Cover collage' })).toBeVisible();
    }
    if (kind === 'artists') {
      await page.getByRole('button', { name: 'Race' }).click();
      await expect(page.getByRole('slider', { name: 'Position in the race' })).toBeVisible();
      await fits();
      const durations = page.locator('.page-body li:not(.out) .count');
      await expect(durations.first()).toHaveText('12h 46m');
      const lines = await durations.evaluateAll((all) => all.map((el) => {
        const text = document.createRange();
        text.selectNodeContents(el);
        return text.getClientRects().length;
      }));
      expect(new Set(lines)).toEqual(new Set([1]));
    }
  });
}

test('list and race are dimmed while a new sort loads, and the head is not', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await signedIn(page);
  let release = () => {};
  await page.route(/sort=time/, async (route) => {
    await new Promise<void>((resolve) => {
      const before = release;
      release = () => { before(); resolve(); };
    });
    await route.fallback();
  });
  await page.goto('/artists');
  const busy = page.locator('.page-body [aria-busy]');
  for (const mode of ['List', 'Race']) {
    await page.getByRole('button', { name: mode, exact: true }).click();
    await page.getByRole('button', { name: 'Listens' }).click();
    await expect(busy).toHaveCSS('opacity', '1');
    await expect(busy.locator('li').first()).toBeVisible();
    await page.getByRole('button', { name: 'Time', exact: true }).click();
    await expect(busy).toHaveCSS('opacity', '0.45');
    await expect(page.locator('.page-head .ridge')).toHaveCSS('opacity', '1');
    release();
    await expect(busy).toHaveCSS('opacity', '1');
  }
});

for (const theme of ['mocha', 'latte']) {
  test(`the tools of the lists look like those of Overview and are readable in ${theme}`, async ({ page }) => {
    await signedIn(page, { theme });
    const look = (el: Element) => {
      const { color, backgroundColor, fontFamily, fontSize, fontWeight, borderRadius, height } = getComputedStyle(el);
      return { color, backgroundColor, fontFamily, fontSize, fontWeight, borderRadius, height };
    };
    await page.goto('/');
    const [on, off] = [page.locator('.segments input:checked + span'), page.locator('.segments input:not(:checked) + span')];
    await expect(on).toBeVisible();
    const overview = {
      on: await on.evaluate(look), off: await off.first().evaluate(look),
      single: await page.getByRole('button', { name: 'Stat card' }).evaluate(look)
    };

    await page.goto('/artists');
    const tools = page.locator('.page-head');
    const pressed = tools.getByRole('button', { pressed: true });
    await expect(pressed).toHaveText(['List', 'Listens']);
    for (const button of await pressed.all()) {
      expect(await button.evaluate(look)).toEqual(overview.on);
      expect(await contrast(button)).toBeGreaterThan(4.5);
    }
    for (const button of await tools.getByRole('button', { pressed: false }).all()) {
      expect(await button.evaluate(look)).toEqual(overview.off);
      expect(await contrast(button, '--base')).toBeGreaterThan(4.5);
    }
    await page.goto('/albums');
    const collage = page.getByRole('button', { name: 'Collage' });
    await expect(collage).toBeEnabled();
    expect(await collage.evaluate(look)).toEqual(overview.single);
  });
}

for (const width of [320, 390, 1440, 1920]) {
  test(`a long name in a narrow row takes two lines at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 1600 });
    await signedIn(page);
    const album = (name: string, count: number) => ({ album: name, artist: 'Daft Punk', count, image_url: null });
    await withArtist(page, 'Daft Punk', {
      'top-albums': [album('Discovery', 297), album('Random Access Memories', 88), album(LONG, 27)]
    });
    await page.goto('/artist?artist=Daft+Punk');
    const name = page.getByRole('link', { name: 'Random Access Memories', exact: true });
    const word = page.locator('.rest').getByRole('link', { name: LONG, exact: true });
    await expect(name).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
    const cut = await name.evaluate((el) => el.scrollHeight > el.clientHeight + 1 || el.scrollWidth > el.clientWidth);
    expect(cut).toBe(false);
    const height = async (row: typeof name) => (await row.boundingBox())!.height;
    const broken = await height(word);
    expect(broken).toBeGreaterThan(30);
    expect(broken).toBeLessThan(45);
    const sideways = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth
    );
    expect(sideways).toBe(0);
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

for (const title of titlePages) {
  const open = async (page: Page, shown: { bodies: Record<string, unknown>; shows: string }) => {
    await signedIn(page, { admin: true });
    await withTitlePage(page, shown);
    await page.goto(title.path);
    await expect(page.getByText(shown.shows, { exact: true }).first()).toBeVisible();
  };

  for (const [state, shown] of [['data', title], ['nothing', title.empty]] as const) {
    if (!shown) continue;
    test(`the ${title.name} page with ${state} does not scroll sideways at 320 and 390 px`, async ({ page }) => {
      await page.setViewportSize({ width: 320, height: 844 });
      await open(page, shown);
      for (const width of [320, 390]) {
        await page.setViewportSize({ width, height: 844 });
        const sideways = await page.evaluate(
          () => document.documentElement.scrollWidth - document.documentElement.clientWidth
        );
        expect(sideways).toBe(0);
        const outside = await page.locator('main :is(h1, h2, p, a, button, input, select, li)').evaluateAll(
          (all) => all.filter((el) => el.getBoundingClientRect().right > innerWidth - 18).map((el) => el.outerHTML)
        );
        expect(outside).toEqual([]);
      }
    });
  }

  test(`the ${title.name} page has its title above the left edge of its first block`, async ({ page }) => {
    await open(page, title);
    await expect(page.locator('header.page-head .eyebrow')).toHaveText(title.eyebrow);
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(title.title);
    const block = page.locator(title.name === 'year index' ? '.page-head .more > *' : '.dashboard > *').first();
    for (const width of [320, 899, 900, 1600]) {
      await page.setViewportSize({ width, height: 844 });
      const [head, first] = [await page.locator('h1').boundingBox(), await block.boundingBox()];
      expect(first!.x, `${width}px`).toBeCloseTo(head!.x, 0);
      expect(first!.y).toBeGreaterThanOrEqual(head!.y + head!.height);
    }
  });
}

for (const base of ['', '/s/TOK']) {
  test(`History shows and clears the artist of ${base}/history at 320 px`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 844 });
    if (base) await shared(page, 'TOK', { recent: listens });
    else {
      await signedIn(page);
      await withDetail(page, { recent: listens });
    }
    const asked: (string | null)[] = [];
    page.on('request', (r) => {
      if (/\/recent\?/.test(r.url())) asked.push(new URL(r.url()).searchParams.get('artist'));
    });
    await page.goto(`${base}/history?artist=${LONG}`);
    const filters = page.getByRole('region', { name: 'History filters' });
    await expect(filters.getByText(LONG)).toBeVisible();
    await expect(page.locator('.session li')).toHaveCount(1);
    const sideways = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth
    );
    expect(sideways).toBe(0);

    await filters.getByRole('button', { name: 'Clear filters' }).click();
    await expect(page).toHaveURL(new RegExp(`${base}/history$`));
    await expect(filters.getByText(LONG)).toHaveCount(0);
    await expect(page.locator('.session li')).toHaveCount(12);
    expect(asked).toEqual([LONG, null]);
  });
}

for (const base of ['', '/s/TOK']) {
  test(`Back leads from the cleared history to the artist of ${base}/artist`, async ({ page }) => {
    if (base) await shared(page, 'TOK', artist('Daft Punk'));
    else {
      await signedIn(page);
      await withArtist(page, 'Daft Punk');
    }
    await page.goto(`${base}/artist?artist=Daft+Punk`);
    await page.getByRole('link', { name: 'View all →' }).click();
    await expect(page).toHaveURL(new RegExp(`${base}/history\\?artist=Daft\\+Punk$`));
    await page.getByRole('button', { name: 'Clear filters' }).click();
    await expect(page).toHaveURL(new RegExp(`${base}/history$`));

    await page.goBack();
    await expect(page).toHaveURL(new RegExp(`${base}/artist\\?artist=Daft\\+Punk$`));
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Daft Punk');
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
