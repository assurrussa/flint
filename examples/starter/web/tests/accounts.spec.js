import { openLanguageMenu, openSettingsSections } from './settings-navigation.js';
import { createHmac } from 'node:crypto';
import { expect, test } from '@playwright/test';
import { checkAccessRoles } from './access-roles.js';

const invitationsEnabled = process.env.FLINT_ADMIN_INVITATIONS === 'true';
const customGuestLayout = process.env.FLINT_TEST_CUSTOM_GUEST_LAYOUT === '1';

test('guest Inertia shell renders the login form without storing form data in history', async ({ page }) => {
  const response = await page.goto('/admin/login?lang=en&theme=dark&unexpected=guest-query');
  expect(response.headers()['cache-control']).toBe('private, no-store');
  const html = await response.text();
  expect(html).toContain('id="flint-document-data"');
  expect(html).not.toContain('<form');
  const guest = await page.locator('script[data-page="app"]').textContent();
  const envelope = JSON.parse(guest);
  expect(envelope.component).toBe('Flint/Guest');
  expect(envelope.encryptHistory).not.toBe(true);
  expect(guest).not.toMatch(/guest-query|loginURL|csrf|navigation|flint-document-data/);
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  const layout = page.getByTestId('custom-guest-layout');
  if (customGuestLayout) {
    await expect(layout.locator('.auth-form')).toBeVisible();
  } else {
    await expect(layout).toHaveCount(0);
  }
  await expect(page.locator('#flint-document-data')).toHaveCount(0);
  await expect(page.locator('#flint-sidebar')).toHaveCount(0);

  const partial = await page.request.get('/admin/login', { headers: { 'X-Inertia': 'true' } });
  expect(partial.status()).toBe(409);
  expect(partial.headers()['x-inertia-location']).toBe('/admin/login');

  await page.evaluate(() => {
    sessionStorage.setItem('historyKey', 'old-staff-key');
    sessionStorage.setItem('historyIv', 'old-staff-iv');
    sessionStorage.setItem('flint:history-session:/admin/', 'old-staff-session');
  });
  await page.reload();
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  expect(await page.evaluate(() => [sessionStorage.getItem('historyKey'), sessionStorage.getItem('historyIv')])).toEqual([null, null]);

  await page.getByLabel('Email', { exact: true }).fill('unknown@example.test');
  await page.getByLabel('Password', { exact: true }).fill('invalid password');
  const invalid = page.waitForNavigation();
  await page.getByRole('button', { name: 'Sign in to your account', exact: true }).click();
  expect((await invalid).status()).toBe(422);
  await expect(page.getByRole('alert')).toBeVisible();
  if (customGuestLayout) {
    await expect(layout.getByRole('alert')).toBeVisible();
  }
});

test('guest Inertia shell adapts the branded login to narrow screens, landscape and host styles', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 568 });
  await page.goto('/admin/login?lang=en&theme=system');
  const shell = customGuestLayout ? page.getByTestId('custom-guest-layout') : page.locator('.flint-guest-outlet');
  const frame = shell.getByRole('main', { name: 'Sign in to your account' });
  const brand = frame.locator('.auth-brand');
  await expect(brand.getByText('Flint', { exact: true })).toBeVisible();
  await expect(brand.locator('.auth-brand__mark')).toHaveText('F');
  await expect(brand.locator('.auth-brand__mark')).toHaveAttribute('aria-hidden', 'true');

  const language = shell.locator('.auth-utilities summary');
  await expect(language).toHaveAccessibleName('Language EN');
  await language.press('Enter');
  await page.keyboard.press('Tab');
  const english = shell.getByRole('link', { name: 'English' });
  await expect(english).toBeFocused();
  await expect(english).toBeInViewport({ ratio: 1 });
  await page.keyboard.press('Escape');
  await expect(english).toBeHidden();
  await expect(language).toBeFocused();

  const email = frame.getByLabel('Email', { exact: true });
  const password = frame.getByLabel('Password', { exact: true });
  const submit = frame.getByRole('button', { name: 'Sign in to your account' });
  for (const control of [language, shell.locator('.auth-utilities .flint-icon-button'), email, password, submit]) {
    const box = await control.boundingBox();
    expect(Math.min(box.width, box.height)).toBeGreaterThanOrEqual(44);
  }
  async function checkLayout(sideBySide) {
    const heading = await frame.locator('.auth-heading').boundingBox();
    const card = await frame.locator('.auth-card').boundingBox();
    if (sideBySide) expect(heading.x + heading.width).toBeLessThanOrEqual(card.x);
    else expect(heading.y + heading.height).toBeLessThanOrEqual(card.y);
    expect(await page.locator('html').evaluate(root => root.scrollWidth <= root.clientWidth)).toBe(true);
  }
  await checkLayout(false);
  await email.fill('member@example.test');
  await email.press('Tab');
  await expect(password).toBeFocused();
  await page.setViewportSize({ width: 844, height: 390 });
  await checkLayout(true);
  await expect(submit).toBeInViewport({ ratio: 1 });

  await shell.evaluate(root => {
    root.style.setProperty('--flint-auth-width', '332px');
    root.style.setProperty('--flint-auth-padding', '18px');
  });
  await expect(frame).toHaveCSS('width', '332px');
  await expect(frame).toHaveCSS('padding-inline-start', '18px');
  await checkLayout(false);
  await expect(email).toHaveValue('member@example.test');
  await expect(password).toBeFocused();
});

