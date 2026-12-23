import { expect, test } from '@playwright/test';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { join } from 'node:path';

const link = (scope, name) => scope.getByRole('link', { name, exact: true });

if (process.env.FLINT_TEST_OFFICE) {
  test('an independent host can disable and restore a field option without migrating', async ({ browser, baseURL }, info) => {
    const work = process.env.FLINT_TEST_OFFICE;
    const [client, bare] = info.project.name.split('-');
    const base = bare ? 'admin' : 'office';
    const port = String(Number(new URL(baseURL).port) + 4);
    const origin = 'http://127.0.0.1:' + port;
    const limit = 'Я'.repeat(299) + '🚲';
    for (const phase of ['enabled', 'disabled', 'restored']) {
      const app = spawn(join(work, 'office'), [], { cwd: work, stdio: 'inherit', env: {
        FLINT_MINIMAL_PORT: port, FLINT_MINIMAL_PASSWORD: process.env.FLINT_MINIMAL_PASSWORD,
        OFFICE_DB: join(work, client + '-' + base + '.sqlite'), OFFICE_BASE: bare ? '' : '/office',
        OFFICE_CLIENT: client, OFFICE_HINTS: phase === 'disabled' ? 'off' : 'on',
      } });
      const exited = once(app, 'exit');
      const page = await browser.newPage({ baseURL: origin });
      try {
        await expect.poll(() => fetch(origin).then(r => r.text()).catch(() => ''), { timeout: 20_000 }).toBe('Independent office');
        await page.goto('/' + base + '/articles/1/edit');
        await expect(page).toHaveURL(origin + '/login');
        await page.getByLabel('Preview password').fill(process.env.FLINT_MINIMAL_PASSWORD);
        await page.getByRole('button', { name: 'Sign in' }).click();
        await expect(page).toHaveURL(origin + '/' + base + '/articles/1/edit');
        const summary = page.locator('textarea');
        await expect(summary).toHaveValue(phase === 'enabled' ? 'First draft' : phase === 'disabled' ? limit : limit + '!');
        if (phase === 'disabled') await expect(summary).not.toHaveAttribute('placeholder', 'Add a summary');
        else await expect(summary).toHaveAttribute('placeholder', 'Add a summary');
        if (phase === 'restored') continue;
        await summary.fill(limit + '!');
        if (phase === 'enabled') {
          await expect(summary).toHaveAttribute('aria-invalid', 'true');
          await summary.fill(limit);
        }
        await page.getByRole('button', { name: 'Save', exact: true }).click();
        await expect(page).toHaveURL(origin + '/' + base + '/articles');
      } finally {
        await page.close();
        app.kill('SIGTERM');
        await exited;
      }
    }
  });
}

async function capture(page, info, screen) {
  const dir = process.env.FLINT_TEST_MINIMAL_SCREENSHOTS;
  if (!dir) return;
  await page.mouse.move(0, 0);
  await page.evaluate(() => document.fonts.ready);
  await page.screenshot({ path: `${dir}/${info.project.name}-${screen}.png`, animations: 'disabled' });
}

test('a Laravel website mounts Flint and can remove its optional module', async ({ page }, info) => {
  const enabled = !info.project.name.endsWith('-bare');
  await page.goto('/');
  await expect(page.getByRole('heading', { name: 'My Laravel app' })).toBeVisible();
  await expect(link(page, 'About')).toHaveCount(enabled ? 1 : 0);
  await expect(link(page, 'Open Flint')).toHaveAttribute('href', '/office');
  await link(page, 'Open Flint').click();
  await expect(page).toHaveURL('/login');
  await page.getByLabel('Preview password').fill(process.env.FLINT_MINIMAL_PASSWORD);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL('/office');
  await expect(page.getByRole('main')).toBeVisible();
  if (!enabled) {
    await expect(page.locator('a[href="/office/about"]')).toHaveCount(0);
    await expect(page.getByText('Quick links')).toHaveCount(0);
    expect((await page.request.get('/office/about')).status()).toBe(404);
    return;
  }

  const nav = page.getByRole('navigation', { name: 'Administration' });
  await expect(page.getByRole('heading', { name: 'Resources' })).toHaveCount(0);
  await expect(page.getByText('No data yet.')).toHaveCount(0);
  const shortcut = link(page.getByRole('main'), 'About this panel');
  await expect(link(nav, 'About')).toHaveAttribute('href', '/office/about');
  await expect(shortcut).toHaveAttribute('href', '/office/about');
  await capture(page, info, 'dashboard');

  const reloads = [];
  page.on('request', request => {
    if (request.isNavigationRequest() && request.frame() === page.mainFrame()) reloads.push(request.url());
  });
  await shortcut.click();
  await expect(page).toHaveURL('/office/about');
  await expect(page.getByRole('heading', { name: 'About this panel' })).toBeVisible();
  const crumbs = page.getByRole('navigation', { name: 'Breadcrumbs' });
  await expect(crumbs.getByText('About', { exact: true })).toBeVisible();
  await expect(link(page.getByRole('main'), 'Home')).toHaveCount(1);
  await capture(page, info, 'about');
  await link(crumbs, 'Home').click();
  await expect(page).toHaveURL('/office');
  await page.keyboard.press('Control+k');
  const search = page.getByRole('dialog', { name: 'Search administration' });
  await search.getByRole('combobox', { name: 'Search pages' }).fill('About');
  await expect(search.getByRole('option', { selected: true })).toHaveAttribute('href', '/office/about');
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL('/office/about');
  expect(reloads).toEqual([]);
  await page.goto('/');
  await link(page, 'About').click();
  await expect(page).toHaveURL('/office/about');
});
