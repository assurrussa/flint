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
const language = scope => scope.getByRole('combobox', { name: /^(Record language|Язык записи)$/ });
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
  await actions(page, key).getByRole('button', { name: /^(Save|Сохранить) / }).click();
  const response = await reply;
  expect(response.request().method()).toBe('PATCH');
  expect(response.status()).toBe(status);
  if (status === 200) await expect(actions(page, key).getByRole('status')).toHaveText(/^(Section saved|Раздел сохранён)\.$/);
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

test('an unsaved address hidden by Pickup keeps the drawer on Cancel', async ({ page }) => {
  await edit(page, orders, 'Northwind Works');
  const drawer = page.locator('dialog.flint-editor-dialog[data-surface="drawer"]');
  const fulfillment = field(page, 'Fulfillment');
  await expect(fulfillment).toHaveValue('pickup');
  await expect(drawer.getByRole('link', { name: 'Close', exact: true })).toBeVisible();
  await fulfillment.selectOption('delivery');
  await field(page, 'Address').fill('12 Hidden Street');
  await fulfillment.selectOption('pickup');
  await expect(field(page, 'Address')).toBeHidden();
  await expect(button(drawer, 'Save all changes')).toBeDisabled();
  await drawer.getByRole('link', { name: 'Cancel', exact: true }).click();
  const discard = page.getByRole('dialog', { name: 'Discard unsaved changes?' });
  await button(discard, 'Discard changes').click();
  await expect(drawer).toHaveCount(0);
  await expect(page).toHaveURL(orders);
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
  await expect(button(page, 'Save all changes')).toBeDisabled();
  await button(conflict, 'Use current values').click();
  await expect(field(page, 'Billing address')).toHaveValue('18 Park Avenue');
  await expect(quantity(page)).toHaveValue('4');
  await quantity(page).fill('3');
  await expect(page.getByLabel('Total', { exact: true })).toHaveText('RUB 5,100.00');
  await button(page, 'Save all changes').click();
  await expect(page.locator('dialog.flint-editor-dialog')).toHaveCount(0);
  // The other editor still has the original quantities. Saving a scalar
  // must not authorize a future full replacement with those stale rows.
  await field(other, 'Billing address').fill('22 Park Avenue');
  await save(other, 'billing');
  await expect(other.getByText('Other fields changed. Reopen the record before saving the whole form.')).toBeVisible();
  await expect(quantity(other)).toHaveValue('2');
  await expect(button(other, 'Move to trash')).toBeDisabled();
  await field(other, 'Address').fill('Unsubmitted');
  await expect(button(other, 'Save all changes')).toBeDisabled();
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
  await expect(button(page, 'Save all changes')).toBeDisabled();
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
  await button(page, 'Save all changes').click();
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
    await expect(button(page, 'Save all changes')).toBeDisabled();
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
  const picker = language(page.locator('form#flint-page-editor'));
  await expect(picker).toHaveValue('ru');
  await field(page, 'Product').fill('Коврик');
  await picker.selectOption('en');
  const translated = field(page, 'Product (EN)');
  await expect(translated).toHaveValue('');
  await expect(translated).toHaveAttribute('placeholder', 'Original (RU): Коврик');
  await translated.fill('Desk pad');
  await picker.selectOption('ru');
  await expect(field(page, 'Product')).toHaveValue('Коврик');
  await field(page, 'Product').fill('Desk Mat');
  await picker.selectOption('en');
  await expect(translated).toHaveValue('Desk pad');
  if (process.env.FLINT_TEST_RC2_SCREENSHOTS && test.info().project.name === 'react') {
    await page.evaluate(() => document.fonts.ready);
    await page.mouse.move(0, 0);
    await page.screenshot({ path: fileURLToPath(new URL('../../../../docs/record-language-react.png', import.meta.url)),
      animations: 'disabled', caret: 'hide' });
  }
  const patch = await save(page, 'name');
  expect(patch.values).toEqual({ name_en: 'Desk pad' });
  const price = field(page, 'Price');
  const oldPrice = await price.inputValue();
  await price.fill(String(Number(oldPrice) + 1));
  const change = await save(page, 'price');
  expect(change.values).not.toHaveProperty('name_en');
  await page.goto(products);
  await language(page.locator('.flint-list-title')).selectOption('en');
  const row = page.getByRole('row').filter({ has: page.getByRole('cell', { name: 'Desk pad', exact: true }) });
  await expect(row.getByTitle('Edit Product in table')).toHaveCount(0);
  await button(row, 'View').click();
  const detail = page.getByRole('dialog').filter({ has: page.locator('#flint-list-record-title') });
  await expect(detail.getByRole('heading', { name: 'Desk pad' })).toBeVisible();
  await language(detail).selectOption('ru');
  await expect(detail.locator('[data-field-key="name"] dd')).toHaveText('Desk Mat');
  await page.keyboard.press('Escape');
  await page.goto(url);
  await expect(field(page, 'Product')).toHaveValue('Desk Mat');
  await picker.selectOption('en');
  await expect(translated).toHaveValue('Desk pad');
  await translated.fill('');
  await save(page, 'name');
  await price.fill(oldPrice);
  await save(page, 'price');
  await page.reload();
  await picker.selectOption('en');
  await expect(translated).toHaveValue('');
  await page.goto(products);
  await language(page.locator('.flint-list-title')).selectOption('en');
  await expect(page.getByRole('cell', { name: 'Desk Mat · RU', exact: true })).toBeVisible();
});

