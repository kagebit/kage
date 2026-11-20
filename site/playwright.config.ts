import { defineConfig } from '@playwright/test';

// Uses Debian's chromium package (apt), like compose-city: no browser downloaded by Playwright.
export default defineConfig({
  testDir: 'e2e',
  fullyParallel: false,
  workers: 1,
  reporter: 'list',
  use: {
    baseURL: 'http://127.0.0.1:4326',
    viewport: { width: 375, height: 812 },
    launchOptions: { executablePath: process.env.CHROME_PATH ?? '/usr/bin/chromium' },
    trace: 'off',
  },
  webServer: {
    command: 'npx astro preview --host 127.0.0.1 --port 4326',
    url: 'http://127.0.0.1:4326',
    reuseExistingServer: true,
    timeout: 60_000,
  },
});
