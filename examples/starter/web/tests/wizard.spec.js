import { copyFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { field, grantOrderReports, signInDirectory } from './support.js';

const persistent = process.env.FLINT_TEST_WIZARD === 'draft';
const root = '/panel/demo-venues';
const form = root + '/create';
const draft = form + '/wizard/draft';
const step = form + '/wizard/check';
const button = (page, name) => page.getByRole('button', { name, exact: true });
const at = (page, key) => expect(page.locator('form[data-wizard]')).toHaveAttribute('data-wizard', key);
const choose = page => field(page, 'Owner').selectOption({ label: 'Northwind Works' });

async function start(page) {
  await page.goto(form);
  await at(page, 'owner');
  await expect(button(page, 'Skip')).toBeEnabled();
}

async function details(page, name) {
  await at(page, 'venue');
  await field(page, 'Venue name').fill(name);
  await field(page, 'Address').fill('7 Willow Lane');
}

async function enter(page, name) {
  await start(page);
  await button(page, 'Skip').click();
  await details(page, name);
  await button(page, 'Next').click();
  await at(page, 'contacts');
}

async function post(page, path, data, status) {
  const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
  const response = await page.request.post(path, { data, headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token } });
  expect(response.status(), await response.text()).toBe(status);
  return response.json();
}

if (!persistent) {
  test('memory-only steps validate, retain edits and confirm one venue without an owner', async ({ page }, info) => {
    const name = 'Birch House';
    const storage = [];
    let submitted = 0;
    page.on('request', request => {
      if (request.url().endsWith(draft)) storage.push(request.method());
      if (request.url().endsWith(root) && request.method() === 'POST') submitted++;
    });
    await signInDirectory(page);
    await start(page);
    await expect(button(page, 'Save draft')).toHaveCount(0);
    await choose(page);
    await button(page, 'Next').click();
    await at(page, 'venue');
    await button(page, 'Back').click();
    await expect(field(page, 'Owner')).not.toHaveValue('');
    await button(page, 'Skip').focus();
    await page.keyboard.press('Enter');
    await at(page, 'venue');
    await button(page, 'Next').click();
    await expect(field(page, 'Venue name')).toBeFocused();
    await details(page, name);
    await page.getByRole('link', { name: 'Cancel', exact: true }).click();
    const dialog = page.getByRole('dialog', { name: 'Discard unsaved changes?' });
    await button(dialog, 'Cancel').click();
    await expect(field(page, 'Venue name')).toHaveValue(name);
    await field(page, 'Address').press('Enter');
    await at(page, 'contacts');
    await field(page, 'Phone').fill('invalid');
    await button(page, 'Next').click();
    await expect(field(page, 'Phone')).toBeFocused();
    await field(page, 'Phone').fill('+1 202 555 0123');
    await field(page, 'Website').fill('https://birch.example.test');
    await button(page, 'Back').click();
    await expect(field(page, 'Address')).toHaveValue('7 Willow Lane');
    await field(page, 'Address').fill('9 Willow Lane');
    await field(page, 'Add contact details').uncheck();
    await button(page, 'Next').click();
    await at(page, '__review');
    const review = page.locator('.flint-wizard-review');
    await expect(review).not.toContainText('Northwind Works');
    await expect(review).not.toContainText('birch.example.test');
    await expect(page.getByRole('list', { name: 'Progress' }).getByRole('listitem')).toHaveCount(3);
    await button(page, 'Back').click();
    await field(page, 'Add contact details').check();
    await button(page, 'Next').click();
    await expect(field(page, 'Website')).toHaveValue('https://birch.example.test');
    await button(page, 'Next').click();
    await at(page, '__review');
    await expect(review).toContainText('9 Willow Lane');
    await expect(review).toContainText('+1 202 555 0123');
    expect(await (await page.request.get(root)).text()).not.toContain(name);
    expect(storage).toEqual([]);
    expect(await page.evaluate(() => JSON.stringify([localStorage, sessionStorage, history.state]))).not.toContain(name);
    await capture(page, info);
    await button(page, 'Confirm').dblclick();
    await expect(page).toHaveURL(root);
    const row = page.getByRole('row').filter({ hasText: name });
    await expect(row).toHaveCount(1);
    await expect(row).not.toContainText('Northwind Works');
    await expect(row).toContainText('9 Willow Lane');
    expect(submitted).toBe(1);
    expect((await page.request.get(draft)).status()).toBe(404);
  });

  test('the create handler and step endpoint reject direct bypasses', async ({ page }) => {
    await signInDirectory(page);
    await start(page);
    const values = { name: 'Not stored', address: '1 First Street', contacts: true, website: 'invalid' };
    const incomplete = await post(page, step, { step: 'contacts', values: { phone: '+123456789' } }, 422);
    expect(incomplete.errors).toHaveProperty('address');
    await post(page, step, { step: 'venue', fields: [], values: {} }, 400);
    const invalid = await post(page, root, { values }, 422);
    expect(invalid.errors).toHaveProperty('website');
    const hidden = await post(page, root, { values: { ...values, contacts: false } }, 422);
    expect(hidden.errors).toHaveProperty('website');
    expect(await (await page.request.get(root)).text()).not.toContain('Not stored');
  });
}

