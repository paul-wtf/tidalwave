import { test, expect } from '@playwright/test';
import { signedIn, titlePages, withTitlePage } from './fixtures';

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
