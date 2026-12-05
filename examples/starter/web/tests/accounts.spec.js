import { expect, test } from '@playwright/test';
import { checkAccessRoles } from './access-roles.js';

test('independent login, account settings and the public project brand', async ({ page, context, browser, baseURL }) => {
  const email = 'owner@example.test';
  const password = 'starter-accounts-example';
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/admin/login?lang=ru&theme=dark');
  await expect(page.locator('html')).toHaveAttribute('lang', 'ru');
  await expect(page.locator('html')).toHaveAttribute('data-theme-mode', 'dark');
  await expect(page.getByLabel('Запомнить меня')).not.toBeChecked();
  await expect(page.locator('head link[rel="icon"]')).toHaveAttribute('href', '/favicon.ico');
  await page.getByRole('link', { name: 'Создать первого администратора' }).click();
  await expect(page.locator('html')).toHaveAttribute('lang', 'ru');
  await page.getByLabel('Электронная почта').fill(email);
  await page.getByLabel('Пароль', { exact: true }).fill(password);
  await page.getByLabel('Повторите пароль').fill(password);
  await page.getByLabel('Токен установки').fill(process.env.FLINT_TEST_SETUP_TOKEN);
  await page.getByRole('button', { name: 'Создать администратора' }).click();

  await page.goto('/admin/login?lang=en');
  await page.getByLabel('Email', { exact: true }).fill(email);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByLabel('Remember me').check();
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL(/\/admin$/);
  const session = (await context.cookies()).find(cookie => cookie.name === 'flint_admin_session');
  expect(session.expires).toBeGreaterThan(Date.now() / 1000);

  await test.step('access: select role permissions and an explicit scope', () => checkAccessRoles(page, test.info()));

  await page.getByRole('tab', { name: 'Roles' }).click();
  await page.getByRole('button', { name: 'Create role', exact: true }).click();
  await page.getByLabel('Role ID').fill('preview-example');
  await page.getByLabel('Role name').fill('Preview example');
  await page.getByRole('checkbox', { name: /appearance\.update$/ }).check();
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('region', {name: 'Roles', exact: true}).getByRole('listitem').filter({hasText: 'Preview example'})).toBeVisible();
  await page.goto('/admin/settings/profile');
  await test.step('preview a saved role and exit from the header without leaving the current page', async () => {
    const url = page.url();
    const menu = page.locator('.flint-account summary');
    const before = await page.evaluate(async () => (await (await fetch('/admin/access', {headers: {Accept: 'application/json'}})).json()).snapshot.generation);
    const sessionBefore = (await context.cookies()).find(cookie => cookie.name === 'flint_admin_session');
    await menu.click();
    await page.getByRole('button', { name: 'Role preview', exact: true }).click();
    const picker = page.locator('.flint-role-dialog[open]');
    await expect(picker.getByRole('button', {name: 'Open preview'})).toBeDisabled();
    await expect(picker.getByRole('combobox').locator('option')).not.toHaveCount(1);
    const roleName = await picker.getByRole('combobox').locator('option').nth(1).textContent();
    await picker.getByRole('combobox').selectOption({index: 1});
    await picker.getByRole('button', {name: 'Open preview'}).click();
    const stage = page.locator('.flint-role-stage[open]');
    await expect(stage).toBeVisible();
    await expect(stage.getByText('Demo only. No live records are loaded.')).toBeVisible();
    await expect(stage.getByRole('button', {name: 'Preview mode: ' + roleName})).toBeVisible();
    await stage.getByRole('button', {name: 'Preview mode: ' + roleName}).click();
    await page.getByRole('button', {name: 'Cancel', exact: true}).click();
    await expect(stage).toBeVisible();
    await stage.getByRole('button', {name: 'Preview mode: ' + roleName}).click();
    await page.getByRole('button', {name: 'Exit preview'}).click();
    await expect(stage).toHaveCount(0);
    await expect(page).toHaveURL(url);
    await expect(menu).toBeFocused();
    const after = await page.evaluate(async () => (await (await fetch('/admin/access', {headers: {Accept: 'application/json'}})).json()).snapshot.generation);
    expect(after).toBe(before);
    expect((await context.cookies()).find(cookie => cookie.name === 'flint_admin_session').value).toBe(sessionBefore.value);
  });
  await page.getByText('Edit profile', { exact: true }).click();
  await page.getByLabel('Display name').fill('Starter Owner');
  await page.getByRole('button', { name: 'Save name' }).click();
  await expect(page.getByRole('heading', { name: 'Starter Owner' })).toBeVisible();
  await expect(page.locator('.flint-profile-avatar')).toHaveText('SO');
  await expect(page.locator('.flint-notification').getByText('Display name updated.')).toBeVisible();
  await page.reload();
  await expect(page.locator('.flint-notification').getByText('Display name updated.')).toHaveCount(0);
  await page.getByText('Edit profile', { exact: true }).click();
  await page.getByRole('button', { name: 'Save name' }).click();
  await expect(page.getByRole('heading', { name: 'Starter Owner' })).toBeVisible();
  await expect(page.locator('.flint-notification').getByText('Display name updated.')).toHaveCount(0);
  await page.locator('.flint-profile').getByRole('link', { name: 'Settings' }).click();
  const nav = page.getByRole('navigation', { name: 'Settings' });
  await nav.getByRole('link', { name: 'Account', exact: true }).click();
  await expect(nav.getByRole('link', { name: 'Account', exact: true })).toHaveAttribute('aria-current', 'page');
  await expect(page.getByRole('heading', { name: 'Sign-in email' })).toBeVisible();
  await expect(page.getByText('Email delivery must be configured to change your sign-in email.')).toBeVisible();
  await nav.getByRole('link', { name: 'Security' }).click();
  await expect(page.getByRole('heading', { name: 'Change password' })).toBeVisible();
  await expect(page.locator('.security-form input[name="code"]')).toHaveCount(0);
  if (process.env.FLINT_MFA_MODE === 'optional') {
    await expect(page.getByRole('button', { name: 'Set up two-step verification' })).toBeVisible();
  }
  await page.locator('.flint-locale summary').click();
  await page.getByRole('button', { name: 'Русский' }).click();
  await expect(page.getByRole('heading', { name: 'Изменить пароль' })).toBeVisible();
  await page.locator('.flint-locale summary').click();
  await page.getByRole('button', { name: 'English' }).click();
  await expect(page.getByRole('heading', { name: 'Change password' })).toBeVisible();
  await nav.getByRole('link', { name: 'Project appearance' }).click();

  await page.emulateMedia({ colorScheme: 'dark' });
  const canvasBefore = await page.locator('html').evaluate(root => getComputedStyle(root).backgroundColor);
  await page.getByRole('group', { name: 'Colors for mode' }).getByRole('button', { name: 'Dark', exact: true }).click();
  await page.getByLabel('Accent color', { exact: true }).fill('#FFFF00');
  await page.getByRole('button', { name: 'Apply', exact: true }).click();
  await expect(page.locator('html')).not.toHaveCSS('background-color', canvasBefore);
  await nav.getByRole('link', { name: 'Security' }).click();
  await expect(page.getByRole('button', { name: 'Change password', exact: true }))
    .toHaveCSS('background-image', /rgb\(255, 255, 0\)/);
  const surface = await page.locator('.flint-security-content .security-section').first()
    .evaluate(section => getComputedStyle(section).backgroundColor);
  const themedGuest = await browser.newPage({ baseURL, viewport: { width: 390, height: 844 } });
  try {
    await themedGuest.goto('/admin/login?lang=ru&theme=dark');
    await expect(themedGuest.getByRole('heading', { name: 'Вход в систему' })).toBeVisible();
    await expect(themedGuest.getByLabel('Пароль', { exact: true })).toHaveAttribute('placeholder', 'Введите пароль');
    await expect(themedGuest.locator('.auth-card')).toHaveCSS('background-color', surface);
    await expect(themedGuest.getByRole('button', { name: 'Вход в систему' })).toHaveCSS('background-image', /rgb\(255, 255, 0\)/);
  } finally {
    await themedGuest.close();
  }

  await nav.getByRole('link', { name: 'Project appearance' }).click();
  await page.getByRole('radio', { name: 'Violet', exact: true }).check();
  await page.getByLabel('Primary button fill', { exact: true }).selectOption('solid');
  await page.getByLabel('Start color', { exact: true }).fill('#36495D');
  await page.getByRole('button', { name: 'Apply', exact: true }).click();
  await expect(page.locator('html')).toHaveAttribute('data-palette', 'violet');
  await page.getByLabel('Brand name').fill('Starter Studio');
  const png = await page.evaluate(() => document.createElement('canvas').toDataURL('image/png').split(',')[1]);
  await page.getByLabel('Light theme logo').setInputFiles({
    name: 'studio.png', mimeType: 'image/png', buffer: Buffer.from(png, 'base64'),
  });
  await page.getByRole('button', { name: 'Save brand' }).click();
  await expect(page.getByLabel('Brand name')).toHaveValue('Starter Studio');
  const guest = await browser.newPage({ baseURL, viewport: { width: 390, height: 844 } });
  guest.setDefaultTimeout(5000);
  try {
    await guest.goto('/admin/login?lang=ru&theme=dark');
    await expect(guest.locator('.auth-brand')).toHaveText('Starter Studio');
    await expect(guest.locator('html')).toHaveAttribute('data-palette', 'violet');
    await expect(guest.locator('.auth-form button[type="submit"]')).toHaveCSS('background-image', /rgb\(54, 73, 93\)/);
    const logo = guest.locator('.auth-brand img:visible');
    await expect(logo).toHaveAttribute('src', /\/flint\/brand\/light\?v=/);
    await expect.poll(() => logo.evaluate(image => image.naturalWidth)).toBeGreaterThan(0);

    const authUtilities = guest.locator('.auth-utilities');
    await authUtilities.locator('summary').press('Enter');
    await expect(authUtilities.getByRole('link', { name: 'Русский' })).toHaveAttribute('aria-current', 'true');
    await authUtilities.getByRole('link', { name: 'English' }).click();
    await expect(guest.locator('html')).toHaveAttribute('lang', 'en');
    await authUtilities.locator('.flint-icon-button').click();
    await expect(guest.locator('html')).toHaveAttribute('data-theme-mode', 'system');
    await authUtilities.locator('summary').click();
    await authUtilities.getByRole('link', { name: 'Русский' }).click();
    await guest.goto('/login');
    await expect(guest.locator('html')).toHaveAttribute('lang', 'ru');
    await expect(guest.locator('.auth-brand')).toHaveText('Starter Studio');
    await expect(guest.locator('input[name="remember"]')).toHaveCount(0);
    await guest.getByLabel('Электронная почта').fill('missing@example.test');
    await guest.getByLabel('Пароль', { exact: true }).fill('unrecognized-password');
    await guest.getByRole('button', { name: 'Войти' }).click();
    await expect(guest.getByRole('alert')).toHaveText('Неверная почта или пароль.');
    await guest.goto('/login?lang=en&theme=light');
    await guest.goto('/admin/login');
    await expect(guest.locator('html')).toHaveAttribute('lang', 'en');
    await expect(guest.locator('html')).toHaveAttribute('data-theme-mode', 'light');
  } finally {
    await guest.close();
  }
});
