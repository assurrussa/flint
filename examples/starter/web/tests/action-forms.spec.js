import { fileURLToPath } from 'node:url';
import { expect, test } from '@playwright/test';
import { signInDirectory } from './support.js';

const tickets = '/panel/ticket-desk';
const orders = '/panel/order-desk';
const bulkMove = '/panel/tickets/bulk-actions/move';

function button(scope, name) {
  return scope.getByRole('button', { name, exact: true });
}

function row(page, id) {
  return page.locator('tbody tr').filter({ has: page.getByText('#' + id, { exact: true }) });
}

function shouldCapture(info, client) {
  return process.env.FLINT_TEST_ACTION_SCREENSHOTS === '1' && info.project.name === 'custom-' + client;
}

async function capture(page, info, client) {
  await expect(page.locator('html')).toHaveAttribute('lang', 'en');
  const path = fileURLToPath(new URL('../../docs/starter-actions-' + client + '.png', import.meta.url));
  await page.mouse.move(1, 1);
  await page.screenshot({ path, animations: 'disabled' });
  await info.attach('action-' + client, { path, contentType: 'image/png' });
}

async function readRows(page, desk = tickets) {
  const response = await page.request.get(desk + '/rows');
  expect(response.status()).toBe(200);
  return response.json();
}

async function submit(dialog, name, path, status) {
  const result = dialog.page().waitForResponse(response => response.url().endsWith(path));
  await button(dialog, name).click();
  const response = await result;
  expect(response.status(), path).toBe(status);
  return response.request().postDataJSON();
}

test('reviews three of five tickets, reconciles a conflict and confirms only the remaining two', async ({ page }, info) => {
  await page.setViewportSize({ width: 1350, height: 870 });
  await signInDirectory(page);
  await page.goto(tickets);
  const filter = page.getByRole('combobox', { name: 'Queue', exact: true });
  const sort = page.getByRole('combobox', { name: 'Sort', exact: true });
  await filter.selectOption('inbox');
  await sort.selectOption('desc');
  await button(page, 'Apply').click();
  await page.getByRole('link', { name: 'Next', exact: true }).click();
  await expect(page).toHaveURL(/ticket-desk\?filter=inbox&sort=desc&page=2$/);
  await expect(page.locator('tbody th span')).toHaveText(['#5', '#4', '#3', '#2', '#1']);
  const all = page.getByRole('checkbox', { name: 'Select all on this page' });
  await all.check();
  const name = 'Move 3 of 5';
  await button(page, name).click();
  const dialog = page.getByRole('dialog', { name: 'Move selected tickets?' });
  for (const id of [4, 3, 1]) await expect(dialog.getByText('#' + id, { exact: true })).toBeVisible();
  await dialog.getByText('Skipped 2').click();
  await expect(dialog.getByText('Closed tickets cannot be moved.', { exact: false })).toHaveCount(2);
  const queue = dialog.getByLabel('Queue');
  await queue.selectOption('billing');
  if (shouldCapture(info, 'react')) await capture(page, info, 'react');

  // A second operator moves #4 out of the inbox, leaving the original confirmation stale.
  const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
  const concurrent = await page.request.post('/panel/tickets/4/actions/move', {
    headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token },
    data: { revision: '1', values: { queue: 'support' }, confirmed: true },
  });
  expect(concurrent.status()).toBe(200);
  const writes = [];
  page.on('request', request => {
    if (request.url().endsWith(bulkMove)) writes.push(request.postDataJSON());
  });
  const previous = await submit(dialog, name, bulkMove, 409);
  expect(previous.records.map(record => record.id).sort()).toEqual(['1', '3', '4']);
  await expect(dialog.getByRole('alert')).toContainText('The selection changed.');
  await expect(dialog).toContainText('Available now: 2');
  await expect(queue).toHaveValue('billing');
  await expect(dialog.getByText('#4', { exact: true })).toHaveCount(0);
  const before = await readRows(page);
  expect(before.rows.map(item => item.state)).toEqual(['inbox', 'inbox', 'inbox', 'support', 'inbox']);
  expect(writes).toHaveLength(1);
  const current = await submit(dialog, /^Move 2/, bulkMove, 200);
  expect(current.records.map(record => record.id).sort()).toEqual(['1', '3']);
  expect(current.values.queue).toBe('billing');
  await expect(dialog).toHaveCount(0);
  await expect(all).toBeFocused();
  await expect(all).not.toBeChecked();
  await expect(page).toHaveURL(/ticket-desk\?filter=inbox&sort=desc&page=2$/);
  await expect(filter).toHaveValue('inbox');
  await expect(sort).toHaveValue('desc');
  await expect(page.locator('tbody th span')).toHaveText(['#5', '#2']);
  const after = await readRows(page);
  expect(after.rows.map(item => item.state)).toEqual(['billing', 'inbox', 'billing', 'support', 'inbox']);
  expect(writes).toHaveLength(2);
});

