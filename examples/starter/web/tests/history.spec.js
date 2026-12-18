import { expect, test } from '@playwright/test';
import { signInDirectory } from './support.js';

const products = '/panel/demo-products';

function button(scope, name) {
  return scope.getByRole('button', { name, exact: true });
}

async function capture(page, info, name) {
  const path = info.outputPath(name + '.png');
  await page.screenshot({ path, animations: 'disabled' });
  await info.attach(name, { path, contentType: 'image/png' });
}

async function fixture(page, name) {
  const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
  const headers = { Accept: 'application/json', 'X-CSRF-TOKEN': token };
  const created = await page.request.post(products, { headers, data: { values: {
    name, seller: '1', price: '12010',
  } } });
  expect(created.status()).toBe(200);
  await page.goto(products + '?filter.search=' + encodeURIComponent(name));
  const { props } = JSON.parse(await page.locator('script[data-page]').first().textContent());
  const row = props.rows.find(item => item.values.name === name);
  expect(row.historyUrl).toBe(products + '/' + row.id + '/history');
  async function update(revision, price) {
    const saved = await page.request.patch(products + '/' + row.id, { headers, data: { values: { price }, revision } });
    expect(saved.status()).toBe(200);
  }
  await update(row.revision, '12020');
  await page.reload();
  return { row, update };
}

test('loads history on demand, compares versions, rejects a stale restore and restores the selected field', async ({ page }, info) => {
  test.setTimeout(60_000);
  await page.setViewportSize({ width: 1680, height: 960 });
  await signInDirectory(page);
  const { row, update } = await fixture(page, 'History desk');
  const requests = [];
  page.on('request', request => {
    if (new URL(request.url()).pathname.startsWith(row.historyUrl)) requests.push(request);
  });
  const product = page.getByRole('row').filter({ hasText: 'History desk' });
  await button(product, 'View').click();
  const detail = page.locator('.flint-record-detail[open]');
  const tab = detail.getByRole('tab', { name: 'History', exact: true });
  const tabs = detail.getByRole('tablist', { name: 'Form sections' });
  const tabRows = () => tabs.evaluate(el => new Set([...el.children].map(child => child.offsetTop)).size);
  await expect(tabs.getByRole('tab')).toHaveCount(4);
  for (const [width, height] of [[390, 844], [320, 568]]) {
    await page.setViewportSize({ width, height });
    await expect.poll(tabRows).toBe(2);
    await expect.poll(() => tabs.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true);
    await expect(tab).toBeInViewport({ ratio: 1 });
  }
  expect(requests.filter(req => req.method() === 'GET')).toHaveLength(0);
  await tabs.getByRole('tab', { name: 'General' }).press('End');
  await expect(tab).toBeFocused();
  await expect(tab).toHaveAttribute('aria-selected', 'true');
  await page.setViewportSize({ width: 480, height: 320 });
  await expect.poll(tabRows).toBe(1);
  await expect(tab).toBeInViewport({ ratio: 1 });
  await page.setViewportSize({ width: 1680, height: 960 });
  const panel = detail.getByRole('tabpanel', { name: 'History' });
  await expect(panel.getByText('Record created', { exact: true })).toBeVisible();
  await button(panel, 'Compare').click();
  const comparison = panel.getByRole('region', { name: 'Version comparison' });
  await expect(comparison.locator('del')).toContainText('120.10');
  await expect(comparison.locator('ins')).toContainText('120.20');
  await capture(page, info, 'history-compare');
  await button(comparison, 'Close').click();

  const original = panel.getByRole('listitem').filter({ hasText: 'Record created' });
  await button(original, 'Preview restoration').click();
  const preview = panel.getByRole('group', { name: 'Restore preview' });
  await expect(preview).toContainText('Proposed value');
  const apply = button(preview, 'Restore selected fields');
  await expect(apply).toBeDisabled();
  await preview.getByRole('checkbox', { name: /Price/ }).check();
  await update('2', '12030');
  const response = page.waitForResponse(res => res.url().endsWith('/history/restore') && res.request().method() === 'POST');
  await apply.click();
  expect((await response).status()).toBe(409);
  await expect(panel.getByText('The record changed. Review the new version before restoring.')).toBeVisible();
  await expect(preview).toHaveCount(0);
  expect(requests.filter(req => req.method() === 'POST' && req.url().endsWith('/restore'))).toHaveLength(1);
  await page.setViewportSize({ width: 390, height: 844 });
  await button(original, 'Preview restoration').click();
  await expect(preview.locator('del')).toContainText('120.30');
  await preview.getByRole('checkbox', { name: /Price/ }).check();
  await expect.poll(() => detail.evaluate(el => el.scrollWidth - el.clientWidth)).toBe(0);
  await capture(page, info, 'history-restore-mobile');
  await apply.click();
  await expect(panel.getByText('Selected fields restored.')).toBeVisible();
  await expect(panel.getByText('Version restored from #1', { exact: true })).toHaveCount(1);
  const writes = requests.filter(req => req.method() === 'POST' && req.url().endsWith('/restore'));
  expect(writes).toHaveLength(2);
  expect(writes[1].postDataJSON()).toEqual({ revision: '3', version: expect.any(String), fields: ['price'] });
  if (row.historyViewUrl) expect(requests.filter(req => req.url().endsWith('/view'))).toHaveLength(1);
  await detail.getByRole('tab', { name: 'General' }).click();
  await expect(detail).toContainText('120.10');
  await page.keyboard.press('Escape');
  await expect(product).toContainText('120.10');

  await page.setViewportSize({ width: 1320, height: 840 });
  await page.goto('/panel/audit-log');
  await expect(page.getByRole('heading', { name: 'Audit log', exact: true })).toBeVisible();
  await page.getByLabel('Resource', { exact: true }).fill('demo-products');
  const actor = page.getByLabel('Actor', { exact: true });
  await actor.fill('missing-namespace');
  await button(page, 'Filter').click();
  await expect(page.getByRole('alert').filter({ hasText: 'Enter an actor as namespace/ID.' })).toBeVisible();
  await expect(page.getByLabel('Resource', { exact: true })).toHaveValue('demo-products');
  await expect(actor).toBeFocused();
  await expect(actor).toHaveAttribute('aria-invalid', 'true');
  await actor.clear();
  await button(page, 'More filters').click();
  await page.getByLabel('Outcome', { exact: true }).fill('success');
  await page.getByLabel('Record ID', { exact: true }).fill(row.id);
  await button(page, 'Filter').click();
  await expect(page).toHaveURL(/recordId=/);
  await expect(page).toHaveURL(/outcome=success/);
  const events = page.getByRole('table', { name: 'Audit log' });
  await expect(events).toContainText('Version restored');
  await expect(events).toContainText('Success');
  await expect(events).not.toContainText('120.10');
  await capture(page, info, 'audit-log');
});

