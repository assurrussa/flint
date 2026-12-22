import { expect, test } from '@playwright/test';
import { signIn, visitCategoriesWith } from './support.js';

const products = '/admin/demo-products';
const button = (page, name) => page.getByRole('button', { name, exact: true });

test('boolean shortcuts filter categories by deletion protection without replacing Only active', async ({ page }, info) => {
  await signIn(page);
  const list = '/admin/categories';
  await page.goto(list + '?sort=-name&page=999');
  const bar = page.getByRole('navigation', { name: 'Deletion protection', exact: true });
  const link = name => bar.getByRole('link', { name, exact: true });
  const current = bar.locator('[aria-current="page"]');
  const office = page.getByRole('row').filter({ hasText: 'Office' });
  const restricted = page.getByRole('row').filter({ hasText: 'Restricted' });
  await expect(bar.getByRole('link')).toHaveText(['All', 'Protected', 'Unprotected']);
  await expect(current).toHaveText('All');
  await expect(link('Protected')).toHaveAttribute('href', list + '?sort=-name&filter.locked=true');
  await link('All').focus();
  await page.keyboard.press('Tab');
  await expect(link('Protected')).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(list + '?sort=-name&filter.locked=true');
  await expect(current).toHaveText('Protected');
  await expect(restricted.locator('.flint-record-badge')).toHaveText('On');
  await expect(button(restricted, 'Delete')).toHaveCount(0);
  await expect(office).toHaveCount(0);
  await expect(page.getByRole('group', { name: 'Active filters' })).toHaveCount(0);
  await page.reload();
  await expect(current).toHaveText('Protected');
  for (const [width, height] of [[1280, 800], [390, 844]]) {
    await page.setViewportSize({ width, height });
    await expect(current).toBeInViewport({ ratio: 1 });
    await expect(link('Unprotected')).toBeInViewport({ ratio: 1 });
    await expect(restricted.locator('.flint-record-badge')).toBeInViewport({ ratio: 1 });
    expect(await bar.evaluate(node => node.scrollWidth <= node.clientWidth && document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.mouse.move(1, 1);
    await page.evaluate(() => document.fonts.ready);
    const path = info.outputPath(`boolean-filters-${width}.png`);
    await page.screenshot({ path, animations: 'disabled' });
    await info.attach(`boolean-filters-${width}`, { path, contentType: 'image/png' });
  }
  await button(restricted, 'View').click();
  const detail = page.getByRole('dialog', { name: 'View record' });
  await expect(detail.locator('[data-field-key="locked"] .flint-record-badge')).toHaveText('On');
  await page.keyboard.press('Escape');
  await expect(detail).toBeHidden();
  await link('Unprotected').click();
  await expect(current).toHaveText('Unprotected');
  await expect(office.locator('.flint-record-badge')).toHaveText('Off');
  await expect(restricted).toHaveCount(0);
  await page.goBack();
  await expect(current).toHaveText('Protected');
  await expect(restricted).toBeVisible();

  await page.goto(list + '?sort=-name&filter.locked=0');
  await expect(current).toHaveText('Unprotected');
  await button(page, 'Filters 1').click();
  const select = page.getByRole('combobox', { name: 'Deletion protection' });
  await expect(select.locator('option')).toHaveText(['Any', 'On', 'Off']);
  await expect(select).toHaveValue('0');
  await page.getByRole('checkbox', { name: 'Only active' }).check();
  await button(page, 'Apply filters').click();
  await expect(button(page, 'Remove filter Deletion protection · Off')).toBeVisible();
  expect(new URL(page.url()).searchParams.get('filter.locked')).toBe('0');
  await expect(office).toBeVisible();
  await link('Protected').click();
  await expect(current).toHaveText('Protected');
  await expect(page.locator('.flint-list .datagrid-empty')).toHaveText('No records match these filters.');
  await expect(button(page, 'Remove filter Deletion protection · On')).toBeVisible();
  await link('All').click();
  await expect(current).toHaveText('All');
  expect(Object.fromEntries(new URL(page.url()).searchParams)).toEqual({ sort: '-name', 'filter.active': 'true' });
  await expect(office).toBeVisible();
  await expect(restricted).toHaveCount(0);
});

test('a linked boolean badge remains clickable and inline editing blocks quick filters until cancel', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin');
  const target = '/admin/categories?filter.locked=1';
  // Model an embedding that opts into inline editing and a link on another column.
  await visitCategoriesWith(page, ({ rows }) => {
    const row = rows.find(row => row.values.name === 'Restricted');
    row.inlineUrl = '/admin/categories/' + row.id;
    row.inlineValues = { name: row.values.name };
    row.revision = '1';
    row.fieldLinks = { locked: target };
  });
  const row = page.getByRole('row').filter({ hasText: 'Restricted' });
  const badge = row.getByRole('link', { name: 'On', exact: true });
  await expect(badge).toHaveAttribute('href', target);
  await button(row, 'Restricted').click();
  const bar = page.locator('.flint-filter-links');
  await expect(bar).toHaveJSProperty('inert', true);
  await expect(page.locator('[data-grid-editing]').getByRole('textbox')).toBeFocused();
  await expect(page.getByRole('tooltip')).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(bar).toHaveJSProperty('inert', false);
  await badge.click();
  await expect(page).toHaveURL(target);
  await expect(bar.locator('[aria-current="page"]')).toHaveText('Protected');
  await expect(row.locator('.flint-record-badge')).toHaveText('On');
});

test('applying another condition keeps an explicit false toggle from a direct link', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/categories?filter.active=0');
  const active = button(page, /^Remove filter Only active · (Yes|No)$/);
  await expect(active).toHaveText('Only active · No');
  await button(page, 'Filters 1').click();
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill('Office');
  await button(page, 'Apply filters').click();
  await expect(page).toHaveURL(url => url.searchParams.get('filter.name') === 'Office');
  await expect(active).toBeVisible();
  expect(new URL(page.url()).searchParams.get('filter.active')).toBe('0');
  const office = page.getByRole('row').filter({ hasText: 'Office' });
  await expect(office).toHaveCount(0);
  await active.click();
  await expect(page).toHaveURL(url => !url.searchParams.has('filter.active') && url.searchParams.get('filter.name') === 'Office');
  await expect(office).toBeVisible();
  await page.goBack();
  await expect(active).toHaveText('Only active · No');
  await expect(office).toHaveCount(0);
  await button(page, 'Filters 2').click();
  await page.getByRole('checkbox', { name: 'Only active' }).check();
  await button(page, 'Apply filters').click();
  await expect(page).toHaveURL(url => url.searchParams.get('filter.active') === 'true');
  await expect(office).toBeVisible();
  await button(page, 'Filters 2').click();
  await page.getByRole('checkbox', { name: 'Only active' }).uncheck();
  await button(page, 'Apply filters').click();
  await expect(page).toHaveURL(url => !url.searchParams.has('filter.active'));
  await expect(active).toHaveCount(0);
});

