import { join } from 'node:path';
import { expect, test } from '@playwright/test';
import { checkStockClient, field, isFormSubmission, signInDirectory } from './support.js';

test.use({ locale: 'en-US', reducedMotion: 'reduce', deviceScaleFactor: 1, hasTouch: true });

const sellers = '/panel/demo-sellers';
const button = (scope, name) => scope.getByRole('button', { name, exact: true });

async function saveSeller(page, method, path) {
  const [submitted] = await Promise.all([
    page.waitForRequest(request => isFormSubmission(request, method) && new URL(request.url()).pathname === path),
    button(page, 'Save').click(),
  ]);
  await expect(page).toHaveURL(sellers);
  return submitted.postDataJSON().values;
}

async function capture(page, name) {
  const directory = process.env.FLINT_SLUG_SCREENSHOTS;
  if (!directory) return;
  await expect(page.locator('html')).toHaveAttribute('lang', 'en');
  await page.evaluate(() => document.fonts.ready);
  await page.screenshot({ path: join(directory, name + '.png'), animations: 'disabled', caret: 'hide' });
}

test('seller slugs follow the name on create and require explicit regeneration on edit', async ({ page }, { project }) => {
  await signInDirectory(page);
  await page.goto(sellers + '/create');
  await checkStockClient(page, project.name);
  const name = field(page, 'Seller');
  const slug = field(page, 'Slug');
  const fromName = button(page, 'Generate from Seller');
  await name.fill('North Point');
  await expect(slug).toHaveValue('north-point');
  await slug.fill('northpoint');
  await name.fill('North Point Studio');
  await expect(fromName).toHaveAttribute('title', 'north-point-studio');
  await expect(slug).toHaveValue('northpoint');
  await expect(page.getByText('/sellers/northpoint', { exact: true })).toBeVisible();
  expect(await saveSeller(page, 'POST', sellers)).toHaveProperty('slug', 'northpoint');

  const row = page.getByRole('row').filter({ has: page.getByRole('cell', { name: 'North Point Studio', exact: true }) });
  const edit = row.getByRole('link', { name: 'Edit', exact: true });
  const url = await edit.getAttribute('href');
  await edit.click();
  await expect(slug).toHaveValue('northpoint');
  const record = new URL(url, page.url()).pathname.replace(/\/edit$/, '');
  await name.fill('North Point Workshop');
  await expect(fromName).toHaveAttribute('title', 'north-point-workshop');
  await expect(slug).toHaveValue('northpoint');
  expect(await saveSeller(page, 'PATCH', record)).not.toHaveProperty('slug');

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(url);
  await expect(name).toHaveValue('North Point Workshop');
  await expect(slug).toHaveValue('northpoint');
  const id = record.split('/').at(-1);
  const fromID = button(page, 'Generate from ID');
  await fromID.click();
  await expect(slug).toHaveValue(id);
  await fromName.click();
  await expect(slug).toHaveValue('north-point-workshop');
  await expect(page.getByText('/sellers/north-point-workshop', { exact: true })).toBeVisible();
  for (const control of [fromName, fromID]) {
    const bounds = await control.boundingBox();
    expect(bounds.height).toBeGreaterThanOrEqual(44);
    expect(bounds.x + bounds.width).toBeLessThanOrEqual(390);
  }
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await capture(page, 'slug-seller-mobile-' + project.name);
  expect(await saveSeller(page, 'PATCH', record)).toHaveProperty('slug', 'north-point-workshop');
  await page.goto(url);
  await expect(slug).toHaveValue('north-point-workshop');
  await slug.clear();
  expect(await saveSeller(page, 'PATCH', record)).toHaveProperty('slug', '');
  await page.goto(url);
  await expect(slug).toHaveValue('');
  await expect(name).toHaveValue('North Point Workshop');
});

test('clearing a suggested slug on create survives another preview and reopening', async ({ page }) => {
  await signInDirectory(page);
  await page.goto(sellers + '/create');
  const name = field(page, 'Seller');
  const slug = field(page, 'Slug');
  await name.fill('South Point');
  await expect(slug).toHaveValue('south-point');
  await slug.clear();
  await name.fill('South Point Studio');
  await expect(button(page, 'Generate from Seller')).toHaveAttribute('title', 'south-point-studio');
  await expect(slug).toHaveValue('');
  expect(await saveSeller(page, 'POST', sellers)).toHaveProperty('slug', '');
  const row = page.getByRole('row').filter({ has: page.getByRole('cell', { name: 'South Point Studio', exact: true }) });
  await row.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(name).toHaveValue('South Point Studio');
  await expect(slug).toHaveValue('');
});

test.describe('desktop gallery', () => {
  test.use({ hasTouch: false, viewport: { width: 1600, height: 900 } });

  test('the editable slug offers three sources and reset', async ({ page }, { project }) => {
    await signInDirectory(page);
    await page.goto('/panel/ui-gallery');
    const slug = page.locator('#gallery-field-slug');
    await expect(slug).toHaveValue('desk-lamp');
    for (const [source, value] of [['Code', 'lmp-84'], ['UID', '1248'], ['Title', 'desk-lamp']]) {
      await button(page, 'Generate from ' + source).click();
      await expect(slug).toHaveValue(value);
      await expect(page.getByText('/products/' + value, { exact: true })).toBeVisible();
    }
    await capture(page, 'slug-gallery-' + project.name);
    await slug.fill('brass-lamp');
    await expect(page.getByText('/products/brass-lamp', { exact: true })).toBeVisible();
    await button(page, 'Reset example').click();
    await button(page.getByRole('dialog', { name: 'Reset the example?' }), 'Reset').click();
    await expect(slug).toHaveValue('desk-lamp');
  });
});
