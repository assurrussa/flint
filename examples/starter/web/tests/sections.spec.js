import { fileURLToPath } from 'node:url';
import { expect, test } from '@playwright/test';
import { field, signInDirectory } from './support.js';

test.use({ locale: 'en-US', reducedMotion: 'reduce', deviceScaleFactor: 1 });

// Exercise sign-in once per worker. Replaying it for every editor test
// exhausts the login throttle when the slug suite uses the same server.
let ownerCookies;
test.beforeEach(async ({ page }) => {
  if (!ownerCookies) {
    await signInDirectory(page);
    ownerCookies = await page.context().cookies();
    return;
  }
  await page.context().addCookies(ownerCookies);
  await page.goto('/panel');
  await expect(page).toHaveURL(/\/panel$/);
});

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

test('a translated product name survives a price-only patch without copying the fallback', async ({ page }) => {
  const url = await edit(page, products, 'Desk Mat');
  const translated = field(page, 'Product (EN)');
  await expect(translated).toHaveValue('');
  await expect(translated).toHaveAttribute('placeholder', 'Original (RU): Desk Mat');
  await translated.fill('Desk pad');
  const patch = await save(page, 'name');
  expect(patch.values.name_en).toBe('Desk pad');
  const price = field(page, 'Price');
  const oldPrice = await price.inputValue();
  await price.fill(String(Number(oldPrice) + 1));
  const change = await save(page, 'price');
  expect(change.values).not.toHaveProperty('name_en');
  await page.goto(url);
  await expect(translated).toHaveValue('Desk pad');
  await expect(field(page, 'Product')).toHaveValue('Desk Mat');
  await translated.fill('');
  await save(page, 'name');
  await price.fill(oldPrice);
  await save(page, 'price');
  await page.reload();
  await expect(translated).toHaveValue('');
});

