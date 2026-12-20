import { copyFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { grantOrderReports, signInDirectory } from './support.js';

const orders = '/panel/demo-orders';
const diagnostic = page => page.getByRole('region', { name: /^SQL Inspector/ });
const button = (scope, name) => scope.getByRole('button', { name, exact: true });

test('inspect page and SQL separately, expand queries by keyboard in both themes', async ({ page }, info) => {
  await signInDirectory(page);
  for (const colorScheme of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme });
    for (const width of [1280, 375]) {
      await page.setViewportSize({ width, height: 880 });
      await page.goto(orders);
      const header = diagnostic(page).first();
      const footer = diagnostic(page).last();
      await expect(diagnostic(page)).toHaveCount(2);
      await expect(header).toContainText('Page preparation');
      await expect(header).not.toContainText('SQLite');
      await expect(footer).toContainText('SQLite');
      await expect(footer).toContainText('With COUNT');
      const summaries = footer.locator('summary');
      await summaries.first().focus();
      await page.keyboard.press('Enter');
      await page.keyboard.press('Tab');
      await expect(summaries.nth(1)).toBeFocused();
      await page.keyboard.press('Space');
      await expect(footer.locator('details[open]')).toHaveCount(2);
      await expect(footer.locator('code').first()).toContainText('SELECT COUNT');
      expect(await footer.locator('code').allTextContents()).not.toEqual([]);
      expect((await footer.locator('code').allTextContents()).join(' ')).not.toMatch(/demo_|price|northwind|password|secret|\d/i);
      expect(await page.evaluate(() => JSON.stringify(history.state))).not.toContain('flintInspector');
      await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
      const capture = info.project.name === 'react' ? width === 1280 && colorScheme === 'light' : width === 375 && colorScheme === 'dark';
      if (capture) {
        await page.mouse.move(1, 1);
        await page.evaluate(() => document.fonts.ready);
        await footer.evaluate(el => el.scrollIntoView({ block: 'end' }));
        const path = info.outputPath('inspector.png');
        await page.screenshot({ path, animations: 'disabled' });
        await info.attach('inspector', { path, contentType: 'image/png' });
        if (process.env.FLINT_TEST_INSPECTOR_SCREENSHOTS === '1') {
          await copyFile(path, new URL('../../../../docs/inspector-' + info.project.name + '.png', import.meta.url));
        }
      }
    }
  }
  await page.goto('/panel/demo-products');
  await expect(diagnostic(page)).toHaveCount(1);
  await expect(diagnostic(page)).toHaveAttribute('data-position', 'footer');
  await expect(diagnostic(page)).toContainText('SQLite');
  await expect(diagnostic(page).locator('summary')).toHaveCount(0);
  await page.goto('/panel/demo-sellers');
  await expect(diagnostic(page)).toHaveCount(1);
  await expect(diagnostic(page)).toHaveAttribute('data-position', 'header');
  await expect(diagnostic(page)).toContainText('Page preparation');
  await expect(diagnostic(page)).not.toContainText('SQLite');
});

test('a second user receives metrics only and loses them on history traversal after revocation', async ({ browser, page }) => {
  await signInDirectory(page);
  await grantOrderReports(page, ['View inspector.view']);
  const reader = await browser.newPage({ baseURL: new URL(page.url()).origin });
  try {
    await signInDirectory(reader, 'directory-member@example.test');
    await reader.goto(orders);
    const footer = diagnostic(reader).last();
    await expect(footer).toContainText('SQLite');
    await expect(footer.locator('summary')).toHaveCount(0);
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
