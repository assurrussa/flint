import { expect, test } from '@playwright/test';

import { checkStockClient, signIn } from './support.js';

test('shows native relationships from the local demo catalog', async ({ page }, { project }) => {
  await signIn(page);
  await page.goto('/admin/demo-products');
  await expect(page.getByRole('heading', { name: 'Demo products' })).toBeVisible();

  expect(await page.locator('script[data-page]').first().textContent()).not.toContain('flintInspector');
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
  await checkStockClient(page, project.name);
  const seller = page.getByRole('row').filter({
    has: page.getByRole('cell', { name: 'Northwind Works', exact: true }),
  });
  await expect(page.getByRole('columnheader', { name: 'ID', exact: true })).toBeVisible();
  await expect(seller.getByRole('cell').first()).toHaveText(/^\d+$/);
  await expect(page.getByRole('link', { name: 'New record', exact: true })).toHaveCount(0);
  await expect(seller.getByRole('link', { name: 'Edit', exact: true })).toHaveCount(0);
  await expect(page.getByRole('columnheader', { name: 'Slug', exact: true })).toHaveCount(0);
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
  await expect(productCell('Signal Lamp')).toBeInViewport();
  expect(await page.locator('.flint-list-toolbar').evaluate(el => el.clientHeight)).toBeLessThanOrEqual(122);

  await page.getByRole('button', { name: 'Filters', exact: true }).click();
  await page.getByRole('textbox', { name: 'Stores', exact: true }).fill('Missing');
  await page.getByRole('button', { name: 'Apply filters' }).click();
  await expect(page).toHaveURL(/filter\.stores\.name=Missing/);
  await expect(search).toHaveValue('Riverside');
  await expect(productCell('Signal Lamp')).toHaveCount(0);
  const empty = page.locator('.flint-list .datagrid-empty[role="status"]');
  const clear = page.getByRole('button', { name: 'Clear search', exact: true });
  const holdEnter = async (control, target) => {
    await control.focus();
    await page.keyboard.down('Enter');
    try {
      await expect(target).toBeFocused();
      await page.keyboard.down('Enter');
    } finally {
      await page.keyboard.up('Enter');
    }
  };
  const combined = 'No records match this search and these filters.';
  await expect(empty).toContainText(combined);
  await expect(page.getByText(combined, { exact: false })).toHaveCount(1);
  await expect(page.getByRole('link', { name: 'New record' })).toHaveCount(0);
  await search.fill('');
  await expect(empty).toContainText(combined);
  let cleared = 0;
  page.on('request', request => {
    const url = new URL(request.url());
    if (url.pathname === '/admin/demo-products' && url.search === '?filter.stores.name=Missing') cleared++;
  });
  await holdEnter(clear, search);
  await expect(empty).toContainText('No records match these filters.');
  await expect(search).toBeFocused();
  expect(Object.fromEntries(new URL(page.url()).searchParams)).toEqual({ 'filter.stores.name': 'Missing' });
  await page.goBack();
  await expect(empty).toContainText(combined);
  await expect(search).toHaveValue('Riverside');
  expect(cleared).toBe(1);

  const filters = page.getByRole('button', { name: /^Filters(?: 1)?$/ });
  await filters.click();
  await holdEnter(page.getByRole('button', { name: 'Reset filters' }), filters);
  await expect(page).toHaveURL(/filter\.search=Riverside/);
  await expect(productCell('Signal Lamp')).toBeVisible();
  await expect(filters).toBeFocused();
  await expect(filters).toHaveAttribute('aria-expanded', 'false');
  await search.fill('No such product');
  await search.press('Enter');
  await expect(empty).toContainText('No results for this search.');
  await search.fill('Desk Mat');
  await expect(empty).toContainText('No results for this search.');
  await page.setViewportSize({ width: 320, height: 740 });
  if (!await page.locator('.flint-locale summary').isVisible()) await page.locator('details.flint-utilities > summary').click();
  await page.locator('.flint-locale summary').click();
  await page.getByRole('button', { name: 'Русский', exact: true }).click();
  await expect(empty).toContainText('По вашему запросу ничего не найдено.');
  expect(await empty.evaluate(node => node.scrollWidth <= node.clientWidth + 1)).toBeTruthy();
  if (!await page.locator('.flint-locale summary').isVisible()) await page.locator('details.flint-utilities > summary').click();
  await page.locator('.flint-locale summary').click();
  await page.getByRole('button', { name: 'English', exact: true }).click();
  await expect(empty).toContainText('No results for this search.');
  await clear.press('Enter');
  await expect(page).toHaveURL(/\/admin\/demo-products$/);
  await expect(search).toBeFocused();
  await expect(search).toHaveValue('');
  await expect(productCell('Desk Mat')).toBeVisible();
  await expect(empty).toHaveCount(0);
});

test('a new search supersedes an interrupted clear without restoring stale results', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/demo-products?filter.search=Notebook');
  const status = page.locator('.flint-list .datagrid-empty[role="status"]');
  await expect(status).toHaveText('No results for this search.');
  const release = Promise.withResolvers();
  await page.route('**/admin/demo-products', async route => {
    await release.promise;
    await route.continue();
  }, { times: 1 });
  try {
    await page.getByRole('button', { name: 'Clear search' }).press('Enter');
    await expect(status).toHaveText('Loading records…');
    const search = page.getByRole('searchbox', { name: 'Search' });
    await search.fill('Lamp');
    await search.press('Enter');
    await expect(page.getByRole('cell', { name: 'Signal Lamp', exact: true }).first()).toBeVisible();
  } finally {
    release.resolve();
  }
  await expect(page).toHaveURL(/filter\.search=Lamp$/);
  await expect(page.getByRole('cell', { name: 'Desk Mat', exact: true })).toHaveCount(0);
  await expect(status).toHaveCount(0);
});
