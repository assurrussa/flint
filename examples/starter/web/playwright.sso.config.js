import { defineConfig } from '@playwright/test';
import { join } from 'node:path';

const baseURL = process.env.FLINT_TEST_SSO_URL;
if (!/^https:\/\/localhost:\d+$/.test(baseURL)) throw new Error('Run web/test-sso.sh');

export default defineConfig({
  testDir: '.',
  testMatch: process.env.FLINT_TEST_SSO_MULTI === '1' ? 'providers.spec.js' : 'sso.spec.js',
  workers: 1,
  timeout: 90_000,
  outputDir: join(process.env.FLINT_TEST_SSO_DIR, 'results'),
  projects: [{ name: process.env.FLINT_TEST_SSO_BROWSER }],
  use: {
    baseURL, ignoreHTTPSErrors: true, locale: 'en-US', reducedMotion: 'reduce',
    launchOptions: { args: ['--ignore-certificate-errors-spki-list=' + process.env.FLINT_TEST_SSO_PIN] },
    proxy: { server: 'http://127.0.0.1:9', bypass: '127.0.0.1,localhost' },
  },
});
