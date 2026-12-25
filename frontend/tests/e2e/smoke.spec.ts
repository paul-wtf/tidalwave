import { test, expect } from '@playwright/test';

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
