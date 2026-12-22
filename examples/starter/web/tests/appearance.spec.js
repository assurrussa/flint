import { openSettingsSections } from './settings-navigation.js';
import { expect, test } from '@playwright/test';
import { field, hostHeading, signIn } from './support.js';

const appearanceURL = '/admin/settings/appearance';
const interfaceURL = '/admin/settings/interface';
const dashboardURL = '/admin';

function modeResponse(page) {
  return page.waitForResponse(response =>
    response.request().method() === 'POST' && new URL(response.url()).pathname === `${appearanceURL}/mode`
  );
}

async function expectSavedMode(page, response, mode) {
  expect(response.status()).toBe(200);
  const data = await response.json();
  expect(data).toMatchObject({ mode, modeRevision: expect.stringMatching(/^\d+$/) });
  expect(data).not.toHaveProperty('notification');
  await expect(page.getByRole('button', { name: /Switch to .* mode/ })).toBeEnabled();
  await expect(html(page)).toHaveAttribute('data-theme-mode', mode);
  await expect(page.locator('.flint-notification[data-type="success"]')).toHaveCount(0);
  return data;
}

async function setHeaderMode(page, expected) {
  const button = page.getByRole('button', { name: /Switch to .* mode/ });
  const root = page.locator('html');
  const next = { system: 'light', light: 'dark', dark: 'system' };
  let mode = await root.getAttribute('data-theme-mode');
  if (mode === expected) return;
  for (let remaining = 2; remaining > 0; remaining--) {
    const target = next[mode];
    const response = modeResponse(page);
    await button.click();
    await expectSavedMode(page, await response, target);
    if (target === expected) return;
    mode = target;
  }
  expect(mode).toBe(expected);
}

function html(page) {
  return page.locator('html');
}

function contrastRatio(foreground, background) {
  const luminance = value => value.match(/[\d.]+/g).slice(0, 3)
    .map(channel => Number(channel) / 255)
    .map(x => x <= .04045 ? x / 12.92 : ((x + .055) / 1.055) ** 2.4)
    .reduce((sum, x, i) => sum + x * [.2126, .7152, .0722][i], 0);
  const ink = luminance(foreground);
  const surface = luminance(background);
  return (Math.max(ink, surface) + .05) / (Math.min(ink, surface) + .05);
}

function settingsNav(page) {
  return page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Settings', exact: true });
}

