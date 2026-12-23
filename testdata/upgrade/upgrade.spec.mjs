import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { expect, test } from '@playwright/test';
import { field, grantOrderReports, readRows, signInDirectory } from './support.js';

const matrix = process.env.UPGRADE_STAGE === 'matrix';
const install = matrix || process.env.UPGRADE_STAGE === 'install';
const products = '/panel/demo-products';
const original = 'UPGRADE LAMP';
const photo = readFileSync(new URL('./signal-lamp.png', import.meta.url));
const button = (scope, name) => scope.getByRole('button', { name, exact: true });
const title = page => field(page, 'Product');
const product = (page, name) => page.getByRole('row').filter({ has: page.getByRole('cell', { name, exact: true }) });

async function headers(page) {
  const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
  return { Accept: 'application/json', 'X-CSRF-TOKEN': token };
}

async function create(page, name) {
  const response = await page.request.post(products, {
    headers: await headers(page), data: { values: { name, seller: '1', price: '12010' } },
  });
  expect(response.status()).toBe(200);
  await page.goto(products);
  await expect(product(page, name)).toBeVisible();
}

async function assignGuideRole(page) {
  await page.goto('/panel/access');
  await button(page, 'Create role').click();
  await page.getByLabel('Role ID').fill('shop-guide');
  await page.getByLabel('Role name').fill('Guide reader');
  await page.getByRole('checkbox', { name: /appearance\.update$/ }).check();
  await button(page, 'Save').click();
  await expect(page.getByText('Guide reader').first()).toBeVisible();
  await page.getByRole('tab', { name: 'Members' }).click();
  await page.getByLabel('Member namespace', { exact: true }).fill('flint-admin');
  await page.getByLabel('Member subject', { exact: true }).fill('2');
  await button(page, 'Add member').click();
  await expect(page.getByRole('region', { name: 'Members', exact: true }).getByText('flint-admin/2', { exact: true })).toBeVisible();
  await page.getByRole('tab', { name: 'Assignments' }).click();
  await page.getByLabel('Member', { exact: true }).selectOption({ label: 'flint-admin/2' });
  await page.getByLabel('Role', { exact: true }).selectOption('shop-guide');
  await page.getByLabel('Scope', { exact: true }).selectOption('panel');
  await button(page, 'Assign role').click();
  await expect(page.getByRole('region', { name: 'Assigned roles' })).toContainText('Guide reader');
}

async function checkCustomField(page, initial = install) {
  const categories = '/panel/shop-categories';
  await page.goto(categories);
  await expect(product(page, 'Other team')).toHaveCount(0);
  await expect(product(page, 'Restricted')).toHaveCount(0);
  const current = initial ? 'Office' : 'OFFICE SUPPLIES';
  await product(page, current).getByRole('link', { name: 'Edit', exact: true }).click();
  const code = page.locator('[data-catalog-code]');
  await expect(code).toHaveValue(current);
  const updated = initial ? 'Office supplies' : 'Office goods';
  await code.fill(updated);
  await expect(code).toHaveValue(updated.toUpperCase());
  await button(page, 'Save').click();
  await expect(page).toHaveURL(/\/panel\/shop-categories$/);
  await page.reload();
  await expect(product(page, updated.toUpperCase())).toBeVisible();
}

async function queueCSV(page) {
  await page.goto('/panel/demo-orders?filter.fulfillment=pickup');
  await button(page, 'Export').click();
  const queued = page.waitForResponse(response => response.request().method() === 'POST'
    && new URL(response.url()).pathname === '/panel/demo-orders/export/queue');
  await button(page.getByRole('form', { name: 'Export' }), 'Queue CSV').click();
  const response = await queued;
  expect(response.status()).toBe(202);
  return (await response.json()).id;
}

async function checkQueue(page, initial = install) {
  if (initial) await queueCSV(page);
  await page.goto('/panel/operations');
  await expect(page.locator('li[data-operation-id]')).toHaveAttribute('data-status', 'queued');
}

