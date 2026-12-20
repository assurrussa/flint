import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { grantOrderReports, importWorkbook, previewOrderReports, readRows, signInDirectory } from './support.js';

const orders = '/panel/demo-orders';
const products = '/panel/demo-products';
const button = (scope, name) => scope.getByRole('button', { name, exact: true });
const link = (scope, name) => scope.getByRole('link', { name, exact: true });
const checkbox = (scope, name) => scope.getByRole('checkbox', { name, exact: true });
const openOperations = page => link(page, 'My operations').and(page.locator('.flint-operations-link')).click();

async function queued(page, path, action) {
  const pending = page.waitForResponse(response => response.request().method() === 'POST' &&
    new URL(response.url()).pathname.startsWith(path));
  await action();
  const response = await pending;
  expect(response.status()).toBe(202);
  expect(response.request().headers()['idempotency-key']).toBeTruthy();
  const operation = await response.json();
  expect(operation.id).toBeTruthy();
  expect(operation).not.toHaveProperty('confirmation');
  return page.locator(`li[data-operation-id="${operation.id}"]`);
}

async function ready(row) {
  await expect(row).toHaveAttribute('data-status', 'ready', { timeout: 15_000 });
  await expect(row).toContainText('Ready');
}

test('queued order exports survive reload and worker replacement', async ({ page }, info) => {
  test.setTimeout(60_000);
  await signInDirectory(page);
  const endpoint = orders + '/export/queue';
  await page.goto(orders + '?filter.fulfillment=pickup');
  const noToken = await page.request.post(endpoint, { form: { format: 'csv' } });
  expect(noToken.status()).toBe(419);
  for (const format of ['csv', 'xlsx']) {
    await page.goto(orders + '?filter.fulfillment=pickup');
    await button(page, 'Export').click();
    const menu = page.getByRole('form', { name: 'Export' });
    let scope = menu;
    if (format === 'xlsx') {
      await button(menu, 'Select records').click();
      scope = page.getByRole('group', { name: 'Export selected records' });
      await expect(button(scope, 'Queue XLSX')).toBeDisabled();
      await checkbox(page, 'Select record 1').check();
      await button(scope, 'Columns (4)').click();
      const columns = page.getByRole('dialog', { name: 'Export columns' });
      await checkbox(columns, 'Fulfillment').uncheck();
      await checkbox(columns, 'Total').uncheck();
      await button(columns, 'Move Status up').click();
      await button(columns, 'Apply').click();
    }
    const label = format.toUpperCase();
    const row = await queued(page, endpoint, () => button(scope, 'Queue ' + label).click());
    await openOperations(page);
    await expect(page).toHaveURL(/\/panel\/operations$/);
    await ready(row);
    await expect(page.locator('.flint-notification[data-operation-id]')).toHaveCount(0);
    const title = 'Export · Demo orders · ' + label;
    await expect(row.getByRole('heading')).toHaveText(title);
    await expect(row.getByRole('status', { name: title })).toHaveText('Ready');
    if (format === 'xlsx') {
      await expect(row).toContainText('1 of 1');
      await info.attach('operations', { body: await page.screenshot({ animations: 'disabled' }), contentType: 'image/png' });
    }
    await button(row, 'Mark as read').click();
    await expect(button(row, 'Mark as read')).toHaveCount(0);
    for (let read = 0; read < 2; read++) {
      if (read) await page.reload();
      await ready(row);
      await expect(button(row, 'Mark as read')).toHaveCount(0);
      const pending = page.waitForEvent('download');
      await link(row, 'Download ' + label).click();
      const file = await pending;
      expect(file.suggestedFilename()).toBe('demo-orders.' + format);
      expect(readRows(await file.path(), format)).toEqual(format === 'xlsx'
        ? [['status', 'id'], ['draft', '1']]
        : [['id', 'status', 'fulfillment', 'total'], ['1', 'draft', 'pickup', '360000']]);
    }
    const downloadURL = await link(row, 'Download ' + label).getAttribute('href');
    const remove = button(row, 'Remove from history');
    const operationID = await row.getAttribute('data-operation-id');
    const removed = page.waitForResponse(response => response.request().method() === 'POST' &&
      new URL(response.url()).pathname === `/panel/operations/${operationID}/dismiss`);
    expect((await page.request.post(`/panel/operations/${operationID}/dismiss`, { data: {} })).status()).toBe(419);
    await remove.click();
    expect((await removed).status()).toBe(200);
    await expect(row).toHaveCount(0);
    await page.reload();
    await expect(row).toHaveCount(0);
    expect((await page.request.get(downloadURL)).ok()).toBe(true);
  }
});

