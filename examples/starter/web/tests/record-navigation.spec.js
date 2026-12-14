import { expect, test } from '@playwright/test';
import { signIn } from './support.js';

function workspaceSaved(page, key) {
  return page.waitForResponse(response => response.url().endsWith('/settings/workspace') &&
    response.request().method() === 'POST' && response.request().postDataJSON().key === key &&
    response.status() === 200);
}

test('pins permitted menu links and opens authorized search results and recent records', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin');
  const nav = page.locator('#flint-sidebar nav');
  const favorite = nav.getByRole('group', { name: 'Favorites' });
  await nav.getByRole('button', { name: 'Pin Demo products', exact: true }).click();
  await expect(favorite.getByRole('link', { name: 'Demo products' })).toBeVisible();
  await page.reload();
  await favorite.getByRole('button', { name: 'Unpin Demo products', exact: true }).click();
  await expect(favorite).toHaveCount(0);
  await page.keyboard.press('Control+k');
  const search = page.getByRole('dialog', { name: 'Search administration' });
  await search.getByRole('combobox').fill('DEMO-LAMP');
  const found = search.getByRole('option', { name: /Signal Lamp/ });
  await expect(found).toBeVisible();
  const saved = workspaceSaved(page, 'navigation');
  await found.click();
  await expect(page.locator('.flint-record-detail[open]')).toContainText('Signal Lamp');
  await saved;
  await page.keyboard.press('Escape');
  await page.goto('/admin');
  const recent = Promise.withResolvers();
  await page.route('**/navigation/records', async route => {
    await recent.promise;
    await route.continue();
  }, { times: 1 });
  await page.getByRole('button', { name: 'Search administration' }).click();
  const selected = search.getByRole('option', { selected: true });
  const input = search.getByRole('combobox');
  await input.press('ArrowDown');
  const selectedPage = await selected.getAttribute('href');
  recent.resolve();
  await expect(search.getByText('Recent records')).toBeVisible();
  await expect(found).toBeVisible();
  await expect(selected).toHaveAttribute('href', selectedPage);

  const results = Promise.withResolvers();
  await page.route('**/navigation/records?q=DEMO', async route => {
    await results.promise;
    await route.continue();
  }, { times: 1 });
  await input.fill('DEMO');
  await input.press('ArrowDown');
  await expect(selected).toContainText('Demo sellers');
  results.resolve();
  await expect(found).toBeVisible();
  await expect(selected).toContainText('Demo sellers');
  await input.press('Enter');
  await expect(page).toHaveURL(/\/admin\/demo-sellers$/);
});

test('changes widget layout across reloads and restores defaults', async ({ page }) => {
  await signIn(page);
  // A layout saved under the original widget keys must survive the new Go declarations.
  await page.goto('/admin');
  const { props } = JSON.parse(await page.locator('script[data-page]').first().textContent());
  const revision = props.workspace.entries?.dashboard?.revision ?? '0';
  const saved = await page.request.post(props.workspace.url, {
    headers: { 'X-CSRF-Token': await page.locator('meta[name="csrf-token"]').getAttribute('content') },
    data: { key: 'dashboard', revision, value: {
      order: ['quick-actions', 'product-count', 'category-activity', 'category-state'],
      hidden: ['category-state'],
    } },
  });
  expect(saved.status()).toBe(200);
  await page.reload();
  const headings = page.locator('.flint-widget h2');
  await expect(headings).toHaveText(['Quick actions', 'Total products', 'Recent category changes']);
  const actions = page.getByRole('region', { name: 'Quick actions' });
  await expect(actions.getByRole('link')).toHaveText(['Add category']);
  await expect(actions.getByRole('link')).toHaveAttribute('href', '/admin/categories/create');
  const card = page.getByRole('region', { name: 'Total products' });
  await expect(card.locator('strong')).toHaveText('3');
  const editor = page.locator('.flint-widget-editor');
  await editor.locator('summary').click();
  await editor.getByRole('button', { name: /Move up.*Total products/ }).click();
  await editor.getByRole('checkbox', { name: 'Total products' }).uncheck();
  await Promise.all([workspaceSaved(page, 'dashboard'), editor.getByRole('button', { name: 'Save' }).click()]);
  await page.reload();
  await expect(card).toHaveCount(0);
  await editor.locator('summary').click();
  await expect(editor.getByRole('checkbox').first()).toHaveAccessibleName('Total products');
  await editor.getByRole('button', { name: 'Reset widgets' }).click();
  await Promise.all([workspaceSaved(page, 'dashboard'), editor.getByRole('button', { name: 'Save' }).click()]);
  await page.reload();
  await expect(headings).toHaveText(['Recent category changes', 'Total products', 'Category status', 'Quick actions']);
});

test('a default sort keeps a record opened from global search in view', async ({ page }) => {
  await signIn(page);
  const list = '/admin/demo-products';
  const views = page.getByRole('combobox', { name: 'Saved views' });
  const button = name => page.getByRole('button', { name, exact: true });
  const chooseDefault = async id => {
    await Promise.all([workspaceSaved(page, 'grid:demo-products'), views.selectOption(id)]);
    if (id) await expect(page).toHaveURL(/sort=name/);
    else await expect(page).not.toHaveURL(/sort=name/);
    await button('Customize view').click();
    await Promise.all([workspaceSaved(page, 'grid:demo-products'), button('Make default').click()]);
    await button('Done').click();
  };
  await page.goto(list);
  await chooseDefault('by-name');
  await page.goto('/admin');
  await button('Search administration').click();
  const search = page.getByRole('dialog', { name: 'Search administration' });
  await search.getByRole('combobox').fill('DEMO-LAMP');
  await search.getByRole('option', { name: /Signal Lamp/ }).click();
  const detail = page.locator('.flint-record-detail[open]');
  await expect(detail).toContainText('Signal Lamp');
  await page.reload();
  await expect(detail).toContainText('Signal Lamp');
  await expect(page).toHaveURL(/navigation\/records\/demo-products\//);
  await page.goto(list);
  await expect(page).toHaveURL(/sort=name/);
  await chooseDefault('');
});

test('shortcuts and an external badge refresh leave the form draft intact', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/categories');
  await page.getByRole('button', { name: 'Search administration' }).focus();
  await page.keyboard.press('?');
  await expect(page.locator('.flint-search-help[open]')).toBeVisible();
  await page.keyboard.press('Escape');
  await page.keyboard.press('Alt+n');
  await expect(page).toHaveURL(/\/categories\/create/);
  const name = page.getByRole('textbox', { name: 'Name', exact: true });
  await name.fill('Draft for badge refresh');
  const refreshed = page.waitForResponse(response => response.request().headers()['x-inertia-partial-data'] === 'navigationBadges');
  await page.evaluate(() => window.dispatchEvent(new Event('flint:refresh-badges')));
  expect((await refreshed).ok()).toBe(true);
  await expect(name).toHaveValue('Draft for badge refresh');
  const save = page.locator('[data-flint-save]');
  await save.evaluate(button => button.addEventListener('click', event => {
    event.preventDefault();
    button.dataset.clicked = 'true';
  }));
  await page.getByRole('link', { name: 'Back to application' }).click();
  const discard = page.getByRole('dialog', { name: 'Discard unsaved changes?' });
  await expect(discard).toBeVisible();
  await page.keyboard.press('Control+s');
  await expect(save).not.toHaveAttribute('data-clicked', 'true');
  await discard.getByRole('button', { name: 'Cancel' }).click();
  await name.press('Control+s');
  await expect(save).toHaveAttribute('data-clicked', 'true');
});
