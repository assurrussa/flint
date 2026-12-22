import { fileURLToPath } from 'node:url';
import { expect, test } from '@playwright/test';
import { signIn } from './support.js';

async function captureGallery(page, info, mobile = false) {
  const client = mobile ? 'vue' : 'react';
  const name = mobile ? 'gallery-dark' : 'gallery';
  const docs = process.env.FLINT_TEST_GALLERY_SCREENSHOTS === '1' && info.project.name === client;
  const path = docs
    ? fileURLToPath(new URL(`../../../../docs/starter-${name}-${client}.png`, import.meta.url))
    : info.outputPath(name + '.png');
  await page.evaluate(() => document.fonts.ready);
  await page.mouse.move(0, 0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.screenshot({ path, fullPage: true, animations: 'disabled', caret: 'hide' });
}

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
  for (const control of [
    drawer.getByRole('button', { name: 'Close', exact: true }),
    drawer.getByRole('combobox', { name: 'Density' }),
    drawer.locator('.datagrid-position button:enabled').first(),
  ]) {
    const box = await control.boundingBox();
    expect(Math.min(box.width, box.height)).toBeGreaterThanOrEqual(44);
  }
  await page.screenshot({ path: info.outputPath('grid-settings-mobile.png') });
  await saved(() => button('Reset layout').click());
  await button('Done').click();
  await expect(headers.first()).toHaveText('ID');
  await expect(table.getByRole('columnheader', { name: 'SKU' })).toBeVisible();
  await expect(views).toBeEnabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

test('Tab reaches a scrollable product table only while it overflows', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signIn(page);
  await page.goto('/admin/demo-products');
  const area = page.locator('.flint-list .datagrid-scroll');
  await expect(area).toHaveAttribute('tabindex', '0');
  const first = area.locator('button:enabled, a[href], input:enabled, [tabindex="0"]').filter({ visible: true }).first();
  await first.focus();
  await page.keyboard.press('Shift+Tab');
  await expect(area).toBeFocused();
  await expect(area).toHaveCSS('outline-style', 'solid');
  await page.keyboard.press('ArrowRight');
  await expect.poll(() => area.evaluate(el => el.scrollLeft)).toBeGreaterThan(0);
  await page.keyboard.press('Tab');
  await expect(first).toBeFocused();
  await page.setViewportSize({ width: 2560, height: 1400 });
  await expect(area).not.toHaveAttribute('tabindex');
  await page.setViewportSize({ width: 320, height: 650 });
  await expect(area).toHaveAttribute('tabindex', '0');
});

test('gallery preserves Unicode paste and ignores stale server choices', async ({ page, context }) => {
  await signIn(page);
  await page.goto('/admin/ui-gallery');
  const text = page.locator('#gallery-field-summary');
  const limit = page.locator('#gallery-field-summary-limit');
  const counter = page.getByRole('checkbox', { name: 'Show counter' });
  await expect(limit).toContainText('300 left');
  await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: new URL(page.url()).origin });
  const paste = async value => {
    await page.evaluate(value => navigator.clipboard.writeText(value), value);
    await text.press('ControlOrMeta+v');
  };
  const long = 'Я'.repeat(299) + '🚲'.repeat(16);
  await paste(long);
  await expect(text).toHaveValue(long);
  await expect(limit).toContainText('Shorten by 15');
  await counter.uncheck();
  await expect(limit).toContainText('Shorten by 15');
  await text.fill('');
  await page.getByRole('checkbox', { name: 'Strict limit' }).check();
  await paste(long);
  await expect(text).toHaveValue('');
  await expect(limit).toContainText('Text rejected');
  await text.fill('Я'.repeat(299));
  await expect(limit).toBeHidden();
  await counter.check();
  await expect(limit).toContainText('1 left');
  await text.press('End');
  await paste('🚲');
  await expect(limit).toContainText('0 left');
  await text.evaluate(el => el.setSelectionRange(0, 1));
  await paste('Ю');
  await expect(text).toHaveValue('Ю' + 'Я'.repeat(298) + '🚲');
  await paste('!');
  await expect(limit).toContainText('Text rejected');

  const input = page.locator('#gallery-remote');
  let release;
  const held = new Promise(resolve => { release = resolve; });
  await page.route('**/ui-gallery/choices?q=LT', async route => {
    await held;
    await route.fulfill({ json: { choices: [{ label: 'Late', value: 'LT-002' }] } }).catch(() => {});
  });
  const sent = page.waitForRequest('**/ui-gallery/choices?q=LT');
  await input.fill('LT');
  await sent;
  try {
    await input.fill('NB');
    await expect(page.getByRole('option', { name: 'NB-018' })).toBeVisible();
  } finally {
    release();
    await page.unrouteAll({ behavior: 'wait' });
  }
  await expect(page.getByRole('option', { name: 'Late' })).toHaveCount(0);
  await input.press('Enter');
  const remove = page.getByRole('button', { name: 'Remove NB-018' });
  await remove.click();
  await expect(remove).toHaveCount(0);
});

