import { expect, test } from '@playwright/test';
import { signInDirectory } from './support.js';

const collections = '/panel/demo-collections';

async function choose(page, field, name) {
  const input = page.getByRole('combobox', { name: field, exact: true });
  await input.fill(name);
  await page.getByRole('option', { name, exact: true }).click();
}

test('saves a collection with its products and preserves links on cancel', async ({ page }) => {
  await signInDirectory(page);
  const save = page.getByRole('button', { name: 'Save', exact: true });
  await page.goto('/panel/demo-sellers/create');
  await page.getByLabel('Seller', { exact: true }).fill('Lakeside Supplies');
  await save.click();
  await expect(page).toHaveURL('/panel/demo-sellers');

  await page.goto(collections + '/create');
  const name = page.getByLabel('Collection name', { exact: true });
  const products = page.getByRole('combobox', { name: 'Products', exact: true });
  const removeMat = page.getByRole('button', { name: 'Remove Desk Mat', exact: true });
  const removeClip = page.getByRole('button', { name: 'Remove Cable Clip', exact: true });
  await name.fill('Studio essentials');
  await choose(page, 'Seller', 'Northwind Works');
  await choose(page, 'Products', 'Desk Mat');
  await expect(removeMat).toBeVisible();
  await choose(page, 'Products', 'Cable Clip');
  await expect(removeClip).toBeVisible();
  await choose(page, 'Seller', 'Lakeside Supplies');
  await expect(products).toHaveAttribute('aria-invalid', 'true');
  await expect(name).toHaveValue('Studio essentials');
  await choose(page, 'Seller', 'Northwind Works');
  await expect(products).not.toHaveAttribute('aria-invalid', 'true');
  await save.click();
  await expect(page).toHaveURL(collections);
  const row = page.getByRole('row').filter({ hasText: 'Studio essentials' });
  const edit = row.getByRole('link', { name: 'Edit', exact: true });
  await edit.click();
  await expect(removeClip).toBeVisible();
  await removeMat.click();
  await page.getByRole('link', { name: 'Cancel', exact: true }).click();
  await page.getByRole('dialog', { name: 'Discard unsaved changes?' })
    .getByRole('button', { name: 'Discard changes' }).click();
  await edit.click();
  await page.setViewportSize({ width: 375, height: 812 });
  await expect(removeClip).toBeVisible();
  await expect(removeMat).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
  await removeMat.click();
  await save.click();
  await expect(page).toHaveURL(collections);
  await page.setViewportSize({ width: 1280, height: 800 });
  await edit.click();
  await expect(removeClip).toBeVisible();
  await expect(removeMat).toHaveCount(0);
});
