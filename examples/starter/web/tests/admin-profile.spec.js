import { expect, test } from '@playwright/test';
import { field, signIn } from './support.js';

const profilesURL = '/admin/admin-profiles';

test('host owner assigns a store in Flint without granting the editor profile access', async ({ page, browser }) => {
  await signIn(page);
  await page.goto('/admin');
  await page.locator('#flint-sidebar').getByRole('link', { name: 'Admin profiles', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/admin-profiles$/);
  const profile = page.getByRole('row').filter({ hasText: 'editor@example.test' });
  await expect(profile).toContainText('Riverside');
  await profile.getByRole('link', { name: 'Edit' }).click();
  await expect(page).toHaveURL(/\/edit$/);
  const editURL = new URL(page.url()).pathname;
  await field(page, 'Job title').fill('Regional editor');
  await field(page, 'Assigned store').selectOption({ label: 'Hilltop' });
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(profile).toContainText('Hilltop');
  await expect(profile).toContainText('Regional editor');
  await profile.getByRole('link', { name: 'Edit' }).click();
  await expect(field(page, 'Job title')).toHaveValue('Regional editor');

  const isolated = await browser.newContext({ baseURL: new URL(page.url()).origin });
  try {
    const editor = await isolated.newPage();
    await signIn(editor, 'editor@example.test');
    expect((await editor.goto('/admin')).status()).toBe(200);
    await expect(editor.getByRole('link', { name: 'Admin profiles', exact: true })).toHaveCount(0);
    expect((await editor.goto(profilesURL)).status()).toBe(403);
    expect((await editor.goto(editURL)).status()).toBe(403);
  } finally {
    await isolated.close();
  }
});
