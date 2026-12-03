import { expect, test } from '@playwright/test';

import { field, hostHeading, signIn } from './support.js';

const categoriesURL = '/admin/categories';

function row(page, name) {
  return page.getByRole('row').filter({ hasText: name });
}

async function openPanelFromHost(page) {
  await page.getByRole('link', { name: 'Open Flint admin' }).click();
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
}

async function openCategories(page) {
  await page.getByRole('link', { name: 'Categories', exact: true }).first().click();
  await expect(page.getByRole('heading', { name: 'Categories' })).toBeVisible();
}

test('isolates the application and panel across browser history', async ({ page }) => {
  const runtimeErrors = [];
  page.on('pageerror', (error) => runtimeErrors.push(error.message));

  await page.goto(categoriesURL);
  await expect(page).toHaveURL(/\/login$/);
  await signIn(page);
  await openPanelFromHost(page);
  await openCategories(page);
  await expect(row(page, 'Office')).toBeVisible();
  await field(page, 'Name').fill('Office');
  await page.getByRole('button', { name: 'Filter' }).click();
  await expect(row(page, 'Office')).toBeVisible();
  await expect(row(page, 'Restricted')).toHaveCount(0);
  await page.getByRole('link', { name: 'Clear filters' }).click();
  await expect(row(page, 'Restricted')).toBeVisible();
  await page.getByRole('link', { name: 'Back to application' }).click();
  await expect(page.getByRole('heading', { name: hostHeading })).toBeVisible();
  await openPanelFromHost(page);
  await page.goBack();
  await expect(page.getByRole('heading', { name: hostHeading })).toBeVisible();
  await page.goForward();
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
  await page.getByRole('link', { name: 'Back to application' }).click();
  await expect(page.getByRole('heading', { name: hostHeading })).toBeVisible();
  await openPanelFromHost(page);
  await openCategories(page);
  await expect(page.getByRole('link', { name: 'New record' })).toBeVisible();
  expect(runtimeErrors).toEqual([]);
});

test('creates, edits, and deletes with validation and revision recovery', async ({ page, browser, baseURL }) => {
  await signIn(page);
  await page.goto(categoriesURL);
  await page.getByRole('link', { name: 'New record' }).click();

  await field(page, 'Description').fill('A description without a name');
  const failedSave = page.waitForResponse(res =>
    res.request().method() === 'POST' && new URL(res.url()).pathname === categoriesURL
  );
  await page.getByRole('button', { name: 'Save' }).click();
  expect((await failedSave).status()).toBe(422);
  await expect(field(page, 'Name').locator('..').getByText(/required/i)).toBeVisible();
  await expect(field(page, 'Description')).toHaveValue('A description without a name');

  await field(page, 'Name').fill('Browser example');
  await field(page, 'Description').fill('Original description');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(row(page, 'Browser example')).toBeVisible();
  await row(page, 'Browser example').getByRole('link', { name: 'Edit' }).click();

  const secondSession = await browser.newContext({ baseURL });
  try {
    const second = await secondSession.newPage();
    await signIn(second, 'editor@example.test');
    await second.goto(page.url());
    await field(page, 'Name').fill('Browser renamed');
    await field(second, 'Description').fill('Concurrent description');
    await second.getByRole('button', { name: 'Save' }).click();
    await expect(row(second, 'Browser example')).toBeVisible();
  } finally {
    await secondSession.close();
  }

  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('heading', { name: 'Record changed' })).toBeVisible();
  await expect(field(page, 'Name')).toHaveValue('Browser renamed');
  await page.getByRole('button', { name: 'Apply my changes' }).click();
  await expect(row(page, 'Browser renamed')).toBeVisible();
  await row(page, 'Browser renamed').getByRole('link', { name: 'Edit' }).click();
  await expect(field(page, 'Description')).toHaveValue('Concurrent description');

  page.on('dialog', (dialog) => dialog.accept());
  await page.getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`${categoriesURL}$`));
  await expect(row(page, 'Browser renamed')).toHaveCount(0);
});

test('external SDK renders custom sidebar, field, and appearance setting', async ({ page }, info) => {
  test.skip(!info.project.name.startsWith('custom-'), 'requires a consumer bundle');
  await signIn(page);
  await page.goto(categoriesURL);
  await expect(page.locator('#flint-sidebar').getByTestId('consumer-sidebar')).toHaveText('Consumer navigation');
  await page.getByRole('link', { name: 'New record' }).click();
  await expect(page.locator('#flint-sidebar').getByTestId('consumer-sidebar')).toHaveText('Consumer navigation');
  const customField = page.getByTestId('demo-description');
  await expect(customField).toBeVisible();
  await customField.fill('Consumer description');
  await expect(customField).toHaveValue('Consumer description');

  await page.locator('.flint-account summary').click();
  await page.getByRole('link', { name: 'Settings', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/settings\/interface$/);
  const settings = page.getByRole('navigation', { name: 'Settings' });
  await settings.getByRole('link', { name: 'Project appearance' }).click();
  await expect(page.getByTestId('consumer-appearance')).toHaveText('Custom control for Project appearance');
  await expect(page.getByRole('group', { name: 'Project palette' })).toHaveCount(0);
});
