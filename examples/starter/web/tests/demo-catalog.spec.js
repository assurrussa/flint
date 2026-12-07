import { expect, test } from '@playwright/test';

import { signIn } from './support.js';

test('shows native relationships from the local demo catalog', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/demo-products');
  await expect(page.getByRole('heading', { name: 'Demo products' })).toBeVisible();

  const lamp = page.getByRole('row').filter({
    has: page.getByRole('cell', { name: 'Signal Lamp', exact: true }),
  });
  await expect(lamp.getByRole('cell', { name: 'Northwind Works', exact: true })).toBeVisible();
  await expect(lamp.getByRole('cell', { name: 'DEMO-LAMP', exact: true })).toBeVisible();
  await expect(lamp.getByRole('cell', { name: /Riverside.*Hilltop|Hilltop.*Riverside/ })).toBeVisible();
  await expect(lamp.getByRole('cell', { name: /Desk Mat.*Cable Clip|Cable Clip.*Desk Mat/ })).toBeVisible();
  await expect(lamp.getByRole('link', { name: 'Edit', exact: true })).toHaveCount(0);
  await expect(lamp.getByRole('button', { name: 'Delete', exact: true })).toHaveCount(0);

  await page.goto('/admin/demo-sellers');
  await expect(page.getByRole('heading', { name: 'Demo sellers' })).toBeVisible();
  const seller = page.getByRole('row').filter({
    has: page.getByRole('cell', { name: 'Northwind Works', exact: true }),
  });
  for (const product of ['Signal Lamp', 'Desk Mat', 'Cable Clip']) {
    await expect(seller.getByRole('cell', { name: new RegExp(product) })).toBeVisible();
  }
});
