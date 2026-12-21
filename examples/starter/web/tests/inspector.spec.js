import { copyFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { grantOrderReports, signIn, signInDirectory } from './support.js';

const orders = '/panel/demo-orders';
const diagnostic = page => page.getByRole('region', { name: /^SQL Inspector/ });
const button = (scope, name) => scope.getByRole('button', { name, exact: true });
const overview = page => page.locator('.flint-list-title').getByRole('region', { name: 'SQL Inspector overview' });
const details = page => page.locator('.flint-list .flint-list-footer + [data-position="footer"]');

async function capture(page, info, width, scheme, open) {
  const sample = open && (info.project.name === 'react' ? width === 1280 && scheme === 'light' : width === 375 && scheme === 'dark');
  const name = sample ? 'inspector' : `inspector-${width}-${scheme}-${open ? 'open' : 'closed'}`;
  await page.mouse.move(1, 1);
  await page.evaluate(() => document.fonts.ready);
  await details(page).evaluate(el => el.scrollIntoView({ block: 'end' }));
  const path = info.outputPath(name + '.png');
  await page.screenshot({ path, animations: 'disabled' });
  if (sample) {
    await info.attach(name, { path, contentType: 'image/png' });
    if (process.env.FLINT_TEST_INSPECTOR_SCREENSHOTS === '1') {
      await copyFile(path, new URL('../../../../docs/inspector-' + info.project.name + '.png', import.meta.url));
    }
  }
}

test('a site session and site credentials cannot open the independent panel or inspect SQL', async ({ page }) => {
  const email = 'admin@example.test';
  await signIn(page, email);
  for (const path of ['/panel', orders]) {
    const response = await page.request.get(path, { maxRedirects: 0 });
    expect(response.status()).toBe(302);
    expect(response.headers().location).toMatch(/^\/panel\/login(?:\?|$)/);
    expect(await response.text()).not.toMatch(/Northwind Works|flintInspector|SELECT COUNT/);
  }

  await page.goto('/panel/login?lang=en');
  await page.getByLabel('Email', { exact: true }).fill(email);
  await page.getByLabel('Password', { exact: true }).fill('local-flint-demo');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('alert')).toContainText('Email or password is incorrect.');

  const refresh = await page.request.get(orders, { headers: { 'X-Inertia': 'true', 'X-Flint-Refresh': '1' } });
  expect(refresh.status()).toBe(409);
  expect(refresh.headers()['x-inertia-location']).toMatch(/^\/panel\/login(?:\?|$)/);
  expect(await refresh.text()).not.toMatch(/Northwind Works|flintInspector|SELECT COUNT/);
});