test('queued import remaps a stored source and applies only a confirmed preview', async ({ page }, info) => {
  test.setTimeout(75_000);
  await signInDirectory(page);
  await page.goto(products);
  await button(page, 'Import').click();
  const dialog = page.getByRole('dialog', { name: 'Import preview' });
  await checkbox(dialog, 'Preview in background').check();
  const source = {
    name: 'catalog.csv', mimeType: 'text/csv',
    buffer: Buffer.from('Item title,sku,price,seller\nQueued lamp,QUEUE-001,2500,Northwind Works\n'),
  };
  const pending = await queued(page, products + '/import/preview/queue',
    () => dialog.locator('input[type=file]').setInputFiles(source));
  await expect(dialog).toBeHidden();
  await openOperations(page);
  await expect(page).toHaveURL(/\/panel\/operations$/);
  await page.reload();
  await ready(pending);
  await button(pending, 'Review preview').click();
  await expect(button(dialog, 'Apply import')).toHaveCount(0);
  await dialog.getByRole('combobox', { name: 'Product', exact: true }).selectOption('1');
  const preview = await queued(page, '/panel/operations/', () => button(dialog, 'Preview').click());
  await expect(dialog).toBeHidden();
  await ready(preview);
  await button(preview, 'Review preview').click();
  await expect(dialog.getByRole('row').filter({ hasText: 'Queued lamp' })).toContainText('Create');
  expect(await page.evaluate(() => JSON.stringify(history.state))).not.toContain('QUEUE-001');
  const confirmation = page.getByRole('dialog', { name: 'Apply import?' });
  await button(dialog, 'Apply import').click();
  await expect(confirmation).toContainText('Create 1 · Update 0');
  await button(confirmation, 'Cancel').click();
  await page.goto(products + '?filter.search=QUEUE-001');
  await expect(page.getByRole('row').filter({ hasText: 'Queued lamp' })).toHaveCount(0);
  await openOperations(page);
  await button(preview, 'Review preview').click();
  await button(dialog, 'Apply import').click();
  const applied = await queued(page, '/panel/operations/', () => button(confirmation, 'Apply import').click());
  await expect(dialog).toBeHidden();
  await page.reload();
  await ready(applied);
  await button(applied, 'View report').click();
  const report = page.getByRole('dialog', { name: 'Import report' });
  await expect(report.getByRole('cell', { name: 'Created' })).toHaveCount(1);
  await info.attach('operation-report', { body: await page.screenshot({ animations: 'disabled' }), contentType: 'image/png' });
  await button(report, 'Close').click();
  await page.goto(products + '?filter.search=QUEUE-001');
  await expect(page.getByRole('row').filter({ hasText: 'Queued lamp' })).toHaveCount(1);
  const metrics = process.env.FLINT_TEST_METRICS_DIR;
  if (metrics && process.env.FLINT_TEST_TELEMETRY !== 'off') {
    // A worker can finish the import between two exports. Observe the live
    // process before Playwright tears down the web server and its children.
    const worker = metrics + '/' + info.project.name + '/flint-worker.prom';
    await expect.poll(() => readFile(worker, 'utf8'), { timeout: 15000 })
      .toContain('flint_queue_attempts_total{process="worker",outcome="succeeded"} 3');
  }
});