async function openAppearance(page) {
  await settingsNav(page).click();
  await openSettingsSections(page);
  await page.getByRole('navigation', { name: 'Settings' }).getByRole('link', { name: 'Project appearance', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(appearanceURL + '$'));
}

function palette(page, name) {
  return page.getByRole('radio', { name, exact: true });
}

function buttonFill(page, name) {
  return page.getByRole('group', { name: 'Primary button fill' }).getByRole('radio', { name, exact: true });
}

function preview(page, mode) {
  return page.locator(`.flint-previews [data-flint-preview][data-theme-mode="${mode}"]`);
}

async function openInterface(page) {
  await openSettingsSections(page);
  await page.getByRole('link', { name: 'Interface', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(interfaceURL + '$'));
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
  await expect(html(page)).toHaveAttribute('data-palette', 'flint');
  await expect(html(page)).toHaveAttribute('data-theme-mode', 'system');
  await expect(html(page)).toHaveCSS('color-scheme', 'light dark');
  await openAppearance(page);
  await expect(page.getByRole('heading', { name: 'Project appearance', exact: true })).toBeVisible();
  const placeholder = await field(page, 'Accent color').evaluate(element => {
    const hint = getComputedStyle(element, '::placeholder');
    return { color: hint.color, opacity: hint.opacity, background: getComputedStyle(element).backgroundColor };
  });
  expect(placeholder.opacity).toBe('1');
  expect(contrastRatio(placeholder.color, placeholder.background)).toBeGreaterThanOrEqual(4.5);

  await openInterface(page);
  const lightSaved = modeResponse(page);
  await field(page, 'Personal color mode').selectOption('light');
  await expectSavedMode(page, await lightSaved, 'light');
  await page.reload();
  await expect(html(page)).toHaveAttribute('data-theme-mode', 'light');
  await expect(html(page)).toHaveCSS('color-scheme', 'light');

  const editorSession = await browser.newContext({ baseURL, colorScheme: 'light' });
  try {
    const editor = await editorSession.newPage();
    await signIn(editor, 'editor@example.test');
    await editor.goto(appearanceURL);
    await expect(editor.getByRole('radio')).toHaveCount(0);
    await expect(preview(editor, 'light')).toBeVisible();
    await expect(preview(editor, 'dark')).toBeVisible();
    await editor.setViewportSize({ width: 390, height: 844 });
    await editor.getByRole('group', { name: 'Preview color mode' }).getByRole('button', { name: 'Dark' }).click();
    await expect(preview(editor, 'light')).toBeHidden();
    await expect(preview(editor, 'dark')).toBeVisible();
    await expect(html(editor)).toHaveAttribute('data-theme-mode', 'system');
    await editor.setViewportSize({ width: 1280, height: 720 });
    await openInterface(editor);
    await expect(field(editor, 'Personal color mode')).toHaveValue('system');
    await expect(editor.getByRole('button', { name: 'Apply', exact: true })).toHaveCount(0);
    await setHeaderMode(editor, 'dark');
    await expect(editor.getByRole('button', { name: /Switch to .* mode/ })).toBeEnabled();
    await editor.reload();
    await expect(html(editor)).toHaveAttribute('data-theme-mode', 'dark');
    await page.reload();
    await expect(html(page)).toHaveAttribute('data-theme-mode', 'light');
    const systemSaved = modeResponse(editor);
    await field(editor, 'Personal color mode').selectOption('system');
    await expectSavedMode(editor, await systemSaved, 'system');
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

test('Flint separates selection, focus, primary and danger colors in both modes', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await signIn(page);
  await page.goto('/admin/categories');
  await expect(html(page)).toHaveAttribute('data-palette', 'flint');
  await expect(html(page)).toHaveAttribute('data-theme-mode', 'system');
  const create = page.getByRole('link', { name: 'New record' });
  const remove = page.locator('.flint-list-action-danger:visible').first();
  const index = page.locator('.flint-list:has(> .flint-list-toolbar)');
  await expect(index.locator('.datagrid-table tbody tr').first()).toBeVisible();
  const alignment = await index.evaluate(panel => {
    const inset = (el, side) => parseFloat(getComputedStyle(el)[side]);
    const first = panel.querySelector('thead th:first-child');
    const toolbar = panel.querySelector('.flint-list-toolbar');
    const row = panel.querySelector('tbody tr');
    const footer = panel.querySelector('.flint-list-footer');
    return {
      start: inset(toolbar, 'paddingInlineStart'),
      column: inset(first, 'paddingInlineStart'),
      body: inset(row.firstElementChild, 'paddingInlineStart'),
      end: inset(row.lastElementChild, 'paddingInlineEnd'),
      footer: inset(footer, 'paddingInlineEnd'),
    };
  });
  expect(alignment.start).toBe(alignment.column);
  expect(alignment.body).toBe(alignment.footer);
  expect(alignment.end).toBe(alignment.footer);
  const modes = ['light', 'dark'];
  const surfaces = {
    light: {
      canvas: 'rgb(242, 246, 248)', panel: 'rgb(255, 255, 255)',
      input: 'rgb(252, 253, 254)', sidebar: 'rgb(248, 251, 252)',
    },
    dark: {
      canvas: 'rgb(16, 29, 42)', panel: 'rgb(26, 43, 59)',
      input: 'rgb(21, 37, 52)', sidebar: 'rgb(19, 35, 49)',
    },
  };
  const list = new Map();
  for (const colorScheme of modes) {
    await page.emulateMedia({ colorScheme, reducedMotion: 'reduce' });
    const { canvas, panel, sidebar } = surfaces[colorScheme];
    await expect(html(page)).toHaveCSS('background-color', canvas);
    await expect(index).toHaveCSS('background-color', panel);
    await expect(page.locator('#flint-sidebar')).toHaveCSS('background-color', sidebar);
    await remove.hover();
    const colors = await page.locator('#flint-sidebar nav a[aria-current="page"]').evaluate(link => ({
      ink: getComputedStyle(link).color,
      selection: getComputedStyle(link.parentElement).backgroundColor,
    }));
    const button = await create.evaluate(el => ({
      ink: getComputedStyle(el).color,
      accent: getComputedStyle(el).backgroundImage.match(/rgb\([^)]+\)/)[0],
    }));
    const danger = await remove.evaluate(el => ({
      ink: getComputedStyle(el).color,
      fill: getComputedStyle(el).backgroundColor,
      border: getComputedStyle(el).borderColor,
    }));
    expect(contrastRatio(colors.ink, colors.selection)).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(button.ink, button.accent)).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(danger.ink, danger.fill)).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(danger.border, danger.fill)).toBeGreaterThanOrEqual(3);
    expect(colors.selection).not.toBe(danger.fill);
    list.set(colorScheme, [colors.ink, button.accent, danger.ink]);
  }

  await create.click();
  const name = field(page, 'Name');
  // A strict limit rejects the edit before blur. Clear a real value to
  // exercise the server's required-field error and its focus styling.
  await name.fill('Hardware');
  await name.fill('');
  await name.press('Tab');
  await expect(name).toHaveAttribute('aria-invalid', 'true');
  await page.keyboard.press('Shift+Tab');
  await expect(name).toBeFocused();
  for (const colorScheme of modes) {
    await page.emulateMedia({ colorScheme, reducedMotion: 'reduce' });
    const [active, primary, danger] = list.get(colorScheme);
    await expect(name).toHaveCSS('border-color', danger);
    const input = await name.evaluate(el => {
      const style = getComputedStyle(el);
      return {
        background: style.backgroundColor, focus: style.outlineColor,
        error: getComputedStyle(el.closest('.flint-field').querySelector('.flint-field-error')).color,
      };
    });
    expect(input.background).toBe(surfaces[colorScheme].input);
    expect(input.error).toBe(danger);
    expect(new Set([active, primary, input.focus, danger]).size).toBe(4);
    expect(contrastRatio(input.error, input.background)).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(input.focus, input.background)).toBeGreaterThanOrEqual(3);
  }
});

