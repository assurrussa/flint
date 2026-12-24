import { expect, test } from '@playwright/test';

import { field, fulfillModified, isFormSubmission, signIn, visitWithResponse } from './support.js';

const categoriesURL = '/admin/categories';

test('visible progress ends before the explicit refresh notification expires', async ({ page }) => {
  await signIn(page);
  await page.goto(categoriesURL);
  const initial = JSON.parse(await page.locator('script[data-page]').textContent());
  expect(initial.props.feedbackMessages?.['Could not refresh the list.']?.type).toBe('error');
  const onceKeys = Object.entries(initial.onceProps ?? {})
    .filter(([, value]) => value.prop === 'feedbackMessages').map(([key]) => key);
  expect(onceKeys).toHaveLength(1);
  const [onceKey] = onceKeys;
  const progress = page.locator('.flint-request-progress');
  const notice = page.locator('.flint-notification[data-type="info"]');
  const fromServer = 'Refresh copy supplied with the Inertia page';
  let release;
  const wait = new Promise(resolve => { release = resolve });
  await page.route('**/admin/categories', async route => {
    await wait;
    expect(route.request().headers()).toMatchObject({ 'x-inertia': 'true', 'x-flint-refresh': '1' });
    expect(route.request().headers()['x-inertia-except-once-props']?.split(',')).toContain(onceKey);
    const response = await route.fetch();
    const data = await response.json();
    expect(data.props).not.toHaveProperty('feedbackMessages');
    expect(data.flash.notification).toMatchObject({ type: 'info', message: 'Data refreshed.' });
    data.flash.notification.message = fromServer;
    await fulfillModified(route, response, { json: data });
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
  await expect(notice).toContainText(fromServer);
  await notice.getByText(fromServer).hover();
  await expect(notice).toHaveAttribute('data-paused', 'true');
  await page.mouse.move(0, 0);
  await expect(notice).not.toHaveAttribute('data-paused', 'true');
  await notice.getByRole('button', { name: 'Close notification' }).focus();
  await expect(notice).toHaveAttribute('data-paused', 'true');
  await notice.getByRole('button', { name: 'Close notification' }).press('Enter');
  await expect(notice).toHaveCount(0);

  const refreshed = page.waitForResponse(response => response.request().headers()['x-flint-refresh'] === '1');
  await page.getByRole('button', { name: 'Refresh', exact: true }).click();
  const response = await refreshed;
  expect(response.status()).toBe(200);
  expect(response.request().headers()['x-inertia-except-once-props']?.split(',')).toContain(onceKey);
  const data = await response.json();
  expect(data.props).not.toHaveProperty('feedbackMessages');
  expect(data.flash.notification).toMatchObject({ type: 'info', message: 'Data refreshed.' });
  await expect(notice).toContainText(data.flash.notification.message);

  await page.reload();
  const boot = JSON.parse(await page.locator('script[data-page]').textContent());
  expect(boot.props.feedbackMessages).toEqual(initial.props.feedbackMessages);
});

test('narrow notifications and confirmations have reachable controls with reduced motion', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.setViewportSize({ width: 320, height: 568 });
  await signIn(page);
  await page.goto('/admin/ui-gallery');
  const button = name => page.getByRole('button', { name, exact: true });
  async function checkClose(name) {
    const close = button(name);
    await expect(close).toBeInViewport({ ratio: 1 });
    const { width, height } = await close.boundingBox();
    expect(Math.min(width, height)).toBeGreaterThanOrEqual(44);
    await close.click();
  }
  await button('Show notification').click();
  const alert = page.locator('.flint-notification');
  await expect(alert).toBeInViewport({ ratio: 1 });
  await expect(alert.locator('.flint-notification-time')).toBeHidden();
  await checkClose('Close notification');
  await expect(alert).toHaveCount(0);
  const reset = button('Reset example');
  await reset.click();
  await checkClose('Close');
  await expect(reset).toBeFocused();
});

test('uses the saved-page notification verbatim without replaying it through history', async ({ page }) => {
  await signIn(page);
  await page.goto(categoriesURL);
  await page.getByRole('link', { name: 'New record' }).click();
  await expect(page.getByRole('heading', { name: 'New record' })).toBeVisible();
  await field(page, 'Name').fill('Server notification fixture');
  const fromServer = { title: 'Server save title', message: 'Save copy supplied with the Inertia page' };
  await page.route('**/admin/categories', async route => {
    expect(route.request().method()).toBe('POST');
    expect(route.request().headers()).toMatchObject({ 'x-inertia': 'true', 'x-flint-form': '1' });
    // Playwright routes only the initial URL of a redirect chain. Fetch through
    // the real redirect to vary the destination page before giving it to Inertia.
    const response = await route.fetch();
    expect(response.ok()).toBeTruthy();
    const data = await response.json();
    expect(data.flash.notification).toMatchObject({ type: 'success', message: 'Record created.' });
    Object.assign(data.flash.notification, fromServer);
    await fulfillModified(route, response, { json: data });
  }, { times: 1 });

  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('heading', { name: 'Categories' })).toBeVisible();
  const notice = page.locator('.flint-notification[data-type="success"]');
  await expect(notice).toHaveCount(1);
  await expect(notice).toContainText(fromServer.title);
  await expect(notice).toContainText(fromServer.message);
  await notice.getByRole('button', { name: 'Close notification' }).click();

  await page.goBack();
  await expect(page.getByRole('heading', { name: 'New record' })).toBeVisible();
  await page.goForward();
  await expect(page.getByRole('heading', { name: 'Categories' })).toBeVisible();
  await expect(notice).toHaveCount(0);
});

