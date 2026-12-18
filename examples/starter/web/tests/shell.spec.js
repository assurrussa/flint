import { expect, test } from '@playwright/test';

import { field, isFormSubmission, signIn } from './support.js';

const categoriesURL = '/admin/categories';
const profileURL = '/admin/settings/profile';
const localeFields = ['feedbackMessages', 'locale', 'localeRevision'];

function isLocaleReload(request) {
  const headers = request.headers();
  return request.method() === 'GET' && headers['x-inertia'] === 'true' &&
    headers['x-inertia-partial-data']?.split(',').includes('feedbackMessages');
}

async function selectLanguage(page, language) {
  const saved = page.waitForResponse(response =>
    response.request().method() === 'POST' && new URL(response.url()).pathname === '/admin/locale'
  );
  await page.locator('.flint-locale summary').click();
  await page.getByRole('button', { name: language === 'ru' ? 'Русский' : 'English', exact: true }).click();
  const response = await saved;
  expect(response.status()).toBe(200);
  expect(response.request().headers()['x-flint-feedback-catalog']).toBe('inertia');
  const data = await response.json();
  expect(data).toMatchObject({ locale: language, localeRevision: expect.any(String) });
  expect(data).not.toHaveProperty('feedbackMessages');
  expect(data).not.toHaveProperty('notification');
  return data;
}

function expectCatalog(data, language) {
  expect(data.props.locale).toBe(language);
  expect(data.props.feedbackMessages?.['Could not refresh the list.']).toEqual({
    type: 'error',
    title: language === 'ru' ? 'Ошибка' : 'Error',
    message: language === 'ru' ? 'Не удалось обновить список.' : 'Could not refresh the list.',
  });
  const keys = Object.entries(data.onceProps ?? {})
    .filter(([, value]) => value.prop === 'feedbackMessages');
  expect(keys).toHaveLength(1);
  return keys[0][0];
}

async function changeLanguage(page, language) {
  const reloaded = page.waitForResponse(response => isLocaleReload(response.request()));
  const { localeRevision } = await selectLanguage(page, language);
  const response = await reloaded;
  expect(response.status()).toBe(200);
  expect(response.request().headers()['x-inertia-partial-data'].split(',').sort()).toEqual(localeFields);
  const data = await response.json();
  expect(Object.keys(data.props).filter(key => key !== 'errors').sort()).toEqual(localeFields);
  expect(data.props.localeRevision).toBe(localeRevision);
  const key = expectCatalog(data, language);
  await expect(page.locator('html')).toHaveAttribute('lang', language);
  await expect(page.locator('.flint-locale')).toHaveAttribute('aria-busy', 'false');
  await expect(page.locator('.flint-notification[data-type="success"]')).toHaveCount(0);
  return key;
}

async function visitSidebar(page, path) {
  const visited = page.waitForResponse(response => new URL(response.url()).pathname === path &&
    response.request().method() === 'GET' && response.request().headers()['x-inertia'] === 'true');
  await page.locator(`#flint-sidebar nav a[href="${path}"]`).click();
  const response = await visited;
  expect(response.status()).toBe(200);
  await expect(page).toHaveURL(new RegExp(`${path}$`));
  return response;
}

async function expectCachedCatalog(response, key) {
  expect(response.request().headers()['x-inertia-except-once-props']?.split(',')).toContain(key);
  const data = await response.json();
  expect(data.props).not.toHaveProperty('feedbackMessages');
  expect(data.onceProps?.[key]).toMatchObject({ prop: 'feedbackMessages' });
}

