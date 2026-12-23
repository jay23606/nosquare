import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: 'tests',
  workers: 1,
  fullyParallel: false,
  timeout: 90_000,
  outputDir: 'test-results/run',
  reporter: [['list']],
  use: {
    baseURL: 'http://127.0.0.1:4347/nosquare/',
    viewport: { width: 1280, height: 800 },
    contextOptions: { reducedMotion: 'reduce' },
    launchOptions: { args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] },
  },
  webServer: { command: 'node scripts/serve.mjs 4347', url: 'http://127.0.0.1:4347/nosquare/', reuseExistingServer: false },
});
