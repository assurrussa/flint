import { expect, test } from '@playwright/test';
import { fulfillModified, signInDirectory } from './support.js';

const orders = '/panel/demo-orders';

function button(scope, name) {
  return scope.getByRole('button', { name, exact: true });
}

function row(page, amount) {
  return page.getByRole('row').filter({ hasText: amount });
}

async function capture(page, info, name) {
  const path = info.outputPath(name + '.png');
  await page.mouse.move(1, 1);
  const dismiss = page.getByRole('button', { name: /^(Close notification|Закрыть уведомление)$/ });
  while (await dismiss.count()) await dismiss.first().click({ timeout: 2_000 });
  await expect(page.locator('.flint-notification')).toHaveCount(0);
  await page.screenshot({ path, animations: 'disabled' });
  await info.attach(name, { path, contentType: 'image/png' });
}

async function confirm(page, scope, name) {
  await button(scope, name).click();
  // The detail dialog still has a button with the same name while the
  // confirmation component loads. Only the action dialog can submit it.
  await button(page.locator('.flint-action-dialog:modal'), name).click();
}

async function post(page, path, data, expected = 200) {
  const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
  const headers = { Accept: 'application/json', 'X-CSRF-TOKEN': token };
  const response = await page.request.post(path, { headers, data });
  expect(response.status(), path).toBe(expected);
}

async function createDraft(page, count) {
  await post(page, orders, {
    values: { seller: '1', fulfillment: 'pickup' },
    repeaters: { items: [{ values: { product: '2', quantity: String(count) }, expected: { price: '20000' } }] },
  });
}

// The fresh catalogue has one draft. Add nine more with distinct totals.
async function prepareSelection(page) {
  for (let count = 1; count <= 9; count++) await createDraft(page, count);
  await post(page, orders + '/bulk-actions/confirm', {
    records: ['2', '3'].map(id => ({ id, revision: '1' })), confirmed: true,
  });
  await page.reload();
}