test('desktop shell, account navigation, permissions and logout', async ({ page }) => {
  const heavy = [];
  page.on('request', request => {
    if (request.resourceType() === 'script' && /\/(richtext-tiptap|tus-upload)-/.test(request.url())) heavy.push(request.url());
  });
  await signIn(page, 'editor@example.test');
  await page.goto(categoriesURL);
  await expect(page.getByRole('navigation', { name: 'Breadcrumbs' }).getByText('Categories')).toHaveAttribute('aria-current', 'page');
  expect(heavy).toEqual([]);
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
  const query = search.getByRole('combobox', { name: 'Search pages' });
  await query.fill('/settings/profile');
  await expect(query).toHaveValue('/settings/profile');
  await expect(search.getByRole('option', { selected: true })).toHaveAttribute('href', profileURL);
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
  expect(rejected.status()).toBe(403);
  expect(rejected.headers()['x-csrf-error']).toBe('token-mismatch');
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
  await expect(page.locator('.flint-layout')).toHaveAttribute('data-sidebar', 'compact');
  await branch.getByRole('button', { name: 'Open navigation' }).press('Enter');
  await expect(toggle).toBeFocused();
  await expect.poll(async () => (await branch.boundingBox()).width).toBeGreaterThan(220);
  const nav = branch.getByRole('navigation', { name: 'Administration' });
  const header = page.locator('.flint-topbar');
  const brand = branch.locator('.flint-brand-row');
  const headerHeight = (await header.boundingBox()).height;
  expect(Math.abs(headerHeight - (await brand.boundingBox()).height)).toBeLessThan(1);
  expect(headerHeight).toBeLessThanOrEqual(54);
  expect((await nav.getByRole('link', { name: 'Home' }).boundingBox()).height).toBeLessThanOrEqual(36);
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

test('host layout settings keep search aligned with the content gutter', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.setViewportSize({ width: 1440, height: 900 });
  await signIn(page);
  await page.goto('/admin');
  const layout = page.locator('.flint-layout');
  await layout.evaluate(root => {
    root.style.setProperty('--flint-sidebar-width', '280px');
    root.style.setProperty('--flint-rail-width', '80px');
    root.style.setProperty('--flint-gutter', '20px');
    root.style.setProperty('--flint-dashboard-width', '960px');
  });
  const sidebar = page.locator('#flint-sidebar');
  const search = page.locator('.flint-search-trigger');
  await expect(sidebar).toHaveCSS('width', '280px');
  await expect(page.locator('.flint-main')).toHaveCSS('width', '960px');
  expect((await search.boundingBox()).x).toBe(300);
  await sidebar.getByRole('button', { name: 'Close navigation' }).click();
  await expect(sidebar).toHaveCSS('width', '80px');
  expect((await search.boundingBox()).x).toBe(100);
});

test.describe('touch navigation', () => {
  test.use({ hasTouch: true, viewport: { width: 1024, height: 820 } });

  test('long brand names leave the sidebar and drawer controls in reach', async ({ page }) => {
    await signIn(page);
    await page.goto('/admin');
    const sidebar = page.locator('#flint-sidebar');
    await sidebar.getByRole('button', { name: 'Open navigation' }).tap();
    await expect(page.locator('.flint-layout')).toHaveAttribute('data-sidebar', 'open');
    await expect.poll(async () => (await sidebar.boundingBox()).width).toBeGreaterThan(220);
    const name = 'FlintStarterExampleProject Administration';
    await page.route(`**${categoriesURL}`, async route => {
      const response = await route.fetch();
      const data = await response.json();
      data.props.brand = { ...data.props.brand, name };
      await route.fulfill({ response, json: data });
    }, { times: 1 });
    await visitSidebar(page, categoriesURL);

    async function checkBrand(container) {
      const link = container.getByRole('link', { name, exact: true });
      await expect(link).toHaveAttribute('title', name);
      const row = container.locator('.flint-brand-row');
      const header = page.locator('.flint-topbar');
      expect(Math.abs((await row.boundingBox()).height - (await header.boundingBox()).height)).toBeLessThan(1);
      expect(await row.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true);
      const close = container.getByRole('button', { name: 'Close navigation' });
      const box = await close.boundingBox();
      expect(Math.min(box.width, box.height)).toBeGreaterThanOrEqual(44);
      await close.tap();
    }

    await checkBrand(sidebar);
    await page.setViewportSize({ width: 320, height: 740 });
    const mobileBrand = page.locator('.flint-topbar-brand');
    await expect(mobileBrand).toHaveText(name);
    await expect(mobileBrand).toBeVisible();
    await expect(mobileBrand).toHaveCSS('text-overflow', 'ellipsis');
    await page.getByRole('button', { name: 'Open navigation' }).tap();
    const drawer = page.getByRole('dialog', { name: 'Navigation' });
    await checkBrand(drawer);
    await expect(drawer).toBeHidden();
    await page.locator('summary[aria-label="Profile"]').tap();
    const profile = page.locator('.flint-account-menu');
    await expect(profile).toBeVisible();
    const box = await profile.boundingBox();
    expect(box.x).toBeGreaterThanOrEqual(0);
    expect(box.x + box.width).toBeLessThanOrEqual(320);
    await page.keyboard.press('Escape');
    await expect(profile).toBeHidden();
  });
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

test('Tab follows the visible header order as quick links move into the mobile menu', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.setViewportSize({ width: 1440, height: 900 });
  await signIn(page);
  await page.goto('/admin');
  await page.route(`**${categoriesURL}`, async route => {
    const response = await route.fetch();
    const data = await response.json();
    data.props.headerLinks = [
      { id: 'home', label: 'Start', url: '/admin' },
      { id: 'profile', label: 'My profile', url: profileURL },
    ];
    await route.fulfill({ response, json: data });
  }, { times: 1 });
  await visitSidebar(page, categoriesURL);
  const bar = page.locator('.flint-topbar');
  const menu = bar.locator('.flint-header-links > details > summary');
  const shortcut = bar.getByRole('link', { name: 'Start', exact: true });
  const profile = bar.getByRole('link', { name: 'My profile', exact: true });
  for (const width of [1440, 320, 390, 1440]) {
    await page.setViewportSize({ width, height: 844 });
    const mobile = width < 640;
    await expect(menu).toHaveAccessibleName(mobile ? 'Quick links and preferences' : 'Quick links');
    await expect(shortcut).toHaveCount(mobile ? 0 : 1);
    const controls = bar.locator(':is(a[href], button:enabled, summary):visible');
    const order = await controls.evaluateAll(items => items
      .map((item, index) => ({ index, x: item.getBoundingClientRect().x }))
      .sort((a, b) => a.x - b.x).map(item => item.index));
    await controls.nth(order[0]).focus();
    for (const index of order.slice(1)) {
      await page.keyboard.press('Tab');
      await expect(controls.nth(index)).toBeFocused();
    }
    await menu.press('Enter');
    await expect(shortcut).toHaveCount(1);
    await expect(profile).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(menu).toBeFocused();
    await expect(profile).toBeHidden();
  }
});

test('narrow shell groups preferences and keeps header controls separate', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 680 });
  await signIn(page);
  await page.goto('/admin');
  const tools = page.locator('.flint-utilities > summary');
  await tools.press('Enter');
  await expect(page.locator('.flint-locale summary')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(tools).toBeFocused();
  await expect(page.locator('.flint-locale summary')).toBeHidden();
  const clear = await page.locator('.flint-topbar :is(a, button, summary, .flint-topbar-brand):visible').evaluateAll(items => {
    const boxes = items.map(el => ({ rect: el.getBoundingClientRect(), interactive: el.matches('a, button, summary') }));
    boxes.sort((a, b) => a.rect.left - b.rect.left);
    return boxes.every(({ rect, interactive }, i) => rect.left >= 0 && rect.right <= innerWidth &&
      (!i || boxes[i - 1].rect.right <= rect.left + 1) && (!interactive || Math.min(rect.height, rect.width) >= 44));
  });
  expect(clear).toBe(true);
  await page.setViewportSize({ width: 900, height: 800 });
  await expect(page.locator('.flint-layout')).toHaveAttribute('data-sidebar', 'compact');
  await page.locator('.flint-sidebar-trigger').click();
  await page.reload();
  await expect(page.locator('.flint-layout')).toHaveAttribute('data-sidebar', 'open');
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
  const conflict = page.waitForResponse(response => isFormSubmission(response.request(), 'PATCH'));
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
    const initial = JSON.parse(await page.locator('script[data-page]').textContent());
    const initialKey = expectCatalog(initial, 'en');
    const russianKey = await changeLanguage(page, 'ru');
    expect(russianKey).not.toBe(initialKey);
    await expectCachedCatalog(await visitSidebar(page, '/admin'), russianKey);
    const acrossTabs = await visitSidebar(other, '/admin');
    expect(acrossTabs.request().headers()['x-inertia-except-once-props']?.split(',')).toContain(initialKey);
    expect(expectCatalog(await acrossTabs.json(), 'ru')).toBe(russianKey);
    await expect(other.locator('html')).toHaveAttribute('lang', 'ru');
    await expectCachedCatalog(await visitSidebar(other, categoriesURL), russianKey);
    const englishKey = await changeLanguage(other, 'en');
    expect(englishKey).not.toBe(initialKey);
    expect(englishKey).not.toBe(russianKey);
    const reloaded = page.waitForResponse(response => isLocaleReload(response.request()));
    const unchanged = await selectLanguage(page, 'en');
    expect(unchanged).not.toHaveProperty('notification');
    const refreshed = await (await reloaded).json();
    expect(refreshed.props.localeRevision).toBe(unchanged.localeRevision);
    expect(expectCatalog(refreshed, 'en')).toBe(englishKey);
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    await expect(page.locator('.flint-notification[data-type="success"]')).toHaveCount(0);
    await expectCachedCatalog(await visitSidebar(page, categoriesURL), englishKey);
    await expectCachedCatalog(await visitSidebar(other, '/admin'), englishKey);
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

test('keeps the current language when syncing fails after a confirmed language save', async ({ page }) => {
  await signIn(page);
  await page.goto(categoriesURL);
  const failed = page.waitForEvent('requestfailed', isLocaleReload);
  await page.route(`**${categoriesURL}`, async route => {
    if (isLocaleReload(route.request())) await route.abort();
    else await route.fallback();
  }, { times: 1 });

  const { syncWarning, localeRevision } = await selectLanguage(page, 'ru');
  await failed;
  expect(syncWarning).toMatchObject({ type: 'warning', message: expect.any(String) });
  await expect(page.locator('.flint-notification[data-type="warning"]')).toContainText(syncWarning.message);
  await expect(page.locator('html')).toHaveAttribute('lang', 'en');
  await expect(page.getByRole('heading', { name: 'Categories' })).toBeVisible();

  const recovered = await visitSidebar(page, '/admin');
  const data = await recovered.json();
  expect(data.props.localeRevision).toBe(localeRevision);
  const key = expectCatalog(data, 'ru');
  await expect(page.locator('html')).toHaveAttribute('lang', 'ru');
  await expectCachedCatalog(await visitSidebar(page, categoriesURL), key);
  await changeLanguage(page, 'en');
});

test('category name validates on blur without submitting the form', async ({ page }) => {
  await signIn(page);
  await page.goto(categoriesURL + '/create');
  const name = field(page, 'Name');
  const validate = async value => {
    await name.fill(value);
    const response = page.waitForResponse(res =>
      res.request().headers().precognition === 'true' &&
      new URL(res.url()).searchParams.get('field') === 'name');
    await name.blur();
    return response;
  };
  const invalid = await validate('x'.repeat(256));
  expect(invalid.status()).toBe(422);
  await expect(name).toHaveAttribute('aria-invalid', 'true');
  const valid = await validate('Hardware');
  expect(valid.status()).toBe(204);
  expect(valid.headers()['precognition-success']).toBe('true');
  await expect(name).not.toHaveAttribute('aria-invalid', 'true');
  await expect(page).toHaveURL(/\/categories\/create$/);
  await expect(name).toHaveValue('Hardware');
});
