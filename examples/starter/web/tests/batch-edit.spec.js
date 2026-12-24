import { expect, test } from '@playwright/test';
import { fulfillModified, signInDirectory } from './support.js';

const storePrices = '/panel/store-prices';
const shiftLimits = '/panel/shift-limits';
const priceDesk = '/panel/price-desk';

test('export selection cannot replace or widen a batch edit selection', async ({ page }) => {
  await page.setViewportSize({ width: 1350, height: 870 });
  await signInDirectory(page);
  await page.goto(storePrices);

  // Model a host with both features. The export selection can span multiple
  // pages, while the batch editor must only use the original page selection.
  await page.route(url => url.pathname === storePrices, async route => {
    const response = await route.fetch();
    const json = await response.json();
    Object.assign(json.props, {
      exportUrl: storePrices + '/export', exportFormats: ['csv'], exportMaxSelected: 100, exportContext: 'prices',
    });
    await fulfillModified(route, response, { json });
  }, { times: 1 });
  await page.getByRole('button', { name: 'Refresh', exact: true }).click();
  const exporter = page.getByRole('button', { name: 'Export', exact: true });
  const batch = page.locator('[data-batch-toggle]');
  const first = page.getByRole('checkbox', { name: 'Select record 1', exact: true });
  const second = page.getByRole('checkbox', { name: 'Select record 2', exact: true });
  await expect(exporter).toBeEnabled();
  await first.check();
  await exporter.click();
  await page.getByRole('button', { name: 'Select records', exact: true }).click();
  await expect(first).not.toBeChecked();
  await second.check();
  await expect(batch).toBeHidden();
  await expect(page.locator('[data-batch-open-selected]')).toBeHidden();
  await page.getByRole('button', { name: 'Exit', exact: true }).click();
  await expect(first).toBeChecked();
  await expect(second).not.toBeChecked();
  await batch.click();
  await expect(page.locator('[data-batch-fill-apply]')).toHaveText('Apply to selected (1)');
  await expect(exporter).toBeDisabled();
});

test('store-prices built-in BatchEdit: column fill, per-row override, unchanged exclusion, 422 focus, and 409 3-way conflict', async ({ page }) => {
  await page.setViewportSize({ width: 1350, height: 870 });
  await signInDirectory(page);
  await page.goto(storePrices);

  // Select first three rows (A-07, B-09, C-10); row D-11 is locked and not selectable for batch edit.
  await page.getByRole('checkbox', { name: 'Select record 1' }).check();
  await page.getByRole('checkbox', { name: 'Select record 2' }).check();
  await page.getByRole('checkbox', { name: 'Select record 3' }).check();
  await page.locator('[data-batch-open-selected]').click();
  await expect(page.locator('[data-batch-editor]')).toBeVisible();

  // Locked row D-11 is displayed as Read-only.
  await expect(page.locator('[data-batch-row="4"]')).toHaveAttribute('data-readonly', 'true');

  // Column fill: set Price (RUB) to 12500 across the 3 selected rows.
  // C-10 already had 12500, so only 2 rows become dirty!
  await page.locator('#flint-batch-fill-col').selectOption('price');
  await page.locator('#flint-batch-fill-val').fill('12500');
  await page.locator('[data-batch-fill-apply]').click();
  await expect(page.getByText('Edited rows: 2')).toBeVisible();

  // Keyboard Escape reverts a cell back to baseline.
  const price1 = page.locator('#batch-1-price');
  await price1.focus();
  await price1.press('Escape');
  await expect(price1).toHaveValue('11000');
  await price1.fill('12500');

  // Manual override on B-09: price=0 while active=true -> 422 validation + focus on first invalid cell!
  const price2 = page.locator('#batch-2-price');
  await price2.fill('0');
  const invalidResp = page.waitForResponse(r => r.url().endsWith('/batch-edit/preview'));
  await page.locator('[data-batch-preview]').click();
  expect((await invalidResp).status()).toBe(422);
  await expect(page.locator('[data-batch-cell="2:price"]')).toHaveAttribute('data-field-invalid', '');
  await expect(price2).toBeFocused();

  // Fix B-09 to 14300 and uncheck Active -> preview shows 2 rows, 3 cells!
  await price2.fill('14300');
  await page.locator('#batch-2-active').uncheck();
  const okPreview = page.waitForResponse(r => r.url().endsWith('/batch-edit/preview'));
  await page.locator('[data-batch-preview]').click();
  expect((await okPreview).status()).toBe(200);
  await expect(page.locator('[data-batch-preview-body]')).toBeVisible();
  await expect(page.locator('[data-preview-change]')).toHaveCount(3);
  await expect(page.locator('[data-batch-editor]')).toHaveAttribute('data-batch-frozen', 'true');

  // Simulate external concurrent edit to B-09 via direct PATCH before Save!
  const csrf = await page.locator('meta[name="csrf-token"]').getAttribute('content');
  const ext = await page.request.patch('/panel/store-prices/2', {
    headers: { Accept: 'application/json', 'X-CSRF-TOKEN': csrf },
    data: { revision: '1', values: { price: '19900' } },
  });
  expect(ext.status()).toBe(200);

  // Applying now returns 409, rolls back A-07, and opens 3-way conflict comparison for B-09.
  const conflictResp = page.waitForResponse(r => r.url().endsWith('/batch-edit/apply'));
  await page.locator('[data-batch-apply]').click();
  expect((await conflictResp).status()).toBe(409);
  await expect(page.locator('[data-batch-conflicts]')).toBeVisible();
  await expect(page.locator('[data-conflict-row="2"]').first()).toContainText('B-09');

  // Keep user value on B-09 -> manual re-preview -> save succeeds atomically!
  await page.locator('[data-conflict-keep="2"]').click();
  await expect(page.locator('[data-batch-conflicts]')).toHaveCount(0);

  const preview2 = page.waitForResponse(r => r.url().endsWith('/batch-edit/preview'));
  await page.locator('[data-batch-preview]').click();
  expect((await preview2).status()).toBe(200);
  const apply2 = page.waitForResponse(r => r.url().endsWith('/batch-edit/apply'));
  await page.locator('[data-batch-apply]').click();
  expect((await apply2).status()).toBe(200);
  await expect(page.locator('[data-batch-preview-body]')).toHaveCount(0);
});