const manualRule = process.env.FLINT_TEST_MANUAL_TRANSLATIONS === '1'
  ? process.env.FLINT_TEST_TRANSLATION_RULE ?? 'fallback' : '';
if (manualRule === 'fallback') {
  test('manual translations without AI keep Russian controls and independent prices', async ({ page }) => {
    const url = await edit(page, products, 'Desk Mat');
    const picker = language(page.locator('form#flint-page-editor'));
    const requests = [];
    page.on('request', r => { if (r.url().includes('/panel/ai/')) requests.push(r.url()); });
    await picker.selectOption('en');
    await field(page, 'Product (EN)').fill('Desk mat in English');
    await page.locator('.flint-locale summary').click();
    await button(page, 'Русский').click();
    await expect(page.locator('html')).toHaveAttribute('lang', 'ru');
    await expect(field(page, 'Название (EN)')).toHaveValue('Desk mat in English');
    await expect(page.locator('[href$="/ai"], .flint-ai-preview')).toHaveCount(0);
    expect((await save(page, 'name')).values).toEqual({ name_en: 'Desk mat in English' });
    await field(page, 'Цена').fill('150001');
    expect(Object.keys((await save(page, 'price')).values)).toEqual(['price']);
    await page.goto(url);
    await expect(field(page, 'Название')).toHaveValue('Desk Mat');
    await picker.selectOption('en');
    await expect(field(page, 'Название (EN)')).toHaveValue('Desk mat in English');
    await expect(field(page, 'Цена')).toHaveValue('150001');
    expect(requests).toEqual([]);
  });
} else if (manualRule === 'missing') {
  test('manual translations without AI distinguish a missing version from a competing edit', async ({ page, context }) => {
    const url = await edit(page, products, 'Desk Mat');
    const editor = page.locator('form#flint-page-editor');
    await language(editor).selectOption('en');
    await expect(field(page, 'Product (EN)')).toHaveAttribute('placeholder', 'Translation missing');
    await field(page, 'Price').fill('150001');
    expect(Object.keys((await save(page, 'price')).values)).toEqual(['price']);
    await page.goto(products);
    await language(page.locator('.flint-list-title')).selectOption('en');
    await expect(page.getByRole('cell', { name: 'Translation missing', exact: true }).first()).toBeVisible();
    await page.goto(url);
    await language(editor).selectOption('en');
    const translation = field(page, 'Product (EN)');
    await expect(translation).toHaveValue('');
    await translation.fill('Я😀'.repeat(128));
    await language(editor).selectOption('ru');
    await save(page, 'name', 422);
    await expect(translation).toBeFocused();
    await expect(translation).toHaveAttribute('aria-invalid', 'true');
    await translation.fill('My translation');
    const other = await context.newPage();
    await other.goto(url);
    await language(other.locator('form#flint-page-editor')).selectOption('en');
    await field(other, 'Product (EN)').fill('Another translation');
    await save(other, 'name');
    await save(page, 'name', 409);
    const conflict = actions(page, 'name').getByRole('alert');
    await expect(conflict).toContainText('My translation');
    await expect(conflict).toContainText('Another translation');
    await other.reload();
    await language(other.locator('form#flint-page-editor')).selectOption('en');
    await expect(field(other, 'Product (EN)')).toHaveValue('Another translation');
  });
} else if (manualRule === 'required') {
  test('manual translations without AI require English on a full save but keep a price section independent', async ({ page }) => {
    const url = await edit(page, products, 'Desk Mat');
    const picker = language(page.locator('form#flint-page-editor'));
    await field(page, 'Price').fill('150001');
    await button(page, 'Save all changes').click();
    const translated = field(page, 'Product (EN)');
    await expect(translated).toBeFocused();
    await expect(translated).toHaveValue('');
    await expect(translated).toHaveAttribute('aria-required', 'true');
    await expect(translated).toHaveAttribute('aria-invalid', 'true');
    expect(Object.keys((await save(page, 'price')).values)).toEqual(['price']);
    await page.goto(url);
    await expect(field(page, 'Price')).toHaveValue('150001');
    await picker.selectOption('en');
    await expect(translated).toHaveValue('');
    await translated.fill('Desk mat, translated');
    await button(page, 'Save all changes').click();
    await expect(page).toHaveURL(products);
    await page.goto(url);
    await picker.selectOption('en');
    await expect(translated).toHaveValue('Desk mat, translated');
  });
}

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
    return test.step(`Save ${key} and expect ${code}`, async () => {
      const save = group(p, key).getByRole('button', { name: /^Save / });
      await expect(save).toBeEnabled();
      const [response] = await Promise.all([
        p.waitForResponse(r => r.url().endsWith('/sections/' + key)),
        save.click(),
      ]);
      expect(response.request().method()).toBe('PATCH');
      expect(response.status()).toBe(code);
      return response.request().postDataJSON().values;
    });
  }
  await expect(group(page, 'car')).toContainText('Hyundai Santa Fe 2013');
  const url = page.url();
  const other = await context.newPage();
  await other.goto(url);
  await expect(group(other, 'car')).toContainText('Hyundai Santa Fe 2013');
  await editField(other, 'Car');
  // Opening the editor focuses Make asynchronously. Let the picker open
  // before moving focus to Year so it cannot reopen over the stale draft.
  await expect(field(other, 'Make')).toBeFocused();
  await field(other, 'Year').fill('2019');
  await expect(field(other, 'Make')).toHaveAttribute('aria-expanded', 'false');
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
  await expect(group(page, 'note')).toContainText('Call tomorrow.');
  await expect(field(other, 'Year')).toHaveValue('2019');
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
  // Both requests must carry the same snapshot, whichever worker gets the lock.
  const attempts = [[page, 4], [other, 2]];
  const submitted = await Promise.all(attempts.map(async ([tab, value]) => {
    const result = tab.waitForResponse(r => r.url().endsWith('/sections/quality') && r.request().method() === 'PATCH');
    await button(confirm(tab, value), 'Confirm rating').click();
    return { tab, value, status: (await result).status() };
  }));
  expect(submitted.map(r => r.status).sort()).toEqual([200, 409]);
  const accepted = submitted.find(r => r.status === 200).value;
  const conflict = submitted.find(r => r.status === 409).tab;
  await expect(button(group(conflict, 'quality'), 'Keep my changes')).toHaveCount(0);
  await button(conflict, 'Use current values').click();
  for (const [tab] of attempts) {
    await expect(star(tab, 'quality', accepted)).toBeDisabled();
    await expect(star(tab, 'quality', accepted)).toHaveAttribute('aria-checked', 'true');
  }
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
  await expect(star(page, 'quality', accepted)).toBeDisabled();
  await expect(star(page, 'quality', accepted)).toHaveAttribute('aria-checked', 'true');
  await expect(star(page, 'service', 3)).toHaveAttribute('aria-checked', 'true');
  for (const key of ['review', 'follow_up']) {
    await expect(star(page, key, 5)).toHaveAttribute('aria-checked', 'true');
  }
  await page.setViewportSize({ width: 360, height: 780 });
  await editField(page, 'Car');
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

