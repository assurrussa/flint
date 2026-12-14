import { expect, test } from '@playwright/test';
import { signIn } from './support.js';

async function saved(page, key, act) {
  const pending = page.waitForResponse(r => r.url().endsWith('/settings/workspace') &&
    r.request().method() === 'POST' && r.request().postDataJSON().key === key);
  await act();
  const response = await pending;
  expect(response.status()).toBe(200);
  return response.json();
}

test('named grid views survive reload, honor explicit filters and reset cleanly', async ({ page }) => {
  await signIn(page);
  const path = '/admin/categories';
  await page.goto(path + '?filter.name=Office');
  const button = name => page.getByRole('button', { name, exact: true });
  const views = page.getByRole('combobox', { name: 'Saved views' });
  await button('Customize view').click();
  const input = page.getByRole('textbox', { name: 'View name' });
  await input.fill('Office view');
  const snapshot = await saved(page, 'grid:categories', () => button('Save as new').click());
  expect(snapshot.value.views[0].filters).toMatchObject({ name: 'Office' });
  await input.fill('Only office');
  await saved(page, 'grid:categories', () => button('Rename').click());
  await saved(page, 'grid:categories', () => button('Make default').click());
  const density = page.getByRole('combobox', { name: 'Density', exact: true });
  await saved(page, 'grid:categories', () => density.selectOption('spacious'));
  await button('Done').click();
  await expect(views).toHaveValue('~');
  await page.goto(path);
  await expect(page).toHaveURL(/filter\.name=Office/);
  await expect(views).toHaveValue(snapshot.value.active);
  await button('Customize view').click();
  await expect(density).toHaveValue(snapshot.value.views[0].layout.density ?? '');
  await button('Done').click();
  await page.goto(path + '?filter.name=Missing');
  await expect(page.locator('.flint-list .datagrid-empty[role="status"]')).toContainText('No records match these filters.');
  await button('Reset filters').press('Enter');
  await expect(page).toHaveURL(url => url.pathname === path && url.searchParams.get('view') === '~' && !url.searchParams.has('filter.name'));
  await expect(button('Filters')).toBeFocused();
  await page.reload();
  await expect(page.getByRole('row').filter({ hasText: 'Restricted' })).toBeVisible();
  await expect(views.getByRole('option', { name: 'Only office ★', exact: true })).toHaveCount(1);
  await page.goto(path + '?filter.name=Restricted');
  await button('Customize view').click();
  await button('Delete view').click();
  await expect(button('Confirm deletion')).toBeVisible();
  await input.fill('Different selection');
  await saved(page, 'grid:categories', () => button('Save as new').click());
  await expect(button('Confirm deletion')).toHaveCount(0);
  await button('Done').click();
  await page.goto(path);
  await expect(page).toHaveURL(/filter\.name=Office/);
  await expect(views.locator('option:checked')).toContainText('Only office');
  await page.reload();
  await expect(views.locator('option:checked')).toContainText('Only office');
  await saved(page, 'grid:categories', () => views.selectOption(''));
  await expect(page.getByRole('row').filter({ hasText: 'Restricted' })).toBeVisible();
  await page.getByRole('row').filter({ hasText: 'Office' }).getByRole('link',{name:'Edit'}).click();
  await page.getByRole('link', {name:'Cancel', exact:true}).click();
  await expect(page.getByRole('row').filter({ hasText: 'Restricted' })).toBeVisible();
  await expect(views).toHaveValue('');
  await page.goto(path + '?filter.name=Restricted');
  await expect(page.getByRole('row').filter({ hasText: 'Restricted' })).toBeVisible();
  await expect(page.getByRole('row').filter({ hasText: 'Office' })).toHaveCount(0);
  for (const label of ['Only office ★', 'Different selection']) {
    await views.selectOption({ label });
    await expect(page).toHaveURL(label.startsWith('Only') ? /filter.name=Office/ : /filter.name=Restricted/);
    await button('Customize view').click();
    await button('Delete view').click();
    await saved(page, 'grid:categories', () => button('Confirm deletion').click());
    await button('Done').click();
  }
  await page.goto(path);
  await expect(page.getByRole('row').filter({ hasText: 'Office' })).toBeVisible();
  await expect(page.getByRole('row').filter({ hasText: 'Restricted' })).toBeVisible();
  await expect(views).toHaveCount(0);
});

test('personal display can override and reset the shared density and text size', async ({page}) => {
  await signIn(page);
  await page.goto('/admin/settings/interface');
  const section = page.getByRole('group', { name: 'My display' });
  const control = name => section.getByRole('combobox', { name, exact: true });
  await saved(page, 'display', () => control('Text size').selectOption('large'));
  await expect(page.locator('html')).toHaveCSS('font-size', '16px');
  await page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Home', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
  await page.goBack();
  await expect(control('Text size')).toHaveValue('large');
  await expect(page.locator('html')).toHaveCSS('font-size', '16px');
  await saved(page, 'display', () => control('Interface density').selectOption('compact'));
  await page.reload();
  await expect(control('Text size')).toHaveValue('large');
  await expect(page.locator('html')).toHaveCSS('font-size', '16px');
  await expect(control('Interface density')).toHaveValue('compact');
  await saved(page, 'display', () => section.getByRole('button', {name:'Use project defaults'}).click());
  await expect(control('Text size')).toHaveValue('');
});

test('project design previews sidebar and header independently and persists after apply', async ({page}) => {
  await signIn(page);
  await page.emulateMedia({colorScheme:'light'});
  await page.goto('/admin/settings/appearance');
  const control = name => page.getByRole('combobox',{name,exact:true});
  const apply = async () => {
    const response = page.waitForResponse(r => r.request().method() === 'PATCH' && r.url().endsWith('/settings/appearance'));
    await page.getByRole('button', {name:'Apply',exact:true}).click();
    expect((await response).status()).toBe(200);
  };
  await page.getByRole('button', {name:'Ocean breeze'}).click();
  await control('Sidebar background').selectOption('solid');
  await page.getByRole('slider',{name:'Sidebar background · Intensity'}).fill('24');
  await control('Typeface').selectOption('mono');
  const light = page.locator('[data-flint-preview][data-theme-mode="light"]');
  await expect(light.locator('h4')).toHaveCSS('background-image', /linear-gradient/);
  await apply();
  await page.reload();
  await expect(control('Header background')).toHaveValue('gradient');
  await expect(control('Sidebar background')).toHaveValue('solid');
  await expect(control('Typeface')).toHaveValue('mono');
  await expect(page.getByRole('slider',{name:'Sidebar background · Intensity'})).toHaveValue('24');
  await expect(page.locator('.flint-topbar')).toHaveCSS('background-image', /linear-gradient/);
  await control('Header background').selectOption('solid');
  await page.getByLabel('Header background · Start color', { exact: true }).fill('#101010');
  await page.getByRole('slider', {name:'Header background · Intensity'}).fill('100');
  await apply();
  const search = page.locator('.flint-search-trigger');
  await expect(search).toHaveCSS('color', 'rgb(255, 255, 255)');
  await search.hover();
  await expect(search.locator('kbd')).toHaveCSS('color', 'rgb(255, 255, 255)');
  await page.getByRole('button', {name:'Flint default'}).click();
  await apply();
});