test('confirmed orders keep readable item history and comparison without restore controls', async ({ page }) => {
  await signInDirectory(page);
  const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
  const headers = { Accept: 'application/json', 'X-CSRF-TOKEN': token };
  const orders = '/panel/demo-orders';
  const created = await page.request.post(orders, { headers, data: {
    values: { seller: '1', fulfillment: 'pickup' },
    repeaters: { items: [{ values: { product: '2', quantity: '97' }, expected: { price: '20000' } }] },
  } });
  expect(created.status()).toBe(200);
  const { recordId } = await created.json();
  const confirmed = await page.request.post(orders + '/' + recordId + '/actions/confirm', {
    headers, data: { revision: '1', confirmed: true },
  });
  expect(confirmed.status()).toBe(200);
  await page.goto(orders + '?sort=-total');
  await button(page.getByRole('row').filter({ hasText: '19,400.00' }), 'View').click();
  const detail = page.locator('.flint-record-detail[open]');
  const tab = detail.getByRole('tab', { name: 'History', exact: true });
  await tab.click();
  const panel = detail.getByRole('tabpanel', { name: 'History' });
  await expect(panel.getByText('Record created', { exact: true })).toHaveCount(1);
  await expect(panel.getByText(/Record updated · confirm/)).toHaveCount(1);
  await expect(panel).toContainText('Quantity');
  await expect(panel).toContainText('19,400.00');
  await expect(button(panel, 'Preview restoration')).toHaveCount(0);
  await button(panel, 'Compare').click();
  const diff = panel.getByRole('region', { name: 'Version comparison' });
  await expect(diff).toContainText('Draft');
  await expect(diff).toContainText('Confirmed');
  await expect(detail.locator('.flint-detail-actions')).toBeHidden();
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(tab).toBeVisible();
  await expect.poll(() => detail.evaluate(el => el.scrollWidth - el.clientWidth)).toBe(0);
});