test('shift-limits enforces capacity >= booked and custom price-desk uses exported SDK BatchEditor on mobile', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signInDirectory(page);

  // 1. Shift limits validation: capacity cannot be below booked (8).
  await page.goto(shiftLimits);
  await page.locator('[data-batch-toggle]').click();
  const cap1 = page.locator('#batch-1-capacity');
  await cap1.fill('5');
  const bad = page.waitForResponse(r => r.url().endsWith('/batch-edit/preview'));
  await page.locator('[data-batch-preview]').click();
  expect((await bad).status()).toBe(422);
  await expect(page.locator('[data-batch-cell="1:capacity"]')).toContainText('booked');

  await cap1.fill('14');
  await page.locator('#batch-3-open').check();
  const prev = page.waitForResponse(r => r.url().endsWith('/batch-edit/preview'));
  await page.locator('[data-batch-preview]').click();
  expect((await prev).status()).toBe(200);
  const apply = page.waitForResponse(r => r.url().endsWith('/batch-edit/apply'));
  await page.locator('[data-batch-apply]').click();
  expect((await apply).status()).toBe(200);

  // 2. Custom page PriceDesk using flint.DescribeBatchEdit + SDK <BatchEditor> on mobile viewport.
  await page.goto(priceDesk);
  await expect(page.locator('[data-price-desk]')).toBeVisible();
  await expect(page.locator('[data-batch-editor]')).toBeVisible();
  const usd1 = page.locator('#batch-1-usd_price');
  const otherPrice = page.locator('#batch-3-usd_price');
  const original = await otherPrice.inputValue();
  await page.getByLabel('Fill group').selectOption('Retail');
  const outsideGroup = page.getByRole('checkbox', { name: 'C-10', exact: true });
  await outsideGroup.check();
  await expect(page.locator('[data-batch-fill-apply]')).toBeDisabled();
  await outsideGroup.uncheck();
  await page.locator('#flint-batch-fill-col').selectOption('usd_price');
  await page.locator('#flint-batch-fill-val').fill('155');
  await page.locator('[data-batch-fill-apply]').click();
  await expect(usd1).toHaveValue('155');
  await expect(page.locator('#batch-2-usd_price')).toHaveValue('155');
  await expect(otherPrice).toHaveValue(original);
  const deskPrev = page.waitForResponse(r => r.url().endsWith('/batch-edit/preview'));
  await page.locator('[data-batch-preview]').click();
  expect((await deskPrev).status()).toBe(200);
  const deskApply = page.waitForResponse(r => r.url().endsWith('/batch-edit/apply'));
  await page.locator('[data-batch-apply]').click();
  expect((await deskApply).status()).toBe(200);
  await expect(usd1).toHaveValue('155');
});