for (const followup of ['network error', 'forbidden redirect']) {
  test(`keeps a save unconfirmed after a ${followup} following the write`, async ({ page }) => {
    await signIn(page);
    await page.goto(categoriesURL);
    await page.getByRole('link', { name: 'New record' }).click();
    const name = `Unconfirmed save fixture (${followup})`;
    const save = page.getByRole('button', { name: 'Save' });
    await field(page, 'Name').fill(name);
    await page.route('**/admin/categories', async route => {
      expect(route.request().method()).toBe('POST');
      const response = await route.fetch({ maxRedirects: 0 });
      expect(response.status()).toBe(303);
      if (followup === 'network error') await route.abort();
      else await route.fulfill({ status: 403, body: 'Forbidden' });
    }, { times: 1 });

    await save.click();
    await expect(page.locator('.flint-notification[data-type="error"]')).toContainText('The result could not be confirmed.');
    await expect(save).toBeDisabled();
    await expect(field(page, 'Name')).toHaveValue(name);
    await expect(page.locator('.flint-notification[data-type="success"]')).toHaveCount(0);
    await page.goto(categoriesURL + '?filter.name=' + encodeURIComponent(name));
    await expect(page.getByRole('row').filter({ hasText: name })).toHaveCount(1);
    await expect(page.locator('.flint-notification[data-type="success"]')).toHaveCount(0);
  });
}

test('technical details of a failed page visit expire from browser history', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin');
  const link = page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Categories' });
  await visitWithResponse(page, { path: categoriesURL, link, heading: '500', status: 500 }, route => route.fulfill({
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
  }));

  const requestId = page.getByText('history-case', { exact: true });
  await expect(requestId).toBeVisible();
  await page.getByText('Technical details', { exact: true }).click();
  await expect(page.getByText('Temporary cause')).toBeVisible();
  await page.getByRole('link', { name: 'Return to dashboard' }).click();
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
  await page.goBack();
  await expect(page).toHaveURL(new RegExp(categoriesURL + '$'));
  await expect(requestId).toBeVisible();
  await expect(page.getByText('Temporary cause')).toHaveCount(0);
  await expect(page.getByText('Technical details', { exact: true })).toHaveCount(0);
});

const diagnostics = process.env.FLINT_TEST_AUDIT_FAILURE === 'true' && process.env.FLINT_DIAGNOSTICS === 'true';
for (const [email, canDiagnose] of diagnostics ? [['admin@example.test', true], ['editor@example.test', false]] : []) {
  test(`server details follow diagnostics permission for ${email}`, async ({ page }) => {
    await signIn(page, email);
    await page.goto(categoriesURL);
    await page.getByRole('link', { name: 'New record' }).click();
    await field(page, 'Name').fill('Rollback example');
    const response = page.waitForResponse(result => isFormSubmission(result.request(), 'POST') &&
      new URL(result.url()).pathname === categoriesURL);
    await page.getByRole('button', { name: 'Save' }).click();
    const result = await response;
    expect(result.status()).toBe(500);
    const body = await result.json();
    const { requestId } = body.props.error;
    expect(requestId).toBe(result.headers()['x-request-id']);
    expect(Boolean(body.flash?.flintDiagnostic)).toBe(canDiagnose);

    const toast = page.locator('.flint-notification[data-type="error"]');
    await expect(toast).toContainText(requestId);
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
