import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: 'e2e',
  workers: 1,
  fullyParallel: false,
  timeout: 90_000,
  outputDir: 'test-results/run',
  reporter: [['list']],
  use: {
    baseURL: 'http://127.0.0.1:4198',
    viewport: { width: 1280, height: 800 },
    contextOptions: { reducedMotion: 'reduce' },
    launchOptions: { args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] },
  },
  webServer: { command: 'npx vite preview --port 4198 --strictPort --host 127.0.0.1', url: 'http://127.0.0.1:4198', reuseExistingServer: false },
});