async function installProduct(page) {
  await create(page, 'BEFORE PHOTO');
  await button(page, 'Customize view').click();
  const saved = page.waitForResponse(res => res.url().endsWith('/settings/workspace')
    && res.request().method() === 'POST' && res.request().postDataJSON().key === 'grid:demo-products');
  await page.getByRole('dialog', { name: 'Customize view' })
    .getByRole('combobox', { name: 'Density' }).selectOption('spacious');
  expect((await saved).status()).toBe(200);
  await button(page, 'Done').click();

  await product(page, 'BEFORE PHOTO').getByRole('link', { name: 'Edit', exact: true }).click();
  await title(page).fill(original);
  await expect(title(page)).toHaveValue(original);
  await field(page, 'Price').fill('12020');
  await page.getByLabel('Product photo', { exact: true }).setInputFiles({
    name: 'lamp.png', mimeType: 'image/png', buffer: photo,
  });
  await page.locator('[data-flint-save]').click();
  await expect(page).toHaveURL(/\/panel\/demo-products$/);
}

async function checkProduct(page) {
  await page.goto(products);
  await expect(page.locator('.datagrid-scroll')).toHaveAttribute('data-density', 'spacious');
  const row = product(page, original);
  await button(row, 'View').click();
  const detail = page.locator('.flint-record-detail[open]');
  await detail.getByRole('tab', { name: 'History' }).click();
  await expect(detail.getByText('Record created', { exact: true })).toBeVisible();
  await button(detail, 'Compare').click();
  const comparison = detail.getByRole('region', { name: 'Version comparison' });
  await expect(comparison.locator('del')).toContainText(['120.10']);
  await expect(comparison.locator('ins')).toContainText(['120.20']);
  await page.goto(products);
  const edit = product(page, original).getByRole('link', { name: 'Edit', exact: true });
  const href = await edit.getAttribute('href');
  await edit.click();
  await expect(title(page)).toHaveValue(original);
  await expect(field(page, 'Price')).toHaveValue('12020');
  const image = page.getByRole('img', { name: 'Product photo', exact: true });
  await expect(image).toBeVisible();
  const url = await image.getAttribute('src');
  const download = await page.request.get(url);
  expect(download.status()).toBe(200);
  expect((await download.body()).equals(photo)).toBe(true);
  return { href, url };
}

async function checkMember(browser, baseURL, { href, url }) {
  const member = await browser.newPage({ baseURL });
  try {
    await signInDirectory(member, 'directory-member@example.test');
    await member.goto('/panel/guide');
    await expect(member.getByText('Names use uppercase.')).toBeVisible();
    await expect(member.locator('html')).toHaveAttribute('data-shop', 'existing');
    expect((await member.request.get('/panel/access/administrators')).status()).toBe(403);
    expect((await member.request.get(href)).status()).toBe(404);
    expect((await member.request.get(url)).status()).toBe(403);
    const write = await member.request.post(products, {
      headers: await headers(member), data: { values: { name: 'BLOCKED', seller: '1', price: '1' } },
    });
    expect(write.status()).toBe(403);
  } finally {
    await member.close();
  }
}

async function saveName(page, status) {
  const response = page.waitForResponse(res => res.url().endsWith('/sections/name') && res.request().method() === 'PATCH');
  await page.locator('[data-section-key="name"]').getByRole('button', { name: /^Save / }).click();
  expect((await response).status()).toBe(status);
}

async function draftTabs(page, href) {
  const other = await page.context().newPage();
  await other.goto(href);
  await title(other).fill('NEW VALUE');
  await title(page).fill('MY DRAFT');
  await field(page, 'Price').fill('19000');
  return other;
}

async function conflict(page, other) {
  await saveName(other, 200);
  await saveName(page, 409);
  const comparison = page.locator('[data-section-key="name"]').getByRole('alert');
  await expect(comparison).toContainText('NEW VALUE');
  await expect(comparison).toContainText('MY DRAFT');
  await button(comparison, 'Use current values').click();
  await expect(title(page)).toHaveValue('NEW VALUE');
  await expect(field(page, 'Price')).toHaveValue('19000');
  await other.reload();
  await expect(title(other)).toHaveValue('NEW VALUE');
  await expect(field(other, 'Price')).toHaveValue('12020');
  await create(other, 'AFTER UPGRADE');
}

// The Python runner owns processes and databases. Acknowledge each step only
// when its assertions pass. No page navigation or cookie transfer at cutover.
async function checkpoint(step) {
  const path = join(process.env.UPGRADE_SIGNALS, step);
  writeFileSync(path, '', { flag: 'wx' });
  await expect.poll(() => existsSync(path + '.done'), { timeout: 90_000 }).toBe(true);
}

