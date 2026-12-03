import { expect, test } from '@playwright/test';

import { field, signIn } from './support.js';

const categoriesURL = '/admin/categories';
const profileURL = '/admin/settings/profile';

async function changeLanguage(page, language) {
  const saved = page.waitForResponse(response =>
    response.request().method() === 'POST' && new URL(response.url()).pathname === '/admin/locale'
  );
  await page.locator('.flint-locale summary').click();
  await page.getByRole('button', { name: language === 'ru' ? 'Русский' : 'English', exact: true }).click();
  const response = await saved;
  expect(response.status()).toBe(200);
  const { notification } = await response.json();
  expect(notification).toMatchObject({ type: 'success', message: language === 'ru' ? 'Язык сохранён.' : 'Language saved.' });
  await expect(page.locator('.flint-notification[data-type="success"]')).toContainText([notification.message]);
  await expect(page.locator('html')).toHaveAttribute('lang', language);
}

test('desktop shell, account navigation, permissions and logout', async ({ page }) => {
  await signIn(page, 'editor@example.test');
  await page.goto(categoriesURL);
  await expect(page.getByRole('navigation', { name: 'Breadcrumbs' }).getByText('Categories')).toHaveAttribute('aria-current', 'page');
  await page.getByRole('button', { name: 'Close navigation' }).click();
  await page.reload();
  await expect(page.getByRole('button', { name: 'Open navigation' })).toBeVisible();
  await expect(page.getByRole('contentinfo').getByText(/development build|v\d+\.\d+/)).toBeVisible();

  await page.getByRole('button', { name: 'Filters', exact: true }).click();
  await field(page, 'Name').focus();
  await page.keyboard.press('Control+k');
  await expect(page.getByRole('dialog', { name: 'Search administration' })).toHaveCount(0);
  await page.getByRole('button', { name: 'Search administration' }).focus();
  await page.keyboard.press('Control+k');
  const search = page.getByRole('dialog', { name: 'Search administration' });
  await search.getByRole('combobox', { name: 'Search pages' }).fill('/settings/profile');
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(new RegExp(profileURL + '$'));

  const account = page.locator('summary[aria-label="Profile"]');
  await account.click();
  await page.locator('.flint-account').getByRole('link', { name: 'Settings', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/settings\/interface$/);
  await expect(page.getByRole('heading', { name: 'Interface', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Apply', exact: true })).toHaveCount(0);
  await account.click();
  const rejected = await page.request.post('/logout', { form: { _token: 'wrong' }, maxRedirects: 0 });
  expect(rejected.status()).toBe(419);
  await page.getByRole('button', { name: 'Sign out' }).click();
  await expect(page).toHaveURL(/\/login$/);
  await page.goto(profileURL);
  await expect(page).toHaveURL(/\/login$/);
});

test('compact rail keeps links accessible and the two header edges aligned', async ({ page }) => {
  await page.setViewportSize({ width: 1024, height: 820 });
  await signIn(page);
  await page.goto(categoriesURL);
  const branch = page.locator('#flint-sidebar');
  const toggle = branch.getByRole('button', { name: 'Close navigation' });
  const nav = branch.getByRole('navigation', { name: 'Administration' });
  const header = page.locator('.flint-topbar');
  const brand = branch.locator('.flint-brand-row');
  expect(Math.abs((await header.boundingBox()).height - (await brand.boundingBox()).height)).toBeLessThan(1);
  expect(await page.locator('body').evaluate(body => body.scrollWidth)).toBeLessThanOrEqual(1024);
  await expect(page.locator('.flint-layout')).toHaveCSS('transition-property', 'grid-template-columns');

  await toggle.press('Enter');
  await expect(nav.getByRole('link', { name: 'Categories' })).toHaveAttribute('aria-current', 'page');
  await expect(nav.getByRole('link', { name: 'Categories' })).toHaveAttribute('title', 'Categories');
  await expect.poll(async () => (await branch.boundingBox()).width).toBeLessThan(80);
  const opener = branch.getByRole('button', { name: 'Open navigation' });
  await expect(opener).toBeFocused();
  await page.reload();
  await expect(opener).toBeVisible();
  await nav.getByRole('link', { name: 'Home' }).click();
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
  await expect(opener).toBeVisible();
  await opener.press('Enter');
  await expect(branch.getByRole('button', { name: 'Close navigation' })).toBeFocused();
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await expect(page.locator('.flint-layout')).toHaveCSS('transition-duration', '0s');
});

test('only the matching sidebar destination is active', async ({ page }) => {
  await signIn(page);
  const sidebar = page.getByRole('navigation', { name: 'Administration' });
  const active = sidebar.locator('a[aria-current="page"]');

  await page.goto('/admin');
  await expect(active).toHaveText('Home');
  await expect(sidebar.getByRole('link', { name: 'Profile', exact: true })).toHaveCount(0);
  await expect(sidebar.getByRole('link', { name: 'Appearance', exact: true })).toHaveCount(0);
  await sidebar.getByRole('link', { name: 'Settings', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/settings\/interface$/);
  await expect(active).toHaveText('Settings');
  await page.goto('/admin/settings/appearance');
  await expect(active).toHaveText('Settings');
  await page.goto(profileURL);
  await expect(active).toHaveCount(0);
  await expect(page.getByRole('navigation', { name: 'Breadcrumbs' }).getByText('Profile')).toBeVisible();
  await page.goto(categoriesURL + '/create');
  await expect(active).toHaveText('Categories');
});

test('header disclosures support keyboard dismissal and outside clicks', async ({ page }) => {
  await signIn(page);
  await page.goto(categoriesURL);
  const locale = page.locator('.flint-locale summary');
  await locale.press('Enter');
  const english = page.getByRole('button', { name: 'English', exact: true });
  await expect(english).toHaveAttribute('aria-pressed', 'true');
  await page.keyboard.press('Tab');
  await expect(english).toBeFocused();
  await english.press('Escape');
  await expect(english).toBeHidden();
  await expect(locale).toBeFocused();

  const account = page.locator('.flint-account summary');
  const settings = page.locator('.flint-account').getByRole('link', { name: 'Settings', exact: true });
  await account.press('Enter');
  await expect(settings).toBeVisible();
  await page.getByRole('heading', { name: 'Categories' }).click();
  await expect(settings).toBeHidden();
  await account.press('Enter');
  await settings.click();
  await expect(page.getByRole('heading', { name: 'Interface' })).toBeVisible();
  await page.getByRole('link', { name: 'Back to profile' }).click();
  await expect(page).toHaveURL(new RegExp(profileURL + '$'));
});

test('mobile drawer closes by keyboard and navigation', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signIn(page);
  await page.goto('/admin');
  const open = page.getByRole('button', { name: 'Open navigation' });
  await open.click();
  const drawer = page.getByRole('dialog', { name: 'Navigation' });
  await expect(drawer).toBeVisible();
  await page.keyboard.press('Control+k');
  await expect(page.getByRole('dialog', { name: 'Search administration' })).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(drawer).toHaveCount(0);
  await expect(open).toBeFocused();
  await open.click();
  await drawer.getByRole('link', { name: 'Categories', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(categoriesURL + '$'));
  await expect(drawer).toHaveCount(0);
  await expect(open).toBeFocused();
});

test('language switching translates validation and preserves the stale draft revision', async ({ page, browser, baseURL }) => {
  await signIn(page);
  await page.goto(categoriesURL);
  await page.getByRole('row').filter({ hasText: 'Office' }).getByRole('link', { name: 'Edit' }).click();
  await expect(page.getByRole('heading', { name: 'Edit record' })).toBeVisible();
  const editURL = page.url();
  await field(page, 'Description').fill('Unsaved localized draft');
  await field(page, 'Name').fill('');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(field(page, 'Name').locator('..').getByText(/required/i)).toBeVisible();

  const otherSession = await browser.newContext({ baseURL });
  try {
    const other = await otherSession.newPage();
    await signIn(other, 'editor@example.test');
    await other.goto(editURL);
    await field(other, 'Description').fill('Concurrent localization test update');
    await other.getByRole('button', { name: 'Save' }).click();
    await expect(other).toHaveURL(new RegExp(categoriesURL + '$'));
  } finally {
    await otherSession.close();
  }

  await changeLanguage(page, 'ru');
  await expect(page.getByText('Это поле обязательно.')).toBeVisible();
  await expect(field(page, 'Описание')).toHaveValue('Unsaved localized draft');
  await field(page, 'Название').fill('Office');
  const conflict = page.waitForResponse(response => response.request().method() === 'PATCH');
  await page.getByRole('button', { name: 'Сохранить', exact: true }).click();
  const rejected = await conflict;
  expect(rejected.request().headers()).toMatchObject({ 'x-inertia': 'true', 'x-flint-form': '1' });
  expect(rejected.status()).toBe(303);
  await expect(page.getByRole('heading', { name: 'Запись изменилась' })).toBeVisible();
  await changeLanguage(page, 'en');
  await expect(page.getByRole('heading', { name: 'Record changed' })).toBeVisible();
});

test('two tabs write language and filter failures render through the panel', async ({ page, context }) => {
  await signIn(page);
  await page.goto(categoriesURL);
  const other = await context.newPage();
  try {
    await other.goto(categoriesURL);
    await changeLanguage(page, 'ru');
    await other.reload();
    await expect(other.locator('html')).toHaveAttribute('lang', 'ru');
    await changeLanguage(other, 'en');
    await page.reload();
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
  } finally {
    await other.close();
  }

  const invalidURL = categoriesURL + '?filter.active=invalid';
  const version = await page.locator('script[data-page]').first().textContent();
  const response = await page.request.get(invalidURL, {
    headers: {
      Accept: 'text/html, application/xhtml+xml',
      'X-Inertia': 'true',
      'X-Inertia-Version': JSON.parse(version).version,
    },
  });
  expect(response.status()).toBe(400);
  expect(response.headers()['x-inertia']).toBe('true');
  expect((await response.json()).component).toBe('Flint/Error');
  expect((await page.goto(invalidURL)).status()).toBe(400);
  await page.getByRole('link', { name: 'Clear filters' }).click();
  await expect(page).toHaveURL(new RegExp(categoriesURL + '$'));
});
