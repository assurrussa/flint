import { defineConfig } from '@playwright/test';

const { APP_URL, APP_BASE_PATH, FLINT_CLIENT } = process.env;
const matrix = process.env.UPGRADE_STAGE === 'matrix';
export default defineConfig({
  testMatch: 'upgrade.spec.mjs',
  outputDir: APP_BASE_PATH + "/results",
  timeout: matrix ? 300_000 : 60_000,
  workers: 1,
  reporter: 'line',
  use: { baseURL: APP_URL, locale: 'en-US', viewport: { width: 1480, height: 940 }, reducedMotion: 'reduce' },
  projects: [{ name: FLINT_CLIENT }],
  webServer: matrix ? undefined : {
    cwd: APP_BASE_PATH,
    command: `../shop-app serve --host=127.0.0.1 --port=${new URL(APP_URL).port}`,
    url: APP_URL + '/panel/login',
    reuseExistingServer: false,
    stderr: 'pipe',
  },
});