test('handles row, detail and bulk order actions with conflicts and cancellation', async ({ page }, info) => {
  test.setTimeout(60_000);
  await page.setViewportSize({ width: 1350, height: 870 });
  await signInDirectory(page);
  await page.goto(orders);
  await prepareSelection(page);
  const first = row(page, '3,600.00');
  await expect(first.locator('[data-tone="neutral"]')).toHaveText('Draft');
  await button(first, 'Row actions').click();
  const menu = page.locator('.flint-list-popover:popover-open');
  await expect(button(menu, 'Start processing')).toBeDisabled();
  await expect(button(menu, 'Start processing')).toHaveAttribute('title', /Only confirmed orders/);
  await capture(page, info, 'row-actions');
  await confirm(page, menu, 'Confirm order');
  await expect(first.locator('[data-tone="info"]')).toHaveText('Confirmed');
  await expect(first.getByRole('link', { name: 'Edit' })).toHaveCount(0);

  await button(first, 'View').click();
  const details = page.locator('.flint-record-detail[open]');
  await expect(details).toContainText('Desk Mat');
  await expect(button(details, 'Confirm order')).toBeDisabled();
  await confirm(page, details, 'Start processing');
  await expect(details.locator('[data-tone="warning"]')).toHaveText('Processing');
  await capture(page, info, 'processing');
  await confirm(page, details, 'Complete order');
  await expect(details.locator('[data-tone="success"]')).toHaveText('Completed');
  await expect(button(details, 'Cancel order')).toBeDisabled();
  await page.keyboard.press('Escape');
  await expect(first.locator('[data-tone="success"]')).toHaveText('Completed');

  const all = page.getByRole('checkbox', { name: 'Select all on this page' });
  const bulk = page.locator('.flint-list-bulk');
  const statuses = page.getByRole('navigation', { name: 'Status', exact: true });
  const records = page.getByRole('checkbox', { name: /^Select record / });
  await statuses.getByRole('link', { name: 'Confirmed' }).click();
  // The unfiltered page already has two Confirmed badges. Wait for the
  // filtered rows before selecting everything on the page.
  await expect(page).toHaveURL(orders + '?filter.status=confirmed');
  await expect(records).toHaveCount(2);
  await expect(page.locator('.flint-record-badge[data-tone="info"]')).toHaveCount(2);
  await all.check();
  await expect(bulk).toContainText('Selected: 2');
  await statuses.getByRole('link', { name: 'All', exact: true }).click();
  await expect(page).toHaveURL(orders);
  await expect(records).toHaveCount(10);
  await expect(first).toBeVisible();
  await expect(bulk).toHaveCount(0);
  await expect(all).not.toBeChecked();
  await all.check();
  await expect(button(bulk, 'Confirm order 7 of 10')).toBeVisible();
  await capture(page, info, 'bulk');
  const submitted = page.waitForRequest(request => request.url().endsWith('/bulk-actions/confirm'));
  await confirm(page, bulk, 'Confirm order 7 of 10');
  const payload = (await submitted).postDataJSON();
  expect(payload.records.map(record => Number(record.id)).sort((a, b) => a - b)).toEqual([4, 5, 6, 7, 8, 9, 10]);
  await expect(page.locator('.flint-record-badge[data-tone="info"]')).toHaveCount(9);
  await expect(all).not.toBeChecked();

  // Another operator processes the last order while the selection is awaiting confirmation.
  await all.check();
  const process = 'Start processing 9 of 10';
  await button(bulk, process).click();
  await post(page, orders + '/10/actions/process', { revision: '2', confirmed: true });
  const raced = page.waitForResponse(response => response.url().endsWith('/bulk-actions/process'));
  await button(page.locator(':modal'), process).click();
  expect((await raced).status()).toBe(409);
  await expect(page.locator('.flint-record-badge[data-tone="warning"]')).toHaveCount(1);
  await expect(page.locator('.flint-record-badge[data-tone="info"]')).toHaveCount(8);
  const review = page.locator('.flint-action-dialog[open]');
  await expect(review.locator('.flint-conflict')).toContainText('The selection changed.');
  await expect(button(review, 'Start processing 8 of 9')).toBeVisible();
  await review.getByText('Skipped 1', { exact: true }).click();
  await expect(review.locator('details[open]')).toContainText('#10');
  await button(review, 'Close').click();

  await all.check();
  await button(bulk, 'Cancel order 9 of 10').click();
  const dialog = page.locator('.flint-action-dialog[open]');
  const reason = dialog.getByLabel('Reason');
  const comment = dialog.getByLabel('Comment');
  await reason.selectOption({ label: 'Other' });
  await expect(comment).toBeVisible();
  await expect(comment).toHaveAttribute('aria-required', 'true');
  await button(dialog, 'Cancel order 9 of 10').click();
  await expect(comment).toHaveAttribute('aria-invalid', 'true');
  await expect(comment).toBeFocused();
  await expect(reason).toHaveValue('other');
  await reason.selectOption({ label: 'Customer request' });
  await expect(comment).toHaveCount(0);
  await reason.selectOption({ label: 'Other' });
  await comment.fill('The customer rescheduled delivery.');
  await page.setViewportSize({ width: 390, height: 844 });
  await expect.poll(() => dialog.evaluate(element => element.scrollWidth - element.clientWidth)).toBe(0);
  await capture(page, info, 'cancel-mobile');
  // The record still qualifies for cancellation but the old revision must be rejected.
  await post(page, orders + '/4/actions/process', { revision: '2', confirmed: true });
  const conflict = page.waitForResponse(response => response.url().endsWith('/bulk-actions/cancel'));
  await button(dialog, 'Cancel order 9 of 10').click();
  expect((await conflict).status()).toBe(409);
  await expect(dialog.locator('.flint-conflict')).toContainText('Available now: 9');
  await expect(comment).toHaveValue('The customer rescheduled delivery.');
  await expect(reason).toHaveValue('other');
  await expect(page.locator('.flint-record-badge[data-tone="danger"]')).toHaveCount(0);
  const confirmed = page.waitForRequest(request => request.url().endsWith('/bulk-actions/cancel'));
  await button(dialog, 'Cancel order 9').click();
  expect((await confirmed).postDataJSON().records).toContainEqual({ id: '4', revision: '3' });
  await expect(dialog).toHaveCount(0);
  await page.setViewportSize({ width: 1350, height: 870 });
  await expect(page.locator('.flint-record-badge[data-tone="danger"]')).toHaveCount(9);
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.locator('.flint-locale summary').click();
  await button(page, 'Русский').click();
  const cancelled = page.getByRole('row').filter({ hasText: 'Отменён' }).first();
  await expect(cancelled).toBeVisible();
  await button(cancelled, 'Просмотреть').click();
  await expect(details.locator('dt').filter({ hasText: /^ID$/ })).toHaveCount(1);
  await expect(details).toContainText('Другое');
  await expect(details).toContainText('The customer rescheduled delivery.');
  await expect(button(details, 'Отменить заказ')).toBeDisabled();
  await capture(page, info, 'cancelled-ru');
  await page.keyboard.press('Escape');
  await button(page, 'Фильтры').click();
  const status = page.locator('#filter-status');
  await status.selectOption({ label: 'Отменён' });
  await button(page, 'Применить фильтры').click();
  await expect(page).toHaveURL(/filter\.status=cancelled/);
  await expect(page.locator('.flint-record-badge[data-tone="success"]')).toHaveCount(0);
  await expect(page.locator('.flint-record-badge[data-tone="danger"]')).toHaveCount(9);
  await page.locator('.flint-locale summary').click();
  await button(page, 'English').click();
  await expect(status.locator('option:checked')).toHaveText('Cancelled');
  await expect(page.locator('.flint-record-badge').filter({ hasText: /^Cancelled$/ })).toHaveCount(9);
});

