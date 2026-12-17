import { expect, test } from '@playwright/test';
import { writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { field } from './support.js';

// Run alone with a fresh independent Starter. Keep the session cookie but
// disable the HTTP cache so each direct visit includes its own startup graph.
test('cold client bundle profile', async ({ page }, info) => {
  const output = process.env.FLINT_PROFILE_OUTPUT;
  const samples = Number(process.env.FLINT_PROFILE_SAMPLES ?? 1);
  expect(Number.isSafeInteger(samples) && samples > 0).toBe(true);
  info.setTimeout(90_000 + 12_000 * (samples - 1));
  const measurements = {};
  await page.context().route('**/*', route => route.continue());
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  const measure = async (name, path, ready) => {
    expect((await page.goto(path)).status()).toBe(200);
    await ready();
    const result = await page.evaluate(() => {
      const ready = performance.now();
      const navigation = performance.getEntriesByType('navigation')[0];
      const scripts = performance.getEntriesByType('resource')
        .filter(entry => new URL(entry.name).pathname.endsWith('.js'));
      return {
        files: scripts.map(entry => new URL(entry.name).pathname.split('/').pop()),
        metrics: {
          ready_ms: ready,
          ttfb_ms: navigation.responseStart,
          dom_content_loaded_ms: navigation.domContentLoadedEventEnd,
          html_bytes: navigation.decodedBodySize,
          js_bytes: scripts.reduce((total, entry) => total + entry.decodedBodySize, 0),
          js_files: scripts.length,
        },
      };
    });
    expect(result.metrics.js_bytes).toBeGreaterThan(0);
    expect(result.metrics.ready_ms).toBeGreaterThanOrEqual(result.metrics.ttfb_ms);
    expect(result.files.some(file => /^(richtext-tiptap|tus-upload)-/.test(file))).toBe(false);
    if (name.startsWith('login') && process.env.FLINT_TEST_BUNDLE_PROFILE !== 'baseline') {
      expect(result.files.some(file => /^flint-core-/.test(file))).toBe(false);
    }
    return result.metrics;
  };
  const visit = async (name, path, ready) => {
    const values = [];
    for (let i = 0; i < samples; i++) values.push(await measure(name, path, ready));
    measurements[name] = values;
    console.log('Bundle', info.project.name, name, values[0].js_bytes, 'bytes in', values[0].js_files, 'scripts');
  };
  const email = 'profile@example.test';
  const password = 'starter-profile-example';
  await visit('login-ru', '/admin/login?lang=ru', () => expect(page.getByLabel('Пароль', { exact: true })).toBeVisible());
  await visit('login-en', '/admin/login?lang=en', () => expect(field(page, 'Password')).toBeVisible());
  await page.getByRole('link', { name: 'Set up the first administrator' }).click();
  await field(page, 'Email').fill(email);
  await field(page, 'Password').fill(password);
  await field(page, 'Repeat password').fill(password);
  await page.getByLabel('Setup token').fill(process.env.FLINT_TEST_SETUP_TOKEN);
  await page.getByRole('button', { name: 'Create administrator' }).click();
  await page.waitForURL('**/admin/login');
  await field(page, 'Email').fill(email);
  await field(page, 'Password').fill(password);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL(/\/admin$/);

  const lamp = page.getByRole('row').filter({ hasText: 'Signal Lamp' });
  await visit('list', '/admin/demo-products', () => expect(lamp).toBeVisible());
  const edit = lamp.getByRole('link', { name: 'Edit', exact: true });
  const path = await edit.getAttribute('href');
  await edit.click();
  await expect(field(page, 'Product')).toHaveValue('Signal Lamp');
  await visit('form', path, () => expect(field(page, 'Product')).toHaveValue('Signal Lamp'));
  expect(errors).toEqual([]);
  if (output) await writeFile(join(output, `${info.project.name}.json`), JSON.stringify(measurements));
});
