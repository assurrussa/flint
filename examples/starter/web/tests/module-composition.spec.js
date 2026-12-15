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
    expect((await denied.goto(panel + '/training-sessions/create')).status()).toBe(403);
    if (process.env.FLINT_TEST_CUSTOM_FIELDDIR) {
      expect((await denied.request.get(panel + '/training-instructors?id=1')).status()).toBe(403);
    }
  } finally {
    await editor.close();
  }
});

if (process.env.FLINT_TEST_MODULE_COMPOSITION === '1') {
  test('external module composition: detect a links-only conflict in a second database', async ({ page, context }) => {
    await signIn(page);
    const sessions = panel + '/training-sessions';
    const save = page.getByRole('button', { name: 'Save', exact: true });
    await page.goto(sessions + '/create');
    const sessionTitle = page.getByRole('textbox', { name: 'Session title', exact: true });
    await sessionTitle.fill('Typography');
    await page.getByRole('combobox', { name: 'Campus' }).fill('Down');
    await page.getByRole('option', { name: 'Downtown' }).click();
    const instructors = page.getByRole('combobox', { name: 'Instructors' });
    await instructors.fill('Jordan');
    await page.getByRole('option', { name: 'Jordan Bell' }).click();
    await save.click();
    await expect(page).toHaveURL(sessions);

    const row = page.getByRole('row').filter({ hasText: 'Typography' });
    await row.getByRole('link', { name: 'Edit', exact: true }).click();
    const remove = page.getByRole('button', { name: 'Remove Jordan Bell' });
    await expect(remove).toBeVisible();
    const stale = await context.newPage();
    try {
      await stale.goto(page.url());
      const title = stale.getByRole('textbox', { name: 'Session title', exact: true });
      await title.fill('Typography for designers');
      await remove.click();
      await save.click();
      await expect(page).toHaveURL(sessions);
      await stale.getByRole('button', { name: 'Save', exact: true }).click();
      await expect(stale.getByText('Reopen the record to edit the latest version.')).toBeVisible();
      await expect(stale.getByRole('button', { name: 'Apply my changes' })).toHaveCount(0);
      await expect(title).toHaveValue('Typography for designers');
    } finally {
      await stale.close();
    }
    await row.getByRole('link', { name: 'Edit', exact: true }).click();
    await expect(sessionTitle).toHaveValue('Typography');
    await expect(remove).toHaveCount(0);
  });

  if (process.env.FLINT_TEST_CUSTOM_FIELDDIR) {
    test('external module composition: shortlist instructors in a standalone SDK picker', async ({ page }) => {
      await signIn(page);
      await page.goto(panel + '/training-planner');
      const picker = page.getByRole('combobox', { name: 'Shortlist' });
      const remove = page.getByRole('button', { name: 'Remove Jordan Bell' });
      await expect(remove).toBeVisible();
      await picker.fill('Ari');
      await expect(page.getByRole('option', { name: 'Ari Fox' })).toBeVisible();
      await picker.press('ArrowDown');
      await picker.press('Enter');
      await expect(page.getByRole('button', { name: 'Remove Ari Fox' })).toBeVisible();
      await remove.click();
      await expect(remove).toHaveCount(0);
      await expect(picker).toBeFocused();
    });
  }
}
