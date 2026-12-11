import { expect, test } from '@playwright/test';

import { signIn } from './support.js';

const panel = '/office';
const review = panel + '/change-approvals';

test('external module composition: replace landing, extend Settings, approve a scoped record', async ({ page, browser, baseURL }) => {
  test.skip(process.env.FLINT_TEST_MODULE_COMPOSITION !== '1', 'Requires the generated external starter consumer');

  expect((await page.request.get('/healthz')).status()).toBe(204);

  await page.goto(review);
  await expect(page).toHaveURL(/\/login$/);
  await signIn(page);
  await page.getByRole('link', { name: 'Open Flint admin' }).click();
  await expect(page).toHaveURL(panel);
  const inbox = page.getByRole('link', { name: 'Owner review inbox', exact: true });
  await expect(inbox).toHaveAttribute('href', review);
  await page.getByRole('link', { name: 'Settings', exact: true }).first().click();
  const accessReview = page.getByRole('link', { name: 'Catalog access review', exact: true });
  await expect(accessReview).toHaveAttribute('href', review);
  await expect(page.locator('.flint-settings-group').filter({ has: accessReview })).toContainText('Project settings');
  await accessReview.click();
  await expect(page).toHaveURL(review);
  await expect(page.getByRole('heading', { name: 'Change approvals' })).toBeVisible();
  await expect(page.getByRole('row').filter({ hasText: 'Office' })).toHaveCount(0);
  await expect(page.getByRole('row').filter({ hasText: 'Other team' })).toHaveCount(0);

  const item = page.getByRole('row').filter({ hasText: 'Restricted' });
  await expect(page.getByRole('columnheader', { name: 'Category number' })).toHaveCount(0);
  await item.getByRole('button', { name: 'View', exact: true }).click();
  const detail = page.getByRole('dialog', { name: 'View record' });
  await expect(detail.getByText('Category number')).toBeVisible();
  await expect(detail.getByText('Approved')).toHaveCount(0);
  await page.keyboard.press('Escape');
  await item.getByRole('button', { name: 'Row actions' }).click();
  await item.getByRole('button', { name: 'Approve category' }).click();
  await expect(item.getByRole('button', { name: 'Row actions' })).toHaveCount(0);
  await item.getByRole('link', { name: /edit/i }).click();
  await expect(page).toHaveURL(/\/change-approvals\/\d+\/edit$/);
  const edit = new URL(page.url()).pathname;
  await expect(page.getByRole('checkbox', { name: 'Approved' })).toBeChecked();
  await page.getByRole('checkbox', { name: 'Approved' }).uncheck();
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(review);
  await page.goto(edit);
  await expect(page.getByRole('checkbox', { name: 'Approved' })).not.toBeChecked();

  const editor = await browser.newContext({ baseURL });
  try {
    const denied = await editor.newPage();
    await signIn(denied, 'editor@example.test');
    await denied.goto(panel);
    await expect(denied.getByRole('link', { name: 'Owner review inbox', exact: true })).toHaveCount(0);
    await denied.goto(panel + '/settings');
    await expect(denied.getByRole('link', { name: 'Catalog access review', exact: true })).toHaveCount(0);
    expect((await denied.goto(review)).status()).toBe(403);
    expect((await denied.goto(edit)).status()).toBe(403);
  } finally {
    await editor.close();
  }
});