async function capture(page, info) {
  for (const [width, colorScheme] of [[1280, 'light'], [375, 'dark']]) {
    await page.emulateMedia({ colorScheme });
    await page.setViewportSize({ width, height: 900 });
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
    const capture = info.project.name === 'react' ? width === 1280 : width === 375;
    if (capture && process.env.FLINT_TEST_WIZARD_SCREENSHOTS === '1') {
      const file = info.outputPath('wizard.png');
      await page.screenshot({ path: file, animations: 'disabled', fullPage: true });
      await info.attach('wizard', { path: file, contentType: 'image/png' });
      await copyFile(file, new URL('../../../../docs/wizard-' + info.project.name + '.png', import.meta.url));
    }
  }
}

if (persistent) {
  test('restores one staff draft, keeps it on rejection and reconciles a lost confirmation', async ({ page, context }) => {
    await signInDirectory(page);
    const name = 'Harbour Hall';
    const first = await context.newPage();
    await enter(first, name);
    await field(first, 'Website').fill('https://harbour.example.test');
    await button(first, 'Save draft').click();
    await expect(first.getByText('Draft saved.', { exact: true })).toBeVisible();
    const saved = await (await first.request.get(draft)).json();
    expect(saved.step).toBe('contacts');
    expect(saved.values.name).toBe(name);
    expect(Object.keys(saved.values).sort()).toEqual(['address', 'contacts', 'name', 'website']);
    await first.close();
    await page.goto(form);
    await at(page, 'contacts');
    await expect(field(page, 'Website')).toHaveValue('https://harbour.example.test');
    expect(await page.evaluate(() => JSON.stringify([history.state, sessionStorage, localStorage]))).not.toContain(name);
    await post(page, root, { wizardRevision: saved.revision, values: { ...saved.values, name: '' } }, 422);
    expect(await (await page.request.get(draft)).json()).toEqual(saved);
    await button(page, 'Next').click();
    await at(page, '__review');
    let count = 0;
    let inspected = false;
    await page.route('**/demo-venues', async route => {
      if (route.request().method() !== 'POST') return route.continue();
      count++;
      const result = await route.fetch();
      expect(result.status()).toBe(200);
      await route.abort('failed');
    });
    page.on('request', request => { if (request.url().endsWith(draft)) inspected = true; });
    await button(page, 'Confirm').click();
    await expect(page.getByRole('alert')).toContainText('This draft is closed.');
    expect(inspected).toBe(true);
    await expect(button(page, 'Confirm')).toBeDisabled();
    expect(count).toBe(1);
    const done = await (await page.request.get(draft)).json();
    expect(done.revision).not.toBe(saved.revision);
    expect(done.values).toBeUndefined();
    await post(page, draft, saved, 409);
    await post(page, root, { wizardRevision: saved.revision, values: saved.values }, 409);
    expect(await (await page.request.get(root)).text()).toContain(name);
  });

  test('a delayed save cannot replace edits or reopen a draft completed elsewhere', async ({ page, context }) => {
    await signInDirectory(page);
    await enter(page, 'Willow Rooms');
    await field(page, 'Phone').fill('202 555 0174');
    const committed = Promise.withResolvers();
    const release = Promise.withResolvers();
    await page.route('**/create/wizard/draft', async route => {
      if (route.request().method() !== 'POST') return route.continue();
      const response = await route.fetch();
      committed.resolve(response.status());
      await release.promise;
      await route.fulfill({ response });
    });
    await button(page, 'Save draft').click();
    expect(await committed.promise).toBe(200);
    await field(page, 'Phone').fill('202 555 0175');
    const other = await context.newPage();
    try {
      await other.goto(form);
      await at(other, 'contacts');
      await expect(field(other, 'Phone')).toHaveValue('202 555 0174');
      await button(other, 'Next').click();
      await button(other, 'Confirm').click();
      await expect(other).toHaveURL(root);
      await expect(other.getByRole('row').filter({ hasText: 'Willow Rooms' })).toHaveCount(1);
    } finally {
      release.resolve();
      await other.close();
    }
    await expect(page.getByRole('alert')).toContainText('This draft has changed.');
    await expect(field(page, 'Phone')).toHaveValue('202 555 0175');
    await expect(button(page, 'Save draft')).toBeDisabled();
    expect((await (await page.request.get(draft)).json()).values).toBeUndefined();
  });

  test('a rejected older save keeps a new authorized choice', async ({ page }) => {
    await signInDirectory(page);
    await start(page);
    const rejected = Promise.withResolvers();
    const release = Promise.withResolvers();
    await page.route('**/create/wizard/draft', async route => {
      const input = route.request().postDataJSON();
      input.values.owner = '999999999';
      const response = await route.fetch({ postData: JSON.stringify(input) });
      rejected.resolve(response.status());
      await release.promise;
      await route.fulfill({ response });
    }, { times: 1 });
    await button(page, 'Save draft').click();
    expect(await rejected.promise).toBe(422);
    await choose(page);
    const owner = await field(page, 'Owner').inputValue();
    release.resolve();
    await expect(page.getByRole('alert')).toContainText('Save your changes again.');
    await expect(field(page, 'Owner')).toHaveValue(owner);
    await button(page, 'Save draft').click();
    await expect(page.getByText('Draft saved.', { exact: true })).toBeVisible();
    expect((await (await page.request.get(draft)).json()).values.owner).toBe(owner);
    await button(page, 'Next').click();
    await details(page, 'Orchard Pavilion');
    await button(page, 'Next').click();
    await button(page, 'Next').click();
    await button(page, 'Confirm').click();
    await expect(page).toHaveURL(root);
  });

  test('an unavailable owner cannot leak through a step, final validation or resume', async ({ page, browser }) => {
    await signInDirectory(page);
    await start(page);
    await button(page, 'Skip').click();
    await details(page, 'Private owner draft');
    await button(page, 'Save draft').click();
    await expect(page.getByText('Draft saved.', { exact: true })).toBeVisible();
    await grantOrderReports(page, [/resource\.demo-venues\.list$/, /resource\.demo-venues\.create$/]);
    const member = await browser.newContext({ baseURL: new URL(page.url()).origin });
    const reader = await member.newPage();
    const release = Promise.withResolvers();
    try {
      await signInDirectory(reader, 'directory-member@example.test');
      await start(reader);
      expect(await (await reader.request.get(draft)).text()).not.toContain('Private owner draft');
      await choose(reader);
      const owner = await field(reader, 'Owner').inputValue();
      await button(reader, 'Next').click();
      await details(reader, 'Third Avenue');
      await field(reader, 'Add contact details').uncheck();
      await button(reader, 'Next').click();
      await at(reader, '__review');
      const committed = Promise.withResolvers();
      await reader.route('**/create/wizard/draft', async route => {
        const response = await route.fetch();
        committed.resolve(response.status());
        await release.promise;
        await route.fulfill({ response });
      }, { times: 1 });
      await button(reader, 'Save draft').click();
      expect(await committed.promise).toBe(200);
      const saved = await (await reader.request.get(draft)).json();
      expect(String(saved.values.owner)).toBe(owner);
      // Keep another review open to exercise the ordinary final POST as well.
      const other = await member.newPage();
      await other.goto(form);
      await at(other, '__review');
      await expect(other.locator('.flint-wizard-review')).toContainText('Northwind Works');
      await page.getByRole('tab', { name: 'Roles', exact: true }).click();
      const role = page.getByRole('region', { name: 'Roles', exact: true }).getByRole('listitem').filter({ hasText: 'Order reports' });
      await button(role, 'Edit').click();
      await page.getByRole('checkbox', { name: 'resource.demo-sellers.list' }).uncheck();
      await button(page, 'Save').click();
      await expect(button(role, 'Edit')).toBeEnabled();
      await expect.poll(async () => (await (await reader.request.get(draft)).json()).unavailable).toEqual(['owner']);
      const resumed = await (await reader.request.get(draft)).json();
      expect(resumed.revision).toBe(saved.revision);
      expect(resumed.values).not.toHaveProperty('owner');
      expect(resumed.choices.owner).toEqual([]);
      expect(JSON.stringify(resumed)).not.toContain('Northwind Works');
      release.resolve();
      await at(reader, 'owner');
      await expect(field(reader, 'Owner')).toBeFocused();
      await expect(field(reader, 'Owner').locator('option:checked')).toHaveText('No selection');
      await expect(field(reader, 'Owner')).toHaveAttribute('aria-invalid', 'true');
      await expect(field(reader, 'Owner').locator('option')).toHaveText(['Choose an option', 'No selection']);
      await expect(reader.locator('body')).not.toContainText('Northwind Works');
      await expect(reader.getByText('Draft saved.', { exact: true })).toHaveCount(0);
      await button(other, 'Confirm').click();
      await at(other, 'owner');
      await expect(field(other, 'Owner')).toBeFocused();
      await expect(field(other, 'Owner')).not.toContainText('Northwind Works');
      const rejected = await post(reader, root, { values: saved.values, wizardRevision: saved.revision }, 422);
      expect(rejected.errors).toHaveProperty('owner');
      expect(JSON.stringify(rejected)).not.toContain('Northwind Works');
      await post(reader, step, { step: 'owner', values: { owner } }, 422);
      await reader.reload();
      await at(reader, 'owner');
      await expect(reader.locator('body')).not.toContainText('Northwind Works');
      await expect(field(reader, 'Owner')).toBeFocused();
      await button(reader, 'Skip').click();
      await expect(field(reader, 'Venue name')).toHaveValue('Third Avenue');
      await button(reader, 'Next').click();
      await button(reader, 'Confirm').click();
      await expect(reader).toHaveURL(root);
      await expect(reader.getByRole('row').filter({ hasText: 'Third Avenue' })).toHaveCount(1);
      await expect(reader.locator('body')).not.toContainText('Northwind Works');
    } finally {
      release.resolve();
      await member.close();
    }
  });
}
