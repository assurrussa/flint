import { expect, test } from '@playwright/test';

import { signIn } from './support.js';

const host = process.env.FLINT_TEST_CATALOG_HOST;
const base = '/' + host;

async function openProductEditor(page) {
  await signIn(page);
  const editor = await page.goto(base + '/products/1/edit');
  expect(editor.status()).toBe(200);
  if (process.env.FLINT_TEST_CATALOG_UPGRADE_FROM) {
    await expect(page.locator('html')).toHaveAttribute('data-catalog-host', 'existing');
  }
}

if (host && process.env.FLINT_TEST_CATALOG_HINTS === 'false') {
  test('catalog without hints keeps the original controls and drops the guide route', async ({ page }) => {
    await openProductEditor(page);
    const code = page.locator('[data-catalog-code]');
    await expect(code).toHaveValue('SHOP-001');
    await code.fill('shop-2');
    await expect(code).toHaveValue('SHOP-2');
    await expect(page.locator('[data-catalog-hint]')).toHaveCount(0);
    expect((await page.goto(base + '/catalog-guide')).status()).toBe(404);
  });
} else if (host) {
  test('catalog package shares controls across CRUD, models and sections', async ({ page }) => {
    test.setTimeout(60_000);
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    const sku = host === 'shop' ? 'SHOP-001' : 'WH-001';
    const code = page.locator('[data-catalog-code]');
    const tags = page.locator('[data-catalog-tags]');
    const save = page.locator('[data-flint-save]');
    await openProductEditor(page);
    await expect(code).toHaveValue(sku);
    const hint = page.locator('[data-catalog-hint]');
    await expect(hint).toHaveText('Enter a code in uppercase.');
    // The previous hosts have no Locale module or guide route.
    if (!process.env.FLINT_TEST_CATALOG_UPGRADE_FROM) {
      await page.locator('.flint-locale summary').click();
      await page.getByRole('button', { name: 'Русский', exact: true }).click();
      await expect(hint).toHaveText('Коды сохраняются в верхнем регистре.');
      await page.locator('.flint-locale summary').click();
      await page.getByRole('button', { name: 'English', exact: true }).click();
      await expect(hint).toHaveText('Enter a code in uppercase.');
      expect((await page.goto(base + '/catalog-guide')).status()).toBe(200);
      await expect(page.getByRole('heading', { name: 'Product code guide' })).toBeVisible();
      await page.goto(base + '/products/1/edit');
      await expect(code).toHaveValue(sku);
    }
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
    const { props } = JSON.parse(await page.locator('script[data-page]').first().textContent());
    expect(props.record.values.tags).toEqual([]);
    await expect(tags).toHaveAttribute('data-catalog-tags', 'list');
    await page.goto(base + '/suppliers/1/edit');
    await expect(code).toHaveValue('SUP-001');
    await code.fill('sup-2');
    await expect(code).toHaveValue('SUP-2');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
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
    const other = await page.context().newPage();
    try {
      await other.goto(base + '/catalog-desk');
      await other.locator('[data-catalog-code]').fill('fresh-8');
      await other.getByRole('button', { name: 'Save details' }).click();
      await expect(other.getByRole('table', { name: 'Catalog' })).toContainText('FRESH-8');
    } finally {
      await other.close();
    }
    await code.fill('mine-7');
    const conflict = page.waitForResponse(response => response.url().endsWith('/sections/general'));
    await page.getByRole('button', { name: 'Save details' }).click();
    expect((await conflict).status()).toBe(409);
    const comparison = page.getByRole('alert').filter({ hasText: 'Section changed' });
    await expect(comparison.getByRole('cell')).toHaveText(['FRESH-8', 'MINE-7']);
    const screenshotDir = process.env.FLINT_TEST_CATALOG_SCREENSHOTS;
    const client = process.env.FLINT_TEST_CUSTOM_CLIENT;
    const viewport = page.viewportSize();
    await page.setViewportSize({ width: 390, height: 844 });
    if (screenshotDir && host === 'shop') {
      await page.screenshot({ path: `${screenshotDir}/catalog-conflict-${client}.png`, animations: 'disabled', fullPage: true });
    }
    const revised = 'SKU-' + '9'.repeat(64);
    await code.fill(revised);
    await expect(comparison.getByRole('cell')).toHaveText(['FRESH-8', revised]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
    await comparison.getByRole('button', { name: 'Use current values' }).click();
    await expect(comparison).toHaveCount(0);
    await page.setViewportSize(viewport);
    await expect(table).toContainText('FRESH-8');
    await expect(code).toHaveValue('FRESH-8');
    await expect(price).toHaveValue('175');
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

  test('catalog package enforces each host policy on direct visits and section saves', async ({ page }) => {
    await signIn(page, 'editor@example.test');
    const denied = host === 'shop';
    if (denied) {
      await page.goto(base);
      await expect(page.locator('[data-header-link="catalog.open"]')).toHaveCount(0);
      const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
      expect(token).toBeTruthy();
      // Check authorization before any snapshot error could disclose the row.
      const write = await page.request.patch(base + '/products/1/sections/general', {
        headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token },
        data: { snapshot: 'unavailable', values: { sku: 'DENIED' } },
      });
      expect(write.status()).toBe(403);
      expect(await write.text()).not.toContain('sectionState');
    }
    for (const path of ['/catalog-desk', '/products/1/edit']) {
      const response = await page.goto(base + path);
      expect(response.status()).toBe(denied ? 403 : 200);
      if (denied) {
        expect(await response.text()).not.toContain('Shop product');
        await expect(page.locator('[data-catalog-code]')).toHaveCount(0);
      } else {
        await expect(page.locator('[data-catalog-code]')).toBeVisible();
      }
    }
  });
}