test('batch drafts survive preview failure and incomplete list refreshes until explicitly discarded', async ({ page }, info) => {
  await signInDirectory(page);
  await page.goto(storePrices);
  await page.getByRole('checkbox', { name: 'Select record 1' }).check();
  await page.locator('[data-batch-open-selected]').click();
  await expect(page.locator('[data-batch-fill-apply]')).toHaveText('Apply to selected (1)');
  const price = page.locator('#batch-1-price');
  const preview = page.locator('[data-batch-preview]');
  await price.fill('13777');
  await page.route('**/batch-edit/preview', route => route.fulfill({ status: 503 }), { times: 1 });
  await preview.click();
  await expect(page.getByText('Could not update the preview.', { exact: true })).toBeVisible();
  await expect(price).toBeEditable();
  await price.fill('13778');
  await preview.click();
  await page.locator('[data-batch-preview-back]').click();

  const refresh = page.getByRole('button', { name: 'Refresh', exact: true });
  const discard = page.getByRole('dialog', { name: 'Discard unsaved changes?' });
  for (const missing of ['descriptor', 'visible', 'row']) {
    const pendingRefresh = Promise.withResolvers();
    await page.route(url => url.pathname === storePrices, async route => {
      const response = await route.fetch();
      const json = await response.json();
      if (missing === 'descriptor') delete json.props.batchEdit;
      else if (missing === 'row') delete json.props.batchEdit.rows['1'];
      else {
        // Keep the server's edit descriptor, but lose the row from the visible list.
        const rows = json.props.gridScroll?.data ?? json.props.rows;
        rows.splice(rows.findIndex(row => row.id === '1'), 1);
        await pendingRefresh.promise;
      }
      await fulfillModified(route, response, { json });
    }, { times: 1 });
    await refresh.click();
    if (missing === 'visible') {
      try {
        await preview.click();
        await expect(page.locator('[data-batch-preview-body]')).toBeVisible();
      } finally {
        pendingRefresh.resolve();
      }
    }
    await expect(page.locator('[data-batch-unavailable]')).toBeVisible();
    await expect(page.getByText('Data refreshed.', { exact: true })).toHaveCount(0);
    await expect(price).toHaveCount(0);
    await expect(preview).toHaveCount(0);
    const output = process.env.FLINT_TEST_BATCH_SCREENSHOTS;
    if (output && missing === 'descriptor' && process.env.FLINT_TEST_BATCH_EDIT === 'sqlite') {
      await page.mouse.move(1, 1);
      await page.screenshot({ path: output + '/batch-' + info.project.name + '.png', animations: 'disabled' });
    }
    await page.locator('[data-batch-close]').click();
    if (missing !== 'row') {
      await discard.getByRole('button', { name: 'Cancel' }).click();
      await page.getByRole('button', { name: 'Check again' }).click();
      await expect(price).toHaveValue('13778');
      await expect(page.locator('[data-batch-fill-apply]')).toHaveText('Apply to selected (1)');
      await expect(preview).toBeEnabled();
      await expect(page.locator('[data-batch-preview-body]')).toHaveCount(0);
    } else {
      await discard.getByRole('button', { name: 'Discard changes' }).click();
      await expect(page.locator('[data-batch-editor]')).toHaveCount(0);
    }
  }
});

test('a failed batch refresh leaves the draft locked until fresh rows arrive', async ({ page }) => {
  await signInDirectory(page);
  await page.goto(priceDesk);
  const price = page.locator('#batch-1-usd_price');
  await price.fill('161');
  const preview = page.locator('[data-batch-preview]');
  await preview.click();
  // Keep interception active across the failed write and the first read.
  // The price input is already disabled while previewing, so it cannot tell
  // us that the failed write has been processed and the dialog has closed.
  await page.route('**/price-desk/rows', route => route.fulfill({ status: 503 }), { times: 1 });
  await page.route('**/batch-edit/apply', route => route.fulfill({ status: 503 }), { times: 1 });
  const apply = page.locator('[data-batch-apply]');
  await apply.click();
  const reload = page.locator('[data-batch-reload-unknown]');
  await expect(apply).toBeHidden();
  await expect(reload).toBeVisible();
  await expect(price).toBeDisabled();
  const [failedRead] = await Promise.all([page.waitForResponse('**/price-desk/rows'), reload.click()]);
  expect(failedRead.status()).toBe(503);
  await expect(price).toBeDisabled();
  await expect(preview).toBeDisabled();
  await reload.click();
  await expect(preview).toBeEnabled();
  await expect(price).toHaveValue('161');
  // The native dialog keeps its footer mounted even when closed.
  await expect(page.locator('[data-batch-preview-body]')).toHaveCount(0);
  await expect(page.locator('[data-batch-apply]')).toBeHidden();
  await preview.click();
  await expect(page.locator('[data-batch-apply]')).toBeEnabled();
  await expect(page.locator('[data-batch-preview-body]')).toBeVisible();
});
