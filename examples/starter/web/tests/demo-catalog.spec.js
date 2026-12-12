import { expect, test } from '@playwright/test';

import { signIn } from './support.js';

test('shows native relationships from the local demo catalog', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/demo-products');
  await expect(page.getByRole('heading', { name: 'Demo products' })).toBeVisible();

  const lamp = page.getByRole('row').filter({
    has: page.getByRole('cell', { name: 'Signal Lamp', exact: true }),
  });
  await expect(page.getByRole('columnheader', { name: 'ID', exact: true })).toBeVisible();
  await expect(lamp.getByRole('cell').first()).toHaveText(/^\d+$/);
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
  await expect(page.getByRole('columnheader', { name: 'ID', exact: true })).toBeVisible();
  await expect(seller.getByRole('cell').first()).toHaveText(/^\d+$/);
  for (const product of ['Signal Lamp', 'Desk Mat', 'Cable Clip']) {
    await expect(seller.getByRole('cell', { name: new RegExp(product) })).toBeVisible();
  }
});

test('searches related values and combines exact relation filters', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ colorScheme: 'dark' });
  await signIn(page);
  await page.goto('/admin/demo-products');
  const search = page.getByRole('searchbox', { name: 'Search' });
  await expect(search).toBeVisible();
  const colors = await search.evaluate(input => {
    const sample = document.createElement('span');
    sample.style.backgroundColor = 'var(--flint-input-background)';
    sample.style.borderColor = 'var(--flint-input-border)';
    input.after(sample);
    const expected = getComputedStyle(sample);
    const actual = getComputedStyle(input);
    const result = {
      background: actual.backgroundColor,
      border: actual.borderTopColor,
      themedBackground: expected.backgroundColor,
      themedBorder: expected.borderTopColor,
    };
    sample.remove();
    return result;
  });
  expect(colors.background).toBe(colors.themedBackground);
  expect(colors.border).toBe(colors.themedBorder);
  const productCell = (name) => page.getByRole('cell', { name, exact: true }).first();

  await search.fill('Riverside');
  await search.press('Enter');
  await expect(page).toHaveURL(/filter\.search=Riverside/);
  await expect(productCell('Signal Lamp')).toBeVisible();
  await expect(productCell('Desk Mat')).toHaveCount(0);

  await page.getByRole('button', { name: 'Filters', exact: true }).click();
  await page.getByRole('textbox', { name: 'Stores', exact: true }).fill('Missing');
  await page.getByRole('button', { name: 'Apply filters' }).click();
  await expect(page).toHaveURL(/filter\.stores\.name=Missing/);
  await expect(search).toHaveValue('Riverside');
  await expect(productCell('Signal Lamp')).toHaveCount(0);

  await page.getByRole('button', { name: 'Reset filters' }).click();
  await expect(page).toHaveURL(/filter\.search=Riverside/);
  await expect(productCell('Signal Lamp')).toBeVisible();
  await page.getByRole('button', { name: 'Clear search' }).click();
  await expect(page).toHaveURL(/\/admin\/demo-products$/);
  await expect(productCell('Desk Mat')).toBeVisible();
});
