import { test, expect } from '@playwright/test';
import { signedIn } from './fixtures';

test('Overview answers how much, when and what without scrolling', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await signedIn(page);
  await page.goto('/');
  const heading = page.getByRole('heading', { level: 1 });
  await expect(heading).toHaveText('1,284 songs');
  const firstSmallTile = page.getByTestId('wall').getByRole('link').nth(3);
  for (const shown of [heading, page.getByText(/^Mostly/), firstSmallTile]) {
    const { y, height } = (await shown.boundingBox())!;
    expect(y).toBeGreaterThanOrEqual(10);
    // The time strip covers the lowest 96 px.
    expect(y + height).toBeLessThanOrEqual(900 - 96);
  }
});

test('landing shows connect CTA when anonymous', async ({ page }) => {
  // /auth/me has no backend in preview → intercept it as 401 (anonymous).
  await page.route('**/auth/me', (route) => route.fulfill({ status: 401, body: '{"detail":"no"}' }));
  await page.route('**/auth/pending', (route) => route.fulfill({ status: 404, body: '{"detail":"no"}' }));
  await page.goto('/');
  await expect(page.getByRole('link', { name: /sign in with tidal/i })).toBeVisible();
  await expect(page.getByRole('link', { name: 'tidalwave' })).toHaveAttribute('href', '/');
  await expect(page.getByRole('region', { name: 'Time range' })).toHaveCount(0);
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'mocha');
  await page.getByRole('button', { name: 'Toggle theme' }).click();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'latte');
});