// The browser fixture explicitly runs db:seed --force. In the independent
// Starter that includes the demo-clients seeder registered by bootstrap.
test('the client card commits one car, leaves sibling drafts alone and checks every rating mode', async ({ page, context }) => {
  await page.goto('/panel/demo-clients');
  const record = page.getByRole('row').filter({ hasText: 'Alex Morgan' });
  await record.getByRole('link', { name: 'Edit', exact: true }).click();
  const group = (p, key) => p.locator(`[data-inline-section="${key}"]`);
  const editField = (p, label) => button(p, 'Edit ' + label).click();
  const select = async (name, query, choice) => {
    const input = field(page, name);
    await expect(input).toBeEnabled();
    await input.fill(query);
    await page.getByRole('option', { name: choice, exact: true }).click();
  };
  async function submit(p, key, code = 200) {
    const reply = p.waitForResponse(r => r.url().endsWith('/sections/' + key));
    await group(p, key).getByRole('button', { name: /^Save / }).click();
    const response = await reply;
    expect(response.request().method()).toBe('PATCH');
    expect(response.status()).toBe(code);
    return response.request().postDataJSON().values;
  }
  await expect(group(page, 'car')).toContainText('Hyundai Santa Fe 2013');
  const url = page.url();
  const other = await context.newPage();
  await other.goto(url);
  await editField(other, 'Car');
  await field(other, 'Year').fill('2019');
  await editField(page, 'Name');
  await field(page, 'Name').fill('Alex Johnson');
  await editField(page, 'Note');
  const overlong = 'ф'.repeat(301);
  await field(page, 'Note').fill(overlong);
  await expect(field(page, 'Note')).toHaveAttribute('aria-invalid', 'true');
  await editField(page, 'Car');
  await select('Make', 'ki', 'Kia');
  await expect(field(page, 'Model')).toHaveValue('');
  await select('Model', 'spo', 'Sportage');
  await field(page, 'Year').fill('2022');
  const saved = await submit(page, 'car');
  expect(Object.keys(saved).sort()).toEqual(['make', 'model', 'year']);
  await expect(group(page, 'car')).toContainText('Kia Sportage 2022');
  await expect(field(page, 'Note')).toHaveValue(overlong);
  await expect(field(page, 'Name')).toHaveValue('Alex Johnson');
  await button(page, 'Cancel Name').click();
  await expect(group(page, 'name')).toContainText('Alex Morgan');
  await expect(field(page, 'Note')).toHaveValue(overlong);
  await field(page, 'Note').fill('Ask for details.\nCall tomorrow.');
  expect(await submit(page, 'note')).toEqual({note: 'Ask for details.\nCall tomorrow.'});
  await submit(other, 'car', 409);
  await expect(group(other, 'car').getByRole('alert')).toContainText('Sportage');
  await expect(group(other, 'car').getByRole('alert')).toContainText('Santa Fe');
  await expect(group(other, 'car').getByRole('alert')).toContainText('2022');
  await expect(group(other, 'car').getByRole('alert')).toContainText('2019');
  await button(other, 'Use current values').click();
  await expect(group(other, 'car')).toContainText('Kia Sportage 2022');
  await other.reload();

  const star = (p, key, n) => group(p, key).getByRole('radio', { name: n + ' out of 5' });
  const confirm = (p, n) => p.getByRole('dialog', { name: 'Rate ' + n + '?' });
  const commit = async (p, key, click, status = 200) => {
    const response = p.waitForResponse(r => r.url().endsWith('/sections/' + key));
    await click();
    expect((await response).status()).toBe(status);
  };
  await star(page, 'quality', 4).click();
  await expect(confirm(page, 4)).toContainText('This rating is final.');
  await button(confirm(page, 4), 'Cancel').click();
  await expect(star(page, 'quality', 4)).toHaveAttribute('aria-checked', 'false');
  await star(page, 'quality', 4).click();
  await star(other, 'quality', 2).click();
  await commit(page, 'quality', () => button(confirm(page, 4), 'Confirm rating').click());
  await commit(other, 'quality', () => button(confirm(other, 2), 'Confirm rating').click(), 409);
  await expect(button(group(other, 'quality'), 'Keep my changes')).toHaveCount(0);
  await expect(star(page, 'quality', 4)).toBeDisabled();
  await expect(star(page, 'quality', 4)).toHaveAttribute('aria-checked', 'true');
  await button(other, 'Use current values').click();
  await expect(star(other, 'quality', 4)).toBeDisabled();
  await commit(page, 'service', () => star(page, 'service', 2).click());
  await commit(page, 'service', () => star(page, 'service', 3).click());
  for (const key of ['review', 'follow_up']) {
    await star(page, key, 1).click();
    await button(confirm(page, 1), 'Cancel').click();
    await star(page, key, 5).click();
    await commit(page, key, () => button(confirm(page, 5), 'Confirm rating').click());
  }
  await page.reload();
  await expect(group(page, 'car')).toContainText('Kia Sportage 2022');
  await expect(group(page, 'note')).toContainText('Call tomorrow.');
  await expect(star(page, 'quality', 4)).toBeDisabled();
  await expect(star(page, 'service', 3)).toHaveAttribute('aria-checked', 'true');
  for (const key of ['review', 'follow_up']) {
    await expect(star(page, key, 5)).toHaveAttribute('aria-checked', 'true');
  }
  await page.setViewportSize({ width: 360, height: 780 });
  await editField(page, 'Car');
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

test('assistant drafts need a separate staff confirmation before the product changes', async ({ page }) => {
  const url = await edit(page, products, 'Cable Clip');
  const id = url.match(/\/demo-products\/(\d+)/)?.[1];
  expect(id).toBeTruthy();
  const dialog = page.getByRole('dialog', { name: 'Assistant' });
  async function generate() {
    await button(page, 'Assistant').click();
    await dialog.getByLabel('Record ID').fill(id);
    const draft = page.waitForResponse(response => response.url().endsWith('/panel/ai/draft'));
    await button(dialog, 'Generate draft').click();
    expect((await draft).status()).toBe(200);
    await expect(dialog.locator('del')).toHaveText('Cable Clip');
    await expect(dialog.getByText('CABLE CLIP', { exact: true })).toBeVisible();
  }
  await generate();
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await page.reload();
  await expect(field(page, 'Product')).toHaveValue('Cable Clip');

  await generate();
  const applied = page.waitForResponse(response => response.url().endsWith('/panel/ai/confirm'));
  await button(dialog, 'Confirm changes').click();
  expect((await applied).status()).toBe(200);
  await expect(dialog.getByRole('status')).toContainText('Changes saved');
  await page.reload();
  await expect(field(page, 'Product')).toHaveValue('CABLE CLIP');
});

test('translation draft allows edits and ignores responses after the editor changed the text', async ({ page }) => {
  await edit(page, products, 'Desk Mat');
  const input = field(page, 'Product (EN)');
  const generate = page.getByRole('button', { name: /Translate saved text/ });
  const preview = page.getByRole('textbox', { name: 'Translation draft' });
  const accept = button(page, 'Use draft');
  const initial = await input.inputValue();
  await input.fill('My version');
  await generate.click();
  await expect(preview).toHaveValue('Sample (en) Desk Mat');
  await expect(input).toHaveValue('My version');
  await preview.fill('a'.repeat(256));
  await expect(accept).toBeDisabled();
  await preview.fill('A desk pad');
  await accept.click();
  await expect(input).toHaveValue('A desk pad');
  await expect(preview).toHaveCount(0);

  let release;
  const delay = new Promise(resolve => { release = resolve; });
  await page.route('**/panel/ai/draft', async route => {
    await delay;
    await route.fulfill({ json: { text: 'Late reply' } }).catch(() => {});
  });
  const request = page.waitForRequest('**/panel/ai/draft');
  await generate.click();
  await request;
  await input.fill('Still editing');
  release();
  await page.unrouteAll({ behavior: 'wait' });
  await expect(input).toHaveValue('Still editing');
  await expect(preview).toHaveCount(0);
  await page.reload();
  await expect(input).toHaveValue(initial);
});