test('assistant drafts need a separate staff confirmation before the product changes', async ({ page }) => {
  const otherURL = await edit(page, products, 'Desk Mat');
  const secondID = otherURL.match(/\/demo-products\/(\d+)/)?.[1];
  expect(secondID).toBeTruthy();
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
  await dialog.getByLabel('Record ID').fill([id, secondID].join(', '));
  await button(dialog, 'Generate draft').click();
  await expect(dialog.locator('del')).toHaveText(['Cable Clip', 'Desk Mat']);
  await expect(dialog.getByText('DESK MAT', { exact: true })).toBeVisible();
  await expect(button(dialog, 'Confirm changes')).toHaveCount(1);
  if (process.env.FLINT_TEST_RC2_SCREENSHOTS && test.info().project.name === 'vue') {
    await page.evaluate(() => document.fonts.ready);
    await page.mouse.move(0, 0);
    await dialog.screenshot({ path: fileURLToPath(new URL('../../../../docs/assistant-review-vue.png', import.meta.url)),
      animations: 'disabled', caret: 'hide' });
  }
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
  await language(page.locator('form#flint-page-editor')).selectOption('en');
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
  const picker = language(page.locator('form#flint-page-editor'));
  await picker.selectOption('en');
  await expect(input).toHaveValue(initial);
  await generate.click();
  await preview.fill('Edited translation');
  await accept.click();
  expect((await save(page, 'name')).values).toEqual({ name_en: 'Edited translation' });
  await page.reload();
  await picker.selectOption('en');
  await expect(input).toHaveValue('Edited translation');
  await input.fill(initial);
  await save(page, 'name');
});

