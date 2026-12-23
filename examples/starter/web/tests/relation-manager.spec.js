import { expect, test } from '@playwright/test';
import { signInDirectory } from './support.js';

const products = '/panel/demo-products';
const sellers = '/panel/demo-sellers';
const stores = '/panel/demo-stores';

function row(scope, name) {
  return scope.getByRole('row').filter({ has: scope.page().getByRole('cell', { name, exact: true }) });
}

function button(scope, name) {
  return scope.getByRole('button', { name, exact: true });
}

function tab(scope, name) {
  return scope.getByRole('tab', { name, exact: true });
}

async function capture(page, info, name) {
  const notifications = page.getByRole('button', { name: 'Close notification' });
  while (await notifications.first().isVisible()) await notifications.first().click();
  const path = info.outputPath(name + '.png');
  await page.screenshot({ path });
  await info.attach(name, { path, contentType: 'image/png' });
}

test('creates and edits a seller product without replacing the seller draft', async ({ page }, info) => {
  await signInDirectory(page);
  await page.goto(sellers + '/create');
  const seller = page.getByLabel('Seller', { exact: true });
  await seller.fill('Studio North');
  await expect(page.getByText('Save this record first to manage related records.')).toBeVisible();
  await button(page, 'Save and continue editing').click();
  await expect(page).toHaveURL(/\/panel\/demo-sellers\/\d+\/edit$/);
  const parentURL = page.url();
  await seller.fill('Pending change');
  await tab(page, 'Products (0)').click();
  const panel = page.locator('.flint-relation:visible');
  await button(panel, 'Add record').click();
  const child = page.locator('dialog[data-related]');
  const name = child.getByRole('textbox', { name: 'Product', exact: true });
  await expect(child.getByRole('combobox', { name: 'Seller account' })).toHaveCount(0);
  await button(child, 'Save').click();
  await expect(name).toHaveAttribute('aria-invalid', 'true');
  await name.fill('Signal Lamp');
  await expect(child.locator('.flint-notification[data-type="warning"]')).toBeVisible();
  const actions = child.locator('.flint-editor-actions');
  await expect(actions).toBeInViewport();
  expect(await actions.evaluate(bar => {
    const rect = bar.getBoundingClientRect();
    const stack = bar.closest('dialog').querySelector('.flint-notifications').getBoundingClientRect();
    return rect.bottom <= stack.top || stack.bottom <= rect.top || rect.right <= stack.left || stack.right <= rect.left;
  })).toBe(true);
  await button(child, 'Save').click();
  await expect(child.getByText('A product with this name already exists.')).toBeVisible();
  await expect(name).toHaveValue('Signal Lamp');
  await name.fill('Ceramic cup');
  await button(child, 'Save').click();
  await expect(child).toHaveCount(0);
  await expect(tab(page, 'Products (1)')).toBeVisible();
  await expect(row(panel, 'Ceramic cup')).toBeVisible();
  await capture(page, info, 'seller-products');
  await button(row(panel, 'Ceramic cup'), 'Edit').click();
  await expect(name).toHaveValue('Ceramic cup');
  await name.fill('Ceramic mug');
  await capture(page, info, 'nested-product');
  await button(child, 'Save').click();
  await expect(row(panel, 'Ceramic mug')).toBeVisible();
  await expect(page).toHaveURL(parentURL);
  await tab(page, 'General').click();
  await expect(seller).toHaveValue('Pending change');
  await page.getByRole('link', { name: 'Cancel', exact: true }).click();
  await button(page.getByRole('dialog', { name: 'Discard unsaved changes?' }), 'Discard changes').click();
  await expect(page).toHaveURL(new RegExp(sellers + '$'));
  const savedSeller = row(page.locator('main'), 'Studio North');
  await expect(savedSeller).toContainText('Ceramic mug');
  await button(savedSeller, 'View').click();
  const view = page.locator('.flint-record-detail[open]');
  await tab(view, 'Products (1)').click();
  await expect(row(view, 'Ceramic mug')).toBeVisible();
  await expect(button(view, 'Add record')).toHaveCount(0);
  await expect(button(view, 'Edit')).toHaveCount(0);
  await page.keyboard.press('Escape');
  await savedSeller.getByRole('link', { name: 'Edit', exact: true }).click();
  const drawer = page.locator('dialog.flint-editor-dialog[data-surface="drawer"]');
  await drawer.getByLabel('Seller', { exact: true }).fill('Drawer draft');
  await tab(drawer, 'Products (1)').click();
  await button(row(drawer, 'Ceramic mug'), 'Edit').click();
  await expect(name).toHaveValue('Ceramic mug');
  await name.fill('Child draft');
  await page.keyboard.press('Escape');
  const discard = page.getByRole('dialog', { name: 'Discard unsaved changes?' });
  await button(discard, 'Cancel').click();
  await expect(name).toHaveValue('Child draft');
  await page.keyboard.press('Escape');
  await button(discard, 'Discard changes').click();
  await expect(child).toHaveCount(0);
  await expect(row(drawer, 'Ceramic mug')).toBeVisible();
  await expect(drawer).toBeVisible();
  await tab(drawer, 'General').click();
  await expect(drawer.getByLabel('Seller', { exact: true })).toHaveValue('Drawer draft');
});