test('previews all palettes, explains overriding fills and preserves inherited colors', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 1024 });
  await signIn(page);
  await page.goto(appearanceURL);
  const choices = page.getByRole('group', { name: 'Project palette' });
  await expect(choices.getByRole('radio')).toHaveCount(6);
  await expect(palette(page, 'Flint')).toBeChecked();
  await expect(preview(page, 'light').locator('.flint-button')).toHaveCSS('background-image', /rgb\(8, 117, 111\)/);
  await expect(preview(page, 'dark').locator('.flint-button')).toHaveCSS('background-image', /rgb\(101, 214, 196\)/);
  await expect(preview(page, 'dark').locator('.flint-button')).toHaveCSS('color', 'rgb(11, 50, 54)');
  for (const name of ['Ocean', 'Graphite', 'Emerald', 'Violet', 'Mono', 'Flint']) {
    await palette(page, name).check();
    const colors = await choices.locator(`.flint-palette-swatch[data-palette="${name.toLowerCase()}"] span`)
      .evaluateAll(elements => elements.map(element => getComputedStyle(element).backgroundColor));
    expect(new Set(colors).size, name + ' shows both mode accents').toBe(2);
    if (name === 'Flint') expect(colors).toEqual(['rgb(8, 117, 111)', 'rgb(101, 214, 196)']);
    await expect(page.getByText(`Using the ${name} palette`, { exact: true })).toBeVisible();
    for (const mode of ['light', 'dark']) {
      const sample = preview(page, mode);
      await expect(sample).toHaveAttribute('data-palette', name.toLowerCase());
      const { background, inks } = await sample.locator('.flint-preview-field').evaluate(field => ({
        background: getComputedStyle(field).backgroundColor,
        inks: [field, field.querySelector('.flint-preview-link')].map(element => getComputedStyle(element).color),
      }));
      for (const ink of inks) expect(contrastRatio(ink, background), name + ' ' + mode).toBeGreaterThanOrEqual(4.5);
    }
  }
  const selection = mode => preview(page, mode).locator('.flint-preview-nav i:nth-child(2)');
  await expect(selection('light')).toHaveCSS('background-color', 'rgb(0, 103, 98)');
  await expect(selection('dark')).toHaveCSS('background-color', 'rgb(137, 226, 213)');
  await field(page, 'Accent color').fill('#137358');
  await expect(selection('light')).not.toHaveCSS('background-color', 'rgb(0, 103, 98)');
  await expect(selection('dark')).toHaveCSS('background-color', 'rgb(137, 226, 213)');
  await expect(page.getByText('Using the accent for this mode', { exact: true })).toBeVisible();
  await buttonFill(page, 'Custom color').check();
  await field(page, 'Start color').fill('#774ABA');
  await palette(page, 'Ocean').check();
  await expect(page.getByText('Applies to both modes', { exact: true })).toBeVisible();
  for (const mode of ['light', 'dark']) {
    await expect(preview(page, mode).locator('.flint-button')).toHaveCSS('background-image', /rgb\(119, 74, 186\)/);
  }
  await buttonFill(page, 'Theme accent').check();
  await expect(preview(page, 'light').locator('.flint-button')).toHaveCSS('background-image', /rgb\(19, 115, 88\)/);
  await expect(preview(page, 'dark').locator('.flint-button')).toHaveCSS('background-image', /rgb\(56, 189, 248\)/);
  await expect(html(page)).toHaveAttribute('data-palette', 'flint');
});

test('saves a gradient preset and speed, respects reduced motion and isolates preview edits', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await signIn(page);
  await page.goto(appearanceURL);
  const animation = page.getByRole('switch', { name: 'Animate gradient' });
  const speed = page.getByRole('group', { name: 'Animation speed' });
  const primary = preview(page, 'light').locator('.flint-button');
  const secondary = page.locator('.flint-gradient-sample .flint-button-secondary');
  await expect(animation).not.toBeChecked();
  await page.getByRole('button', { name: 'Editorial Dual' }).click();
  await expect(field(page, 'Start color')).toHaveValue('#BE123C');
  await expect(field(page, 'End color')).toHaveValue('#0F766E');
  await expect(primary).toHaveCSS('animation-duration', '6s');
  await speed.getByRole('button', { name: 'Fast' }).click();
  await expect(primary).toHaveCSS('animation-duration', '2.5s');
  await expect(preview(page, 'dark').locator('.flint-button')).toHaveCSS('animation-duration', '2.5s');
  await expect(secondary).toHaveCSS('animation-name', 'none');
  expect((await saveProject(page)).status()).toBe(200);
  try {
    await page.reload();
    await expect(animation).toBeChecked();
    await expect(speed.getByRole('button', { name: 'Fast' })).toHaveAttribute('aria-pressed', 'true');
    await expect(primary).toHaveCSS('animation-duration', '2.5s');
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await expect(primary).toHaveCSS('animation-name', 'none');
    await page.emulateMedia({ reducedMotion: 'no-preference' });
    await animation.click();
    await expect(primary).toHaveCSS('animation-name', 'none');
    await expect(primary).toHaveCSS('background-image', /linear-gradient/);
    const apply = page.getByRole('button', { name: 'Apply', exact: true });
    await expect(apply).toBeEnabled();
    await expect(apply).toHaveCSS('animation-duration', '2.5s');
    expect((await saveProject(page)).status()).toBe(200);
    await page.reload();
    await expect(animation).not.toBeChecked();
  } finally {
    await page.getByRole('button', { name: 'Reset appearance', exact: true }).click();
    expect((await saveProject(page)).status()).toBe(200);
  }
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
  await expect(page.getByRole('heading', { name: 'Project appearance', exact: true })).toBeVisible();
  await expect(html(page)).toHaveAttribute('data-theme-mode', 'dark');
  await setHeaderMode(page, 'system');
  await expect(page.getByRole('button', { name: /Switch to .* mode/ })).toBeEnabled();
});

