import { expect, test } from '@playwright/test';
import { signInDirectory } from './support.js';

const list = '/panel/posts';
const link = (scope, name) => scope.getByRole('link', { name, exact: true });
const button = (scope, name) => scope.getByRole('button', { name, exact: true });

async function expectIcon(control, name) {
  await expect(control).toHaveAttribute('title', name);
  await expect(control).toHaveAccessibleName(name);
  await expect(control).toHaveText('');
  await expect(control.locator('svg[aria-hidden="true"]')).toBeVisible();
}

async function capture(page, info, name) {
  const dir = process.env.FLINT_TEST_POST_SCREENSHOTS;
  if (dir) {
    const close = button(page, 'Close notification');
    if (await close.first().isVisible()) await close.first().click();
    await page.mouse.move(0, 0);
    await page.evaluate(() => document.fonts.ready);
    await page.screenshot({ path: `${dir}/${info.project.name}-${name}.png`, animations: 'disabled', caret: 'hide' });
  }
}

test('personal posts use native Laravel requests and the shared shell without resource forms', async ({ page }, info) => {
  await page.setViewportSize({ width: 1366, height: 900 });
  await signInDirectory(page);
  const documents = [];
  const writes = [];
  page.on('request', req => {
    const path = new URL(req.url()).pathname;
    if (req.isNavigationRequest() && req.frame() === page.mainFrame()) documents.push(path);
    if (path.startsWith(list) && req.method() !== 'GET') writes.push([req.method(), path, req.postDataJSON()]);
  });
  const nav = page.getByRole('navigation', { name: 'Administration' });
  await expect(link(nav, 'My posts').locator('svg path').first()).toHaveAttribute('d', /^M5 2h9l5 5/);
  await link(nav, 'My posts').click();
  await expect(page).toHaveURL(/\/panel\/posts$/);
  await expect(link(nav, 'New post')).toHaveCount(0);
  await link(page, 'New post').click();
  await expect(link(page.getByRole('main'), 'My posts')).toHaveCount(1);
  const title = page.getByRole('textbox', { name: 'Title', exact: true });
  const body = page.getByRole('textbox', { name: 'Body', exact: true });
  const create = button(page, 'Create post');
  const headline = 'A weekend by the coast';
  const text = 'The first boats return at sunrise. By noon, the harbour is full of people.';
  await title.fill(headline);
  await create.click();
  await expect(body).toHaveAttribute('aria-invalid', 'true');
  await expect(body).toHaveAccessibleDescription(/required/i);
  await expect(page.getByRole('main').getByText('The body field is required.', { exact: true })).toHaveCount(1);
  await expect(body).toBeFocused();
  await expect(title).toHaveValue(headline);
  await capture(page, info, 'validation');
  await link(nav, 'My posts').click();
  await expect(button(page, 'Discard changes')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(title).toHaveValue(headline);
  await body.fill(text);
  await create.click();
  const row = page.getByRole('row').filter({ hasText: headline });
  await expect(row).toBeVisible();
  const edit = link(row, 'Edit');
  await expectIcon(edit, 'Edit');
  await expectIcon(button(row, 'Move to trash'), 'Move to trash');
  const target = (await edit.getAttribute('href')).replace(/\/edit$/, '');
  expect(target).toMatch(/^\/panel\/posts\/\d+$/);
  await edit.click();
  await expect(body).toHaveValue(text);
  await capture(page, info, 'edit');
  await page.setViewportSize({ width: 320, height: 780 });
  await capture(page, info, 'edit-mobile');
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);
  await body.fill('Revised text');
  await button(page, 'Save changes').click();
  const item = page.getByRole('listitem').filter({ hasText: headline });
  await expect(button(item, 'Move to trash')).toBeInViewport({ ratio: 1 });
  await expectIcon(link(item, 'Edit'), 'Edit');
  await expectIcon(button(item, 'Move to trash'), 'Move to trash');
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);
  await capture(page, info, 'list-mobile');
  await button(page, 'Table').click();
  await expect(row).toBeVisible();
  await button(page, 'Summary').click();
  await expect(item).toBeVisible();
  await page.setViewportSize({ width: 1366, height: 900 });
  await expect(row).toBeVisible();
  await capture(page, info, 'list');
  const remove = button(row, 'Move to trash');
  await remove.click();
  const dialog = page.getByRole('dialog', { name: 'Move this post to trash?' });
  await button(dialog, 'Cancel').click();
  await remove.click();
  await button(dialog, 'Move to trash').click();
  await expect(row).toHaveCount(0);
  await link(page, 'Trash').click();
  await expectIcon(button(row, 'Restore'), 'Restore');
  await capture(page, info, 'trash');
  await button(row, 'Restore').click();
  await expect(row).toHaveCount(0);
  await link(page.getByRole('main'), 'My posts').last().click();
  await edit.click();
  await expect(body).toHaveValue('Revised text');
  expect(writes).toEqual([
    ['POST', list, { title: headline, body: '' }],
    ['POST', list, { title: headline, body: text }],
    ['PATCH', target, { title: headline, body: 'Revised text', revision: '1' }],
    ['DELETE', target, { revision: '2' }],
    ['POST', target + '/restore', { revision: '3' }],
  ]);
  expect(documents).toEqual([]);
  await page.reload();
  await expect(body).toHaveValue('Revised text');

  // A second tab saves first. The stale submission must preserve both drafts.
  const second = await page.context().newPage();
  await second.goto(page.url());
  await second.getByRole('textbox', { name: 'Body', exact: true }).fill('Newer version');
  await button(second, 'Save changes').click();
  await expect(second).toHaveURL(/\/panel\/posts$/);
  await body.fill('Unsaved draft');
  const conflict = page.waitForResponse(res => res.request().method() === 'PATCH' && res.status() === 409);
  await button(page, 'Save changes').click();
  await conflict;
  await expect(page.getByRole('main').getByRole('alert')).toBeVisible();
  await expect(body).toHaveValue('Unsaved draft');
  await expect(button(page, 'Save changes')).toBeDisabled();
  await second.goto(page.url());
  await expect(second.getByRole('textbox', { name: 'Body', exact: true })).toHaveValue('Newer version');
});
