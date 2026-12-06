import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: 'tests',
  use: {
    baseURL: process.env.E2E_URL ?? 'http://localhost:3000',
    launchOptions: { executablePath: process.env.CHROMIUM_EXECUTABLE },
    viewport: { width: 1320, height: 900 },
    trace: 'retain-on-failure',
  },
});