test('reconciles a color mode already saved in another tab without a success notification', async ({ page, context }) => {
  await signIn(page);
  await page.goto(dashboardURL);
  const other = await context.newPage();
  try {
    await other.goto(dashboardURL);
    const switchToLight = candidate => candidate.getByRole('button', { name: 'System. Switch to Light mode' });
    const saved = modeResponse(other);
    await switchToLight(other).click();
    const changed = await expectSavedMode(other, await saved, 'light');

    const repeated = modeResponse(page);
    await switchToLight(page).click();
    const result = await repeated;
    expect(result.ok()).toBeTruthy();
    const unchanged = await result.json();
    expect(unchanged).toEqual({ mode: 'light', modeRevision: changed.modeRevision });
    await expect(html(page)).toHaveAttribute('data-theme-mode', 'light');
    await expect(page.getByRole('button', { name: /Switch to Dark mode/ })).toBeEnabled();
    await expect(page.locator('.flint-notification[data-type="success"]')).toHaveCount(0);
  } finally {
    await other.close();
    await setHeaderMode(page, 'system');
  }
});

test('keeps the project draft through a revision conflict and applies the shared gradient', async ({ page, context }) => {
  await signIn(page);
  await page.goto(appearanceURL);
  await palette(page, 'Violet').check();
  await buttonFill(page, 'Gradient').check();
  await field(page, 'Start color').fill('#183560');
  await field(page, 'End color').fill('#682248');
  await expect(html(page)).toHaveAttribute('data-palette', 'flint');
  await expect(preview(page, 'light')).toHaveAttribute('data-palette', 'violet');
  await expect(preview(page, 'dark')).toHaveAttribute('data-palette', 'violet');

  const second = await context.newPage();
  try {
    await second.goto(appearanceURL);
    await palette(second, 'Emerald').check();
    expect((await saveProject(second)).status()).toBe(200);
    await expect(html(second)).toHaveAttribute('data-palette', 'emerald');
  } finally {
    await second.close();
  }

  expect((await saveProject(page)).status()).toBe(409);
  await expect(palette(page, 'Violet')).toBeChecked();
  await expect(field(page, 'Start color')).toHaveValue('#183560');
  await expect(field(page, 'End color')).toHaveValue('#682248');
  const retried = page.waitForResponse(response => response.request().method() === 'PATCH' && new URL(response.url()).pathname === appearanceURL);
  await page.getByRole('button', { name: 'Apply draft to current revision' }).click();
  expect((await retried).status()).toBe(200);
  await expect(html(page)).toHaveAttribute('data-palette', 'violet');

  await page.goto('/admin/categories');
  await expect(html(page)).toHaveAttribute('data-palette', 'violet');
  await expect(page.getByRole('link', { name: 'New record' })).
    toHaveCSS('background-image', /linear-gradient.*(?:rgb\(24, 53, 96\)|#183560)/);

  await openAppearance(page);
  await palette(page, 'Flint').check();
  await buttonFill(page, 'Theme accent').check();
  expect((await saveProject(page)).status()).toBe(200);
  await page.reload();
  await expect(buttonFill(page, 'Theme accent')).toBeChecked();
  await expect(html(page)).toHaveAttribute('data-palette', 'flint');
});

test('accepting the current project clears a conflicting draft and its exit warning', async ({ page, context }) => {
  await signIn(page);
  await page.goto(appearanceURL);
  await palette(page, 'Violet').check();
  const other = await context.newPage();
  try {
    await other.goto(appearanceURL);
    await palette(other, 'Graphite').check();
    expect((await saveProject(other)).status()).toBe(200);
  } finally {
    await other.close();
  }

  expect((await saveProject(page)).status()).toBe(409);
  await page.getByRole('button', { name: 'Use current settings' }).click();
  await page.getByRole('dialog', { name: 'Discard unsaved changes?' })
    .getByRole('button', { name: 'Discard changes' }).click();
  await expect(palette(page, 'Graphite')).toBeChecked();
  await expect(page.getByRole('button', { name: 'Apply', exact: true })).toBeDisabled();
  const dialogs = [];
  page.on('dialog', dialog => {
    dialogs.push(dialog.type());
    return dialog.dismiss();
  });
  await page.getByRole('link', { name: 'Categories', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/categories$/);
  expect(dialogs).toEqual([]);
  await openAppearance(page);
  await palette(page, 'Flint').check();
  expect((await saveProject(page)).status()).toBe(200);
});

test('applying a draft already saved by another tab clears it without success feedback', async ({ page, context }) => {
  await signIn(page);
  await page.goto(appearanceURL);
  await palette(page, 'Violet').check();
  const other = await context.newPage();
  try {
    await other.goto(appearanceURL);
    await palette(other, 'Violet').check();
    const response = await saveProject(other);
    expect(response.ok()).toBeTruthy();
    const saved = await response.json();
    expect(saved.notification).toMatchObject({ type: 'success' });
    expect((await saveProject(page)).status()).toBe(409);

    const retried = page.waitForResponse(response =>
      response.request().method() === 'PATCH' && new URL(response.url()).pathname === appearanceURL
    );
    await page.getByRole('button', { name: 'Apply draft to current revision' }).click();
    const result = await retried;
    expect(result.ok()).toBeTruthy();
    expect(await result.json()).toEqual({ project: saved.project });
    await expect(page.getByRole('button', { name: 'Apply', exact: true })).toBeDisabled();
    await expect(page.getByRole('button', { name: 'Apply draft to current revision' })).toHaveCount(0);
    await expect(page.getByText('Project appearance saved.', { exact: true })).toHaveCount(0);
  } finally {
    await other.close();
  }

  await palette(page, 'Flint').check();
  expect((await saveProject(page)).ok()).toBeTruthy();
});

test('mobile navigation supports keyboard open, escape and follow', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signIn(page);
  await page.goto(dashboardURL);
  const toggle = page.getByRole('button', { name: 'Open navigation' });
  await toggle.focus();
  await page.keyboard.press('Enter');
  await expect(settingsNav(page)).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(settingsNav(page)).toBeHidden();
  await expect(toggle).toBeFocused();

  await page.keyboard.press('Enter');
  const menu = page.getByRole('dialog', { name: 'Navigation' });
  await expect(menu.getByRole('button', { name: 'Close navigation' })).toBeFocused();
  for (const name of ['Home', 'Categories', 'Demo products', 'Demo sellers', 'Demo stores', 'Demo orders', 'Component gallery', 'Settings']) {
    await page.keyboard.press('Tab');
    await expect(menu.getByRole('link', { name, exact: true })).toBeFocused();
    if (name !== 'Settings') {
      await page.keyboard.press('Tab');
      await expect(menu.getByRole('button', { name: 'Pin ' + name, exact: true })).toBeFocused();
    }
  }
  await page.keyboard.press('Enter');
  await expect(page.getByRole('heading', { name: 'Interface', exact: true })).toBeVisible();
});

test('project appearance is independent across starter hosts', async ({ page, browser }, info) => {
  test.skip(info.project.name !== 'react', 'requires the React and Vue hosts');
  const otherBaseURL = `http://127.0.0.1:${process.env.FLINT_VUE_PORT ?? 17702}`;
  await signIn(page);
  await page.goto(appearanceURL);
  await palette(page, 'Graphite').check();
  expect((await saveProject(page)).status()).toBe(200);

  const otherContext = await browser.newContext({ baseURL: otherBaseURL });
  try {
    const other = await otherContext.newPage();
    await signIn(other);
    await other.goto(dashboardURL);
    await expect(html(other)).toHaveAttribute('data-palette', 'flint');
  } finally {
    await otherContext.close();
  }

  await palette(page, 'Flint').check();
  expect((await saveProject(page)).status()).toBe(200);
});

test('opens settings from the profile and applies a localized palette draft', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 1000 });
  await signIn(page);
  await page.goto(dashboardURL);
  await page.locator('summary[aria-label^="Profile "]').click();
  await page.locator('.flint-account').getByRole('link', { name: 'Settings', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(interfaceURL + '$'));
  const settings = page.getByRole('navigation', { name: 'Settings' });
  await settings.getByRole('link', { name: 'Project appearance' }).click();
  await expect(page).toHaveURL(new RegExp(appearanceURL + '$'));
  for (const name of ['Flint', 'Ocean', 'Graphite', 'Emerald', 'Violet', 'Mono']) {
    await expect(palette(page, name)).toHaveCount(1);
  }
  await palette(page, 'Ocean').focus();
  await page.keyboard.press('ArrowRight');
  await expect(palette(page, 'Graphite')).toBeChecked();
  await buttonFill(page, 'Custom color').check();
  await field(page, 'Start color').fill('#FDE047');
  await expect(preview(page, 'light').locator('.flint-button')).toHaveCSS('color', 'rgb(0, 0, 0)');
  await buttonFill(page, 'Gradient').check();
  await field(page, 'Start color').fill('#0af');
  await expect(page.getByRole('button', { name: 'Apply', exact: true })).toBeDisabled();
  await expect(field(page, 'Start color')).toHaveAttribute('aria-invalid', 'true');
  await field(page, 'Start color').fill('#FDE047');
  await field(page, 'End color').fill('#FFFFFF');
  for (const mode of ['light', 'dark']) {
    await expect(preview(page, mode)).toBeVisible();
    await expect(preview(page, mode)).toHaveAttribute('data-palette', 'graphite');
    await expect(preview(page, mode).locator('.flint-button')).toHaveCSS('color', 'rgb(255, 255, 255)');
  }
  await expect(preview(page, 'dark')).not.toHaveCSS('background-color',
    await preview(page, 'light').evaluate(element => getComputedStyle(element).backgroundColor));
  await expect(html(page)).toHaveAttribute('data-palette', 'flint');

  await page.locator('summary[aria-label^="Profile "]').click();
  await page.locator('.flint-account').getByRole('link', { name: 'Settings', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(interfaceURL + '$'));
  await field(page, 'Interface language').selectOption('ru');
  await expect(html(page)).toHaveAttribute('lang', 'ru');
  await page.getByRole('link', { name: 'Оформление проекта', exact: true }).click();
  await expect(palette(page, 'Graphite')).toBeChecked();
  await expect(field(page, 'Начальный цвет')).toHaveValue('#FDE047');
  const saved = page.waitForResponse(response => response.request().method() === 'PATCH' && new URL(response.url()).pathname === appearanceURL);
  await page.getByRole('button', { name: 'Применить', exact: true }).click();
  expect((await saved).status()).toBe(200);
  await expect(html(page)).toHaveAttribute('data-palette', 'graphite');
  await page.getByRole('link', { name: 'Интерфейс', exact: true }).click();
  await field(page, 'Язык интерфейса').selectOption('en');
  await expect(html(page)).toHaveAttribute('lang', 'en');
  await page.getByRole('link', { name: 'Categories', exact: true }).click();
  await expect(html(page)).toHaveAttribute('data-palette', 'graphite');
  await expect(page.getByRole('link', { name: 'New record' })).toHaveCSS('background-image', /linear-gradient.*rgb\(253, 224, 71\)/);

  await openAppearance(page);
  await palette(page, 'Flint').check();
  await buttonFill(page, 'Theme accent').check();
  expect((await saveProject(page)).status()).toBe(200);
});

test('isolates the mobile preview and clears an abandoned draft after browser Back', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signIn(page);
  await page.goto(dashboardURL);
  await page.goto(appearanceURL);
  const initialMode = await html(page).getAttribute('data-theme-mode');
  await palette(page, 'Emerald').check();
  const previewModes = page.getByRole('group', { name: 'Preview color mode' });
  const devices = page.getByRole('group', { name: 'Preview device' });
  await devices.getByRole('button', { name: 'Phone' }).click();
  await expect(preview(page, 'light').locator('.flint-preview-nav')).toBeHidden();
  await devices.getByRole('button', { name: 'Desktop' }).click();
  await expect(preview(page, 'light').locator('.flint-preview-nav')).toBeVisible();
  await expect(preview(page, 'light')).toBeVisible();
  await expect(preview(page, 'dark')).toBeHidden();
  await previewModes.getByRole('button', { name: 'Dark', exact: true }).click();
  const colorModes = page.getByRole('group', { name: 'Colors for mode' });
  await expect(colorModes.getByRole('button', { name: 'Dark', exact: true })).toHaveAttribute('aria-pressed', 'true');
  await expect(preview(page, 'dark')).toBeVisible();
  await expect(preview(page, 'light')).toBeHidden();
  await expect(html(page)).toHaveAttribute('data-theme-mode', initialMode);
  await expect(html(page)).toHaveAttribute('data-palette', 'flint');
  await page.getByRole('button', { name: 'Cancel', exact: true }).click();
  await page.getByRole('dialog', { name: 'Discard unsaved changes?' })
    .getByRole('button', { name: 'Discard changes' }).click();
  await expect(palette(page, 'Flint')).toBeChecked();
  await expect(page.getByRole('button', { name: 'Apply', exact: true })).toBeDisabled();

  await palette(page, 'Emerald').check();
  await openInterface(page);
  await page.goBack();
  await expect(palette(page, 'Emerald')).toBeChecked();
  const kept = page.waitForEvent('dialog').then(async dialog => {
    expect(dialog.type()).toBe('beforeunload');
    await dialog.dismiss();
  });
  await page.evaluate(() => window.history.back());
  await kept;
  await expect(page).toHaveURL(new RegExp(appearanceURL + '$'));
  await expect(palette(page, 'Emerald')).toBeChecked();

  const abandoned = page.waitForEvent('dialog').then(dialog => dialog.accept());
  await page.evaluate(() => window.history.back());
  await abandoned;
  await expect(page).toHaveURL(new RegExp(dashboardURL + '$'));
  await page.getByRole('button', { name: 'Open navigation' }).click();
  await openAppearance(page);
  await expect(palette(page, 'Flint')).toBeChecked();
});