async function starterFields(page, first = false) {
  if (!process.env.UPGRADE_FIELDS) return;
  await page.goto('/panel/ui-gallery');
  await expect(page.locator('#gallery-multi')).toHaveAttribute('aria-autocomplete', 'list');
  await expect(page.locator('#gallery-simple')).toHaveAttribute('aria-autocomplete', 'none');
  await expect(page.getByRole('radio', { name: '3 out of 5' })).toHaveAttribute('aria-checked', 'true');
  await expect(page.locator('#gallery-remote')).toBeVisible();
  await expect(page.locator('#gallery-field-summary-limit')).toContainText('300 left');
  await page.goto(products);
  await product(page, 'NEW VALUE').getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(title(page)).toHaveValue('NEW VALUE');
  const language = page.locator('form#flint-page-editor .flint-record-language select');
  await language.selectOption('en');
  const translation = page.locator('input[id$="field-name_en"]:visible');
  if (first) {
    await expect(translation).toHaveValue('Translated lamp');
    await translation.fill('Edited lamp');
    await saveName(page, 200);
    await page.reload();
    await language.selectOption('en');
  }
  await expect(translation).toHaveValue('Edited lamp');
  await language.selectOption('ru');
  await expect(title(page)).toHaveValue('NEW VALUE');
  await page.goto('/panel/demo-clients');
  const client = page.getByRole('row').filter({ hasText: 'Alex Morgan' });
  await client.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(page.locator('[data-inline-section="car"]')).toContainText('Hyundai Santa Fe 2013');
  const quality = page.locator('[data-inline-section="quality"]').getByRole('radio', { name: '4 out of 5' });
  if (first) {
    await button(page, 'Edit Note').click();
    await field(page, 'Note').fill('Keep this note after restore');
    const note = page.waitForResponse(r => r.url().endsWith('/sections/note') && r.request().method() === 'PATCH');
    await button(page, 'Save Note').click();
    expect((await note).status()).toBe(200);
    await expect(page.locator('[data-inline-section="note"]')).toContainText('Keep this note after restore');
    await quality.click();
    const dialog = page.getByRole('dialog', { name: 'Rate 4?' });
    await expect(dialog).toContainText('This rating is final.');
    const response = page.waitForResponse(r => r.url().endsWith('/sections/quality') && r.request().method() === 'PATCH');
    await button(dialog, 'Confirm rating').click();
    expect((await response).status()).toBe(200);
    await expect(quality).toBeDisabled();
    await page.reload();
  }
  await expect(quality).toHaveAttribute('aria-checked', 'true');
  await expect(quality).toBeDisabled();
  await expect(page.locator('[data-inline-section="note"]')).toContainText('Keep this note after restore');
  await page.goto('/panel/posts');
  const article = page.getByRole('row').filter({ hasText: 'Upgrade article' });
  await article.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(page.getByRole('textbox', { name: 'Body', exact: true })).toHaveValue('Body before tagging');
  await expect(button(page, 'Remove Upgrade label')).toBeVisible();
  const summary = page.getByPlaceholder('Write a short introduction');
  if (first) {
    await summary.fill('Saved after upgrade');
    const tags = page.getByRole('combobox', { name: 'Tags on save', exact: true });
    await tags.fill('Form label');
    await tags.press('Enter');
    await expect(button(page, 'Remove Form label')).toBeVisible();
    await button(page, 'Save changes').click();
    await article.getByRole('link', { name: 'Edit', exact: true }).click();
  }
  await expect(summary).toHaveValue('Saved after upgrade');
  await expect(button(page, 'Remove Form label')).toBeVisible();
  await expect(button(page, 'Remove Upgrade label')).toBeVisible();
  const catalog = await page.request.get('/panel/posts/tags');
  expect(catalog.ok()).toBeTruthy();
  expect((await catalog.json()).choices.map(choice => choice.label).sort()).toEqual(['Form label', 'Upgrade label']);

  if (!process.env.UPGRADE_MCP) return;
  await page.goto('/panel/settings/mcp-keys');
  await expect(page.getByRole('heading', { name: 'Legacy inventory' })).toBeVisible();
  const { props: { mcpKeys } } = JSON.parse(await page.locator('script[data-page]').first().textContent());
  const key = mcpKeys.keys.find(item => item.name === 'Legacy inventory');
  expect(key.proposeUpdate).toEqual({ 'demo-products': ['price'] });
  expect(mcpKeys.resources.find(item => item.key === 'demo-products').directUpdate).toContain('name');
  await page.goto('/panel/settings/mcp-clients');
  const { props: { mcpClients } } = JSON.parse(await page.locator('script[data-page]').first().textContent());
  const grant = mcpClients.grants.find(item => item.clientId === 'inventory');
  expect(grant).not.toHaveProperty('proposeUpdate');
  for (const access of [key, grant]) {
    expect(access).toMatchObject({ status: 'active', resources: ['demo-products'] });
    expect(Date.parse(access.expiresAt) - Date.parse(access.createdAt)).toBe(30 * 86400000);
    for (const operation of ['summary', 'proposeCreate', 'directCreate', 'directUpdate', 'bulkUpdate', 'queueUpdate']) {
      expect(access).not.toHaveProperty(operation);
    }
  }
}

