import { join } from 'node:path';
import { expect, test } from '@playwright/test';
import { field, signInDirectory } from './support.js';

test.use({ locale: 'en-US', reducedMotion: 'reduce', deviceScaleFactor: 1, hasTouch: true });

const sellers = '/panel/demo-sellers';
const button = (scope, name) => scope.getByRole('button', { name, exact: true });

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
  const name = field(page, 'Seller');
  const slug = field(page, 'Slug');
  const save = button(page, 'Save');
  const fromName = button(page, 'Generate from Seller');
  await name.fill('North Point');
  await expect(slug).toHaveValue('north-point');
  await slug.fill('northpoint');
  await name.fill('North Point Studio');
  await expect(fromName).toHaveAttribute('title', 'north-point-studio');
  await expect(slug).toHaveValue('northpoint');
  await expect(page.getByText('/sellers/northpoint', { exact: true })).toBeVisible();
  await save.click();
  await expect(page).toHaveURL(sellers);

  const row = page.getByRole('row').filter({ has: page.getByRole('cell', { name: 'North Point Studio', exact: true }) });
  const edit = row.getByRole('link', { name: 'Edit', exact: true });
  const url = await edit.getAttribute('href');
  await edit.click();
  await expect(slug).toHaveValue('northpoint');
  await name.fill('North Point Workshop');
  await expect(fromName).toHaveAttribute('title', 'north-point-workshop');
  await expect(slug).toHaveValue('northpoint');
  await save.click();
  await expect(page).toHaveURL(sellers);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(url);
  await expect(name).toHaveValue('North Point Workshop');
  await expect(slug).toHaveValue('northpoint');
  const id = new URL(page.url()).pathname.split('/').at(-2);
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
  await save.click();
  await expect(page).toHaveURL(sellers);
  await page.goto(url);
  await expect(slug).toHaveValue('north-point-workshop');
  await slug.clear();
  await save.click();
  await expect(page).toHaveURL(sellers);
  await page.goto(url);
  await expect(slug).toHaveValue('');
  await expect(name).toHaveValue('North Point Workshop');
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