test('uses the themed confirmation when leaving changed settings from navigation', async ({ page }) => {
  await signIn(page);
  await page.goto(appearanceURL);
  await palette(page, 'Emerald').check();
  const categories = page.getByRole('link', { name: 'Categories', exact: true });
  const confirm = page.getByRole('dialog', { name: 'Leave without applying appearance changes?' });
  await categories.click();
  await expect(confirm.getByRole('button', { name: 'Cancel' })).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(confirm).not.toBeVisible();
  await expect(categories).toBeFocused();
  await expect(palette(page, 'Emerald')).toBeChecked();
  // A host can cancel the resumed Inertia visit. No page has changed yet.
  await page.evaluate(() => {
    document.addEventListener('inertia:before', function cancelOnce(event) {
      if (event.defaultPrevented) return;
      event.preventDefault();
      document.removeEventListener('inertia:before', cancelOnce);
    });
  });
  await categories.click();
  await confirm.getByRole('button', { name: 'Leave page' }).click();
  await expect(confirm).toBeHidden();
  await expect(palette(page, 'Emerald')).toBeChecked();
  await palette(page, 'Violet').check();
  await categories.click();
  await confirm.getByRole('button', { name: 'Leave page' }).click();
  await expect(page).toHaveURL(/\/admin\/categories$/);
  await openAppearance(page);
  await expect(palette(page, 'Flint')).toBeChecked();
});