test('independent section drawer switches between Close and Cancel without losing saved sections', async ({ page }) => {
  await edit(page, orders, 'Northwind Works');
  const drawer = page.locator('dialog.flint-editor-dialog[data-surface="drawer"]');
  await expect(drawer).toBeVisible();
  await expect(button(drawer, 'Save all changes')).toBeVisible();
  const billingInitial = await field(page, 'Billing address').inputValue();

  // Saving Shipping independently leaves no pending main draft, so the footer
  // action reads Close and closes without a discard confirmation dialog.
  await field(page, 'Fulfillment').selectOption('delivery');
  await field(page, 'Address').fill('70 Harbor Lane');
  await save(page, 'shipping');
  const footerClose = page.getByRole('link', { name: 'Close', exact: true });
  await expect(footerClose).toBeVisible();
  await expect(page.getByRole('link', { name: 'Cancel', exact: true })).toHaveCount(0);
  await footerClose.click();
  await expect(page.getByRole('dialog', { name: 'Discard unsaved changes?' })).toHaveCount(0);
  await expect(drawer).toHaveCount(0);
  await expect(page).toHaveURL(orders);

  await edit(page, orders, 'Northwind Works');
  await expect(field(page, 'Address')).toHaveValue('70 Harbor Lane');

  // Editing Billing dirties the main draft, switching the footer link back
  // to Cancel and guarding navigation while keeping the saved Shipping value.
  await field(page, 'Billing address').fill('99 Unsaved Road');
  const footerCancel = page.getByRole('link', { name: 'Cancel', exact: true });
  await expect(footerCancel).toBeVisible();
  await expect(footerClose).toHaveCount(0);
  await footerCancel.click();
  const discard = page.getByRole('dialog', { name: 'Discard unsaved changes?' });
  await expect(discard).toBeVisible();
  await button(discard, 'Discard changes').click();
  await expect(drawer).toHaveCount(0);
  await expect(page).toHaveURL(orders);

  await edit(page, orders, 'Northwind Works');
  await expect(field(page, 'Address')).toHaveValue('70 Harbor Lane');
  await expect(field(page, 'Billing address')).toHaveValue(billingInitial);
  await page.getByRole('link', { name: 'Close', exact: true }).click();
  await expect(drawer).toHaveCount(0);

  // Verify the same Close vs Cancel distinction in the Russian locale.
  await page.locator('.flint-locale summary').click();
  await button(page, 'Русский').click();
  await expect(page.locator('html')).toHaveAttribute('lang', 'ru');
  try {
    const reopenRu = async () => {
      await page.goto(orders);
      const row = page.getByRole('row').filter({ has: page.getByRole('cell', { name: 'Northwind Works', exact: true }) });
      await row.getByRole('link', { name: 'Изменить', exact: true }).click();
      await expect(drawer).toBeVisible();
    };

    await reopenRu();
    await expect(button(drawer, 'Сохранить все изменения')).toBeVisible();
    await field(page, 'Адрес').fill('71 Harbor Lane');
    await save(page, 'shipping');
    const ruClose = page.getByRole('link', { name: 'Закрыть', exact: true });
    await expect(ruClose).toBeVisible();
    await expect(page.getByRole('link', { name: 'Отмена', exact: true })).toHaveCount(0);
    await ruClose.click();
    await expect(page.getByRole('dialog', { name: 'Отбросить несохранённые изменения?' })).toHaveCount(0);
    await expect(drawer).toHaveCount(0);

    await reopenRu();
    await expect(field(page, 'Адрес')).toHaveValue('71 Harbor Lane');
    await field(page, 'Адрес для счёта').fill('88 Черновик');
    const ruCancel = page.getByRole('link', { name: 'Отмена', exact: true });
    await expect(ruCancel).toBeVisible();
    await expect(ruClose).toHaveCount(0);
    await ruCancel.click();
    const ruDiscard = page.getByRole('dialog', { name: 'Отбросить несохранённые изменения?' });
    await expect(ruDiscard).toBeVisible();
    await button(ruDiscard, 'Отбросить изменения').click();
    await expect(drawer).toHaveCount(0);

    await reopenRu();
    await expect(field(page, 'Адрес')).toHaveValue('71 Harbor Lane');
    await expect(field(page, 'Адрес для счёта')).toHaveValue(billingInitial);
    await page.getByRole('link', { name: 'Закрыть', exact: true }).click();
    await expect(drawer).toHaveCount(0);
  } finally {
    if (!page.isClosed() && await page.locator('html').getAttribute('lang') === 'ru') {
      if (await drawer.count()) {
        page.once('dialog', dialog => dialog.accept().catch(() => {}));
        await page.goto('/panel').catch(() => {});
      }
      await page.locator('.flint-locale summary').click();
      await button(page, 'English').click();
      await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    }
  }
});
