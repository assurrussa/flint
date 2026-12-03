import { expect, test } from '@playwright/test';

import { field, signIn } from './support.js';

const categoriesURL = '/admin/categories';

test('visible progress ends before the explicit refresh notification expires', async ({ page }) => {
  await signIn(page);
  await page.goto(categoriesURL);
  const progress = page.locator('.flint-request-progress');
  const notice = page.locator('.flint-notification[data-type="info"]');
  let release;
  const wait = new Promise(resolve => { release = resolve });
  await page.route('**/admin/categories', async route => {
    await wait;
    await route.continue();
  }, { times: 1 });

  try {
    await page.getByRole('button', { name: 'Refresh', exact: true }).click();
    await expect(progress).toBeVisible();
    await expect(notice).toHaveCount(0);
  } finally {
    release();
  }
  await expect(progress).toBeHidden();
  await expect(notice).toHaveCount(1);
  await expect(notice).toContainText('Data refreshed.');
  await notice.getByRole('button', { name: 'Close notification' }).focus();
  await expect(notice).toHaveAttribute('data-paused', 'true');
  await notice.getByRole('button', { name: 'Close notification' }).press('Enter');
  await expect(notice).toHaveCount(0);
});

test('technical details of a failed page visit expire from browser history', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin');
  await page.route('**/admin/categories', route => route.fulfill({
    status: 500,
    headers: { 'X-Inertia': 'true' },
    json: {
      component: 'Flint/Error',
      props: { error: { status: 500, requestId: 'history-case' } },
      flash: { flintDiagnostic: { operation: 'GET /admin/categories', code: 'test', reason: 'Temporary cause' } },
      url: categoriesURL,
      version: route.request().headers()['x-inertia-version'],
      encryptHistory: true,
    },
  }), { times: 1 });

  await page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Categories' }).click();
  await page.getByText('Technical details', { exact: true }).click();
  await expect(page.getByText('Temporary cause')).toBeVisible();
  await page.getByRole('link', { name: 'Return to dashboard' }).click();
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
  await page.goBack();
  await expect(page).toHaveURL(new RegExp(categoriesURL + '$'));
  await expect(page.getByText('Temporary cause')).toHaveCount(0);
  await expect(page.getByText('Technical details', { exact: true })).toHaveCount(0);
});

for (const [email, canDiagnose] of [['admin@example.test', true], ['editor@example.test', false]]) {
  test(`server details follow diagnostics permission for ${email}`, async ({ page }) => {
    test.skip(process.env.FLINT_TEST_AUDIT_FAILURE !== 'true' || process.env.FLINT_DIAGNOSTICS !== 'true',
      'Requires the starter audit and diagnostics options.');
    await signIn(page, email);
    await page.goto(categoriesURL);
    await page.getByRole('link', { name: 'New record' }).click();
    await field(page, 'Name').fill('Rollback example');
    const response = page.waitForResponse(result => result.request().method() === 'POST' &&
      new URL(result.url()).pathname === categoriesURL);
    await page.getByRole('button', { name: 'Save' }).click();
    const result = await response;
    expect(result.status()).toBe(500);
    const body = await result.json();
    expect(body.requestId).toBe(result.headers()['x-request-id']);
    expect(Boolean(body.diagnostic)).toBe(canDiagnose);

    const toast = page.locator('.flint-notification[data-type="error"]');
    await expect(toast).toContainText(body.requestId);
    await expect(toast).toContainText('The result could not be confirmed.');
    await expect(page.getByRole('button', { name: 'Save' })).toBeDisabled();
    const details = toast.getByText('Technical details', { exact: true });
    if (canDiagnose) {
      await details.click();
      await expect(toast).toContainText('category_audit_rejected');
      await expect(toast).toContainText('The category audit rejected the transaction.');
    } else {
      await expect(details).toHaveCount(0);
    }
  });
}