test('retries only the table read when a single move succeeded and refresh failed', async ({ page }) => {
  await signInDirectory(page);
  await page.goto(tickets + '?sort=desc');
  const path = '/panel/tickets/10/actions/move';
  let writes = 0;
  page.on('request', request => { if (request.url().endsWith(path)) writes++; });
  await button(row(page, 10), 'Move').click();
  const dialog = page.getByRole('dialog', { name: 'Move selected tickets?' });
  await dialog.getByLabel('Queue').selectOption('support');
  await page.route(url => url.pathname === tickets + '/rows', route => route.fulfill({ status: 503 }), { times: 1 });
  await submit(dialog, 'Move', path, 200);
  await button(page, 'Refresh list').click();
  await expect(row(page, 10)).toContainText('Support');
  expect(writes).toBe(1);
});

test('checks an uncertain result before moving exactly three of five tickets', async ({ page }) => {
  await signInDirectory(page);
  await page.goto(tickets + '?sort=desc');
  const all = page.getByRole('checkbox', { name: 'Select all on this page' });
  await all.check();
  const move = button(page, 'Move 3 of 5');
  const dialog = page.getByRole('dialog', { name: 'Move selected tickets?' });
  await button(row(page, 8), 'Move').click();
  await dialog.getByLabel('Queue').selectOption('billing');
  await page.route('**/tickets/8/actions/move', route => route.abort(), { times: 1 });
  await button(dialog, 'Move').click();
  await expect(move).toBeDisabled();
  await button(row(page, 8), 'Refresh list').click();
  await expect(move).toBeEnabled();
  await expect(row(page, 8)).toContainText('Inbox');

  await page.setViewportSize({ width: 1250, height: 420 });
  await page.evaluate(() => window.scrollTo(0, 80));
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(80);
  const writes = [];
  page.on('request', request => {
    if (request.url().endsWith(bulkMove)) writes.push(request.postDataJSON());
  });
  await move.click();
  await dialog.getByLabel('Queue').selectOption('billing');
  const result = page.waitForResponse(response => response.url().endsWith(bulkMove));
  await button(dialog, 'Move 3 of 5').evaluate(element => { element.click(); element.click(); });
  expect((await result).status()).toBe(200);
  await expect(dialog).toHaveCount(0);
  await expect(all).toBeFocused();
  expect(await page.evaluate(() => window.scrollY)).toBe(80);
  expect(writes).toHaveLength(1);
  expect(writes[0].records.map(record => record.id)).toEqual(['10', '8', '6']);
  const after = await page.request.get(tickets + '/rows?sort=desc');
  expect((await after.json()).rows.map(item => item.state)).toEqual(['billing', 'inbox', 'billing', 'inbox', 'billing']);
});

