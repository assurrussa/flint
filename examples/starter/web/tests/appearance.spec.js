import { expect, test } from '@playwright/test';
import { field, hostHeading, signIn } from './support.js';

const appearanceURL = '/admin/settings/appearance';
const dashboardURL = '/admin';

async function setHeaderMode(page, expected) {
  const button = page.getByRole('button', { name: /Switch to .* mode/ });
  const root = page.locator('html');
  const next = { system: 'light', light: 'dark', dark: 'system' };
  let mode = await root.getAttribute('data-theme-mode');
  if (mode === expected) return;
  for (let remaining = 2; remaining > 0; remaining--) {
    const target = next[mode];
    const response = page.waitForResponse(res =>
      res.request().method() === 'POST' && new URL(res.url()).pathname.endsWith('/appearance/mode')
    );
    await button.click();
    expect((await response).status()).toBe(200);
    await expect(button).toBeEnabled();
    await expect(root).toHaveAttribute('data-theme-mode', target);
    if (target === expected) return;
    mode = target;
  }
  expect(mode).toBe(expected);
}

function html(page) {
  return page.locator('html');
}

function appearanceNav(page) {
  return page.getByRole('link', { name: 'Appearance', exact: true });
}

async function saveProject(page) {
  const saved = page.waitForResponse(res =>
    res.request().method() === 'PATCH' && new URL(res.url()).pathname === appearanceURL
  );
  await page.getByRole('button', { name: 'Apply', exact: true }).click();
  return saved;
}

test('dashboard and settings honor system mode and isolate personal mode', async ({ page, browser, baseURL }) => {
  await page.emulateMedia({ colorScheme: 'dark' });
  await signIn(page);
  await page.goto(dashboardURL);
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
  await expect(html(page)).toHaveAttribute('data-palette', 'ocean');
  await expect(html(page)).toHaveAttribute('data-theme-mode', 'system');
  await expect(html(page)).toHaveCSS('color-scheme', 'light dark');
  await appearanceNav(page).click();
  await expect(page.getByRole('heading', { name: 'Appearance', exact: true })).toBeVisible();

  await field(page, 'Personal color mode').selectOption('light');
  await expect(html(page)).toHaveAttribute('data-theme-mode', 'light');
  await expect(page.getByRole('button', { name: /Switch to .* mode/ })).toBeEnabled();
  await page.reload();
  await expect(html(page)).toHaveAttribute('data-theme-mode', 'light');
  await expect(html(page)).toHaveCSS('color-scheme', 'light');

  const editorSession = await browser.newContext({ baseURL, colorScheme: 'light' });
  try {
    const editor = await editorSession.newPage();
    await signIn(editor, 'editor@example.test');
    await editor.goto(appearanceURL);
    await expect(field(editor, 'Personal color mode')).toHaveValue('system');
    await expect(field(editor, 'Project palette')).toHaveCount(0);
    await expect(editor.getByRole('button', { name: 'Apply', exact: true })).toHaveCount(0);
    await setHeaderMode(editor, 'dark');
    await expect(editor.getByRole('button', { name: /Switch to .* mode/ })).toBeEnabled();
    await editor.reload();
    await expect(html(editor)).toHaveAttribute('data-theme-mode', 'dark');
    await page.reload();
    await expect(html(page)).toHaveAttribute('data-theme-mode', 'light');
    await field(editor, 'Personal color mode').selectOption('system');
    await expect(editor.getByRole('button', { name: /Switch to .* mode/ })).toBeEnabled();
    await expect(html(editor)).toHaveCSS('color-scheme', 'light dark');
  } finally {
    await editorSession.close();
  }

  await setHeaderMode(page, 'system');
  await expect(page.getByRole('button', { name: /Switch to .* mode/ })).toBeEnabled();
  await page.emulateMedia({ colorScheme: 'light' });
  const light = await html(page).evaluate(element => getComputedStyle(element).backgroundColor);
  await page.emulateMedia({ colorScheme: 'dark' });
  await expect(html(page)).not.toHaveCSS('background-color', light);
  await page.getByRole('link', { name: 'Back to application' }).click();
  await expect(page.getByRole('heading', { name: hostHeading })).toBeVisible();
  await expect(html(page)).not.toHaveAttribute('data-palette', /.+/);
});