test('the component gallery uses live controls without creating records', async ({ page }, info) => {
  await page.setViewportSize({ width: 1280, height: 720 });
  await page.emulateMedia({ colorScheme: 'light', reducedMotion: 'reduce' });
  await signIn(page);
  await page.goto('/admin');
  await page.getByRole('link', { name: 'Component gallery', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/ui-gallery$/);
  const table = page.getByRole('table', { name: 'Data table' });
  const product = page.getByRole('textbox', { name: 'Product', exact: true });
  const source = page.locator('#gallery-html');
  await expect(page.locator('#gallery-body')).toHaveText('Desk lamp');
  await expect(source).toHaveValue('<p><strong>Desk lamp</strong></p>');
  const sku = page.getByRole('textbox', { name: 'SKU' });
  await expect(sku).toHaveAccessibleDescription('');
  await page.getByRole('checkbox', { name: 'Show validation' }).check();
  await expect(sku).toHaveAccessibleDescription('This field is required.');
  await expect(page.getByRole('button', { name: 'Disabled', exact: true })).toBeDisabled();
  const surface = () => page.getByRole('region', { name: 'Controls' }).evaluate(el => getComputedStyle(el).backgroundColor);
  const light = await surface();
  await captureGallery(page, info);
  await sku.fill('LT-002');
  await expect(sku).toHaveAttribute('aria-invalid', 'false');
  await expect(sku).toHaveAccessibleDescription('');
  await table.getByRole('button', { name: 'In stock' }).click();
  await expect(table.getByRole('row').nth(1)).toContainText('Desk mat');
  await page.getByRole('button', { name: 'Show notification' }).click();
  await expect(page.locator('.flint-notification[data-type="success"]')).toContainText('This is a sample notification.');
  await page.locator('.flint-notification[data-type="success"]').getByRole('button', { name: 'Close notification', exact: true }).click();
  await product.fill('Changed');
  await source.fill('<p>Changed</p>');
  const options = page.locator('.flint-sample-fields').filter({ has: page.locator('#gallery-multi') });
  const selected = options.locator('.flint-choice-clear');
  await expect(selected).toHaveCount(2);
  await selected.first().click();
  await page.keyboard.press('Escape');
  await options.getByRole('radio', { name: '4 out of 5' }).press('Space');
  await page.getByRole('button', { name: 'Confirm rating' }).click();
  const reset = page.getByRole('button', { name: 'Reset example' });
  const dialog = page.getByRole('dialog', { name: 'Reset the example?' });
  await reset.click();
  await dialog.getByRole('button', { name: 'Cancel', exact: true }).click();
  await expect(product).toHaveValue('Changed');
  await expect(selected).toHaveCount(0);
  await expect(options.getByRole('radio', { name: '4 out of 5' })).toBeChecked();
  await reset.click();
  await dialog.getByRole('button', { name: 'Reset', exact: true }).click();
  await expect(product).toHaveValue('Desk lamp');
  await expect(selected).toHaveCount(2);
  await expect(options.getByRole('radio', { name: '3 out of 5' })).toBeChecked();
  await expect(source).toHaveValue('<p><strong>Desk lamp</strong></p>');
  await expect(sku).toHaveAccessibleDescription('');
  const tabs = page.getByRole('tablist', { name: 'Status and feedback' });
  await page.getByRole('combobox', { name: 'Status', exact: true }).selectOption('warning');
  await expect(tabs.getByRole('tab', { name: 'Warning' })).toHaveAttribute('aria-selected', 'true');
  await tabs.getByRole('tab', { name: 'Success' }).click();
  await expect(page.getByRole('combobox', { name: 'Status', exact: true })).toHaveValue('success');
  await page.getByRole('button', { name: 'Restore the initial status' }).click();
  await expect(tabs.getByRole('tab', { name: 'Information' })).toHaveAttribute('aria-selected', 'true');
  await page.getByRole('link', { name: 'Code examples' }).click();
  const guide = page.getByRole('region', { name: 'Code examples' });
  await guide.locator('summary').filter({ hasText: 'Data table' }).click();
  await expect(guide.locator('details[open] code')).toHaveCount(3);
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.reload();
  await expect(page.locator('#gallery-body')).toHaveText('Desk lamp');
  await expect(source).toHaveValue('<p><strong>Desk lamp</strong></p>');
  await expect.poll(surface).not.toBe(light);
  await captureGallery(page, info, true);
});

test('Checkbox and Badge previews keep the checkbox aligned with its clickable label', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/ui-gallery');
  for (const width of [1440, 360]) {
    await page.setViewportSize({ width, height: 900 });
    for (const [example, caption] of [['Checkbox', 'Email me weekly'], ['Badge', 'Reviewed']]) {
      await page.getByLabel('Select a component').selectOption(example);
      const preview = page.locator(`[data-example="${example}"]`);
      const box = preview.getByRole('checkbox', { name: caption });
      await expect(box).toBeVisible();
      const layout = await box.evaluate(async input => {
        await document.fonts.ready;
        const label = input.closest('label');
        const range = document.createRange();
        range.selectNodeContents(label);
        range.setStartAfter(input);
        const text = range.getBoundingClientRect();
        const check = input.getBoundingClientRect();
        return {
          gap: text.left - check.right,
          offset: Math.abs(text.top + text.height / 2 - check.top - check.height / 2),
          indent: check.left - label.getBoundingClientRect().left,
        };
      });
      expect(layout.gap).toBeGreaterThanOrEqual(6);
      expect(layout.offset).toBeLessThan(2);
      expect(layout.indent).toBeLessThan(2);
      await preview.getByText(caption, { exact: true }).click();
      await expect(box).toBeChecked({ checked: example === 'Badge' });
      if (example === 'Badge') await expect(preview).toContainText('Ready');
    }
  }
});