test('a single removal keeps the applied search and other filters across history and keyboard navigation', async ({ page }, info) => {
  if (info.project.name === 'vue') {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.emulateMedia({ colorScheme: 'dark' });
  }
  await signIn(page);
  const params = { 'filter.search': 'p', 'filter.stores.name': 'Riverside', sort: '-name' };
  await page.goto(products + '?' + new URLSearchParams({ ...params, 'filter.seller.name': 'Portside' }));
  const seller = button(page, 'Remove filter Seller · Portside');
  const stores = button(page, 'Remove filter Stores · Riverside');
  const filters = button(page, /^Filters(?: \d+)?$/);
  const rows = page.locator('.flint-list .datagrid-table tbody tr');
  const search = page.getByRole('searchbox', { name: 'Search' });
  await expect(page.locator('.flint-list .datagrid-empty')).toContainText('No records match this search and these filters.');
  await expect(filters).toHaveAttribute('aria-expanded', 'false');
  await expect(seller).toHaveText('Seller · Portside');
  await expect(stores).toHaveText('Stores · Riverside');
  await page.mouse.move(1, 1);
  if (info.project.name === 'vue') {
    await expect(page.locator('.flint-list-toolbar')).toBeVisible();
    expect(await page.locator('.flint-list-toolbar').evaluate(el => el.clientHeight)).toBeLessThanOrEqual(122);
    await expect(page.locator('.flint-list .datagrid-empty')).toBeInViewport();
    for (const control of [seller, stores, button(page, 'Reset filters')]) {
      const { width, height } = await control.boundingBox();
      expect(Math.min(width, height)).toBeGreaterThanOrEqual(44);
    }
  }
  const path = info.outputPath('active-filters.png');
  await page.screenshot({ path, animations: 'disabled' });
  await info.attach('active-filters', { path, contentType: 'image/png' });
  await filters.click();
  await page.getByRole('textbox', { name: 'Stores', exact: true }).fill('Unapplied');
  await search.fill('Unsaved draft');
  await filters.click();
  await expect(filters).toHaveAttribute('aria-expanded', 'false');
  await expect(stores).toHaveText('Stores · Riverside');

  await seller.focus();
  await page.keyboard.down('Enter');
  try {
    await expect(stores).toBeFocused();
    await page.keyboard.down('Enter');
  } finally {
    await page.keyboard.up('Enter');
  }
  await expect(rows).toHaveCount(1);
  await expect(rows).toContainText('Signal Lamp');
  await expect(search).toHaveValue('p');
  expect(Object.fromEntries(new URL(page.url()).searchParams)).toEqual(params);
  await stores.press('Enter');
  await expect(filters).toBeFocused();
  await expect(rows).toHaveCount(2);
  await expect(rows.last()).toContainText('Cable Clip');
  expect(Object.fromEntries(new URL(page.url()).searchParams)).toEqual({ 'filter.search': 'p', sort: '-name' });
  await page.goBack();
  await expect(rows).toHaveCount(1);
  await expect(stores).toBeVisible();
  expect(Object.fromEntries(new URL(page.url()).searchParams)).toEqual(params);
});

