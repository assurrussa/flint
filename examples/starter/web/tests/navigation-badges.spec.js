import { expect, test } from '@playwright/test';

import { signIn } from './support.js';

test('authorized product counter is available in desktop, compact and mobile menus', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/demo-products');
  const nav = page.locator('#flint-sidebar');
  const item = nav.getByRole('link', { name: 'Demo products', exact: true });
  const rows = page.getByRole('row').filter({ has: page.getByRole('cell') });
  await expect(rows.first()).toBeVisible();
  const count = String(await rows.count());
  expect(Number(count)).toBeGreaterThan(0);
  await expect(item.locator('.flint-nav-badge')).toHaveText(count);
  await expect(item).toHaveAccessibleDescription(count);
  await expect(item.locator('svg path')).toHaveAttribute('d', /^M12 2 3 7/);
  await page.getByRole('button', { name: 'Close navigation' }).click();
  await expect(item).toHaveAttribute('title', `Demo products (${count})`);
  await expect(item.locator('.flint-nav-badge')).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.getByRole('button', { name: 'Open navigation' }).click();
  const drawer = page.getByRole('dialog', { name: 'Navigation' });
  const mobileItem = drawer.getByRole('link', { name: 'Demo products', exact: true });
  await expect(mobileItem.locator('.flint-nav-badge')).toHaveText(count);
  await expect(mobileItem).toHaveAccessibleDescription(count);
});

test('long localized badges fit grouped links and retain their full description', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin');
  const label = 'Waiting for administrator confirmation';
  await page.route('**/admin/demo-products', async route => {
    const response = await route.fetch();
    const data = await response.json();
    const product = data.props.navigation.find(link => link.url === '/admin/demo-products');
    product.parent = 'catalog';
    data.props.navigationGroups = [{ id: 'catalog', title: 'Catalog' }];
    data.props.navigationBadges[product.id] = { texts: { en: label }, tone: 'warning' };
    await route.fulfill({ response, json: data });
  }, { times: 1 });
  const nav = page.locator('#flint-sidebar .flint-nav');
  await nav.getByRole('link', { name: 'Demo products', exact: true }).click();
  await page.waitForURL('/admin/demo-products');
  const group = nav.getByRole('group', { name: 'Catalog' });
  const item = group.getByRole('link', { name: 'Demo products', exact: true });
  await expect(item.locator('svg path')).toHaveAttribute('d', /^M12 2 3 7/);
  await expect(item).toHaveAccessibleDescription(label);
  await expect(item).toHaveAttribute('title', `Demo products (${label})`);
  expect(await nav.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true);
  expect(await item.locator('.flint-nav-badge').evaluate(el => el.scrollWidth > el.clientWidth)).toBe(true);
});