test('the mobile component index collapses after following a section link', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 568 });
  await signIn(page);
  await page.goto('/admin/ui-gallery');
  const index = page.getByRole('navigation', { name: 'Component examples' });
  const button = index.getByRole('button', { name: 'Component examples' });
  const code = index.getByRole('link', { name: 'Code examples' });
  await expect(code).toBeHidden();
  await button.press('Enter');
  await code.click();
  await expect(page.getByRole('heading', { name: 'Code examples' })).toBeInViewport();
  await expect(button).toHaveAttribute('aria-expanded', 'false');
  await page.setViewportSize({ width: 1440, height: 960 });
  await expect(button).toBeHidden();
  await expect(code).toBeVisible();
});

test('gallery keeps personal column widths only on explicit save', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/ui-gallery');
  const handle = page.getByRole('separator', { name: 'Resize Product', exact: true });
  const save = page.getByRole('button', { name: 'Save table layout' });
  await expect(save).toBeDisabled();
  await expect(handle).toHaveAttribute('aria-valuenow', /^[0-9]+$/);
  const original = await handle.getAttribute('aria-valuenow');
  await handle.press('ArrowRight');
  await expect(handle).toHaveAttribute('aria-valuenow', /^[0-9]+$/);
  expect(await handle.getAttribute('aria-valuenow')).not.toBe(original);
  const width = await handle.getAttribute('aria-valuenow');
  const saved = page.waitForResponse(result => result.url().endsWith('/settings/workspace')
    && result.request().method() === 'POST' && result.request().postDataJSON().key === 'grid:sample-stock');
  await save.click();
  expect((await saved).status()).toBe(200);
  await expect(save).toBeDisabled();
  await handle.press('ArrowRight');
  await page.reload();
  await expect(handle).toHaveAttribute('aria-valuenow', width);
  await page.setViewportSize({ width: 390, height: 844 });
  const mode = page.getByRole('group', { name: 'Record layout' });
  await mode.getByRole('button', { name: 'Summary' }).click();
  const first = page.locator('.datagrid-summary > li').first();
  await expect(first).toContainText('Desk lamp');
  await expect(first.getByText('LT-002')).toBeHidden();
  await first.locator('summary').click();
  await expect(first.getByText('LT-002')).toBeVisible();
  await mode.getByRole('combobox').selectOption({ label: 'In stock ↑' });
  await expect(first).toContainText('Desk mat');
  await expect(save).toBeEnabled();
  await page.reload();
  await expect(mode.getByRole('button', { name: 'Table', exact: true })).toHaveAttribute('aria-pressed', 'true');
});

test('gallery sections preserve sibling drafts and resolve a version conflict', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/ui-gallery');
  const contact = page.getByRole('form', { name: 'Contact details' });
  const delivery = page.getByRole('form', { name: 'Delivery instructions' });
  await contact.getByLabel('Draft').fill('Dispatch');
  await delivery.getByLabel('Draft').fill('Rear door');
  await contact.getByRole('button', { name: 'Simulate conflict' }).click();
  await expect(contact.getByLabel('Draft')).toHaveAccessibleDescription(/Section changed.*Reception/);
  await contact.getByRole('button', { name: 'Keep my draft' }).click();
  await expect(contact.getByLabel('Draft')).toBeFocused();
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
  await expect(quantity).toHaveAccessibleDescription('Enter a quantity from 1 to 100.');
  await expect(quantity).toBeFocused();
  await quantity.fill('37');
  await preview.click();
  const modal = page.getByRole('dialog', { name: 'Confirm stock adjustment' });
  await expect(modal).toContainText('LT-002 · 24 → 37');
  await modal.getByRole('button', { name: 'Cancel', exact: true }).click();
  await expect(quantity).toBeFocused();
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
    const trigger = page.getByRole('button', { name: 'View details' });
    await state.selectOption('empty');
    await expect(page.getByRole('region', { name: 'Data table' }).getByRole('status')).toHaveText('No records found.');
    await expect(trigger).toBeDisabled();
    await state.selectOption('loading');
    await expect(page.locator('[role=status][aria-busy=true]')).toBeVisible();
    await state.selectOption('error');
    await expect(page.getByRole('alert')).toContainText('Could not load the sample table.');
    await state.focus();
    await page.keyboard.press('Tab');
    await expect(page.getByRole('button', { name: 'Retry', exact: true })).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(state).toBeFocused();
    await expect(page.getByRole('table', { name: 'Data table' })).toBeVisible();
    await page.keyboard.press('Tab');
    await expect(trigger).toBeFocused();
    await page.keyboard.press('Enter');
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