test('manages stores and keeps the product photo and draft on mobile', async ({ page }, info) => {
  test.setTimeout(60_000);
  await signInDirectory(page);
  await page.goto(stores + '/create');
  const storeName = page.getByRole('textbox', { name: 'Store', exact: true });
  await storeName.fill('South');
  // Enter must keep the normal Save action even when Continue is available.
  await storeName.press('Enter');
  await expect(page).toHaveURL(new RegExp(stores + '$'));
  const list = page.locator('main');
  await row(list, 'South').getByRole('link', { name: 'Edit', exact: true }).click();
  await storeName.fill('South Mall');
  await button(page, 'Save').click();
  await expect(row(list, 'South Mall')).toBeVisible();

  await page.goto(products);
  await row(list, 'Desk Mat').getByRole('link', { name: 'Edit', exact: true }).click();
  await page.setViewportSize({ width: 390, height: 844 });
  const product = page.getByRole('textbox', { name: 'Product', exact: true });
  await product.fill('Desk Mat with stores');
  const photos = process.env.FLINT_DEMO_PRODUCT_UPLOADS !== 'false';
  if (photos) {
    const png = await page.evaluate(() => document.createElement('canvas').toDataURL('image/png').split(',')[1]);
    await page.getByLabel('Product photo', { exact: true }).setInputFiles({
      name: 'desk.png', mimeType: 'image/png', buffer: Buffer.from(png, 'base64'),
    });
  }
  await tab(page, 'Stores (0)').click();
  const panel = page.locator('.flint-relation:visible');
  await button(panel, 'Attach').click();
  const picker = page.locator('dialog.flint-relation-picker');
  await expect(button(picker, 'Cancel')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(button(panel, 'Attach')).toBeFocused();
  await button(panel, 'Attach').click();
  await expect(row(picker, 'South Mall').locator('.flint-checkbox')).toHaveCSS('min-width', '44px');
  await row(picker, 'South Mall').getByRole('checkbox').check();
  await row(picker, 'Riverside').getByRole('checkbox').check();
  await capture(page, info, 'store-picker-mobile');
  await button(picker, 'Attach (2)').click();
  await expect(tab(page, 'Stores (2)')).toBeVisible();
  await expect(row(panel, 'South Mall')).toBeVisible();
  await capture(page, info, 'product-stores-mobile');
  await button(row(panel, 'Riverside'), 'Detach').click();
  await button(page.getByRole('dialog', { name: /Detach record/ }), 'Detach').click();
  await expect(tab(page, 'Stores (1)')).toBeVisible();
  await expect(row(panel, 'Riverside')).toHaveCount(0);
  await expect(row(panel, 'South Mall')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await tab(page, 'Product').click();
  await expect(product).toHaveValue('Desk Mat with stores');
  if (photos) await expect(page.locator('.flint-file-field').filter({ hasText: 'desk.png' })).toBeVisible();
  await button(page, 'Save all changes').click();
  await expect(page).toHaveURL(new RegExp(products + '$'));

  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(stores);
  await expect(row(list, 'Riverside')).toBeVisible();
  const store = row(list, 'South Mall');
  await button(store, 'View').click();
  const view = page.locator('.flint-record-detail[open]');
  await tab(view, 'Products (1)').click();
  await expect(row(view, 'Desk Mat with stores')).toBeVisible();
  await page.keyboard.press('Escape');
  await button(store, 'Move to trash').click();
  await button(page.getByRole('dialog', { name: /Move .*South Mall.* to trash/ }), 'Move to trash').click();
  await expect(store).toHaveCount(0);
  await page.goto(stores + '?filter.deleted=true');
  await button(store, 'Restore').click();
  await expect(store).toHaveCount(0);
  await page.goto(products);
  await expect(row(list, 'Desk Mat with stores')).toContainText('South Mall');
});
