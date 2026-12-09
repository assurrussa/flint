import { expect, test } from '@playwright/test';

test('formats, saves and reopens a message, with only a text summary in the grid', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const email = 'messages-owner@example.test';
  const password = 'starter-formatted-messages';
  await page.goto('/admin/login?lang=en');
  await page.getByRole('link', { name: 'Set up the first administrator' }).click();
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  await page.getByLabel('Email', { exact: true }).fill(email);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByLabel('Repeat password', { exact: true }).fill(password);
  await page.getByLabel('Setup token').fill(process.env.FLINT_TEST_SETUP_TOKEN);
  await Promise.all([
    page.waitForURL('**/admin/login'),
    page.getByRole('button', { name: 'Create administrator' }).click(),
  ]);
  await page.goto('/admin/login?lang=en');
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  await page.getByLabel('Email', { exact: true }).fill(email);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL(/\/admin$/);
  await page.goto('/admin/demo-messages');
  await page.getByRole('link', { name: 'New record' }).click();
  await page.getByRole('textbox', { name: 'Subject', exact: true }).fill('Browser note');
  const message = page.getByRole('textbox', { name: 'Message', exact: true });
  const save = page.getByRole('button', { name: 'Save', exact: true });
  await expect(message).toBeEditable();
  await save.click();
  await expect(message).toHaveAccessibleDescription('This field is required.');

  await message.fill('Hello world');
  await message.press('Control+a');
  await page.getByRole('button', { name: 'Bold', exact: true }).click();
  await expect(message.locator('strong')).toHaveText('Hello world');
  await message.press('Control+z');
  await expect(message.locator('strong')).toHaveCount(0);
  await message.press('Control+Shift+z');
  await expect(message.locator('strong')).toHaveText('Hello world');
  await save.click();
  const row = page.getByRole('row').filter({ hasText: 'Browser note' });
  await expect(row).toContainText('Hello world');
  await expect(row.locator('strong, em')).toHaveCount(0);

  await row.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(message.locator('strong')).toHaveText('Hello world');
  await page.reload();
  await expect(message.locator('strong')).toHaveText('Hello world');

  // Accept clipboard text, never external elements or attributes.
  await message.press('End');
  await message.evaluate(node => {
    const clipboardData = new DataTransfer();
    clipboardData.setData('text/plain', ' safe text');
    clipboardData.setData('text/html', '<img src="/should-never-load" onerror="alert(1)">');
    node.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true }));
  });
  await expect(message).toContainText('safe text');
  await expect(message.locator('img')).toHaveCount(0);
  await save.click();
  await expect(row).toContainText('Hello world safe text');
  await row.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(message).toContainText('safe text');
});