test('refreshes both the order and its visible items when confirmation conflicts', async ({ page }) => {
  await signInDirectory(page);
  await page.goto(orders);
  await createDraft(page, 17);
  await page.reload();
  const draft = row(page, '3,400.00');
  const edit = await draft.getByRole('link', { name: 'Edit', exact: true }).getAttribute('href');
  await button(draft, 'View').click();
  const details = page.locator('.flint-record-detail[open]');
  const items = details.locator('.flint-repeater');
  await expect(items).toContainText('3,400.00');

  const other = await page.context().newPage();
  await other.goto(edit);
  await other.locator('tr.flint-repeat-row').getByLabel('Quantity').fill('19');
  await expect(other.getByLabel('Total', { exact: true })).toHaveText('RUB 3,800.00');
  await button(other, 'Save all changes').click();
  await expect(other).toHaveURL(new RegExp(orders + '$'));
  await other.close();

  const result = page.waitForResponse(response => response.url().endsWith('/actions/confirm'));
  await confirm(page, details, 'Confirm order');
  expect((await result).status()).toBe(409);
  await expect(details).toContainText('3,800.00');
  await expect(items).toContainText('3,800.00');
  await expect(items).not.toContainText('3,400.00');
  await expect(details.locator('[data-tone="neutral"]')).toHaveText('Draft');
  const review = page.locator('.flint-action-dialog[open]');
  await expect(review.locator('.flint-conflict')).toContainText('The selection changed.');
  await expect(review.locator('.flint-action-ids')).toHaveText('#' + edit.split('/').at(-2));
  await button(review, 'Confirm order').click();
  await expect(details.locator('[data-tone="info"]')).toHaveText('Confirmed');
  await expect(details.locator('header > button').first()).toBeFocused();
});

