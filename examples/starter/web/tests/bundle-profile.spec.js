import { expect, test } from '@playwright/test';
import { field } from './support.js';

// Run alone with a fresh independent Starter. Keep the session cookie but
// disable the HTTP cache so each direct visit includes its own startup graph.
test('cold client bundle profile', async ({ page }, info) => {
  info.setTimeout(90_000);
  await page.context().route('**/*', route => route.continue());
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  const visit = async (name, path, ready) => {
    expect((await page.goto(path)).status()).toBe(200);
    await ready();
    const result = await page.evaluate(() => {
      const scripts = performance.getEntriesByType('resource')
        .filter(entry => new URL(entry.name).pathname.endsWith('.js'));
      return {
        files: scripts.map(entry => new URL(entry.name).pathname.split('/').pop()),
        bytes: scripts.reduce((total, entry) => total + entry.decodedBodySize, 0),
      };
    });
    console.log('Bundle', info.project.name, name, result.bytes, 'bytes in', result.files.length, 'scripts');
    expect(result.bytes).toBeGreaterThan(0);
    expect(result.files.some(file => /^(richtext-tiptap|tus-upload)-/.test(file))).toBe(false);
    if (name.startsWith('login') && process.env.FLINT_TEST_BUNDLE_PROFILE !== 'baseline') {
      expect(result.files.some(file => /^flint-core-/.test(file))).toBe(false);
    }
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
});
