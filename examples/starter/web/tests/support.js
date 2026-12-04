import { expect } from '@playwright/test';

export const hostHeading = 'Flint example host';

export async function signIn(page, email = 'admin@example.test') {
  await page.goto('/login');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill('local-flint-demo');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('heading', { name: hostHeading })).toBeVisible();
}

export function field(page, name) {
  return page.getByLabel(name, { exact: true });
}
