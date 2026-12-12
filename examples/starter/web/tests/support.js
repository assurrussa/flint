import { expect } from '@playwright/test';

export const hostHeading = 'Flint example host';

export async function signInDirectory(page, email = 'directory-owner@example.test') {
  await page.goto('/panel/login?lang=en');
  await page.getByLabel('Email', { exact: true }).fill(email);
  await page.getByLabel('Password', { exact: true }).fill('directory-fixture-password');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL(/\/panel$/);
}

export async function signIn(page, email = 'admin@example.test') {
  await page.goto('/login');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill('local-flint-demo');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('heading', { name: hostHeading })).toBeVisible();
}

export function field(page, name) {
  // The table header and its visibility switch can share the field's label.
  return page.getByLabel(name, { exact: true }).and(page.locator('input:visible, select:visible, textarea:visible'));
}