test('inspect page and SQL separately, expand queries by keyboard in both themes', async ({ page }, info) => {
  await signInDirectory(page);
  for (const colorScheme of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme });
    for (const width of [1280, 375]) {
      await page.setViewportSize({ width, height: width === 375 ? 1160 : 800 });
      await page.goto(orders);
      const header = overview(page);
      const footer = details(page);
      await expect(diagnostic(page)).toHaveCount(2);
      await expect(header).toHaveAttribute('data-position', 'header');
      await expect(header).toContainText('Page preparation');
      await expect(header).toContainText('Go + SQLite');
      await expect(header).toContainText(/[\d.]+ ms/);
      await expect(footer).toHaveAccessibleName('SQL Inspector details');
      await expect(footer).toContainText('SQLite');
      await expect(footer).toContainText(/SQL\s*[\d.]+ ms/);
      await expect(footer).toContainText('Queries 3');
      await expect(footer).toContainText('With COUNT');
      const initial = JSON.parse(await page.locator('script[data-page]').first().textContent());
      const queries = initial.flash.flintInspector.tables[0].sql.queries;
      const toggle = footer.getByRole('button');
      await expect(toggle).toHaveCount(1);
      await expect(toggle).toHaveAccessibleName('Show queries');
      await expect(toggle).toHaveAttribute('aria-expanded', 'false');
      await expect(footer.locator('code')).toHaveCount(0);
      await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
      await capture(page, info, width, colorScheme, false);

      const reloads = [];
      const watch = request => {
        const path = new URL(request.url()).pathname;
        if (path.startsWith(orders) || path.includes('/inspector')) reloads.push(path);
      };
      page.on('request', watch);
      await toggle.press('Enter');
      await expect(toggle).toHaveAccessibleName('Hide queries');
      await expect(toggle).toHaveAttribute('aria-expanded', 'true');
      const visible = footer.locator('code:visible');
      await expect(visible).toHaveText(queries.map(query => query.pattern));
      await expect(visible.first()).toContainText('SELECT COUNT');
      expect((await visible.allTextContents()).join(' ')).not.toMatch(/demo_|price|northwind|password|secret|\d/i);
      expect(await page.evaluate(() => JSON.stringify(history.state))).not.toContain('flintInspector');
      await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
      await capture(page, info, width, colorScheme, true);
      await expect(toggle).toBeFocused();
      await page.keyboard.press('Space');
      await expect(toggle).toHaveAccessibleName('Show queries');
      await expect(toggle).toHaveAttribute('aria-expanded', 'false');
      await expect(footer.locator('code')).toHaveCount(0);
      page.off('request', watch);
      expect(reloads).toEqual([]);
      if (colorScheme === 'light' && width === 1280) {
        await toggle.click();
        await expect(visible).toHaveCount(queries.length);
        await Promise.all([
          page.waitForResponse(response => new URL(response.url()).pathname === orders && response.ok()),
          button(page, 'Refresh').click(),
        ]);
        await expect(toggle).toHaveAttribute('aria-expanded', 'false');
        await expect(footer.locator('code')).toHaveCount(0);
      }
    }
  }
  await page.evaluate(() => {
    window.addEventListener('pagehide', () => {
      const regions = Array.from(document.querySelectorAll('[data-flint-diagnostic][data-position]'),
        el => [el.dataset.position, el.hidden, getComputedStyle(el).display]);
      sessionStorage.setItem('inspector-pagehide', JSON.stringify(regions));
    }, { once: true });
  });
  await page.goto('/panel/demo-products');
  expect(await page.evaluate(() => JSON.parse(sessionStorage.getItem('inspector-pagehide')))).toEqual([
    ['header', true, 'none'],
    ['footer', true, 'none'],
  ]);
  await expect(diagnostic(page)).toHaveCount(1);
  await expect(details(page)).toBeVisible();
  await expect(diagnostic(page)).toContainText('SQLite');
  await expect(details(page).locator('button, code')).toHaveCount(0);
  await page.goto('/panel/demo-sellers');
  await expect(diagnostic(page)).toHaveCount(1);
  await expect(overview(page)).toContainText('Page preparation');
  await expect(overview(page)).toContainText('Go');
  await expect(overview(page)).toContainText(/[\d.]+ ms/);
  await expect(diagnostic(page)).not.toContainText('SQLite');
});

test('a second user receives metrics only and loses them on history traversal after revocation', async ({ browser, page }) => {
  await signInDirectory(page);
  await grantOrderReports(page, ['View inspector.view']);
  const reader = await browser.newPage({ baseURL: new URL(page.url()).origin });
  try {
    await signInDirectory(reader, 'directory-member@example.test');
    await reader.goto(orders);
    await expect(diagnostic(reader)).toHaveCount(2);
    const footer = details(reader);
    await expect(footer).toContainText('SQLite');
    await expect(footer.locator('button, code')).toHaveCount(0);
    const initial = JSON.parse(await reader.locator('script[data-page]').first().textContent());
    expect(initial.flash.flintInspector.tables[0].sql).not.toHaveProperty('queries');
    await reader.goto('/panel');
    await page.getByRole('tab', { name: 'Roles', exact: true }).click();
    const role = page.getByRole('region', { name: 'Roles', exact: true }).getByRole('listitem')
      .filter({ hasText: 'Order reports' });
    await button(role, 'Edit').click();
    await page.getByRole('checkbox', { name: 'View inspector.view', exact: true }).uncheck();
    await button(page, 'Save').click();
    await expect(button(role, 'Edit')).toBeEnabled();
    const direct = await reader.request.get(orders, { maxRedirects: 0 });
    expect(direct.status()).toBe(200);
    const document = await direct.text();
    expect(document).toContain('Northwind Works');
    expect(document).not.toContain('flintInspector');
    const partial = await reader.request.get(orders, { headers: {
      'X-Inertia': 'true', 'X-Inertia-Version': initial.version, 'X-Inertia-Partial-Component': initial.component,
      'X-Inertia-Partial-Data': 'records',
    } });
    expect(partial.status()).toBe(200);
    expect(await partial.text()).not.toContain('flintInspector');
    await reader.goBack();
    await expect(reader).toHaveURL(/\/panel\/demo-orders$/);
    await expect(reader.getByRole('heading', { name: 'Demo orders' })).toBeVisible();
    await expect(diagnostic(reader)).toHaveCount(0);
    expect(await reader.content()).not.toContain('flintInspector');
  } finally {
    await reader.close();
  }
});