test('preserves both gradient layers and readable settings after changing palette', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.emulateMedia({ colorScheme: 'light' });
  await signIn(page);
  await page.goto(appearanceURL);
  await setHeaderMode(page, 'system');
  await expect(palette(page, 'Flint')).toBeChecked();
  const modes = page.getByRole('group', { name: 'Colors for mode' });
  const samples = [
    { mode: 'light', label: 'Light', accent: '#FFFF00', start: '#E4E4E4', end: '#E5E5E5' },
    { mode: 'dark', label: 'Dark', accent: '#0000FF', start: '#4C4C4C', end: '#424242' },
  ];
  for (const sample of samples) {
    await modes.getByRole('button', { name: sample.label, exact: true }).click();
    await field(page, 'Accent color').fill(sample.accent);
    await field(page, 'Page background').selectOption('gradient');
    await field(page, 'Background start color').fill(sample.start);
    await field(page, 'Background end color').fill(sample.end);
    // Even these quiet grays need a slight tint for yellow links and blue captions.
    const canvas = preview(page, sample.mode);
    await expect(canvas).toHaveCSS('background-image', /linear-gradient.*linear-gradient/);
    sample.image = await canvas.evaluate(el => getComputedStyle(el).backgroundImage);
  }
  expect(samples[0].image).not.toBe(samples[1].image);
  expect((await saveProject(page)).status()).toBe(200);
  try {
    await page.reload();
    await palette(page, 'Ocean').check();
    for (const { mode, image } of samples) {
      await expect(preview(page, mode)).toHaveCSS('background-image', image);
    }
    expect((await saveProject(page)).status()).toBe(200);
    await expect(html(page)).toHaveAttribute('data-palette', 'ocean');
    await expect(html(page)).toHaveCSS('background-image', samples[0].image);
    await openInterface(page);
    for (const { mode, image } of samples) {
      await page.emulateMedia({ colorScheme: mode });
      await page.reload();
      await expect(html(page)).toHaveAttribute('data-palette', 'ocean');
      await expect(html(page)).toHaveCSS('background-image', image);
      const nav = page.getByRole('navigation', { name: 'Settings', exact: true });
      const bound = mode === 'light' ? 'rgb(231, 231, 231)' : 'rgb(68, 68, 68)';
      for (const text of [
        page.getByRole('heading', { name: 'Settings', exact: true }),
        page.getByRole('heading', { name: 'Interface', exact: true }),
        page.getByRole('navigation', { name: 'Breadcrumbs' }).getByRole('link', { name: 'Home' }),
        nav.locator('.flint-settings-group > p').first(),
        nav.getByRole('link', { name: 'Project appearance' }),
      ]) {
        const ink = await text.evaluate(el => getComputedStyle(el).color);
        expect(contrastRatio(ink, bound), mode + ' settings contrast').toBeGreaterThanOrEqual(4.5);
      }
    }
  } finally {
    await page.goto(appearanceURL);
    await page.getByRole('button', { name: 'Reset appearance', exact: true }).click();
    expect((await saveProject(page)).status()).toBe(200);
    await expect(html(page)).toHaveAttribute('data-palette', 'flint');
    await expect(html(page)).toHaveCSS('background-image', 'none');
  }
});

