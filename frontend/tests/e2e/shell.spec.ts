import { test, expect, type Locator, type Page } from '@playwright/test';
import { dayAgo, insights, shared, signedIn, withHistory, withInsights } from './fixtures';

const WIDTHS = [320, 390, 768, 899, 900, 1024, 1280, 1440];
const LONGEST_USERNAME = 'abcdefghijklmnopqrstuvwxyz1234';
const sideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
const overflow = (page: Page, sel: string) => page.locator(sel).evaluate((e) => e.scrollWidth - e.clientWidth);
const slider = (page: Page) => page.getByRole('slider', { name: 'Selected range' });
const strip = (page: Page) => page.getByRole('region', { name: 'Time range' });

for (const theme of ['mocha', 'latte']) for (const width of WIDTHS) {
  test(`the shell fits ${width}px in ${theme}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 800 });
    await signedIn(page, { theme, username: LONGEST_USERNAME, admin: true });
    await page.goto('/');
    await expect(strip(page)).toBeVisible();
    expect(await sideways(page)).toBe(0);
    const sections = page.getByRole('navigation', { name: 'Sections' });
    if (width >= 900) {
      await expect(sections.getByRole('link', { name: 'Admin' })).toBeVisible();
      await expect(page.getByRole('link', { name: 'Import' })).toBeVisible();
      await expect(page.getByRole('button', { name: LONGEST_USERNAME })).toBeVisible();
      expect(await overflow(page, '.rail')).toBe(0);
    } else {
      await expect(sections).toBeHidden();
      await page.getByRole('button', { name: 'Overview' }).click();
      const sheet = page.getByRole('dialog', { name: 'Navigation' });
      await expect(sheet.getByRole('link', { name: 'Spellings' })).toBeVisible();
      expect(await overflow(page, '.rail')).toBe(0);
      await page.keyboard.press('Escape');
      await expect(sheet).toBeHidden();
      await expect(page.getByRole('button', { name: 'Overview' })).toBeFocused();
    }
  });
}

for (const [path, label] of [['/scrobbling', 'Scrobbling'], ['/s/tok/year/2020', 'Sections']]) {
  test(`the phone bar holds ${label} at 320px`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 568 });
    if (path.startsWith('/s/')) await shared(page, 'tok');
    else await signedIn(page);
    await page.goto(path);
    await expect(page.getByRole('button', { name: label })).toBeVisible();
    expect(await overflow(page, '.phone-bar')).toBe(0);
  });
}

function summaryRequest(page: Page, matches: (query: URLSearchParams) => boolean) {
  return page.waitForRequest((r) => {
    const url = new URL(r.url());
    return url.pathname.endsWith('/summary') && matches(url.searchParams);
  });
}

test.describe('at 1280px', () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test('moving the window with the keyboard changes the range of the next requests', async ({ page }) => {
    await signedIn(page);
    await page.goto('/');
    await slider(page).focus();
    const next = summaryRequest(page, (q) => q.get('start') === dayAgo(30) && q.get('end') === dayAgo(0));
    await page.keyboard.press('ArrowLeft');
    await next;
  });

  test('dragging the window changes the range of the next requests', async ({ page }) => {
    await signedIn(page);
    const first = summaryRequest(page, () => true);
    await page.goto('/');
    const firstStart = new URL((await first).url()).searchParams.get('start')!;
    const box = (await slider(page).boundingBox())!;
    const [x, y] = [box.x + box.width / 2, box.y + box.height / 2];
    const next = summaryRequest(page, (q) => q.has('end'));
    await page.mouse.move(x, y);
    await page.mouse.down();
    await page.mouse.move(x - 120, y, { steps: 8 });
    await page.mouse.up();
    const start = new URL((await next).url()).searchParams.get('start')!;
    expect(start < firstStart).toBe(true);
  });

  test('a range before the history has no window, a visible focus, and moves on a click', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem(
      'tw-range-v2', JSON.stringify({ kind: 'custom', from: '2019-01-01', to: '2019-01-31' })
    ));
    await signedIn(page);
    await withHistory(page, 100);
    await page.goto('/');
    await expect(slider(page)).toHaveAttribute('aria-valuetext', 'Jan 1, 2019 to Jan 31, 2019, 31 days');
    const look = () => slider(page).evaluate((e) => {
      const { backgroundColor, boxShadow, outlineStyle, width } = getComputedStyle(e);
      const grip = getComputedStyle(e, '::before').content;
      const track = getComputedStyle(e.closest('.track')!).width;
      return { backgroundColor, boxShadow, outlineStyle, grip, fills: width === track };
    });
    const nothing = { backgroundColor: 'rgba(0, 0, 0, 0)', boxShadow: 'none', grip: 'none', fills: true };
    expect(await look()).toEqual({ ...nothing, outlineStyle: 'none' });
    await page.getByRole('button', { name: 'all', exact: true }).focus();
    await page.keyboard.press('Tab');
    await expect(slider(page)).toBeFocused();
    expect(await look()).toEqual({ ...nothing, outlineStyle: 'solid' });

    const track = (await page.locator('.strip').boundingBox())!;
    const next = summaryRequest(page, (q) => q.has('end') && q.get('start')! > '2019-01-01');
    await page.mouse.click(track.x + track.width / 2, track.y + 20);
    await next;
    await expect(slider(page)).toHaveAttribute('aria-valuetext', /, 31 days$/);
    expect((await look()).fills).toBe(false);
  });

  for (const width of [1440, 390]) {
    test(`the strip stays in place without the history row, ${width} px`, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      await signedIn(page);
      await withHistory(page, 1000);
      await page.goto('/');
      await page.getByRole('button', { name: '30d', exact: true }).click();
      await expect(page.locator('.track .history')).toHaveCount(1);
      const strip = await page.locator('.strip').boundingBox();
      await page.getByRole('button', { name: 'all', exact: true }).click();
      await expect(page.locator('.track .history')).toHaveCount(0);
      expect(await page.locator('.strip').boundingBox()).toEqual(strip);
    });
  }

  test('a shared view has the strip and a rail without account', async ({ page }) => {
    await shared(page, 'tok');
    await page.goto('/s/tok');
    await expect(page.getByRole('link', { name: 'Insights' })).toBeVisible();
    await expect(page.getByRole('link', { name: '2025' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Import' })).toHaveCount(0);
    await expect(page.locator('.rail .account')).toHaveCount(0);
    await page.getByRole('button', { name: '30d' }).click();
    await slider(page).focus();
    const next = page.waitForRequest((r) => {
      const { pathname, searchParams } = new URL(r.url());
      return pathname.startsWith('/shared/tok/') && searchParams.get('start') === dayAgo(30)
        && searchParams.get('end') === dayAgo(0);
    });
    await page.keyboard.press('ArrowLeft');
    await next;
  });

  for (const [opener, title] of [['Share links', 'Share links'], [LONGEST_USERNAME, 'Account']]) {
    test(`the ${title} panel opens, toggles and closes with real clicks`, async ({ page }) => {
      await signedIn(page, { username: LONGEST_USERNAME });
      await page.goto('/');
      const button = page.getByRole('button', { name: opener });
      const panel = page.getByRole('dialog', { name: title });
      await button.click();
      await expect(panel).toBeVisible();
      await button.click();
      await expect(panel).toBeHidden();
      await button.click();
      await page.keyboard.press('Escape');
      await expect(panel).toBeHidden();
      await expect(button).toBeFocused();
      await button.click();
      await expect(panel).toBeVisible();
      await page.mouse.click(1000, 300);
      await expect(panel).toBeHidden();
    });
  }
});

type Edges = { top: number; right: number; bottom: number; left: number };

async function expectInside(page: Page, inner: Locator, { top, right, bottom, left }: Edges) {
  const box = (await inner.boundingBox())!;
  const { width, height } = page.viewportSize()!;
  expect(box.x).toBeGreaterThanOrEqual(left);
  expect(box.x + box.width).toBeLessThanOrEqual(width - right);
  expect(box.y).toBeGreaterThanOrEqual(top);
  expect(box.y + box.height).toBeLessThanOrEqual(height - bottom);
}

const DESKTOP: Edges = { top: 10, right: 10, bottom: 96, left: 206 };
const PHONE: Edges = { top: 54, right: 6, bottom: 112, left: 6 };

for (const [width, height, edges] of [[900, 600, DESKTOP], [320, 568, PHONE], [844, 390, PHONE]] as const) {
  test(`the range popover stays inside the content at ${width}x${height}`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await signedIn(page);
    await page.goto('/');
    await page.getByRole('button', { name: /Last 30 days|\u2013/ }).click();
    const popover = page.getByRole('dialog', { name: 'Range' });
    await expect(popover).toBeVisible();
    await expectInside(page, popover, edges);
    await popover.getByRole('button', { name: 'Last month' }).click();
    await expect(popover).toBeHidden();
  });
}

for (const [path, button] of [['/', 'Stat card'], ['/albums', 'Collage']]) for (const [width, height] of [[900, 600], [390, 844]]) {
  test(`the dialog of "${button}" covers the frame at ${width}x${height}`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await signedIn(page);
    await page.goto(path);
    await page.getByRole('button', { name: button }).click();
    await expect(page.getByRole('dialog')).toBeVisible();
    const covered = await page.evaluate(([w, h]) =>
      [[20, 20], [w - 20, h - 20], [20, h - 20]].map(([x, y]) => document.elementFromPoint(x, y)?.tagName),
      [width, height]
    );
    expect(covered).toEqual(['DIALOG', 'DIALOG', 'DIALOG']);
  });
}

/** The heading lies in the window, below the frame or the phone bar and above the strip. */
async function expectChapterInView(page: Page, name: string, edges: Edges) {
  const heading = page.getByRole('heading', { level: 2, name });
  await expect.poll(async () => {
    const { y, height } = (await heading.boundingBox())!;
    return y >= edges.top && y + height <= page.viewportSize()!.height - edges.bottom;
  }).toBe(true);
}
const sub = (page: Page, name: string) =>
  page.getByRole('navigation', { name: 'Sections' }).getByRole('link', { name, exact: true });

test.describe('chapters of Insights', () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test('a link to a chapter scrolls there after loading', async ({ page }) => {
    await signedIn(page);
    await withInsights(page);
    await page.goto('/insights#taste');
    await expectChapterInView(page, 'Taste', DESKTOP);
    await expect(page.getByRole('heading', { level: 1 })).not.toBeInViewport();
  });

  test('a link to a chapter scrolls there in a share', async ({ page }) => {
    await shared(page, 'tok', insights);
    await page.goto('/s/tok/insights#marks');
    await expectChapterInView(page, 'Marks', DESKTOP);
    await expect(sub(page, 'Marks')).toHaveAttribute('href', '#marks');
  });

  test('the links in the rail load nothing again, keep the range, and Back works', async ({ page }) => {
    await signedIn(page);
    await withInsights(page);
    await page.goto('/artists');
    await page.getByRole('button', { name: '90d', exact: true }).click();
    await sub(page, 'Insights').click();
    await expect(page.getByRole('heading', { level: 2, name: 'Marks' })).toBeVisible();
    await page.waitForLoadState('networkidle');
    const requests: string[] = [];
    page.on('request', (r) => requests.push(r.url()));

    for (const name of ['Marks', 'Taste']) {
      await sub(page, name).click();
      await expectChapterInView(page, name, DESKTOP);
      // SvelteKit notes the entry only on hashchange, after the scroll; Back before that does nothing.
      await page.waitForFunction(() => history.state !== null);
    }
    await expect(page).toHaveURL('/insights#taste');
    await page.goBack();
    await expect(page).toHaveURL('/insights#marks');
    await expectChapterInView(page, 'Marks', DESKTOP);
    await page.goBack();
    await expect(page).toHaveURL('/insights');
    await expect.poll(() => page.evaluate(() => scrollY)).toBe(0);
    expect(requests).toEqual([]);
    await expect(page.getByRole('button', { name: '90d', exact: true })).toHaveAttribute('aria-pressed', 'true');

    await page.goBack();
    await expect(page).toHaveURL('/artists');
  });

  test('on this day in the head leads to the list', async ({ page }) => {
    await signedIn(page);
    await withInsights(page);
    await page.goto('/insights');
    await page.getByRole('link', { name: /on this day/ }).click();
    await expect(page.getByRole('heading', { level: 3, name: 'On this day' })).toBeInViewport();
  });

  test('a chapter takes the focus of its link each time, without a ring around it', async ({ page }) => {
    await signedIn(page);
    await withInsights(page);
    await page.goto('/insights');
    const taste = page.getByRole('region', { name: 'Taste' });
    await expect(taste).toBeAttached();
    for (const time of ['first', 'second']) {
      await sub(page, 'Taste').focus();
      await page.keyboard.press('Enter');
      await expect(taste, time).toBeFocused();
      await expect(taste).toHaveCSS('outline-style', 'none');
      await expectChapterInView(page, 'Taste', DESKTOP);
      await page.keyboard.press('Tab');
      await expect(taste.getByRole('button', { name: 'Listens' })).toBeFocused();
      await page.evaluate(() => scrollTo(0, 0));
    }
  });

  test('on this day takes the focus of its link each time', async ({ page }) => {
    await signedIn(page);
    await withInsights(page);
    await page.goto('/insights');
    const link = page.getByRole('link', { name: /on this day/ });
    for (const time of ['first', 'second']) {
      await link.focus();
      await page.keyboard.press('Enter');
      await expect(page.locator('#on-this-day'), time).toBeFocused();
      await expect(page.locator('#on-this-day')).toHaveCSS('outline-style', 'none');
    }
  });

  test('a chapter in the address has the focus after loading', async ({ page }) => {
    await signedIn(page);
    await withInsights(page);
    await page.goto('/insights#taste');
    await expect(page.getByRole('region', { name: 'Taste' })).toBeFocused();
    await expectChapterInView(page, 'Taste', DESKTOP);
  });

  test('a chapter in the address leaves the focus where the user has put it', async ({ page }) => {
    await signedIn(page);
    await withInsights(page);
    const gate = Promise.withResolvers<void>();
    await page.route('**/stats/records*', async (route) => {
      await gate.promise;
      await route.fallback();
    });
    await page.goto('/insights#taste');
    const artists = page.getByRole('navigation', { name: 'Sections' }).getByRole('link', { name: 'Artists' });
    await artists.focus();
    gate.resolve();
    await expectChapterInView(page, 'Taste', DESKTOP);
    await expect(artists).toBeFocused();
  });

  test('a switch leaves the page where it is', async ({ page }) => {
    await signedIn(page);
    await withInsights(page);
    await page.goto('/insights#taste');
    await expectChapterInView(page, 'Taste', DESKTOP);
    const position = () => page.evaluate(() => scrollY);
    // Away from the chapter, or a second jump to it would go unseen.
    await page.evaluate(() => scrollBy(0, 60));
    const before = await position();
    const taste = page.getByRole('region', { name: 'Taste' });
    const [time, yearly] = ['Time', 'Yearly'].map((name) => taste.getByRole('button', { name, exact: true }));
    await time.click();
    await expect(time).toHaveAttribute('aria-pressed', 'true');
    await expect(taste.getByText('7h 0m')).toBeVisible();
    expect(await position()).toBe(before);
    await yearly.click();
    await expect(yearly).toHaveAttribute('aria-pressed', 'true');
    await expect(taste.getByText('2025', { exact: true })).toBeAttached();
    expect(await position()).toBe(before);
  });

  test('the rail of an admin cuts nothing off in a window 600px high', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 600 });
    await signedIn(page, { admin: true });
    await withInsights(page);
    await page.goto('/insights');
    await expect(sub(page, 'Marks')).toBeVisible();
    expect(await overflow(page, '.rail')).toBe(0);
    const foot = (await page.locator('.rail .foot').boundingBox())!;
    expect(foot.y + foot.height).toBeLessThanOrEqual(600);
    for (const link of [sub(page, 'Overview'), page.getByRole('button', { name: 'Share links' })]) {
      await link.scrollIntoViewIfNeeded();
      const box = (await link.boundingBox())!;
      const middle = (await page.locator('.rail .middle').boundingBox())!;
      expect(box.y).toBeGreaterThanOrEqual(middle.y - 0.5);
      expect(box.y + box.height).toBeLessThanOrEqual(foot.y + 0.5);
    }
  });
});

test.describe('on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test('a chapter in the sheet closes it and scrolls there', async ({ page }) => {
    await signedIn(page);
    await withInsights(page);
    await page.goto('/insights');
    await expect(page.getByRole('heading', { level: 2, name: 'Marks' })).toBeAttached();
    for (const name of ['Marks', 'Taste', 'Taste']) {
      await page.locator('.phone-bar').getByRole('button', { name: 'Insights' }).click();
      const sheet = page.getByRole('dialog', { name: 'Navigation' });
      await sheet.getByRole('link', { name, exact: true }).click();
      await expect(sheet).toBeHidden();
      await expectChapterInView(page, name, PHONE);
      await expect(page.getByRole('region', { name })).toBeFocused();
    }
  });

  test('a link to a chapter lands below the bar', async ({ page }) => {
    await signedIn(page);
    await withInsights(page);
    await page.goto('/insights#taste');
    await expectChapterInView(page, 'Taste', PHONE);
  });

  test('Escape in the share panel returns the focus to the section button', async ({ page }) => {
    await signedIn(page);
    await page.goto('/');
    const section = page.getByRole('button', { name: 'Overview' });
    await section.click();
    await page.getByRole('button', { name: 'Share links' }).click();
    await expect(page.getByRole('dialog', { name: 'Navigation' })).toBeHidden();
    const panel = page.getByRole('dialog', { name: 'Share links' });
    await expect(panel).toBeVisible();
    await expectInside(page, panel, PHONE);
    await page.keyboard.press('Escape');
    await expect(panel).toBeHidden();
    await expect(section).toBeFocused();
  });

  test('a link in the sheet opens the page and closes the sheet', async ({ page }) => {
    await signedIn(page);
    await page.goto('/');
    await page.getByRole('button', { name: 'Overview' }).click();
    await page.getByRole('link', { name: 'Import' }).click();
    await expect(page).toHaveURL('/import');
    await expect(page.getByRole('dialog', { name: 'Navigation' })).toBeHidden();
    await expect(page.getByRole('button', { name: 'Import', exact: true }).first()).toBeVisible();
  });

  test('Tab never reaches the page behind the open sheet', async ({ page }) => {
    await signedIn(page);
    await page.goto('/');
    await expect(page.getByRole('button', { name: 'Stat card' })).toBeAttached();
    await page.getByRole('button', { name: 'Overview' }).click();
    const sheet = page.getByRole('dialog', { name: 'Navigation' });
    await expect(sheet).toBeFocused();
    const stops: string[] = [];
    for (let i = 0; i < 40 && !stops.includes('strip'); i++) {
      await page.keyboard.press('Tab');
      stops.push(await page.evaluate(() => {
        const at = document.activeElement!;
        return at.closest('main') ? 'page' : at.closest('[role="dialog"]') ? 'sheet' : at.closest('.bottom') ? 'strip' : 'other';
      }));
    }
    expect(stops).toContain('sheet');
    expect(stops.at(-1)).toBe('strip');
    expect(stops).not.toContain('page');
    await page.keyboard.press('Escape');
    await expect(sheet).toBeHidden();
    await expect(page.getByRole('button', { name: 'Overview' })).toBeFocused();
    await page.keyboard.press('/');
    await expect(page.getByRole('combobox', { name: 'Search' })).toBeFocused();
  });

  test('the page behind the open sheet does not scroll', async ({ page }) => {
    await signedIn(page);
    await page.goto('/');
    await expect(page.getByRole('button', { name: 'Stat card' })).toBeAttached();
    await page.getByRole('button', { name: 'Overview' }).click();
    await page.mouse.move(195, 400);
    await page.mouse.wheel(0, 600);
    await page.mouse.move(195, 20);
    await page.mouse.wheel(0, 600);
    await page.waitForTimeout(300);
    expect(await page.evaluate(() => scrollY)).toBe(0);
  });

  test('the strip folds on the way down and unfolds on the way up', async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await signedIn(page);
    await page.goto('/');
    await expect(page.getByRole('button', { name: 'Stat card' })).toBeAttached();
    const height = () => strip(page).evaluate((e) => Math.round(e.getBoundingClientRect().height));
    const scrollBy = (y: number) => page.evaluate((by) => window.scrollBy(0, by), y);
    const position = () => page.evaluate(() => scrollY);
    const pageHeight = () => page.evaluate(() => document.documentElement.scrollHeight);
    expect(await height()).toBe(112);
    const before = await pageHeight();

    await scrollBy(300);
    await expect.poll(height).toBe(44);
    expect(await pageHeight()).toBe(before);
    await scrollBy(-30);
    await expect.poll(height).toBe(112);

    await scrollBy(10_000);
    await expect.poll(height).toBe(44);
    const end = await position();
    const seen = await page.evaluate(async () => {
      const heights = new Set<number>();
      for (let i = 0; i < 40; i++) {
        await new Promise(requestAnimationFrame);
        heights.add(Math.round(document.querySelector('[aria-label="Time range"]')!.getBoundingClientRect().height));
      }
      return [...heights];
    });
    expect(seen).toEqual([44]);
    expect(await position()).toBe(end);

    await strip(page).click({ position: { x: 5, y: 5 } });
    await expect.poll(height).toBe(112);
    expect(await position()).toBe(end);
    const last = (await page.locator('main section').last().boundingBox())!;
    expect(last.y + last.height).toBeLessThanOrEqual(844 - 112);
  });

  test('a folded strip is open again after a detour through the desktop layout', async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await signedIn(page);
    await page.goto('/');
    await expect(page.getByRole('button', { name: 'Stat card' })).toBeAttached();
    await page.evaluate(() => window.scrollBy(0, 300));
    await expect(slider(page)).toBeHidden();
    await page.setViewportSize({ width: 1280, height: 844 });
    await expect(page.getByRole('navigation', { name: 'Sections' })).toBeVisible();
    await page.evaluate(() => window.scrollTo(0, 0));
    await expect.poll(() => page.evaluate(() => scrollY)).toBe(0);
    await page.setViewportSize({ width: 390, height: 844 });
    await expect(page.getByRole('button', { name: 'Overview' })).toBeVisible();
    await expect(slider(page)).toBeVisible();
  });
});