test('accepts newer mode from another session without restoring a stale history preference', async ({ page, browser, baseURL }) => {
  await signIn(page);
  await page.goto(appearanceURL);
  await setHeaderMode(page, 'light');
  await expect(page.getByRole('button', { name: /Switch to .* mode/ })).toBeEnabled();
  await page.reload();
  await expect(html(page)).toHaveAttribute('data-theme-mode', 'light');

  const otherSession = await browser.newContext({ baseURL });
  try {
    const other = await otherSession.newPage();
    await signIn(other);
    await other.goto(dashboardURL);
    await expect(html(other)).toHaveAttribute('data-theme-mode', 'light');
    await setHeaderMode(other, 'dark');
    await expect(other.getByRole('button', { name: /Switch to .* mode/ })).toBeEnabled();
    await expect(html(other)).toHaveAttribute('data-theme-mode', 'dark');
  } finally {
    await otherSession.close();
  }

  await page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Home', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
  await expect(html(page)).toHaveAttribute('data-theme-mode', 'dark');
  await page.goBack();
  await expect(page.getByRole('heading', { name: 'Appearance', exact: true })).toBeVisible();
  await expect(html(page)).toHaveAttribute('data-theme-mode', 'dark');
  await setHeaderMode(page, 'system');
  await expect(page.getByRole('button', { name: /Switch to .* mode/ })).toBeEnabled();
});

test('keeps the project draft through a revision conflict and applies the shared gradient', async ({ page, context }) => {
  await signIn(page);
  await page.goto(appearanceURL);
  await field(page, 'Project palette').selectOption('violet');
  await field(page, 'Primary button fill').selectOption('gradient');
  await field(page, 'Start color').fill('#183560');
  await field(page, 'End color').fill('#682248');
  await expect(html(page)).toHaveAttribute('data-palette', 'ocean');
  await expect(page.locator('[data-flint-preview]')).toHaveAttribute('data-palette', 'violet');

  const second = await context.newPage();
  try {
    await second.goto(appearanceURL);
    await field(second, 'Project palette').selectOption('emerald');
    expect((await saveProject(second)).status()).toBe(200);
    await expect(html(second)).toHaveAttribute('data-palette', 'emerald');
  } finally {
    await second.close();
  }

  expect((await saveProject(page)).status()).toBe(409);
  await expect(field(page, 'Project palette')).toHaveValue('violet');
  await expect(field(page, 'Start color')).toHaveValue('#183560');
  await expect(field(page, 'End color')).toHaveValue('#682248');
  await page.getByRole('button', { name: 'Apply draft to current revision' }).click();
  await expect(html(page)).toHaveAttribute('data-palette', 'violet');

  await page.goto('/admin/categories');
  await expect(html(page)).toHaveAttribute('data-palette', 'violet');
  await expect(page.getByRole('link', { name: 'New record' })).
    toHaveCSS('background-image', /linear-gradient.*(?:rgb\(24, 53, 96\)|#183560)/);

  await appearanceNav(page).click();
  await field(page, 'Project palette').selectOption('ocean');
  await page.getByRole('button', { name: 'Use palette fill' }).click();
  expect((await saveProject(page)).status()).toBe(200);
  await page.reload();
  await expect(field(page, 'Primary button fill')).toHaveValue('palette');
  await expect(html(page)).toHaveAttribute('data-palette', 'ocean');
});

test('mobile navigation supports keyboard open, escape and follow', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signIn(page);
  await page.goto(dashboardURL);
  const toggle = page.getByRole('button', { name: 'Open navigation' });
  await toggle.focus();
  await page.keyboard.press('Enter');
  await expect(appearanceNav(page)).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(appearanceNav(page)).toBeHidden();
  await expect(toggle).toBeFocused();

  await page.keyboard.press('Enter');
  const menu = page.getByRole('dialog', { name: 'Navigation' });
  await expect(menu.getByRole('button', { name: 'Close navigation' })).toBeFocused();
  for (const name of ['Home', 'Categories', 'Profile', 'Appearance']) {
    await page.keyboard.press('Tab');
    await expect(menu.getByRole('link', { name, exact: true })).toBeFocused();
  }
  await page.keyboard.press('Enter');
  await expect(page.getByRole('heading', { name: 'Appearance', exact: true })).toBeVisible();
});

test('project appearance is independent across starter hosts', async ({ page, browser }, info) => {
  test.skip(info.project.name !== 'react', 'requires the React and Vue hosts');
  const otherBaseURL = `http://127.0.0.1:${process.env.FLINT_VUE_PORT ?? 17702}`;
  await signIn(page);
  await page.goto(appearanceURL);
  await field(page, 'Project palette').selectOption('graphite');
  expect((await saveProject(page)).status()).toBe(200);

  const otherContext = await browser.newContext({ baseURL: otherBaseURL });
  try {
    const other = await otherContext.newPage();
    await signIn(other);
    await other.goto(dashboardURL);
    await expect(html(other)).toHaveAttribute('data-palette', 'ocean');
  } finally {
    await otherContext.close();
  }

  await field(page, 'Project palette').selectOption('ocean');
  expect((await saveProject(page)).status()).toBe(200);
});