test('an order operator can confirm but cannot cancel without the separate permission', async ({ page, browser }) => {
  test.setTimeout(60_000);
  await signInDirectory(page);
  await page.goto('/panel/access');
  await createDraft(page, 13);
  const createRole = button(page, 'Create role');
  await expect(createRole).toBeVisible();
  await createRole.click();
  await page.getByLabel('Role ID').fill('orders');
  await page.getByLabel('Role name').fill('Order operator');
  for (const suffix of ['demo-orders.list', 'demo-orders.update', 'demo-sellers.list', 'demo-products.list']) {
    await page.getByRole('checkbox', { name: 'resource.' + suffix }).check();
  }
  await expect(page.getByRole('checkbox', { name: 'orders.cancel' })).not.toBeChecked();
  await button(page, 'Save').click();
  await expect(page.getByText('Order operator').first()).toBeVisible();
  await page.getByRole('tab', { name: 'Members' }).click();
  await page.getByLabel('Member namespace', { exact: true }).fill('flint-admin');
  await page.getByLabel('Member subject', { exact: true }).fill('2');
  await button(page, 'Add member').click();
  await expect(page.getByRole('region', { name: 'Members' }).getByText('flint-admin/2')).toBeVisible();
  await page.getByRole('tab', { name: 'Assignments' }).click();
  await page.getByLabel('Member', { exact: true }).selectOption({ label: 'flint-admin/2' });
  await page.getByLabel('Role', { exact: true }).selectOption('orders');
  await page.getByLabel('Scope', { exact: true }).selectOption('panel');
  await button(page, 'Assign role').click();
  await expect(page.getByRole('region', { name: 'Assigned roles' })
    .getByText('Order operator · Entire panel', { exact: true })).toBeVisible();

  const operator = await browser.newPage({ baseURL: new URL(page.url()).origin });
  try {
    await signInDirectory(operator, 'directory-member@example.test');
    await operator.goto(orders);
    await expect(button(operator, 'Export')).toHaveCount(0);
    const denied = await operator.request.post(orders + '/export', { form: {
      _token: await operator.locator('meta[name="csrf-token"]').getAttribute('content'), format: 'csv',
    } });
    expect(denied.status()).toBe(403);
    const draft = row(operator, '2,600.00');
    const edit = await draft.getByRole('link', { name: 'Edit', exact: true }).getAttribute('href');
    const record = edit.split('/edit')[0];
    await button(draft, 'Row actions').click();
    const menu = operator.locator('.flint-list-popover:popover-open');
    await expect(button(menu, 'Cancel order')).toHaveCount(0);
    await post(operator, record + '/actions/cancel', { revision: '1', confirmed: true, values: { reason: 'stock' } }, 403);
    await confirm(operator, menu, 'Confirm order');
    await expect(draft.locator('[data-tone="info"]')).toHaveText('Confirmed');

    await operator.goto('/panel/demo-products');
    await expect(row(operator, 'Signal Lamp')).toBeVisible();
    await expect(button(operator, 'Import')).toHaveCount(0);
    for (const operation of ['preview', 'apply']) {
      const deniedImport = await operator.request.post('/panel/demo-products/import/' + operation, {
        headers: { 'X-CSRF-TOKEN': await operator.locator('meta[name="csrf-token"]').getAttribute('content') },
        multipart: { format: 'csv', file: { name: 'catalog.csv', mimeType: 'text/csv',
          buffer: Buffer.from('name,sku,price,seller\nSignal Lamp,DEMO-LAMP,80,Northwind Works\n') } },
      });
      expect(deniedImport.status()).toBe(403);
    }
    await test.step('the empty catalogue respects the product grant and keeps searches inside trash',
      () => checkEmptyProducts(page, operator));
  } finally {
    await operator.close();
  }
});