test('previews and persists independent backgrounds, links and accents for both modes', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.emulateMedia({ colorScheme: 'light' });
  await signIn(page);
  await page.goto(appearanceURL);
  await setHeaderMode(page, 'system');
  const canvas = await html(page).evaluate(element => getComputedStyle(element).backgroundColor);
  const modes = page.getByRole('group', { name: 'Colors for mode' });

  await field(page, 'Accent color').fill('#FFFFFF');
  await field(page, 'Link color').fill('#123456');
  await field(page, 'Page background').selectOption('solid');
  await field(page, 'Background color').fill('#DCEEFF');
  const intensity = page.getByRole('slider', { name: 'Background intensity' });
  await expect(intensity).toHaveValue('12');
  await intensity.press('Home');
  await expect(intensity).toHaveAttribute('aria-valuetext', '0%');
  await expect(preview(page, 'light')).toHaveCSS('background-color', 'rgb(255, 255, 255)');
  await intensity.press('End');
  await expect(preview(page, 'light')).toHaveCSS('background-color', 'rgb(220, 238, 255)');
  await expect(preview(page, 'light').locator('.flint-preview-link').first()).toHaveCSS('color', 'rgb(18, 52, 86)');

  await modes.getByRole('button', { name: 'Dark', exact: true }).click();
  await expect(field(page, 'Link color')).toHaveValue('');
  await field(page, 'Link color').fill('#8DECF3');
  await field(page, 'Page background').selectOption('gradient');
  await field(page, 'Background start color').fill('#123');
  await expect(field(page, 'Background start color')).toHaveAttribute('aria-invalid', 'true');
  await expect(page.getByRole('button', { name: 'Apply', exact: true })).toBeDisabled();
  await field(page, 'Background start color').fill('#162A43');
  await field(page, 'Background end color').fill('#233752');
  await expect(intensity).toHaveValue('12');
  await intensity.press('ArrowRight');
  await expect(intensity).toHaveAttribute('aria-valuetext', '13%');
  await page.getByRole('button', { name: 'Reset background', exact: true }).click();
  const confirmReset = page.getByRole('dialog', { name: 'Reset the background for this mode?' });
  await expect(confirmReset).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(confirmReset).toBeHidden();
  await expect(intensity).toHaveValue('13');
  await expect(field(page, 'Background start color')).toHaveValue('#162A43');
  await expect(field(page, 'Background end color')).toHaveValue('#233752');
  await expect(preview(page, 'dark').locator('.flint-preview-link').first()).toHaveCSS('color', 'rgb(141, 236, 243)');
  await expect(html(page)).toHaveCSS('background-color', canvas);
  await expect(html(page)).toHaveCSS('background-image', 'none');

  const response = await saveProject(page);
  expect(response.status()).toBe(200);
  const { project } = await response.json();
  expect(project.light).toMatchObject({ accent: '#FFFFFF', link: '#123456', background: { fill: 'solid', start: '#DCEEFF', intensity: 100 } });
  expect(project.dark).toMatchObject({ link: '#8DECF3', background: { fill: 'gradient', start: '#162A43', end: '#233752', intensity: 13 } });
  await page.goto('/admin/categories');
  await expect(html(page)).toHaveCSS('background-color', 'rgb(220, 238, 255)');
  const breadcrumbs = page.getByRole('navigation', { name: 'Breadcrumbs' });
  await expect(breadcrumbs.getByRole('link', { name: 'Home' })).toHaveCSS('color', 'rgb(18, 52, 86)');
  await page.emulateMedia({ colorScheme: 'dark' });
  await expect(html(page)).toHaveCSS('background-image', /linear-gradient.*rgb\(22, 42, 67\)/);
  await expect(breadcrumbs.getByRole('link', { name: 'Home' })).toHaveCSS('color', 'rgb(141, 236, 243)');
  await page.reload();
  await expect(html(page)).toHaveCSS('background-image', /linear-gradient.*rgb\(22, 42, 67\)/);

  await openAppearance(page);
  await page.emulateMedia({ colorScheme: 'light' });
  const active = page.getByRole('navigation', { name: 'Settings' }).getByRole('link', { name: 'Project appearance' });
  await expect(active).not.toHaveCSS('color', 'rgb(255, 255, 255)');
  await expect(modes.getByRole('button', { name: 'Light', exact: true })).not.toHaveCSS('color', 'rgb(255, 255, 255)');
  await modes.getByRole('button', { name: 'Light', exact: true }).click();
  await expect(intensity).toHaveValue('100');
  await page.getByRole('button', { name: 'Reset background', exact: true }).click();
  await expect(field(page, 'Page background')).toHaveValue('palette');
  await expect(field(page, 'Accent color')).toHaveValue('#FFFFFF');
  await expect(field(page, 'Link color')).toHaveValue('#123456');
  await modes.getByRole('button', { name: 'Dark', exact: true }).click();
  await expect(intensity).toHaveValue('13');
  await expect(field(page, 'Background start color')).toHaveValue('#162A43');
  expect((await saveProject(page)).status()).toBe(200);
  await page.getByRole('button', { name: 'Reset accent and link', exact: true }).click();
  await expect(field(page, 'Link color')).toHaveValue('');
  await expect(intensity).toHaveValue('13');
  await expect(field(page, 'Background end color')).toHaveValue('#233752');
  expect((await saveProject(page)).status()).toBe(200);
  await page.getByRole('button', { name: 'Reset appearance', exact: true }).click();
  expect((await saveProject(page)).status()).toBe(200);
  await expect(html(page)).toHaveCSS('background-image', 'none');
});

