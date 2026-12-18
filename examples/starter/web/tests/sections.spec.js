import { fileURLToPath } from 'node:url';
import { expect, test } from '@playwright/test';
import { field, signInDirectory } from './support.js';

test.use({ locale: 'en-US', reducedMotion: 'reduce', deviceScaleFactor: 1 });

const orders = '/panel/demo-orders';
const products = '/panel/demo-products';
const photo = fileURLToPath(new URL('../testdata/signal-lamp.png', import.meta.url));
const button = (page, name) => page.getByRole('button', { name, exact: true });
const actions = (page, key) => page.locator(`[data-section-key="${key}"]`);
const quantity = page => page.locator('tr.flint-repeat-row').first().getByLabel('Quantity');

async function edit(page, resource, name) {
  await page.goto(resource);
  const row = page.getByRole('row').filter({ has: page.getByRole('cell', { name, exact: true }) });
  const link = row.getByRole('link', { name: 'Edit', exact: true });
  const url = await link.getAttribute('href');
  await link.click();
  await expect(page.locator('[data-section-key]').first()).toBeVisible();
  return url;
}

async function save(page, key, status = 200) {
  const reply = page.waitForResponse(response => response.url().endsWith('/sections/' + key));
  await actions(page, key).getByRole('button', { name: /^Save / }).click();
  const response = await reply;
  expect(response.request().method()).toBe('PATCH');
  expect(response.status()).toBe(status);
  if (status === 200) await expect(actions(page, key).getByRole('status')).toHaveText('Section saved.');
  return response.request().postDataJSON();
}

async function capture(page, client) {
  if (process.env.FLINT_TEST_SECTION_SCREENSHOTS !== '1') return;
  await expect(page.locator('html')).toHaveAttribute('lang', 'en');
  await page.evaluate(() => document.fonts.ready);
  await page.mouse.move(0, 0);
  await page.screenshot({
    path: fileURLToPath(new URL(`../../../../docs/starter-sections-${client}.png`, import.meta.url)),
    animations: 'disabled', caret: 'hide',
  });
}

