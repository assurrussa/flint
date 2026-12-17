import { expect, test } from '@playwright/test';

import { signIn } from './support.js';

const host = process.env.FLINT_TEST_CATALOG_HOST;
const base = '/' + host;

if (host) {
  test('catalog package shares controls across CRUD, models and sections', async ({ page }) => {
    test.setTimeout(60_000);
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    const sku = host === 'shop' ? 'SHOP-001' : 'WH-001';
    const code = page.locator('[data-catalog-code]');
    const tags = page.locator('[data-catalog-tags]');
    const save = page.getByRole('button', { name: 'Save', exact: true });
    await signIn(page);
    const editor = await page.goto(base + '/products/1/edit');
    expect(editor.status()).toBe(200);
    await expect(code).toHaveValue(sku);
    expect(errors).toEqual([]);
    await expect(tags).toHaveValues(['red']);
    const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
    const invalid = await page.request.patch(base + '/products/1', {
      headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token },
      data: { revision: '1', values: { tags: ['unknown'] } },
    });
    expect(invalid.status()).toBe(422);
    expect((await invalid.json()).errors.tags).toBeTruthy();
    await tags.selectOption(['red', 'green']);
    await save.click();
    await expect(page).toHaveURL(base + '/products');
    await page.goto(base + '/products/1/edit');
    await expect(tags).toHaveValues(['red', 'green']);
    await tags.selectOption([]);
    await save.click();
    await expect(page).toHaveURL(base + '/products');
    await page.goto(base + '/products/1/edit');
    await expect(tags).toHaveValues([]);
    await page.goto(base + '/suppliers/1/edit');
    await expect(code).toHaveValue('SUP-001');
    await code.fill('sup-2');
    await expect(code).toHaveValue('SUP-2');
    await save.click();
    await expect(page).toHaveURL(base + '/suppliers');
    await page.goto(base + '/suppliers/1/edit');
    await expect(code).toHaveValue('SUP-2');

    const deskLoaded = () => page.evaluate(() =>
      performance.getEntriesByType('resource').some(entry => /\/Desk-[^/]+\.js$/.test(entry.name)));
    expect(await deskLoaded()).toBe(false);
    await page.locator('[data-header-link="catalog.open"]:visible').click();
    await expect(page).toHaveURL(base + '/catalog-desk');
    const table = page.getByRole('table', { name: 'Catalog' });
    await expect(table.getByRole('row')).toHaveCount(2);
    await expect(table).toContainText(sku);
    expect(await deskLoaded()).toBe(true);
    await expect(code).toHaveValue(sku);
    const price = page.getByLabel('Price', { exact: true });
    await price.fill('175');
    await code.fill('set-9');
    await page.getByRole('button', { name: 'Save details' }).click();
    await expect(table).toContainText('SET-9');
    await expect(price).toHaveValue('175');
    const savePrice = page.getByRole('button', { name: 'Save price' });
    const saved = page.waitForResponse(response => response.url().endsWith('/sections/pricing'));
    await savePrice.click();
    expect((await saved).status()).toBe(200);
    await expect(savePrice).toBeDisabled();
    await page.reload();
    await expect(price).toHaveValue('175');
    await expect(code).toHaveValue('SET-9');
    const screenshotDir = process.env.FLINT_TEST_CATALOG_SCREENSHOTS;
    const client = process.env.FLINT_TEST_CUSTOM_CLIENT;
    if (screenshotDir && host === 'shop') {
      await page.screenshot({ path: `${screenshotDir}/catalog-${client}.png`, animations: 'disabled', fullPage: true });
    }
    await page.setViewportSize({ width: 390, height: 844 });
    await expect(code).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
    if (screenshotDir && host === 'shop') {
      await page.screenshot({ path: `${screenshotDir}/catalog-${client}-mobile.png`, animations: 'disabled', fullPage: true });
    }
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(base + '/products');
    const row = page.getByRole('row').filter({ hasText: 'SET-9' });
    await row.getByRole('button', { name: 'Row actions' }).click();
    await page.locator('.flint-list-popover:popover-open').getByRole('button', { name: 'Publish', exact: true }).click();
    const dialog = page.locator(':modal').filter({ hasText: 'Publish this product?' });
    await expect(dialog).toBeVisible();
    await Promise.all([
      page.waitForResponse(response => response.url().endsWith('/actions/publish') && response.ok()),
      dialog.getByRole('button', { name: 'Publish', exact: true }).click(),
    ]);
    expect((await page.request.get(base + '/products/2/edit')).status()).toBe(404);
    expect(errors).toEqual([]);
  });

  test('catalog package enforces each host policy', async ({ page }) => {
    await signIn(page, 'editor@example.test');
    for (const path of ['/catalog-desk', '/products/1/edit']) {
      expect((await page.request.get(base + path)).status()).toBe(host === 'shop' ? 403 : 200);
    }
  });
}