test('keeps the orange primary gradient and makes a dark blue link readable on mobile', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ colorScheme: 'dark', reducedMotion: 'reduce' });
  await signIn(page);
  await page.goto(appearanceURL);
  await setHeaderMode(page, 'system');
  await page.getByRole('group', { name: 'Colors for mode' }).getByRole('button', { name: 'Dark', exact: true }).click();
  await field(page, 'Accent color').fill('#FF7A05');
  await expect(preview(page, 'light')).toBeHidden();
  await expect(preview(page, 'dark')).toBeVisible();
  await expect(preview(page, 'dark').locator('.flint-button')).toHaveCSS('background-image', /rgb\(255, 122, 5\)/);
  await field(page, 'Link color').fill('#0B00BC');
  const response = await saveProject(page);
  expect((await response.json()).project.dark).toMatchObject({ accent: '#FF7A05', link: '#0B00BC' });

  await page.goto('/admin/categories');
  const primary = page.getByRole('link', { name: 'New record' });
  await expect(primary).toHaveCSS('background-image', /linear-gradient\(135deg in srgb, rgb\(255, 122, 5\), color\(srgb/);
  await expect(primary).toHaveCSS('color', 'rgb(0, 0, 0)');
  const refresh = page.getByRole('button', { name: 'Refresh', exact: true });
  await expect(refresh).toHaveCSS('background-image', 'none');
  const link = page.getByRole('navigation', { name: 'Breadcrumbs' }).getByRole('link', { name: 'Home' });
  const { front, background } = await link.evaluate(element => ({
    front: getComputedStyle(element).color,
    background: getComputedStyle(document.documentElement).backgroundColor,
  }));
  expect(front).not.toBe('rgb(11, 0, 188)');
  expect(contrastRatio(front, background)).toBeGreaterThanOrEqual(4.5);
});