async function checkEmptyProducts(owner, reader) {
  const products = '/panel/demo-products';
  const trash = products + '?filter.deleted=true';
  const empty = page => page.locator('.flint-list .datagrid-empty[role="status"]');
  const create = page => page.getByRole('link', { name: 'New record', exact: true });
  await owner.goto(trash);
  await expect(empty(owner)).toContainText('Trash is empty.');
  await owner.goto(trash + '&filter.stores.name=Riverside');
  await button(owner, 'Remove filter Stores · Riverside').click();
  await expect(owner).toHaveURL(/\/panel\/demo-products\?filter\.deleted=true$/);
  await button(owner, 'Remove filter Deleted only').click();
  await expect(owner).toHaveURL(/\/panel\/demo-products$/);
  await owner.goto(trash);
  const search = owner.getByRole('searchbox', { name: 'Search' });
  await search.fill('Signal Lamp');
  await search.press('Enter');
  await expect(empty(owner)).toContainText('No results for this search.');
  await button(owner, 'Clear search').press('Enter');
  await expect(owner).toHaveURL(/\/panel\/demo-products\?filter\.deleted=true$/);
  await expect(search).toBeFocused();
  await expect(empty(owner)).toContainText('Trash is empty.');
  await button(owner, 'Reset filters').press('Enter');
  await expect(owner).toHaveURL(/\/panel\/demo-products$/);
  await expect(button(owner, 'Filters')).toBeFocused();

  // The isolated SQLite fixture starts with three products and no trash.
  const rows = owner.locator('.flint-list .datagrid-table tbody tr');
  await expect(rows).toHaveCount(3);
  try {
    for (let remaining = 2; remaining >= 0; remaining--) {
      await button(rows.first(), 'Move to trash').click();
      await button(owner.getByRole('dialog'), 'Move to trash').click();
      await expect(rows).toHaveCount(remaining);
    }
    await expect(empty(owner)).toContainText('No products to show yet');
    await expect(create(owner)).toHaveCount(1);
    await create(owner).press('Enter');
    await expect(owner.getByRole('dialog', { name: 'New record' })).toHaveAttribute('data-surface', 'modal');
    await owner.keyboard.press('Escape');
    await expect(create(owner)).toBeFocused();
    await expect(empty(owner)).toContainText('No products to show yet');

    await reader.goto(products + '?filter.search=%20%20');
    await expect(empty(reader)).toContainText('No products to show yet');
    await expect(button(reader, 'Clear search')).toHaveCount(0);
    await expect(create(reader)).toHaveCount(0);
    expect((await reader.request.get(products + '/create')).status()).toBe(403);
    await reader.locator('.flint-locale summary').click();
    await button(reader, 'Русский').click();
    await expect(empty(reader)).toContainText('Пока нет доступных товаров');
    await reader.locator('.flint-locale summary').click();
    await button(reader, 'English').click();
    await expect(empty(reader)).toContainText('No products to show yet');

    const literal = '<b>' + 'Test'.repeat(56) + '</b>';
    await reader.route('**/panel/demo-products*', async route => {
      const response = await route.fetch();
      const json = await response.json();
      json.props.resource.presentation.grid.emptyState = { text: literal };
      await fulfillModified(route, response, { json });
    }, { times: 1 });
    await reader.setViewportSize({ width: 320, height: 740 });
    await button(reader, 'Refresh').click();
    await expect(empty(reader)).toHaveText(literal);
    await expect(empty(reader).locator('b')).toHaveCount(0);
    expect(await empty(reader).evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true);
  } finally {
    await owner.goto(trash);
    await expect(owner.getByRole('heading', { name: 'Demo products' })).toBeVisible();
    for (let remaining = await rows.count(); remaining > 0; remaining--) {
      await button(rows.first(), 'Restore').click();
      await expect(rows).toHaveCount(remaining - 1);
    }
    await expect(empty(owner)).toContainText('Trash is empty.');
  }
  await owner.goto(products);
  await expect(rows).toHaveCount(3);
}