test('validates the original cancellation form in Russian on a phone', async ({ page }, info) => {
  await signInDirectory(page);
  await page.goto(orders);
  if (shouldCapture(info, 'vue')) {
    await page.setViewportSize({ width: 390, height: 844 });
    await button(row(page, 1), 'Cancel order').click();
    const preview = page.getByRole('dialog', { name: 'Cancel selected orders?' });
    await preview.getByLabel('Reason').selectOption('other');
    await preview.getByLabel('Comment').fill('The customer rescheduled delivery.');
    await capture(page, info, 'vue');
    await page.keyboard.press('Escape');
    await expect(preview).toHaveCount(0);
    await page.setViewportSize({ width: 1350, height: 870 });
  }
  await page.locator('.flint-locale summary').click();
  await button(page, 'Русский').click();
  await expect(page.locator('html')).toHaveAttribute('lang', 'ru');
  await page.setViewportSize({ width: 390, height: 844 });
  const action = 'Отменить заказ';
  const path = '/panel/demo-orders/1/actions/cancel';
  await button(row(page, 1), action).click();
  const dialog = page.getByRole('dialog', { name: 'Отменить выбранные заказы?' });
  await expect(dialog.getByText('#1', { exact: true })).toBeVisible();
  const reason = dialog.getByLabel('Причина');
  const comment = dialog.getByLabel('Комментарий');
  await reason.selectOption('stock');
  await expect(comment).toHaveCount(0);
  await reason.selectOption('other');
  await expect(comment).toHaveAttribute('aria-required', 'true');
  await submit(dialog, action, path, 422);
  await expect(comment).toHaveAttribute('aria-invalid', 'true');
  await expect(comment).toBeFocused();
  await expect(reason).toHaveValue('other');
  await comment.fill('Покупатель перенёс доставку.');
  await expect.poll(() => dialog.evaluate(element => element.scrollWidth - element.clientWidth)).toBe(0);
  const payload = await submit(dialog, action, path, 200);
  expect(payload.values).toMatchObject({ reason: 'other', comment: 'Покупатель перенёс доставку.' });
  await expect(row(page, 1)).toContainText('Отменён');
  await expect(button(row(page, 1), action)).toBeDisabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  expect((await readRows(page, orders)).rows[0].state).toBe('cancelled');
  await page.setViewportSize({ width: 1350, height: 870 });
  await page.locator('.flint-locale summary').click();
  await button(page, 'English').click();
  await expect(page.locator('html')).toHaveAttribute('lang', 'en');
});

test('revokes a live operator grant before confirmation and prevents a second submission', async ({ page, browser }) => {
  test.setTimeout(60_000);
  await signInDirectory(page);
  await page.goto('/panel/access');
  await button(page, 'Create role').click();
  await page.getByLabel('Role ID').fill('support');
  await page.getByLabel('Role name').fill('Ticket operator');
  const grant = permission => page.getByRole('checkbox', { name: permission });
  await grant('resource.tickets.list').check();
  await grant('resource.tickets.update').check();
  await grant('tickets.move').check();
  await button(page, 'Save').click();
  await expect(page.getByText('Ticket operator').first()).toBeVisible();
  await page.getByRole('tab', { name: 'Members' }).click();
  await page.getByLabel('Member namespace', { exact: true }).fill('flint-admin');
  await page.getByLabel('Member subject', { exact: true }).fill('2');
  await button(page, 'Add member').click();
  await expect(page.getByRole('region', { name: 'Members' }).getByText('flint-admin/2')).toBeVisible();
  await page.getByRole('tab', { name: 'Assignments' }).click();
  await page.getByLabel('Member', { exact: true }).selectOption({ label: 'flint-admin/2' });
  await page.getByLabel('Role', { exact: true }).selectOption('support');
  await page.getByLabel('Scope', { exact: true }).selectOption('panel');
  await button(page, 'Assign role').click();
  await expect(page.getByRole('region', { name: 'Assigned roles' }).getByText('Ticket operator · Entire panel')).toBeVisible();

  const operator = await browser.newPage({ baseURL: new URL(page.url()).origin });
  try {
    await signInDirectory(operator, 'directory-member@example.test');
    await operator.goto(tickets);
    const before = await readRows(operator);
    await button(row(operator, 1), 'Move').click();
    const dialog = operator.getByRole('dialog', { name: 'Move selected tickets?' });
    await dialog.getByLabel('Queue').selectOption('support');

    await page.getByRole('tab', { name: 'Roles' }).click();
    const role = page.getByRole('listitem').filter({ has: page.getByText('support', { exact: true }) });
    await button(role, 'Edit').click();
    await grant('tickets.move').uncheck();
    await button(page, 'Save').click();
    await expect.poll(async () => (await readRows(operator)).action).toBeNull();
    await submit(dialog, 'Move', '/panel/tickets/1/actions/move', 403);
    await expect(dialog).toHaveCount(0);
    await expect(button(operator, 'Move')).toHaveCount(0);
    expect((await readRows(page)).rows).toEqual(before.rows);
  } finally {
    await operator.close();
  }
});