test('active filters wrap long text, change language and stay applied when removal is interrupted', async ({ page }) => {
  await signIn(page);
  const value = '<b>' + 'x'.repeat(96) + '</b>';
  await page.goto(products + '?' + new URLSearchParams({ 'filter.stores.name': value }));
  const remove = button(page, 'Remove filter Stores · ' + value);
  await expect(remove).toContainText(value);
  await expect(remove.locator('b')).toHaveCount(0);
  for (const width of [1280, 390, 320]) {
    await page.setViewportSize({ width, height: 800 });
    await page.emulateMedia({ colorScheme: width === 1280 ? 'light' : 'dark' });
    await expect(remove).toBeVisible();
    expect(await remove.evaluate(node => node.scrollWidth <= node.clientWidth + 1 &&
      node.getBoundingClientRect().right <= window.innerWidth)).toBeTruthy();
  }
  await button(page, 'Filters 1').click();
  await page.getByRole('textbox', { name: 'Stores', exact: true }).fill('Unapplied');
  await page.getByRole('searchbox').fill('Pending');
  await page.locator('details.flint-utilities > summary').click();
  await page.locator('.flint-locale summary').click();
  await button(page, 'Русский').click();
  try {
    await expect(button(page, 'Снять фильтр Магазины · ' + value)).toContainText(value);
    await expect(page.getByRole('textbox', { name: 'Магазины', exact: true })).toHaveValue('Unapplied');
    await expect(page.getByRole('searchbox')).toHaveValue('Pending');
  } finally {
    if (!await page.locator('.flint-locale summary').isVisible()) await page.locator('details.flint-utilities > summary').click();
    await page.locator('.flint-locale summary').click();
    await button(page, 'English').click();
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
  }

  const release = Promise.withResolvers();
  await page.route('**/admin/demo-products', async route => {
    await release.promise;
    await route.continue();
  }, { times: 1 });
  try {
    await remove.press('Enter');
    await expect(remove).toBeDisabled();
    const search = page.getByRole('searchbox', { name: 'Search' });
    await search.fill('Signal');
    await search.press('Enter');
    await expect(page).toHaveURL(/filter\.search=Signal/);
    await expect(remove).toBeEnabled();
  } finally {
    release.resolve();
  }
  await expect(remove).toContainText(value);
  expect(new URL(page.url()).searchParams.get('filter.stores.name')).toBe(value);
});
