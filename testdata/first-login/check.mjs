import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { chromium, expect } from '@playwright/test';

const [origin, panel, mode, digest, placement] = process.argv.slice(2);
const password = readFileSync(0, 'utf8');
const browser = await chromium.launch();
const independent = mode === 'independent' || mode === 'posts';

async function checkPosts(page) {
  const list = panel + '/posts';
  const title = 'A weekend by the coast ' + digest.slice(0, 8);
  const button = (root, name) => root.getByRole('button', { name, exact: true });
  const row = page.getByRole('row').filter({ hasText: title });
  await page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Posts' }).click();
  await expect(page).toHaveURL(origin + list);
  await page.getByRole('link', { name: 'New record' }).click();
  const input = page.getByRole('textbox', { name: /Title/ });
  await input.fill(title);
  await expect(page.getByRole('checkbox', { name: 'Published' })).toHaveCount(0);
  await button(page, 'Save').click();
  await row.getByRole('link', { name: 'Edit' }).click();
  await input.fill(title + ' revised');
  await button(page, 'Save').click();
  await expect(row).toContainText('revised');
  await button(row, 'Move to trash').click();
  await button(page.getByRole('dialog'), 'Move to trash').click();
  await expect(row).toHaveCount(0);
  await page.goto(list + '?filter.deleted=true');
  await button(row, 'Restore').click();
  await expect(row).toHaveCount(0);
  await page.goto(list);
  const edit = await row.getByRole('link', { name: 'Edit' }).getAttribute('href');
  const action = edit.replace(/\/edit$/, '/actions/publish');
  const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
  const stale = await page.request.post(action, {
    headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token },
    data: { revision: '1', confirmed: true },
  });
  expect(stale.status()).toBe(409);
  const publish = button(page, 'Publish');
  if (placement === 'primary') {
    for (const width of [320, 390]) {
      await page.setViewportSize({ width, height: 780 });
      // The default table can scroll horizontally. Keyboard focus must bring
      // the full control into view, and Summary must fit it without scrolling.
      await button(page, 'Table').click();
      for (let step = 0; step < 20 && !await publish.evaluate(el => el.matches(':focus')); step++) {
        await page.keyboard.press('Tab');
      }
      await expect(publish).toBeFocused();
      await expect(publish).toBeInViewport({ ratio: 1 });
      await button(page, 'Summary').click();
      const compact = page.locator('.datagrid-summary li').filter({ hasText: title });
      await compact.scrollIntoViewIfNeeded();
      await expect(button(compact, 'Publish')).toBeInViewport({ ratio: 1 });
      expect(await page.locator('.datagrid-scroll').evaluate(grid => grid.scrollWidth - grid.clientWidth)).toBe(0);
      await publish.focus();
      await page.keyboard.press('Enter');
      await expect(page.getByRole('dialog')).toBeVisible();
      await page.keyboard.press('Escape');
      await expect(publish).toBeFocused();
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
    }
    await page.setViewportSize({ width: 1280, height: 760 });
    await button(row, 'Publish').press('Enter');
  } else {
    await button(row, 'Row actions').click();
    await button(row, 'Publish').click();
  }
  const submitted = page.waitForResponse(response => response.url().endsWith('/actions/publish'));
  await button(page.getByRole('dialog'), 'Publish').click();
  const published = await submitted;
  expect(published.status()).toBe(200);
  await expect(row).toContainText('Yes');
  await page.reload();
  await expect(row).toContainText('Yes');
  await expect(button(row, 'Row actions')).toHaveCount(0);
  await expect(button(row, 'Move to trash')).toHaveCount(0);
  const revision = BigInt(published.request().postDataJSON().revision) + 1n;
  await expect(button(row, 'Publish')).toHaveCount(0);
  const again = await page.request.post(published.url(), {
    headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token },
    data: { revision: String(revision), confirmed: true },
  });
  expect(again.status()).toBe(403);
}

async function checkOffice(page, panel, manager) {
  await page.goto(panel + '/support');
  await expect(page.getByRole('heading', { name: 'Support' })).toBeVisible();
  await expect(page.getByText('Contact the service desk for access changes.')).toBeVisible();
  const sales = panel + '/sales';
  const api = await page.request.get(sales + '/period');
  if (!manager) {
    await expect(page.locator('a[href="' + sales + '"]')).toHaveCount(0);
    expect(api.status()).toBe(403);
    for (const path of [sales, sales + '/today']) {
      expect((await page.request.get(path)).status()).toBe(403);
    }
    return;
  }
  expect(api.status()).toBe(200);
  expect(await api.json()).toEqual({ period: 'today' });
  await page.goto(panel);
  await page.getByRole('link', { name: 'Sales', exact: true }).last().click();
  await expect(page).toHaveURL(origin + sales);
  await expect(page.getByRole('heading', { name: 'Sales' })).toBeVisible();
  await page.goto(sales + '/today');
  await expect(page.getByRole('heading', { name: 'Today' })).toBeVisible();
  await expect(page.locator('a[href="' + sales + '"]').first()).toBeVisible();
}