test('product editor keeps its width across photo and relation tabs and fits a narrow phone', async ({ page }) => {
  await page.setViewportSize({ width: 1536, height: 960 });
  await signInDirectory(page);
  await edit(page, products, 'Desk Mat');
  const tabs = page.getByRole('tablist', { name: 'Form sections' });
  const stores = tabs.getByRole('tab', { name: /^Stores \(/ });
  await expect(stores).toBeVisible();
  const width = () => tabs.evaluate(strip => strip.clientWidth);
  const initialWidth = await width();
  const trash = button(page, 'Move to trash');
  const actionLeft = await trash.evaluate(button => button.getBoundingClientRect().left);

  await page.getByLabel('Product photo', { exact: true }).setInputFiles(photo);
  const preview = page.getByRole('img', { name: 'Product photo', exact: true });
  await expect(preview).toBeVisible();
  await expect.poll(() => trash.evaluate(button => button.getBoundingClientRect().left)).toBeCloseTo(actionLeft, 0);
  await stores.click();
  await expect(page.locator('.flint-relation:visible')).toBeVisible();
  await expect(preview).toBeHidden();
  await expect.poll(width).toBe(initialWidth);
  await tabs.getByRole('tab', { name: 'Product', exact: true }).click();
  await expect(preview).toBeVisible();
  await expect.poll(width).toBe(initialWidth);

  await page.setViewportSize({ width: 320, height: 640 });
  await expect.poll(() => tabs.evaluate(strip => strip.scrollWidth <= strip.clientWidth)).toBe(true);
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

test('order sections keep the local items and reconcile two open editors', async ({ page, context }, { project }) => {
  await signInDirectory(page);
  await page.setViewportSize({ width: 1370, height: 908 });
  const url = await edit(page, orders, 'Northwind Works');
  const other = await context.newPage();
  await other.goto(url);
  await expect(field(other, 'Billing address')).toHaveValue('');
  await field(other, 'Billing address').fill('18 Park Avenue');

  await quantity(page).fill('4');
  await expect(page.getByLabel('Total', { exact: true })).toHaveText('RUB 6,600.00');
  await field(page, 'Fulfillment').selectOption('delivery');
  await field(page, 'Billing address').fill('A'.repeat(256));
  await save(page, 'billing', 422);
  await expect(field(page, 'Billing address')).toHaveAttribute('aria-invalid', 'true');
  await expect(field(page, 'Billing address')).toBeFocused();
  await expect(field(page, 'Address').locator('..')).toHaveAttribute('data-required', '');
  await field(page, 'Address').fill('42 Market Street');
  const patch = await save(page, 'shipping');
  expect(patch.values).toEqual({ fulfillment: 'delivery', address: '42 Market Street' });
  await expect(field(page, 'Billing address')).toHaveAttribute('aria-invalid', 'true');
  await expect(quantity(page)).toHaveValue('4');
  await field(page, 'Billing address').fill('25 Ocean Road');
  if (project.name === 'react') await capture(page, project.name);

  // The second editor opened before shipping changed. Its billing update
  // must preserve the committed shipping changes and ignore the first draft.
  await save(other, 'billing');
  await expect(field(other, 'Address')).toHaveValue('42 Market Street');
  await expect(quantity(other)).toHaveValue('2');
  await field(page, 'Address').fill('43 Market Street');
  await save(page, 'shipping');
  const conflict = actions(page, 'billing').getByRole('alert');
  await expect(conflict).toContainText('25 Ocean Road');
  await expect(conflict).toContainText('18 Park Avenue');
  await expect(button(page, 'Save')).toBeDisabled();
  await button(conflict, 'Use current values').click();
  await expect(field(page, 'Billing address')).toHaveValue('18 Park Avenue');
  await expect(quantity(page)).toHaveValue('4');
  await quantity(page).fill('3');
  await expect(page.getByLabel('Total', { exact: true })).toHaveText('RUB 5,100.00');
  await button(page, 'Save').click();
  await expect(page.locator('dialog.flint-editor-dialog')).toHaveCount(0);
  // The other editor still has the original quantities. Saving a scalar
  // must not authorize a future full replacement with those stale rows.
  await field(other, 'Billing address').fill('22 Park Avenue');
  await save(other, 'billing');
  await expect(other.getByText('Other fields changed. Reopen the record before saving the whole form.')).toBeVisible();
  await expect(quantity(other)).toHaveValue('2');
  await expect(button(other, 'Move to trash')).toBeDisabled();
  await field(other, 'Address').fill('Unsubmitted');
  await expect(button(other, 'Save')).toBeDisabled();
  await page.goto(url);
  await expect(field(page, 'Billing address')).toHaveValue('22 Park Avenue');
  await expect(field(page, 'Address')).toHaveValue('43 Market Street');
  await expect(quantity(page)).toHaveValue('3');
});

test('product conflict requires explicit resubmission and keeps an uncommitted photo', async ({ page, context }, { project }) => {
  await signInDirectory(page);
  const url = await edit(page, products, 'Signal Lamp');
  const other = await context.newPage();
  await other.goto(url);
  await field(other, 'Product').fill('Brass Lamp');
  await field(page, 'Product').fill('Reading Lamp');
  await field(page, 'Price').fill('260000');
  const file = page.getByLabel('Product photo', { exact: true });
  await file.setInputFiles(photo);
  const preview = page.getByRole('img', { name: 'Product photo', exact: true });
  await expect(preview).toBeVisible();
  await save(other, 'name');
  await save(page, 'name', 409);
  const conflict = actions(page, 'name').getByRole('alert');
  await expect(conflict).toContainText('Brass Lamp');
  await expect(conflict).toContainText('Reading Lamp');
  await expect(button(page, 'Save')).toBeDisabled();
  await expect(button(page, 'Move to trash')).toBeDisabled();
  if (project.name === 'vue') {
    await page.setViewportSize({ width: 390, height: 811 });
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await capture(page, project.name);
  }
  await button(conflict, 'Keep my changes').click();
  await expect(field(page, 'Product')).toHaveValue('Reading Lamp');
  await other.reload();
  await expect(field(other, 'Product')).toHaveValue('Brass Lamp');
  await save(page, 'name');
  await field(page, 'Product').fill('Unsaved name');
  await button(page, 'Move to trash').click();
  const removal = page.getByRole('dialog', { name: 'Move “Reading Lamp” to trash?', exact: true });
  await button(removal, 'Cancel').click();
  await expect(field(page, 'Product')).toHaveValue('Unsaved name');
  await field(page, 'Product').fill('Reading Lamp');
  await expect(field(page, 'Price')).toHaveValue('260000');
  await expect(preview).toBeVisible();
  await other.reload();
  await expect(field(other, 'Product')).toHaveValue('Reading Lamp');
  await expect(field(other, 'Price')).toHaveValue('250000');
  await expect(other.getByRole('img', { name: 'Product photo', exact: true })).toHaveCount(0);
  await button(page, 'Save').click();
  await expect(page).toHaveURL(products);
  await other.reload();
  await expect(field(other, 'Price')).toHaveValue('260000');
  await expect(other.getByRole('img', { name: 'Product photo', exact: true })).toBeVisible();
});

test('editing while a section saves preserves the newer input and the navigation guard', async ({ page }) => {
  await signInDirectory(page);
  const url = await edit(page, products, 'Desk Mat');
  // WebKit can complete this PATCH without calling a Playwright route handler.
  // Delay delivery to the editor only after the real server has committed.
  const release = Promise.withResolvers();
  await page.exposeFunction('holdPriceReply', () => release.promise);
  await page.evaluate(() => {
    const send = window.fetch;
    window.fetch = async (...args) => {
      const response = await send(...args);
      if (response.url.endsWith('/sections/price')) {
        window.fetch = send;
        await window.holdPriceReply();
      }
      return response;
    };
  });
  const committed = page.waitForResponse(response =>
    response.request().method() === 'PATCH' && response.url().endsWith('/sections/price'));
  const price = field(page, 'Price');
  await price.fill('164000');
  await button(page, 'Save Price').click();
  try {
    expect((await committed).status()).toBe(200);
    await expect(button(page, 'Save')).toBeDisabled();
    await price.fill('167000');
  } finally {
    release.resolve();
  }
  await expect(button(page, 'Save Price')).toBeEnabled();
  await expect(price).toHaveValue('167000');
  await expect(price).toBeFocused();
  await page.getByRole('link', { name: 'Cancel', exact: true }).click();
  await button(page.getByRole('dialog', { name: 'Discard unsaved changes?' }), 'Discard changes').click();
  await expect(page).toHaveURL(products);
  await page.goto(url);
  await expect(price).toHaveValue('164000');
});