async function optionalData(browser, baseURL) {
  await checkpoint('enable-extras');
  const page = await browser.newPage({ baseURL });
  const form = '/panel/demo-venues/create';
  const draft = form + '/wizard/draft';
  const analytics = '/panel/analytics';
  const at = key => expect(page.locator('form[data-wizard]')).toHaveAttribute('data-wizard', key);
  async function report() {
    await page.goto(analytics);
    await expect(page.getByRole('region', { name: 'Views' }).locator('strong')).toHaveText('42');
    await expect(page.getByText('/signal-lamps', { exact: true })).toBeVisible();
  }
  try {
    await signInDirectory(page);
    await starterFields(page, true);
    await report();
    await page.goto(form);
    await at('owner');
    await button(page, 'Skip').click();
    await field(page, 'Venue name').fill('Canal Hall');
    await field(page, 'Address').fill('8 Wharf Road');
    await button(page, 'Next').click();
    await at('contacts');
    await field(page, 'Website').fill('https://venue.example');
    await button(page, 'Save draft').click();
    await expect(page.getByText('Draft saved.', { exact: true })).toBeVisible();
    const saved = await (await page.request.get(draft)).json();
    expect(saved.step).toBe('contacts');
    expect(saved.values.name).toBe('Canal Hall');
    await checkpoint('disable-extras');
    await page.goto(form);
    await at('owner');
    await expect(button(page, 'Save draft')).toHaveCount(0);
    await expect(page.getByRole('link', { name: 'Analytics' })).toHaveCount(0);
    const disabled = [analytics, draft];
    if (process.env.UPGRADE_FIELDS) disabled.push('/panel/posts/tags', '/panel/demo-clients');
    if (process.env.UPGRADE_MCP) disabled.push('/panel/settings/mcp-keys', '/panel/settings/mcp-clients');
    for (const path of disabled) {
      const response = await page.request.get(path, { maxRedirects: 0 });
      expect([403, 404]).toContain(response.status());
      expect(await response.text()).not.toMatch(/signal-lamps|Canal Hall|Upgrade label|Private draft|Legacy inventory/);
    }

    for (const step of ['resume-extras', 'recover-extras']) {
      await checkpoint(step);
      await starterFields(page);
      await report();
      await page.goto(form);
      await at('contacts');
      await expect(field(page, 'Website')).toHaveValue('https://venue.example');
      expect(await (await page.request.get(draft)).json()).toEqual(saved);
      await button(page, 'Back').click();
      await expect(field(page, 'Venue name')).toHaveValue('Canal Hall');
      await expect(field(page, 'Address')).toHaveValue('8 Wharf Road');
    }
  } finally {
    await page.close();
  }
}

async function download(page) {
  await page.goto('/panel/operations');
  const row = page.locator('li[data-operation-id]');
  await expect(row).toHaveAttribute('data-status', 'ready');
  const link = row.getByRole('link', { name: 'Download CSV', exact: true });
  const pending = page.waitForEvent('download');
  await link.click();
  const file = await pending;
  expect(file.suggestedFilename()).toBe('demo-orders.csv');
  expect(readRows(await file.path(), 'csv')).toEqual([
    ['id', 'status', 'fulfillment', 'total'], ['1', 'draft', 'pickup', '360000'],
  ]);
  return link.getAttribute('href');
}