test('a queued XLSX import survives sign-out and reopens its report in a new session', async ({ page }) => {
  test.setTimeout(75_000);
  await signInDirectory(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(products);
  await button(page, 'More tools').click();
  await button(page, 'Import').click();
  const dialog = page.getByRole('dialog', { name: 'Import preview' });
  await checkbox(dialog, 'Preview in background').check();
  const preview = await queued(page, products + '/import/preview/queue', () =>
    dialog.locator('input[type=file]').setInputFiles({
      name: 'products.xlsx', mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
      buffer: importWorkbook('Northwind Works'),
    }));
  await expect(dialog).toBeHidden();
  await openOperations(page);
  await ready(preview);
  await button(preview, 'Review preview').click();
  await expect(dialog.getByRole('table', { name: 'Preview rows' })).toContainText('0012');
  await button(dialog, 'Apply import').click();
  const confirmation = page.getByRole('dialog', { name: 'Apply import?' });
  await expect(confirmation).toContainText('Create 2 · Update 0');
  const applied = await queued(page, '/panel/operations/', () => button(confirmation, 'Apply import').click());
  await expect(dialog).toBeHidden();
  await ready(applied);
  const reportURL = `/panel/operations/${await applied.getAttribute('data-operation-id')}/report`;

  await page.setViewportSize({ width: 1280, height: 800 });
  await page.locator('.flint-account summary').click();
  await button(page, 'Sign out').click();
  await expect(page).toHaveURL(/\/panel\/login/);
  const headers = { Accept: 'application/json' };
  expect((await page.request.get(reportURL, { headers, maxRedirects: 0 })).status()).toBe(401);
  await signInDirectory(page);
  await openOperations(page);
  await ready(applied);
  await page.locator('.flint-locale summary').click();
  await button(page, 'Русский').click();
  const opened = page.waitForResponse(response => new URL(response.url()).pathname === reportURL);
  await button(applied, 'Открыть отчёт').click();
  const response = await opened;
  expect(response.status()).toBe(200);
  expect(response.headers()['cache-control']).toContain('no-store');
  const report = page.getByRole('dialog', { name: 'Отчёт об импорте' });
  await expect(report.getByRole('rowheader', { name: '7', exact: true })).toBeVisible();
  await expect(report.getByRole('cell', { name: 'Создано', exact: true })).toHaveCount(2);
  await button(report, 'Закрыть').click();
  await page.locator('.flint-locale summary').click();
  await button(page, 'English').click();
  await expect(button(applied, 'View report')).toBeVisible();
});

test('queued imports distinguish processing, reconciliation and expired reports in both languages', async ({ page }, info) => {
  await signInDirectory(page);
  await page.goto('/panel/operations');
  // The starter uses a single database. Replay the public status responses of a
  // separate writer here, including a stale report link from an earlier poll.
  let published = false;
  let lost = false;
  const base = {
    kind: 'import.apply', resource: 'demo-products', title: 'Demo products', format: 'csv',
    createdAt: '2026-12-17T08:45:00Z', processed: 250, total: 250, rows: 0, skipped: 0, attempt: 1, unread: false,
  };
  const committed = {
    ...base, status: 'ready', rows: 250, expiresAt: '2030-12-18T08:45:00Z',
    reportUrl: '/panel/operations/sample/report', dismissUrl: '/panel/operations/sample/dismiss',
  };
  const checking = { ...base, id: 'checking', status: 'running', code: 'reconciling' };
  const rows = [
    { ...base, id: 'finalizing', status: 'running', format: 'xlsx', createdAt: '2026-12-17T08:40:00Z' },
    { ...committed, id: 'missing', code: 'applied_report_unavailable', createdAt: '2026-12-17T07:30:00Z',
      processed: 42, total: 42, rows: 42 },
    { ...committed, id: 'expired', status: 'expired', code: 'applied_report_expired',
      createdAt: '2026-12-15T14:00:00Z', expiresAt: undefined, processed: 1200, total: 1200, rows: 1200 },
  ];
  await page.route('**/panel/operations?list=1', route => route.fulfill({ json: {
    unread: 0, active: published ? 1 : 2, items: [published ? {
      ...committed, id: 'checking', code: lost ? 'applied_report_unavailable' : undefined,
    } : checking, ...rows],
  } }));
  await button(page, 'Refresh').click();
  const row = id => page.locator(`li[data-operation-id="${id}"]`);
  await expect(row('checking').getByRole('status')).toHaveText('Checking import result');
  await expect(row('checking').getByRole('button')).toHaveCount(0);
  await expect(row('finalizing').getByRole('status')).toHaveText('Finalizing import');
  await expect(row('finalizing')).toContainText('250 of 250');
  await expect(page.getByRole('progressbar')).toHaveCount(0);
  await expect(row('missing')).toContainText('The report is unavailable.');
  await expect(row('expired')).toContainText('The report has expired.');
  for (const id of ['missing', 'expired']) {
    await expect(row(id).getByRole('status')).toHaveText('Import applied');
    await expect(row(id)).not.toContainText('Available until');
  }
  await expect(button(page, 'View report')).toHaveCount(0);
  await page.screenshot({ path: info.outputPath('import-outcomes.png'), animations: 'disabled' });
  await page.setViewportSize({ width: 390, height: 844 });
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
  await page.screenshot({ path: info.outputPath('import-outcomes-mobile.png'), animations: 'disabled', fullPage: true });
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.locator('.flint-locale summary').click();
  await button(page, 'Русский').click();
  await expect(row('checking').getByRole('status')).toHaveText('Проверяем результат импорта');
  await expect(row('expired')).toContainText('Срок хранения отчёта истёк.');
  await expect(row('missing')).toContainText('Отчёт недоступен.');
  // A later poll can publish a report without replaying the write.
  published = true;
  await expect(button(row('checking'), 'Открыть отчёт')).toBeVisible({ timeout: 10_000 });
  await expect(button(page, 'Открыть отчёт')).toHaveCount(1);
  await page.locator('.flint-locale summary').click();
  await button(page, 'English').click();
  await expect(button(row('checking'), 'View report')).toBeVisible();
  await page.route('**/panel/operations/sample/report', route => {
    lost = true;
    return route.fulfill({ status: 410, json: { code: 'expired' } });
  });
  await button(row('checking'), 'View report').click();
  const dialog = page.getByRole('dialog', { name: 'Import report' });
  await expect(dialog).toContainText('The report is unavailable.');
  await button(dialog, 'Close').click();
  await expect(row('checking')).toContainText('The report is unavailable.');
  await expect(button(row('checking'), 'View report')).toHaveCount(0);
});

test('a report reader owns the file and loses access when the grant is revoked', async ({ page, browser }) => {
  test.setTimeout(60_000);
  await signInDirectory(page);
  await grantOrderReports(page);
  const reader = await browser.newPage({ baseURL: new URL(page.url()).origin });
  const headers = { Accept: 'application/json' };
  try {
    await signInDirectory(reader, 'directory-member@example.test');
    await reader.goto(orders);
    await expect(link(reader, 'Edit')).toHaveCount(0);
    await button(reader, 'Export').click();
    const row = await queued(reader, orders + '/export/queue', () => button(reader, 'Queue CSV').click());
    await openOperations(reader);
    await ready(row);
    const url = await link(row, 'Download CSV').getAttribute('href');
    expect((await reader.request.get(url, { headers })).status()).toBe(200);
    expect((await page.request.get(url, { headers })).status()).toBe(404);
    const role = page.getByRole('region', { name: 'Assigned roles' }).getByRole('listitem')
      .filter({ hasText: 'Order reports · Entire panel' });
    await button(role, 'Revoke role').click();
    await button(page.getByRole('dialog'), 'Revoke role').click();
    await expect(role).toHaveCount(0);
    expect((await reader.request.get(url, { headers })).status()).toBe(403);
  } finally {
    await reader.close();
  }
  const preview = await previewOrderReports(page);
  await expect(page.locator('.flint-operations-link')).toHaveCount(0);
  const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
  const response = await page.request.post(preview + '/export/queue', {
    headers: { ...headers, 'Idempotency-Key': 'role-preview' }, form: { format: 'csv', _token: token },
  });
  expect(response.status()).toBe(403);
});
