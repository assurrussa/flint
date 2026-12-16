import { expect, test } from '@playwright/test';
import { signIn } from './support.js';

test('customizes and restores the product table on mobile and desktop', async ({ page, browser, baseURL }, info) => {
  await signIn(page);
  await page.goto('/admin/demo-products');
  const button = name => page.getByRole('button', { name, exact: true });
  const drawer = page.getByRole('dialog', { name: 'Customize view' });
  const views = page.getByRole('combobox', { name: 'Saved views' });
  const table = page.locator('.datagrid-table');
  const headers = table.getByRole('columnheader');
  const saved = async action => {
    const response = page.waitForResponse(result => result.url().endsWith('/settings/workspace')
      && result.request().method() === 'POST' && result.request().postDataJSON().key === 'grid:demo-products');
    await action();
    expect((await response).status()).toBe(200);
  };
  await button('Customize view').click();
  await expect(drawer).toBeVisible();
  await saved(() => drawer.getByRole('checkbox', { name: 'SKU' }).uncheck());
  await saved(() => drawer.getByRole('combobox', { name: 'Density' }).selectOption('spacious'));
  await saved(() => drawer.getByRole('combobox', { name: 'Pin column · Product' }).selectOption('left'));
  await saved(() => drawer.getByRole('checkbox', { name: 'Sticky header' }).check());
  await page.screenshot({ path: info.outputPath('grid-settings.png') });
  await button('Done').click();
  await expect(views).toBeEnabled();
  await page.reload();
  await expect(headers.first()).toHaveText('Product');
  await expect(headers.first()).toHaveAttribute('data-grid-pin', 'left');
  await expect(table.getByRole('columnheader', { name: 'SKU' })).toHaveCount(0);
  await expect(page.locator('.datagrid-scroll')).toHaveAttribute('data-density', 'spacious');
  await expect(page.locator('.datagrid-scroll')).toHaveAttribute('data-sticky-header', 'true');
  // A second account sees its own defaults on the same resource.
  const other = await browser.newPage({ baseURL });
  try {
    await signIn(other, 'editor@example.test');
    await other.goto('/admin/demo-products');
    await expect(other.getByRole('columnheader', { name: 'SKU', exact: true })).toBeVisible();
    await expect(other.getByRole('columnheader').first()).toHaveText('ID');
  } finally {
    await other.close();
  }
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ colorScheme: 'dark' });
  await button('Customize view').click();
  await expect(drawer).toBeVisible();
  expect(await drawer.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
  await page.screenshot({ path: info.outputPath('grid-settings-mobile.png') });
  await saved(() => button('Reset layout').click());
  await button('Done').click();
  await expect(headers.first()).toHaveText('ID');
  await expect(table.getByRole('columnheader', { name: 'SKU' })).toBeVisible();
  await expect(views).toBeEnabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

test('the component gallery uses live controls without creating records', async ({ page }, info) => {
  await signIn(page);
  await page.goto('/admin');
  await page.getByRole('link', { name: 'Component gallery', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/ui-gallery$/);
  const table = page.getByRole('table', { name: 'Data table' });
  const product = page.getByRole('textbox', { name: 'Product', exact: true });
  const source = page.locator('#gallery-html');
  await expect(page.locator('#gallery-body')).toHaveText('Desk lamp');
  await expect(source).toHaveValue('<p><strong>Desk lamp</strong></p>');
  await expect(page.locator('#gallery-sku')).toHaveAccessibleDescription('This field is required.');
  await expect(page.getByRole('button', { name: 'Disabled', exact: true })).toBeDisabled();
  await page.screenshot({ path: info.outputPath('gallery.png'), fullPage: true });
  await table.getByRole('button', { name: 'In stock' }).click();
  await expect(table.getByRole('row').nth(1)).toContainText('Desk mat');
  await page.getByRole('button', { name: 'Show notification' }).click();
  await expect(page.locator('.flint-notification[data-type="success"]')).toContainText('This is a sample notification.');
  await page.locator('.flint-notification[data-type="success"]').getByRole('button', { name: 'Close notification', exact: true }).click();
  await product.fill('Changed');
  await source.fill('<p>Changed</p>');
  const reset = page.getByRole('button', { name: 'Reset example' });
  const dialog = page.getByRole('dialog', { name: 'Reset the example?' });
  await reset.click();
  await dialog.getByRole('button', { name: 'Cancel', exact: true }).click();
  await expect(product).toHaveValue('Changed');
  await reset.click();
  await dialog.getByRole('button', { name: 'Reset', exact: true }).click();
  await expect(product).toHaveValue('Desk lamp');
  await expect(source).toHaveValue('<p><strong>Desk lamp</strong></p>');
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.screenshot({ path: info.outputPath('gallery-dark.png'), fullPage: true });
});

test('gallery keeps personal column widths only on explicit save', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/ui-gallery');
  const handle = page.getByRole('separator', { name: 'Resize Product', exact: true });
  const original = await handle.getAttribute('aria-valuenow');
  await handle.press('ArrowRight');
  await expect(handle).toHaveAttribute('aria-valuenow', /^[0-9]+$/);
  expect(await handle.getAttribute('aria-valuenow')).not.toBe(original);
  const width = await handle.getAttribute('aria-valuenow');
  const saved = page.waitForResponse(result => result.url().endsWith('/settings/workspace')
    && result.request().method() === 'POST' && result.request().postDataJSON().key === 'grid:sample-stock');
  await page.getByRole('button', { name: 'Save table layout' }).click();
  expect((await saved).status()).toBe(200);
  await handle.press('ArrowRight');
  await page.reload();
  await expect(handle).toHaveAttribute('aria-valuenow', width);
});

test('gallery sections preserve sibling drafts and resolve a version conflict', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/ui-gallery');
  const contact = page.getByRole('form', { name: 'Contact details' });
  const delivery = page.getByRole('form', { name: 'Delivery instructions' });
  await contact.getByLabel('Draft').fill('Dispatch');
  await delivery.getByLabel('Draft').fill('Rear door');
  await contact.getByRole('button', { name: 'Simulate conflict' }).click();
  await contact.getByRole('button', { name: 'Keep my draft' }).click();
  await contact.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(contact.getByRole('status')).toContainText('Dispatch');
  await expect(delivery.getByLabel('Draft')).toHaveValue('Rear door');
  await delivery.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(delivery.getByRole('status')).toContainText('Rear door');
});

