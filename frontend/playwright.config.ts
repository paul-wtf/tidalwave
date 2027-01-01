import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: 'tests/e2e',
  use: {
    baseURL: 'http://localhost:4173',
    // For machines on which Playwright's own Chromium cannot start.
    launchOptions: { executablePath: process.env.E2E_CHROMIUM || undefined }
  },
  webServer: {
    command: 'pnpm build && pnpm preview --port 4173',
    port: 4173,
    reuseExistingServer: !process.env.CI
  }
});
