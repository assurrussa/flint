import { defineConfig } from '@playwright/test';

// Exercise the same embedded binaries that a host without Node would use.
const firstPort = Number(process.env.FLINT_MINIMAL_PORT ?? 17841);
const apps = ['react', 'vue'].flatMap((client, index) => [true, false].map(enabled => {
  const port = firstPort + 2 * index + Number(!enabled);
  return { client, enabled, port, baseURL: `http://127.0.0.1:${port}` };
}));

export default defineConfig({
  testDir: './tests',
  testMatch: '**/minimal.spec.js',
  workers: 1,
  projects: apps.map(({ client, enabled, baseURL }) => ({
    name: enabled ? client : client + '-bare',
    use: { baseURL },
  })),
  webServer: apps.map(({ client, enabled, port, baseURL }) => ({
    command: '"$FLINT_TEST_MINIMAL_BIN"',
    url: baseURL,
    gracefulShutdown: { signal: 'SIGTERM', timeout: 5000 },
    env: {
      FLINT_MINIMAL_PORT: String(port),
      FLINT_MINIMAL_CLIENT: client,
      FLINT_MINIMAL_EXTRA: enabled ? '1' : '0',
      FLINT_MINIMAL_BASE_PATH: '/office',
    },
  })),
});