test('gallery previews a command before updating the sample row', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/ui-gallery');
  const quantity = page.getByLabel('New quantity', { exact: false });
  const preview = page.getByRole('button', { name: 'Preview change' });
  await quantity.fill('101');
  await preview.click();
  await expect(page.getByText('Enter a quantity from 1 to 100.')).toBeVisible();
  await quantity.fill('37');
  await preview.click();
  const modal = page.getByRole('dialog', { name: 'Confirm stock adjustment' });
  await expect(modal).toContainText('LT-002 · 24 → 37');
  await modal.getByRole('button', { name: 'Cancel', exact: true }).click();
  const row = page.getByRole('row').filter({ hasText: 'LT-002' });
  await expect(row).toContainText('24');
  await preview.click();
  await modal.getByRole('button', { name: 'Apply change' }).click();
  await expect(row).toContainText('37');
});

test('gallery shows table feedback and a keyboard accessible drawer on desktop and mobile', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/ui-gallery');
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 844 });
    await page.emulateMedia({ colorScheme: width === 390 ? 'dark' : 'light' });
    const state = page.getByLabel('Table state');
    await state.selectOption('empty');
    await expect(page.getByText('No records found.', { exact: true })).toBeVisible();
    await state.selectOption('loading');
    await expect(page.locator('[role=status][aria-busy=true]')).toBeVisible();
    await state.selectOption('error');
    await expect(page.getByRole('alert')).toContainText('Could not load the sample table.');
    await page.getByRole('button', { name: 'Retry', exact: true }).click();
    await expect(page.getByRole('table', { name: 'Data table' })).toBeVisible();
    const trigger = page.getByRole('button', { name: 'View details' });
    await trigger.click();
    await expect(page.getByRole('dialog', { name: 'Product details' })).toContainText('LT-002');
    await page.keyboard.press('Escape');
    await expect(trigger).toBeFocused();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  }
});

test('gallery protects both drafts on Inertia visits and Back until the last section is saved', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin');
  await page.getByRole('link', { name: 'Component gallery', exact: true }).click();
  const contact = page.getByRole('form', { name: 'Contact details' });
  const delivery = page.getByRole('form', { name: 'Delivery instructions' });
  const discard = page.getByRole('dialog', { name: 'Discard unsaved changes?' });
  await contact.getByLabel('Draft').fill('Dispatch');
  await delivery.getByLabel('Draft').fill('Rear door');
  await page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Home', exact: true }).click();
  await discard.getByRole('button', { name: 'Cancel' }).click();
  await expect(contact.getByLabel('Draft')).toHaveValue('Dispatch');
  await contact.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(contact.getByRole('status')).toContainText('Dispatch');
  await page.evaluate(() => history.back());
  await discard.getByRole('button', { name: 'Cancel' }).click();
  await expect(delivery.getByLabel('Draft')).toHaveValue('Rear door');
  await delivery.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(delivery.getByRole('status')).toContainText('Rear door');
  await page.evaluate(() => history.back());
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
});

test('gallery retries a failed preview, reports conflicts and locks an uncertain apply', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/ui-gallery');
  const quantity = page.getByLabel('New quantity');
  const preview = page.getByRole('button', { name: 'Preview change' });
  const apply = page.getByRole('button', { name: 'Apply change' });
  await quantity.fill('35');
  await page.route('**/ui-gallery/stock/preview', route => route.fulfill({ status: 503 }), { times: 1 });
  await preview.click();
  await expect(page.getByText('Could not update the preview.', { exact: true })).toBeVisible();
  await expect(preview).toBeEnabled();
  await preview.click();
  let attempts = 0;
  await page.route('**/ui-gallery/stock/apply', route => route.fulfill({ status: ++attempts === 1 ? 409 : 503 }));
  await apply.click();
  await expect(page.getByText('The data changed. Preview the change again.')).toBeVisible();
  await preview.click();
  await apply.click();
  await expect(page.getByText('The result could not be confirmed. Check the record before retrying.')).toBeVisible();
  await expect(quantity).toBeDisabled();
  await expect(preview).toBeDisabled();
  expect(attempts).toBe(2);
});