test('owner opens the configured invitation form from the directory', async ({ page }, testInfo) => {
  test.skip(!invitationsEnabled, 'configured mail and invitation runtime required');
  test.setTimeout(60_000);
  const email = 'owner@example.test';
  const password = 'starter-accounts-example';
  await page.goto('/admin/login?lang=en');
  await page.getByRole('link', { name: 'Set up the first administrator' }).click();
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  await page.getByLabel('Email', { exact: true }).fill(email);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByLabel('Repeat password', { exact: true }).fill(password);
  await page.getByLabel('Setup token').fill(process.env.FLINT_TEST_SETUP_TOKEN);
  await Promise.all([
    page.waitForURL('**/admin/login'),
    page.getByRole('button', { name: 'Create administrator' }).click(),
  ]);
  await page.goto('/admin/login?lang=en');
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  await page.getByLabel('Email', { exact: true }).fill(email);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL(/\/admin$/);
  await page.goto('/admin/access/administrators');
  const invite = page.getByRole('link', { name: 'Invite administrator', exact: true });
  await expect(invite).toHaveAttribute('href', '/admin/settings/admin-invitations');
  const access = page.locator('#flint-sidebar').getByRole('group', { name: 'Access', exact: true });
  await expect(access.getByRole('link', { name: 'Invite an administrator' })).toHaveAttribute('href', '/admin/settings/admin-invitations');
  await invite.click();
  await expect(page.getByRole('heading', { name: 'Invite an administrator' })).toBeVisible();
  const crumbs = page.getByRole('navigation', { name: 'Breadcrumbs' });
  await expect(crumbs.getByRole('link', { name: 'Administrators' })).toHaveAttribute('href', '/admin/access/administrators');
  await expect(crumbs.getByText('Invite an administrator')).toHaveAttribute('aria-current', 'page');
  await page.getByRole('link', { name: 'Back to administrators' }).click();
  await expect(page).toHaveURL(/\/admin\/access\/administrators$/);
  await invite.click();
  await expect(page.getByRole('heading', { name: 'Invite an administrator' })).toBeVisible();
  await expect(page.locator('#flint-sidebar')).toBeVisible();
  const invitationEmail = 'candidate@example.test';
  await page.getByLabel('Email', { exact: true }).fill(invitationEmail);
  const send = page.getByRole('button', { name: 'Send invitation', exact: true });
  await send.click();
  await expect(page.getByRole('status').filter({ hasText: 'Invitation saved for email delivery.' })).toBeVisible();
  await page.getByLabel('Email', { exact: true }).fill(invitationEmail);
  await send.click();
  await expect(page.getByRole('status').filter({ hasText: 'This address already has an account or pending invitation.' })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('status').filter({ hasText: 'This address already has an account or pending invitation.' })).toHaveCount(0);
  await page.goto('/admin/settings/admin-invitations/recovery');
  await expect(page.getByRole('heading', { name: 'Recover invitation workflows', exact: true })).toBeVisible();
  await expect(page.locator('#flint-sidebar')).toBeVisible();
  await expect(page.getByRole('link', { name: 'Back to settings' })).toHaveAttribute('href', '/admin/settings');
  await expect(crumbs.getByRole('link', { name: 'Settings' })).toHaveAttribute('href', '/admin/settings');
  await expect(crumbs.getByText('Recover invitation workflows')).toHaveAttribute('aria-current', 'page');
  const settingsNav = page.getByRole('navigation', { name: 'Settings', exact: true });
  const screens = [
    ['Interface', 'Interface'],
    ['Account', 'Account'],
    ['Security', 'Security'],
    ['Project appearance', 'Project appearance'],
    ['Administrator invitations', 'Invite an administrator'],
    ['Recover invitation workflows', 'Recover invitation workflows'],
  ];
  await page.evaluate(() => { window.flintSettingsDocument = true; });
  for (const width of [390, 1018, 1440]) {
    await page.setViewportSize({ width, height: 844 });
    let contentStart;
    for (const [name, heading] of screens) {
      await openSettingsSections(page);
      const link = settingsNav.getByRole('link', { name, exact: true });
      await link.click();
      await expect(page.locator('.flint-settings-nav a[aria-current=page]')).toHaveText(name);
      if (width === 390) await expect(settingsNav.locator('.flint-settings-toggle')).toHaveAttribute('aria-expanded', 'false');
      await expect(crumbs.getByText(heading, { exact: true })).toHaveAttribute('aria-current', 'page');
      await expect(page.getByRole('heading', { name: heading, exact: true })).toBeVisible();
      expect(await page.evaluate(() => window.flintSettingsDocument), name).toBe(true);
      const geometry = await page.locator('.flint-settings-content').evaluate(node => {
        const rect = node.getBoundingClientRect();
        return { left: rect.left, right: rect.right, viewport: document.documentElement.clientWidth };
      });
      contentStart ??= geometry.left;
      expect(Math.abs(geometry.left - contentStart)).toBeLessThan(1);
      expect(geometry.right).toBeLessThanOrEqual(geometry.viewport);
      if (process.env.FLINT_CAPTURE_SETTINGS === '1') {
        const title = `settings-${width}-${name}`;
        const body = await page.screenshot({ path: testInfo.outputPath(title + '.png'), animations: 'disabled' });
        await testInfo.attach(title, { body, contentType: 'image/png' });
      }
    }
  }
  await page.locator('.flint-account summary').click();
  await page.getByRole('button', { name: 'Sign out', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/login/);
  await page.goBack({ waitUntil: 'domcontentloaded' });
  await expect(page.getByRole('heading', { name: 'Sign in to your account', exact: true })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Recover invitation workflows', exact: true })).toHaveCount(0);
  const proof = 'c0'.repeat(32);
  await page.goto('/admin/auth/invitation/synthetic#proof=' + proof);
  await expect(page.locator('#invitation-proof')).toHaveValue(proof);
  expect(new URL(page.url()).hash).toBe('');
  expect(await page.locator('script[data-page="app"]').textContent()).not.toContain(proof);
  expect(await page.evaluate(() => JSON.stringify(history.state))).not.toContain(proof);
  await page.getByLabel('Password', { exact: true }).fill('invalid-local-invite-password');
  await page.getByLabel('Repeat password').fill('invalid-local-invite-password');
  await page.getByRole('button', { name: 'Set password' }).click();
  await expect(page.getByRole('status')).toContainText('This invitation is invalid or no longer available.');

});

test('independent login, account settings and the public project brand', async ({ page, context, browser, baseURL }) => {
  test.skip(invitationsEnabled, 'this scenario checks account settings without a mail sender');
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
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  await page.getByLabel('Электронная почта').fill(email);
  await expect(page.getByLabel('Пароль', { exact: true })).toHaveAccessibleDescription('Используйте не менее 12 символов и не более 72 байт.');
  await page.getByLabel('Пароль', { exact: true }).fill(password);
  await page.getByLabel('Повторите пароль').fill(password);
  await page.getByLabel('Токен установки').fill(process.env.FLINT_TEST_SETUP_TOKEN);
  await Promise.all([
    page.waitForURL('**/admin/login'),
    page.getByRole('button', { name: 'Создать администратора' }).click(),
  ]);

  await page.goto('/admin/login?lang=en');
  await page.evaluate(() => {
    sessionStorage.setItem('historyKey', 'legacy-marker');
    sessionStorage.setItem('historyIv', 'legacy-marker');
    sessionStorage.setItem('unrelated-test-state', 'preserved');
  });
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  await page.getByLabel('Email', { exact: true }).fill(email);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByLabel('Remember me').check();
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL(/\/admin$/);
  await expect(page.getByRole('link', { name: 'Appearance settings' })).toHaveAttribute('href', '/admin/settings/appearance');
  await expect(page.getByRole('region', { name: 'Total products' }).locator('strong')).toHaveText('3');
  const quickActions = page.getByRole('region', { name: 'Quick actions' });
  await expect(quickActions.getByRole('link')).toHaveText(['Add product', 'Add seller', 'New order']);
  await expect(quickActions.getByRole('link', { name: 'Add product' })).toHaveAttribute('href', '/admin/demo-products/create');
  await expect(quickActions.getByRole('link', { name: 'Add seller' })).toHaveAttribute('href', '/admin/demo-sellers/create');
  await expect(quickActions.getByRole('link', { name: 'New order' })).toHaveAttribute('href', '/admin/demo-orders/create');
  await expect.poll(() => page.evaluate(() => sessionStorage.getItem('historyKey'))).toMatch(/^\[/);
  const session = (await context.cookies()).find(cookie => cookie.name === 'flint_admin_session');
  expect(session.expires).toBeGreaterThan(Date.now() / 1000);

  await page.goto('/admin/access/administrators');
  await expect(page.getByText('Administrator invitations are disabled. Enable invitations and configure an authentication mail sender.')).toBeVisible();
  await expect(page.getByRole('link', { name: 'Invite administrator' })).toHaveCount(0);
  await page.goto('/admin');

  await test.step('access: select role permissions and an explicit scope', () => checkAccessRoles(page, test.info()));

  await page.getByRole('tab', { name: 'Roles' }).click();
  await page.getByRole('button', { name: 'Create role', exact: true }).click();
  await page.getByLabel('Role ID').fill('preview-example');
  await page.getByLabel('Role name').fill('Preview example');
  await page.getByRole('checkbox', { name: /access\.manage$/ }).check();
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('region', {name: 'Roles', exact: true}).getByRole('listitem').filter({hasText: 'Preview example'})).toBeVisible();
  await page.getByRole('button', { name: 'Create role', exact: true }).click();
  await page.getByLabel('Role ID').fill('preview-no-access');
  await page.getByLabel('Role name').fill('Preview no access');
  await page.getByRole('checkbox', { name: /appearance\.update$/ }).check();
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('region', {name: 'Roles', exact: true}).getByRole('listitem').filter({hasText: 'Preview no access'})).toBeVisible();
  await page.goto('/admin/settings/profile');
  await test.step('open real staff pages under the selected role, with writes forbidden', async () => {
    const originalURL = page.url();
    const getGeneration = () => page.evaluate(async () => (await (await fetch('/admin/access', {headers: {Accept: 'application/json'}})).json()).snapshot.generation);
    const before = await getGeneration();
    const sessionBefore = (await context.cookies()).find(cookie => cookie.name === 'flint_admin_session');
    await page.locator('.flint-account summary').click();
    const previewButton = page.getByRole('button', { name: 'Role preview', exact: true });
    const menu = page.locator('.flint-account-menu');
    const menuColor = await menu.evaluate(element => getComputedStyle(element).color);
    await expect(previewButton).toHaveCSS('color', menuColor);
    await expect(previewButton).toHaveCSS('text-align', 'start');
    await expect(menu.getByRole('button', { name: 'Sign out', exact: true })).not.toHaveCSS('color', menuColor);
    await previewButton.click();
    const picker = page.getByRole('dialog', { name: 'Role preview' });
    await expect(picker.getByRole('button', { name: 'Open preview' })).toBeDisabled();
    await picker.getByRole('searchbox', { name: 'Search roles' }).fill('Preview example');
    await picker.getByRole('radio', { name: 'Preview example' }).check();
    await picker.getByRole('button', { name: 'Open preview' }).click();
    await expect(page).toHaveURL(/\/admin\/access\/preview\/view\/preview-example\//);
    const previewRoot = page.url();
    await expect(page.locator('.flint-layout-notice')).toContainText('Role preview: Preview example');
    await expect(page.locator('.flint-widget')).toHaveCount(0);
    await expect(page.locator('.flint-widget-editor')).toHaveCount(0);
    const workspaceWrite = await page.request.post(previewRoot + '/settings/workspace', {
      headers: { 'X-CSRF-Token': await page.locator('meta[name="csrf-token"]').getAttribute('content') },
      data: { key: 'dashboard', revision: '0', value: { order: [], hidden: [], spans: { 'product-count': 6 } } },
    });
    expect(workspaceWrite.status()).toBe(403);
    await page.getByRole('button', {name: 'Open navigation'}).click();
    const nav = page.getByRole('dialog', {name: 'Navigation'}).getByRole('navigation', {name: 'Administration'});
    await nav.getByRole('link', {name: 'Administrators', exact: true}).click();
    await expect(page.getByRole('heading', {name: 'Administrators', exact: true})).toBeVisible();
    await expect(page.getByText(email, {exact: true})).toBeVisible();
    await page.reload();
    await expect(page.locator('.flint-layout-notice')).toContainText('Role preview: Preview example');
    await page.getByRole('button', {name: 'Open navigation'}).click();
    await nav.getByRole('link', {name: 'Roles', exact: true}).click();
    await expect(page.getByRole('tab', {name: 'Roles'})).toBeVisible();
    await expect(page.getByRole('button', {name: 'Create role', exact: true})).toHaveCount(0);
    const snapshot = page.waitForResponse(response => response.url() === page.url() && response.request().method() === 'GET');
    await page.getByRole('button', {name: 'Refresh', exact: true}).click();
    expect((await (await snapshot).json()).writable).toBe(false);
    const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
    const rejected = await page.request.post(page.url(), {headers: {'X-CSRF-TOKEN': token}, data: {operation: 'remove_member'}});
    expect(rejected.status()).toBe(403);
    const noAccess = previewRoot.replace('/preview-example/', '/preview-no-access/');
    expect(noAccess).not.toBe(previewRoot);
    const denied = await page.request.get(noAccess + '/access/administrators');
    expect(denied.status()).toBe(403);
    await expect(page.getByRole('button', {name: 'Change role'})).toHaveCount(0);
    await expect(picker).toHaveCount(0);
    await page.getByRole('link', {name: 'Exit preview'}).click();
    await expect(page).toHaveURL(originalURL);
    await page.locator('.flint-account summary').click();
    await page.getByRole('button', {name: 'Role preview', exact: true}).click();
    await picker.getByRole('searchbox', { name: 'Search roles' }).fill('Preview no access');
    await picker.getByRole('radio', {name: 'Preview no access'}).check();
    await picker.getByRole('button', {name: 'Open preview'}).click();
    await expect(page).toHaveURL(noAccess);
    await expect(page.locator('.flint-layout-notice')).toContainText('Role preview: Preview no access');
    await expect(page.getByRole('button', {name: 'Change role'})).toHaveCount(0);
    await page.getByRole('button', {name: 'Open navigation'}).click();
    await expect(nav.getByRole('link', {name: 'Administrators', exact: true})).toHaveCount(0);
    await page.getByRole('dialog', {name: 'Navigation'}).getByRole('button', {name: 'Close navigation'}).click();
    await page.getByRole('link', {name: 'Exit preview'}).click();
    await expect(page).toHaveURL(originalURL);
    expect(await getGeneration()).toBe(before);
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
  await openSettingsSections(page);
  await nav.getByRole('link', { name: 'Account', exact: true }).click();
  await expect(nav.locator('a[aria-current=page]')).toHaveText('Account');
  await expect(page.getByRole('heading', { name: 'Sign-in email' })).toBeVisible();
  await expect(page.getByText('Email delivery must be configured to change your sign-in email.')).toBeVisible();
  await openSettingsSections(page);
  await nav.getByRole('link', { name: 'Security' }).click();
  await expect(page.getByRole('heading', { name: 'Change password' })).toBeVisible();
  await expect(page.getByText('Sign in again after changing your password.')).toBeVisible();
  await expect(page.getByLabel('New password', { exact: true })).toHaveAccessibleDescription('Use at least 12 characters and at most 72 bytes.');
  await expect(page.getByLabel('Current password', { exact: true }).first()).toHaveAccessibleDescription('');
  await expect(page.locator('.security-form input[name="code"]')).toHaveCount(0);
  if (process.env.FLINT_MFA_MODE === 'optional') {
    await expect(page.getByRole('button', { name: 'Set up two-step verification' })).toBeVisible();
  }
  await openLanguageMenu(page);
  await page.getByRole('button', { name: 'Русский' }).click();
  await expect(page.getByRole('heading', { name: 'Изменить пароль' })).toBeVisible();
  await openLanguageMenu(page);
  await page.getByRole('button', { name: 'English' }).click();
  await expect(page.getByRole('heading', { name: 'Change password' })).toBeVisible();
  await openSettingsSections(page);
  await nav.getByRole('link', { name: 'Project appearance' }).click();

  await test.step('account and security remain within the same settings draft', async () => {
    const palette = page.getByRole('radio', { name: 'Emerald', exact: true });
    await palette.check();
    for (const name of ['Account', 'Security', 'Project appearance']) {
      await openSettingsSections(page);
      const link = nav.getByRole('link', { name, exact: true });
      await link.click();
      await expect(nav.locator('a[aria-current=page]')).toHaveText(name);
    }
    await expect(palette).toBeChecked();
    await page.getByRole('radio', { name: 'Flint', exact: true }).check();
  });

  await test.step('cancel or confirm history revalidation with a dirty settings draft', async () => {
    await checkDraftHistory(page);
    const fallback = await context.newPage();
    try {
      await fallback.addInitScript(() => Object.defineProperty(window, 'navigation', { value: undefined }));
      await fallback.goto('/admin/settings/appearance');
      await checkDraftHistory(fallback);
    } finally {
      await fallback.close();
    }
  });

  await page.emulateMedia({ colorScheme: 'dark' });
  const canvasBefore = await page.locator('html').evaluate(root => getComputedStyle(root).backgroundColor);
  await page.getByRole('group', { name: 'Colors for mode' }).getByRole('button', { name: 'Light', exact: true }).click();
  await page.getByLabel('Page background', { exact: true }).selectOption('solid');
  await page.getByLabel('Background color', { exact: true }).fill('#1D56B5');
  await page.getByRole('slider', { name: 'Background intensity' }).press('End');
  await page.getByRole('group', { name: 'Colors for mode' }).getByRole('button', { name: 'Dark', exact: true }).click();
  await page.getByLabel('Accent color', { exact: true }).fill('#FFFF00');
  await page.getByLabel('Page background', { exact: true }).selectOption('gradient');
  await page.getByLabel('Background start color', { exact: true }).fill('#36BEDA');
  await page.getByLabel('Background end color', { exact: true }).fill('#251047');
  await page.getByRole('slider', { name: 'Background intensity' }).press('ArrowRight');
  await page.getByRole('button', { name: 'Apply', exact: true }).click();
  await expect(page.locator('html')).not.toHaveCSS('background-color', canvasBefore);
  await expect(page.locator('html')).toHaveCSS('background-image', /linear-gradient.*linear-gradient/);
  const gradient = await page.locator('html').evaluate(root => getComputedStyle(root).backgroundImage);
  await openSettingsSections(page);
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
    await expect(themedGuest.locator('html')).toHaveCSS('background-image', gradient);
    await expect(themedGuest.getByRole('button', { name: 'Вход в систему' })).toHaveCSS('background-image', /rgb\(255, 255, 0\)/);
    await themedGuest.goto('/admin/login?lang=en&theme=light');
    await expect(themedGuest.locator('html')).toHaveCSS('background-color', 'rgb(29, 86, 181)');
    const summary = themedGuest.locator('.auth-utilities summary');
    await summary.press('Enter');
    await expect(summary).toHaveCSS('outline-color', 'rgb(255, 255, 255)');
    const cardInk = await themedGuest.locator('.auth-card').evaluate(card => getComputedStyle(card).color);
    await expect(summary).toHaveCSS('color', cardInk);
    await expect(themedGuest.getByRole('link', { name: 'Русский' })).toHaveCSS('color', cardInk);
  } finally {
    await themedGuest.close();
  }

  await openSettingsSections(page);
  await nav.getByRole('link', { name: 'Project appearance' }).click();
  await page.getByRole('radio', { name: 'Violet', exact: true }).check();
  await page.getByRole('radio', { name: 'Custom color', exact: true }).check();
  await page.getByLabel('Start color', { exact: true }).fill('#36495D');
  await page.getByRole('button', { name: 'Apply', exact: true }).click();
  await expect(page.locator('html')).toHaveAttribute('data-palette', 'violet');
  await page.getByLabel('Brand name').fill('Starter Studio');
  await openLanguageMenu(page);
  await page.getByRole('button', { name: 'Русский', exact: true }).click();
  await expect(page.getByLabel('Название панели', { exact: true })).toHaveValue('Starter Studio');
  await openLanguageMenu(page);
  await page.getByRole('button', { name: 'English', exact: true }).click();
  await expect(page.getByLabel('Brand name', { exact: true })).toHaveValue('Starter Studio');
  await openSettingsSections(page);
  await nav.getByRole('link', { name: 'Security' }).click();
  await page.getByRole('dialog', { name: 'Discard unsaved changes?' }).getByRole('button', { name: 'Cancel' }).click();
  await expect(page.getByLabel('Brand name')).toHaveValue('Starter Studio');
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

  await test.step('rotate the tab history binding after native logout and login', async () => {
    await page.goto('/admin');
    const history = () => page.evaluate(() => ({
      binding: sessionStorage.getItem('flint:history-session:/admin/'),
      key: sessionStorage.getItem('historyKey'),
      iv: sessionStorage.getItem('historyIv'),
      unrelated: sessionStorage.getItem('unrelated-test-state'),
    }));
    const active = await history();
    expect(active).toMatchObject({binding: expect.stringMatching(/^[0-9a-f]{64}$/), key: expect.stringMatching(/^\[/)});
    await page.reload();
    expect(await history()).toEqual(active);
    await page.locator('.flint-account summary').click();
    await page.getByRole('button', { name: 'Sign out' }).click();
    await expect(page).toHaveURL(/\/admin\/login/);
    await expect(page.getByLabel('Email', { exact: true })).toBeVisible();
    const signedOut = await history();
    expect(signedOut).toMatchObject({key: null, iv: null, unrelated: 'preserved'});
    expect(signedOut.binding).not.toBe(active.binding);

    await page.goBack();
    await expect(page).toHaveURL(/\/admin\/login/);
    await expect(page.getByLabel('Email', { exact: true })).toBeVisible();

    await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
    await page.getByLabel('Email', { exact: true }).fill(email);
    await page.getByLabel('Password', { exact: true }).fill(password);
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
    await expect.poll(async () => (await history()).key).toMatch(/^\[/);
    const signedIn = await history();
    expect(signedIn.binding).not.toBe(signedOut.binding);
    expect(signedIn.key).not.toBe(active.key);
    expect(signedIn.unrelated).toBe('preserved');
  });
  await test.step('refresh panel history after a concurrent tab starts a new session', async () => {
    const binding = page.locator('meta[name="flint-session-binding"]');
    const previous = await binding.getAttribute('content');
    // Create a second same-document history entry without changing panel data.
    await page.evaluate(() => window.history.pushState(null, '', '#history-check'));
    await expect(page).toHaveURL(/\/admin#history-check$/);
    await expect(binding).toHaveAttribute('content', previous);

    const second = await context.newPage();
    try {
      await second.goto('/admin');
      await second.locator('.flint-account summary').click();
      await second.getByRole('button', { name: 'Sign out' }).click();
      await expect(second.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
      await second.getByLabel('Email', { exact: true }).fill(email);
      await second.getByLabel('Password', { exact: true }).fill(password);
      await second.getByRole('button', { name: 'Sign in' }).click();
      await expect(second.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
      const current = await second.locator('meta[name="flint-session-binding"]').getAttribute('content');
      expect(current).not.toBe(previous);

      const refreshed = page.waitForRequest(request =>
        new URL(request.url()).pathname === '/admin' && request.method() === 'GET' && request.isNavigationRequest());
      await page.evaluate(() => window.history.back());
      await refreshed;
      await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
      await expect(binding).toHaveAttribute('content', current);
    } finally {
      await second.close();
    }
  });

  await test.step('change the password from the Inertia security screen', async () => {
    await page.goto('/admin/auth/account?section=security');
    const change = page.getByRole('region', { name: 'Change password' });
    const updated = 'replacement-starter-password';
    await change.getByLabel('Current password').fill(password);
    await change.getByLabel('New password').fill(updated);
    await change.getByLabel('Confirm password').fill(updated);
    const submitted = page.waitForResponse(response =>
      new URL(response.url()).pathname === '/admin/auth/account' && response.request().method() === 'POST');
    await change.getByRole('button', { name: 'Change password' }).click();
    expect((await submitted).status()).toBe(303);
    await expect(page).toHaveURL(/\/admin\/login(?:[?#]|$)/);
    await page.getByLabel('Email', { exact: true }).fill(email);
    await page.getByLabel('Password', { exact: true }).fill(updated);
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
  });
});


test('guest MFA renders and consumes enrollment without serializing secrets in Inertia', async ({ page }) => {
  test.skip(process.env.FLINT_TEST_GUEST_MFA !== '1', 'required-MFA browser fixture');
  const login = 'fixture-owner@example.test';
  const password = 'starter-local-mfa-password';
  await page.goto('/admin/auth/register?lang=en');
  await page.getByLabel('Email', { exact: true }).fill(login);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByLabel('Repeat password', { exact: true }).fill(password);
  await page.getByLabel('Setup token').fill(process.env.FLINT_TEST_SETUP_TOKEN);
  await page.getByRole('button', { name: 'Create administrator' }).click();
  await expect(page).toHaveURL(/\/admin\/login/);
  await page.getByLabel('Email', { exact: true }).fill(login);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await page.getByLabel('Verification method').selectOption('totp');
  await page.getByRole('button', { name: 'Continue', exact: true }).click();
  await expect(page.getByRole('img', { name: 'QR code for your authenticator app' })).toBeVisible();
  if (customGuestLayout) {
    await expect(page.getByTestId('custom-guest-layout').getByRole('button', { name: 'Verify' })).toBeVisible();
  }
  const secret = await page.locator('.auth-key code').innerText();
  expect(secret).toMatch(/^[A-Z2-7]{32}$/);
  const pagePayload = page.locator('script[data-page="app"]');
  expect(await pagePayload.textContent()).not.toContain(secret);
  expect(await page.evaluate(() => JSON.stringify(history.state))).not.toContain(secret);
  const key = Buffer.from(secret.match(/.{8}/g).flatMap(chunk => {
    const bits = [...chunk].reduce((acc, letter) => acc * 32 + 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(letter), 0);
    return [32, 24, 16, 8, 0].map(shift => Math.floor(bits / 2 ** shift) & 255);
  }));
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000)));
  const digest = createHmac('sha1', key).update(counter).digest();
  const code = String((digest.readUInt32BE(digest.at(-1) & 15) & 0x7fffffff) % 1_000_000).padStart(6, '0');
  await page.getByLabel('Verification code', { exact: true }).fill(code);
  await page.getByRole('button', { name: 'Verify' }).click();
  const recovery = page.locator('.auth-codes code').first();
  await expect(recovery).toBeVisible();
  const recoveryCode = await recovery.innerText();
  expect(recoveryCode).toMatch(/^[a-f0-9]{32}$/);
  expect(await pagePayload.textContent()).not.toContain(recoveryCode);
  expect(await page.evaluate(() => JSON.stringify(history.state))).not.toContain(recoveryCode);
  await page.getByRole('link', { name: 'Continue', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
  await expect(page.getByTestId('custom-guest-layout')).toHaveCount(0);
});

async function checkDraftHistory(page) {
  await expect(page).toHaveURL(/\/admin\/settings\/appearance$/);
  const settings = page.getByRole('navigation', { name: 'Settings' });
  const appearance = page.url();
  const emerald = page.getByRole('radio', { name: 'Emerald', exact: true });
  const interfaceLink = settings.getByRole('link', { name: 'Interface', exact: true });
  const appearanceLink = settings.getByRole('link', { name: 'Project appearance', exact: true });
  // Put several settings entries in the same document for rapid Back clicks.
  await openSettingsSections(page);
  await interfaceLink.click();
  await expect(settings.locator('a[aria-current=page]')).toHaveText('Interface');
  await openSettingsSections(page);
  await appearanceLink.click();
  await emerald.check();
  await openSettingsSections(page);
  await interfaceLink.click();
  await expect(settings.locator('a[aria-current=page]')).toHaveText('Interface');
  const interfaceURL = page.url();
  const confirmation = page.getByRole('dialog', { name: 'Leave without applying appearance changes?' });

  async function backWithRepeatedKeypress(sourceURL) {
    await page.evaluate(() => { history.back(); history.back(); });
    await expect(confirmation).toBeVisible();
    await expect(page).toHaveURL(sourceURL);
    const bounced = page.waitForEvent('framenavigated', frame => frame === page.mainFrame() && frame.url() === sourceURL);
    await page.evaluate(() => history.back());
    await bounced;
    await expect(confirmation).toHaveCount(1);
    await expect(confirmation).toBeVisible();
  }

  await backWithRepeatedKeypress(interfaceURL);
  await confirmation.getByRole('button', { name: 'Cancel' }).click();
  await expect(page).toHaveURL(interfaceURL);
  await expect(settings.locator('a[aria-current=page]')).toHaveText('Interface');

  await openSettingsSections(page);
  await appearanceLink.click();
  await expect(emerald).toBeChecked();
  // Back must still have the original order, not a duplicate entry from cancellation.
  await backWithRepeatedKeypress(appearance);
  const fresh = page.waitForResponse(response => response.url() === interfaceURL &&
    response.request().method() === 'GET' && response.request().isNavigationRequest());
  await confirmation.getByRole('button', { name: 'Leave page' }).click();
  expect((await fresh).status()).toBe(200);
  await expect(page).toHaveURL(interfaceURL);
  await expect(settings.locator('a[aria-current=page]')).toHaveText('Interface');
  await openSettingsSections(page);
  await appearanceLink.click();
  await expect(page).toHaveURL(appearance);
  await expect(page.getByRole('radio', { name: 'Flint', exact: true })).toBeChecked();
}