async function revoke(owner, browser, baseURL, ownerURL) {
  await grantOrderReports(owner);
  const member = await browser.newPage({ baseURL });
  const options = { headers: { Accept: 'application/json' }, maxRedirects: 0 };
  try {
    await signInDirectory(member, 'directory-member@example.test');
    expect((await member.request.get(ownerURL, options)).status()).toBe(404);
    await queueCSV(member);
    await checkpoint('member');
    const url = await download(member);
    expect((await owner.request.get(url, options)).status()).toBe(404);
    const queued = await queueCSV(member);
    const role = owner.getByRole('region', { name: 'Assigned roles' }).getByRole('listitem')
      .filter({ hasText: 'Order reports · Entire panel' });
    await button(role, 'Revoke role').click();
    await button(owner.getByRole('dialog'), 'Revoke role').click();
    await expect(role).toHaveCount(0);
    await expect.poll(async () => (await member.request.get(url, options)).status()).toBe(403);
    await checkpoint('revoked');
    await member.goto('/panel/operations');
    const failed = member.locator(`li[data-operation-id="${queued}"]`);
    await expect(failed).toHaveAttribute('data-status', 'failed');
    await expect(failed.getByRole('link')).toHaveCount(0);
  } finally {
    await member.close();
  }
}

async function switchAccount(page, owner) {
  await title(page).fill('PRIVATE DRAFT');
  await owner.goto('/panel');
  await owner.locator('.flint-account summary').click();
  await button(owner, 'Sign out').click();
  await expect(owner).toHaveURL(/\/panel\/login/);
  const writes = [];
  page.on('response', res => {
    if (res.request().method() === 'PATCH') writes.push(res);
  });
  page.on('dialog', dialog => dialog.accept());
  await saveName(page, 419);
  await expect(page).toHaveURL(/\/panel\/login/);
  expect(writes[0].headers()['x-flint-csrf-recovery']).toBe('session-changed');
  let replayed = false;
  page.context().on('request', request => {
    const sent = request.url() + '\n' + (request.postData() ?? '');
    replayed ||= /(?:PRIVATE|MY)(?: |\+|%20)DRAFT|\b19000\b/.test(sent);
  });
  await signInDirectory(page, 'directory-member@example.test');
  const leaked = () => page.evaluate(() => /PRIVATE DRAFT|MY DRAFT|\b19000\b/.test(JSON.stringify([
    document.body.innerText, [...document.querySelectorAll('input, textarea')].map(input => input.value),
    localStorage, sessionStorage, history.state,
  ])));
  expect(await leaked()).toBe(false);
  await page.goto('/panel/guide');
  await expect(page.getByText('Names use uppercase.')).toBeVisible();
  expect(writes).toHaveLength(1);
  expect(replayed).toBe(false);
  expect(await leaked()).toBe(false);
}

async function rehearse(page, browser, baseURL, links) {
  const other = await draftTabs(page, links.href);
  await checkpoint('upgrade');
  const owner = await page.context().newPage();
  await checkQueue(owner, false);
  await checkCustomField(owner, false);
  await checkMember(browser, baseURL, await checkProduct(owner));
  await conflict(page, other);
  await other.close();
  await checkpoint('worker');
  const url = await download(owner);
  await checkpoint('redelivery');
  expect(await download(owner)).toBe(url);
  await revoke(owner, browser, baseURL, url);
  await switchAccount(page, owner);
  await owner.close();
  if (process.env.UPGRADE_EXTRAS) await optionalData(browser, baseURL);
  await checkpoint('restore');
  const restored = await browser.newPage({ baseURL });
  try {
    await signInDirectory(restored);
    await checkQueue(restored, false);
    await checkCustomField(restored, false);
    await checkMember(browser, baseURL, await checkProduct(restored));
    await checkpoint('restored-worker');
    await download(restored);
    await checkpoint('verified');
  } finally {
    await restored.close();
  }
}

test(process.env.UPGRADE_STAGE + ' an existing shop', async ({ page, browser, baseURL }) => {
  await signInDirectory(page);
  if (install) {
    await assignGuideRole(page);
    await installProduct(page);
  }
  await checkQueue(page);
  await checkCustomField(page);
  const links = await checkProduct(page);
  await checkMember(browser, baseURL, links);
  if (matrix) await rehearse(page, browser, baseURL, links);
  else if (!install) await conflict(page, await draftTabs(page, links.href));
});