async function visit(email, expected, access) {
  const page = await browser.newPage({ baseURL: origin, locale: 'en-US' });
  await page.route('**/*', route => new URL(route.request().url()).origin === origin
    ? route.continue() : route.abort());
  const guest = await page.goto(panel);
  expect(guest.status()).toBe(200);
  const path = independent ? panel + '/login' : '/staff/sign-in';
  expect(new URL(page.url()).pathname).toBe(path);
  await page.getByLabel('Email', { exact: true }).fill(email + '@example.test');
  await page.getByLabel('Password', { exact: true }).fill(password);
  const submitted = page.waitForResponse(response => response.request().isNavigationRequest()
    && new URL(response.url()).pathname === panel);
  await page.getByRole('button', { name: 'Sign in' }).click();
  expect((await submitted).status()).toBe(expected);
  await expect(page).toHaveURL(origin + panel);
  if (expected === 200) {
    await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
    const script = await page.locator('script[type="module"][src*="/app.js"]').getAttribute('src');
    const bundle = await page.request.get(script);
    expect(createHash('sha256').update(await bundle.body()).digest('hex')).toBe(digest);
    if (mode === 'posts') await checkPosts(page);
    if (mode === 'host-posts') {
      if (email === 'manager') {
        await checkPosts(page);
      } else {
        await expect(page.locator('a[href="' + panel + '/posts"]')).toHaveCount(0);
        expect((await page.request.get(panel + '/posts')).status()).toBe(403);
        const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
        const denied = await page.request.post(panel + '/posts/1/actions/publish', {
          headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token },
          data: { revision: '1', confirmed: true },
        });
        expect(denied.status()).toBe(403);
      }
    }
    if (mode === 'analytics') {
      const link = page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Analytics' });
      const metrics = await page.request.get(panel + '/analytics/metrics');
      if (email === 'manager') {
        await link.click();
        await expect(page).toHaveURL(origin + panel + '/analytics');
        await expect(page.getByRole('heading', { name: 'Analytics' })).toBeVisible();
        const counts = page.getByRole('list', { name: 'Daily visits' }).getByRole('listitem');
        await expect(counts).toHaveText(['42', '56', '39']);
        expect(metrics.status()).toBe(200);
        expect(await metrics.json()).toEqual([42, 56, 39]);
      } else {
        await expect(link).toHaveCount(0);
        expect((await page.request.get(panel + '/analytics')).status()).toBe(403);
        expect(metrics.status()).toBe(403);
      }
    }
    if (mode === 'removed') {
      await expect(page.locator('a[href="' + panel + '/posts"]')).toHaveCount(0);
      expect((await page.request.get(panel + '/posts')).status()).toBe(404);
    }
    if (!independent) await checkOffice(page, panel, email === 'manager');
    if (mode === 'host' && email === 'staff') {
      const [docker, ...args] = JSON.parse(process.env.FLINT_TEST_PSQL);
      const grant = value => execFileSync(docker, args, { input: `UPDATE users SET is_staff = ${value} WHERE id = 2;` });
      grant(false);
      try {
        expect((await page.request.get(panel)).status()).toBe(403);
      } finally {
        grant(true);
      }
      expect((await page.request.get(panel)).status()).toBe(200);
    }
    if (access) expect((await page.request.get(panel + '/access')).status()).toBe(access);
  }
  const cookies = await page.context().cookies();
  const panelPaths = cookies.filter(cookie => cookie.name === 'flint_admin_session').map(cookie => cookie.path);
  expect(panelPaths).toEqual(independent ? [panel] : []);
  if (!independent) {
    expect((await page.goto('/')).status()).toBe(200);
    await expect(page.getByRole('heading', { name: "Let's get started" })).toBeVisible();
    const api = await page.request.get('/api/version');
    expect(await api.json()).toEqual({ laravel: '0.4.0' });
  }
  await page.close();
}

try {
  if (independent) {
    await visit('owner', 200);
  } else {
    await visit('manager', 200, mode === 'access' ? 200 : undefined);
    await visit('staff', 200, mode === 'access' ? 403 : undefined);
    await visit('reader', 403);
  }
} finally {
  await browser.close();
}
