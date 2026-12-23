import { readFileSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { fulfillModified, signInDirectory } from './support.js';

const list = '/panel/posts';
const drafts = JSON.parse(readFileSync(new URL('../../posts/testdata/drafts.json', import.meta.url), 'utf8'));
const link = (scope, name) => scope.getByRole('link', { name, exact: true });
const button = (scope, name) => scope.getByRole('button', { name, exact: true });

// These cases exercise posts, not sign-in. Reuse the real owner's cookies
// within one Playwright worker, keeping a separate page and context per case.
let ownerCookies;
test.beforeEach(async ({ page }) => {
  if (!ownerCookies) {
    await signInDirectory(page);
    ownerCookies = await page.context().cookies();
    return;
  }
  await page.context().addCookies(ownerCookies);
  await page.goto('/panel');
  await expect(page).toHaveURL(/\/panel$/);
});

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
    for (const dismiss of (await close.all()).reverse()) {
      if (await dismiss.isVisible()) await dismiss.click();
    }
    await expect(close).toHaveCount(0);
    await page.mouse.move(0, 0);
    await page.evaluate(() => document.fonts.ready);
    const snapshot = suffix => page.screenshot({
      path: `${dir}/${info.project.name}-${name}${suffix}.png`, animations: 'disabled', caret: 'hide',
    });
    await snapshot('');
    if (name === 'validation' || name === 'list') {
      const root = page.locator('html');
      const light = await root.evaluate(el => getComputedStyle(el).backgroundColor);
      await page.emulateMedia({ colorScheme: 'dark', reducedMotion: 'reduce' });
      await expect(root).not.toHaveCSS('background-color', light);
      await snapshot('-dark');
      await page.emulateMedia({ colorScheme: null, reducedMotion: null });
      await expect(root).toHaveCSS('background-color', light);
    }
  }
}

test('personal posts use native Laravel requests and the shared shell without resource forms', async ({ page }, info) => {
  await page.setViewportSize({ width: 1366, height: 900 });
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
  const headline = drafts.invalid.title;
  const text = 'The first boats return at sunrise. By noon, the harbour is full of people.';
  await title.fill(headline);
  const invalid = page.waitForResponse(res => res.request().method() === 'POST' && new URL(res.url()).pathname === list);
  await create.click();
  const validation = await invalid;
  expect(validation.status()).toBe(422);
  expect(validation.request().postDataJSON()).toEqual(drafts.invalid);
  expect((await validation.json()).errors.body).toContain(drafts.error);
  await expect(body).toHaveAttribute('aria-invalid', 'true');
  await expect(body).toHaveAccessibleDescription(/required/i);
  await expect(page.getByRole('main').getByText(drafts.error, { exact: true })).toHaveCount(1);
  await expect(body).toBeFocused();
  await expect(title).toHaveValue(headline);
  await capture(page, info, 'validation');
  await link(nav, 'My posts').click();
  await expect(button(page, 'Discard changes')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(title).toHaveValue(headline);
  await body.fill(text);
  const summary = page.getByPlaceholder('Write a short introduction');
  await summary.fill('🌊'.repeat(301));
  await expect(summary).toHaveValue('🌊'.repeat(301));
  await expect(page.getByText('Shorten by 1 · Limit 300')).toBeVisible();
  await create.click();
  await expect(summary).toBeEditable();
  expect(writes).toHaveLength(1);
  await summary.fill(drafts.saved.summary);
  await create.click();
  const row = page.getByRole('row').filter({ hasText: headline });
  await expect(row).toBeVisible();
  const search = page.locator('.flint-list-search input[type="search"]');
  const firstCell = await row.locator('td').first().evaluate(cell =>
    cell.getBoundingClientRect().left + parseFloat(getComputedStyle(cell).paddingInlineStart));
  expect(Math.abs((await search.boundingBox()).x - firstCell)).toBeLessThanOrEqual(1);
  const edit = link(row, 'Edit');
  await expectIcon(edit, 'Edit');
  await expectIcon(button(row, 'Move to trash'), 'Move to trash');
  const target = (await edit.getAttribute('href')).replace(/\/edit$/, '');
  expect(target).toMatch(/^\/panel\/posts\/\d+$/);
  await edit.click();
  await expect(body).toHaveValue(text);
  await expect(summary).toHaveValue(drafts.saved.summary);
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
    ['POST', list, drafts.invalid],
    ['POST', list, { title: headline, body: text, summary: drafts.saved.summary }],
    ['PATCH', target, { title: headline, body: 'Revised text', summary: drafts.saved.summary, revision: '1' }],
    ['DELETE', target, { revision: '2' }],
    ['POST', target + '/restore', { revision: '3' }],
  ]);
  expect(documents).toEqual([]);
  await page.reload();
  await expect(body).toHaveValue('Revised text');
  await expect(summary).toHaveValue(drafts.saved.summary);
  await summary.fill('Private draft');
  const assistant = page.getByRole('dialog', { name: 'Assistant' });
  await button(page, 'Assistant').click();
  const tasks = assistant.getByLabel('Task');
  for (const [task, expected] of [['translate', 'Sample (en) Revised text'], ['summarize', 'Revised text'], ['suggest-tags', 'revised, text']]) {
    const option = tasks.locator('option').filter({ hasText: task + ' · my-posts / body' });
    await tasks.selectOption({ label: await option.innerText() });
    await assistant.getByLabel('Record ID').fill(target.split('/').at(-1));
    await button(assistant, 'Generate draft').click();
    await expect(assistant.locator('.flint-ai-preview p')).toHaveText(expected);
    await expect(button(assistant, 'Confirm changes')).toHaveCount(0);
  }
  await page.keyboard.press('Escape');
  await expect(summary).toHaveValue('Private draft');
  await summary.fill(drafts.saved.summary);

  // A second tab saves first. The stale submission must preserve both drafts.
  const second = await page.context().newPage();
  await second.goto(page.url());
  await second.getByRole('textbox', { name: 'Body', exact: true }).fill(drafts.saved.body);
  const saved = second.waitForResponse(res => res.request().method() === 'PATCH');
  await button(second, 'Save changes').click();
  await expect(second).toHaveURL(/\/panel\/posts$/);
  expect((await saved).request().postDataJSON()).toEqual(drafts.saved);
  await body.fill(drafts.stale.body);
  const conflict = page.waitForResponse(res => res.request().method() === 'PATCH' && res.status() === 409);
  await button(page, 'Save changes').click();
  const stale = await conflict;
  expect(new URL(stale.url()).pathname).toBe(target);
  expect(stale.request().postDataJSON()).toEqual(drafts.stale);
  await expect(page.getByRole('main').getByRole('alert')).toBeVisible();
  await expect(body).toHaveValue(drafts.stale.body);
  await expect(button(page, 'Save changes')).toBeDisabled();
  await second.goto(page.url());
  await expect(second.getByRole('textbox', { name: 'Body', exact: true })).toHaveValue(drafts.saved.body);
});

test('personal post tags are created at the selected time, isolated until saved and cleared explicitly', async ({ page }) => {
  const id = Date.now().toString(36);
  const onSave = 'Winter ' + id;
  const immediate = 'Summer ' + id;
  const temporary = 'Autumn ' + id;
  const title = 'Tagged article ' + id;
  const picker = name => page.getByRole('combobox', { name, exact: true });
  const chip = name => button(page, 'Remove ' + name);
  async function tag(field, value) {
    const input = picker(field);
    await input.fill(value);
    await input.press('Enter');
    await expect(chip(value)).toBeVisible();
  }
  async function inCatalog(value) {
    const response = await page.request.get(list + '/tags', { params: { q: value } });
    expect(response.ok()).toBeTruthy();
    return (await response.json()).choices.filter(option => option.label === value).length;
  }
  await link(page, 'My posts').click();
  await link(page, 'New post').click();
  await tag('Tags on save', onSave);
  await tag('Instant tags', immediate);
  await tag('Temporary tags', temporary);
  expect(await inCatalog(onSave)).toBe(0);
  expect(await inCatalog(immediate)).toBe(1);
  expect(await inCatalog(temporary)).toBe(0);
  const discarded = page.waitForResponse(res => res.url().endsWith(list + '/tags') &&
    res.request().method() === 'POST' && res.request().postDataJSON().discard);
  await link(page.getByRole('navigation', { name: 'Administration' }), 'My posts').click();
  await button(page, 'Discard changes').click();
  expect((await discarded).ok()).toBeTruthy();
  expect(await inCatalog(onSave)).toBe(0);
  expect(await inCatalog(immediate)).toBe(1);
  expect(await inCatalog(temporary)).toBe(0);

  await link(page, 'New post').click();
  await page.getByRole('textbox', { name: 'Title', exact: true }).fill(title);
  await tag('Tags on save', onSave);
  await tag('Instant tags', immediate);
  await tag('Temporary tags', temporary);
  await button(page, 'Create post').click();
  await expect(page.getByRole('textbox', { name: 'Body', exact: true })).toHaveAttribute('aria-invalid', 'true');
  await expect(chip(temporary)).toBeVisible();
  await page.getByRole('textbox', { name: 'Body', exact: true }).fill('Visible only to its author');
  await button(page, 'Create post').click();
  const edit = link(page.getByRole('row').filter({ hasText: title }), 'Edit');
  await edit.click();
  for (const label of [onSave, immediate, temporary]) {
    await expect(chip(label)).toBeVisible();
    expect(await inCatalog(label)).toBe(1);
  }
  await page.setViewportSize({ width: 360, height: 780 });
  await chip(temporary).click();
  const all = page.locator('.flint-choice-picker').filter({ has: picker('Tags on save') });
  await button(all, 'Clear all').click();
  await expect(chip(onSave)).toHaveCount(0);
  await expect(chip(immediate)).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
  await page.setViewportSize({ width: 1366, height: 900 });
  await button(page, 'Save changes').click();
  await edit.click();
  await expect(chip(immediate)).toBeVisible();
  await expect(chip(onSave)).toHaveCount(0);
  await expect(chip(temporary)).toHaveCount(0);
  expect(await inCatalog(temporary)).toBe(1);
});

test('suggestions stay editable and only a form save publishes the post summary and tags', async ({ page }) => {
  const title = 'Draft suggestions ' + Date.now();
  const text = 'Fresh winter air';
  const summary = page.getByPlaceholder('Write a short introduction');
  const choice = page.getByRole('combobox', { name: 'Tags on save' });
  const edit = link(page.getByRole('row').filter({ hasText: title }), 'Edit');
  await link(page, 'My posts').click();
  await link(page, 'New post').click();
  await expect(button(page, 'Suggest summary')).toHaveCount(0);
  await page.getByRole('textbox', { name: 'Title', exact: true }).fill(title);
  await page.getByRole('textbox', { name: 'Body', exact: true }).fill(text);
  await button(page, 'Create post').click();
  await edit.click();
  const writes = [];
  page.on('request', req => {
    if (req.method() !== 'GET' && new URL(req.url()).pathname.startsWith(list)) writes.push(req.method());
  });
  await summary.fill('Still editing');
  const preview = page.getByRole('textbox', { name: 'Summary draft' });
  await button(page, 'Suggest summary').click();
  await expect(preview).toHaveValue(text);
  await button(page.locator('.flint-translation').filter({ has: preview }), 'Cancel').click();
  await expect(summary).toHaveValue('Still editing');
  await button(page, 'Suggest summary').click();
  await preview.fill('a'.repeat(301));
  await expect(button(page, 'Use draft')).toBeDisabled();
  await preview.fill('Revised introduction');
  await button(page, 'Use draft').click();
  await expect(summary).toHaveValue('Revised introduction');
  await choice.fill('Previously selected');
  await choice.press('Enter');
  await expect(button(page, 'Remove Previously selected')).toBeVisible();
  await button(page, 'Suggest tags').click();
  const tags = page.getByRole('textbox', { name: 'Suggested tags (comma-separated)' });
  await expect(tags).toHaveValue('fresh, winter, air');
  await tags.fill('Mountain, Mountain, Visiting');
  await button(page, 'Use draft').click();
  await expect(button(page, 'Remove Mountain')).toHaveCount(1);
  expect(writes).toEqual([]);
  await button(page, 'Save changes').click();
  await edit.click();
  await expect(summary).toHaveValue('Revised introduction');
  for (const name of ['Previously selected', 'Mountain', 'Visiting']) {
    await expect(button(page, 'Remove ' + name)).toBeVisible();
  }
  expect(writes).toEqual(['PATCH']);
});

for (const failure of ['veto', 'offline']) {
  test(`retry only the read after a confirmed post or row action (${failure})`, async ({ page }, info) => {
    await link(page, 'My posts').click();
    await link(page, 'New post').click();
    const title = failure === 'veto' ? 'A trail through the dunes' : 'Low tide in the harbour';
    const row = page.getByRole('row').filter({ hasText: title });
    const writes = [];
    page.on('request', request => {
      if (new URL(request.url()).pathname.startsWith(list) && request.method() !== 'GET') writes.push(request.method());
    });
    let offline = false;
    if (failure === 'offline') {
      await page.route(list, route => {
        if (!offline || route.request().method() !== 'GET') return route.continue();
        offline = false;
        return route.abort();
      });
    }
    async function blockNextRead() {
      if (failure === 'veto') {
        await page.evaluate(() => {
          document.addEventListener('inertia:before', event => event.preventDefault(), { once: true });
        });
      } else {
        offline = true;
      }
    }
    await page.getByRole('textbox', { name: 'Title', exact: true }).fill(title);
    await page.getByRole('textbox', { name: 'Body', exact: true }).fill('Out for a walk at sunset.');
    await blockNextRead();
    await button(page, 'Create post').click();
    const main = page.getByRole('main');
    await expect(main.getByRole('status')).toContainText('Changes saved.');
    await expect(button(page, 'Create post')).toHaveCount(0);
    await expect(page.getByRole('textbox', { name: 'Title', exact: true })).toBeDisabled();
    if (failure === 'veto') await capture(page, info, 'saved-form');
    await button(main, 'Continue').click();
    await expect(row).toHaveCount(1);
    const remove = button(row, 'Move to trash');
    await remove.click();
    await blockNextRead();
    await button(page.getByRole('dialog'), 'Move to trash').click();
    await expect(main.getByRole('alert')).toContainText('Saved. Reload the list');
    await expect(main.locator('[aria-busy=true]')).toHaveCount(0);
    await expect(remove).toBeDisabled();
    if (failure === 'veto') await capture(page, info, 'saved-grid');
    await button(main, 'Refresh list').click();
    await expect(row).toHaveCount(0);
    await expect(main.getByRole('alert')).toHaveCount(0);
    expect(writes).toEqual(['POST', 'DELETE']);
  });
}

test('an embedded report keeps three columns on mobile and exposes only the projected details', async ({ page }) => {
  const columns = Array.from({ length: 12 }, (_, i) => i === 0
    ? { key: 'title', label: 'Title', sortable: true }
    : { key: 'column' + i, label: 'Report column ' + i });
  await page.route(url => url.pathname === list, async route => {
    const response = await route.fetch();
    const data = await response.json();
    data.props.grid.columns = columns;
    data.props.grid.summaryFields = ['column3', 'title', 'column11'];
    data.props.grid.rows = [{
      id: 'report',
      values: { ...Object.fromEntries(columns.map((field, i) => [field.key, 'Value ' + i])), internal: 'Private notes' },
      actions: [{ key: 'compose', label: 'New draft', url: list + '/create', icon: 'pencil' }],
    }];
    await fulfillModified(route, response, { json: data });
  });
  await link(page, 'My posts').click();
  const record = page.locator('.datagrid-summary > li');
  for (const width of [320, 390]) {
    await page.setViewportSize({ width, height: 760 });
    await expect(record.locator('dd:visible')).toHaveText(['Value 3', 'Value 0', 'Value 11']);
    const details = record.locator('summary');
    await details.press('Enter');
    await expect(record.locator('dd:visible')).toHaveCount(12);
    await expect(record).not.toContainText('Private notes');
    await expect(link(record, 'New draft')).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
    await details.press('Enter');
    await page.getByRole('combobox', { name: 'Sort records' }).selectOption(width === 320 ? '1' : '0');
    await expect.poll(() => new URL(page.url()).searchParams.get('sort')).toBe(width === 320 ? '-title' : 'title');
  }
  await link(record, 'New draft').press('Enter');
  await expect(page).toHaveURL(/\/panel\/posts\/create$/);
});

test('a custom action uses the shared row menu and returns focus after cancellation', async ({ page }, info) => {
  // Exercise a different host's presentation without adding demo mutations.
  const custom = 'Review the complete editorial history before publication';
  await page.route(list, async route => {
    const response = await route.fetch();
    const data = await response.json();
    data.props.grid.rows = [{
      id: 'sample', values: { title: 'Editorial draft' }, actions: [
        { key: 'compose', label: 'Compose', url: list + '/create', icon: 'pencil' },
        { key: 'history', label: custom, url: list },
        { key: 'delete', label: 'Remove', method: 'DELETE', url: list + '/sample', overflow: true, confirm: 'Remove the draft?' },
      ],
    }];
    await fulfillModified(route, response, { json: data });
  });
  await link(page, 'My posts').click();
  await expectIcon(link(page, 'Compose'), 'Compose');
  for (const width of [1280, 320]) {
    await page.setViewportSize({ width, height: 760 });
    const record = page.getByRole(width === 320 ? 'listitem' : 'row').filter({ hasText: 'Editorial draft' });
    await expect(record).toBeVisible();
    const more = button(record, 'Row actions');
    await more.focus();
    await page.keyboard.press('Enter');
    const menu = page.getByRole('group', { name: 'Row actions' });
    await expect(link(menu, custom)).toBeInViewport({ ratio: 1 });
    await capture(page, info, 'row-menu-' + width);
    const bounds = await link(menu, custom).evaluate(element => [element.scrollWidth, element.clientWidth]);
    expect(bounds[0]).toBeLessThanOrEqual(bounds[1] + 1);
    await button(menu, 'Remove').click();
    await expect(menu).toBeHidden();
    await button(page.getByRole('dialog', { name: 'Remove the draft?' }), 'Cancel').click();
    await expect(more).toBeFocused();
  }
});

test('an independent form preserves host values and presents field and metadata errors once', async ({ page }) => {
  await link(page, 'My posts').click();
  await page.route(list + '/create', async route => {
    const response = await route.fetch();
    const data = await response.json();
    data.props.form = {
      ...data.props.form,
      fields: [
        { key: 'category', kind: 'select', label: 'Category', choices: [{ value: 'local', label: 'Local' }] },
        { key: 'published', kind: 'checkbox', label: 'Published' },
      ],
      values: { category: 'Retired', published: false, revision: '9007199254740993' },
    };
    await fulfillModified(route, response, { json: data });
  });
  const writes = [];
  await page.route(list, async route => {
    if (route.request().method() !== 'POST') return route.continue();
    writes.push(route.request().postDataJSON());
    await route.fulfill({ status: 422, json: {
      message: 'Choose a new category.',
      errors: { category: ['Choose a new category.'], revision: ['Please review the version.'] },
    } });
  });
  await link(page, 'New post').click();
  const category = page.getByRole('combobox', { name: 'Category' });
  await expect(category).toHaveValue('Retired');
  await expect(category.getByRole('option', { name: 'Retired' })).toBeDisabled();
  const published = page.getByRole('checkbox', { name: 'Published' });
  await published.check();
  await button(page, 'Create post').click();
  await expect(category).toBeFocused();
  await expect(category).toHaveAccessibleDescription('Choose a new category.');
  await expect(page.getByRole('main').getByRole('alert')).toHaveText('Please review the version.');
  await expect(published).toBeChecked();
  expect(writes).toEqual([{ category: 'Retired', published: true, revision: '9007199254740993' }]);
  await category.selectOption('local');
  await expect(category).toHaveValue('local');
  await expect(category.getByRole('option', { name: 'Retired' })).toHaveCount(0);
  await expect(category).not.toHaveAttribute('aria-invalid', 'true');
});

test('switching language translates host labels and keeps the validation draft', async ({ page }, info) => {
  const nav = page.getByRole('navigation', { name: 'Administration' });
  await link(nav, 'My posts').click();
  await link(page, 'New post').click();
  const draft = 'Title';
  await page.getByRole('textbox', { name: 'Title', exact: true }).fill(draft);
  await button(page, 'Create post').click();
  await expect(page.getByRole('textbox', { name: 'Body' })).toHaveAttribute('aria-invalid', 'true');
  await page.locator('.flint-locale summary').click();
  await button(page, 'Русский').click();
  const row = page.getByRole('row').filter({ hasText: 'A new draft in Russian' });
  try {
    const title = page.getByRole('textbox', { name: 'Заголовок', exact: true });
    await expect(title).toHaveValue(draft);
    await expect(page.getByRole('heading', { name: 'Новая публикация' })).toBeVisible();
    await expect(link(page.getByRole('navigation', { name: 'Администрирование' }), 'Мои публикации')).toBeVisible();
    const body = page.getByRole('textbox', { name: 'Текст', exact: true });
    await expect(link(page.getByRole('navigation', { name: 'Хлебные крошки' }), 'Мои публикации')).toBeVisible();
    await expect(body).toHaveAccessibleDescription('Введите текст.');
    await capture(page, info, 'validation-ru');
    await title.fill('A new draft in Russian');
    await body.fill('Test content');
    await button(page, 'Создать публикацию').click();
    await expectIcon(link(row, 'Изменить'), 'Изменить');
    await expectIcon(button(row, 'В корзину'), 'В корзину');
    await expect(page.getByRole('columnheader', { name: 'Заголовок' })).toBeVisible();
    await page.keyboard.press('Control+k');
    const search = page.getByRole('dialog');
    await search.getByRole('combobox').fill('публик');
    await expect(search.getByRole('option', { selected: true })).toHaveAttribute('href', list);
  } finally {
    if (await page.getByRole('dialog').isVisible()) await page.keyboard.press('Escape');
    await page.locator('.flint-locale summary').click();
    await button(page, 'English').click();
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    await expect(page.locator('.flint-locale')).toHaveAttribute('aria-busy', 'false');
  }
  await expect(link(nav, 'My posts')).toBeVisible();
  await expectIcon(link(row, 'Edit'), 'Edit');
});

test('a named edit link and its authorized breadcrumb preserve only the list selection', async ({ page }, info) => {
  const headers = {
    Accept: 'application/json',
    'X-CSRF-TOKEN': await page.locator('meta[name="csrf-token"]').getAttribute('content'),
  };
  for (let index = 1; index <= 21; index++) {
    const res = await page.request.post(list, { headers, data: { title: 'Harbour journal ' + index, body: 'Low tide.' } });
    expect(res.status()).toBe(204);
  }
  const selection = '?filter.search=Harbour+journal&page=2';
  await page.goto(list + selection + '&unrelated=omit&back=https://example.test');
  const row = page.getByRole('row').filter({ has: page.getByText('Harbour journal 1', { exact: true }) });
  const edit = link(row, 'Edit');
  await expect(edit).toHaveAttribute('href', /^\/panel\/posts\/\d+\/edit\?filter\.search=Harbour\+journal&page=2$/);
  await expect(link(page, 'New post')).toHaveAttribute('href', list + '/create' + selection);
  await edit.click();
  const back = link(page.getByRole('main'), 'My posts');
  await expect(back).toHaveAttribute('href', list + selection);
  await back.click();
  await expect(page).toHaveURL(list + selection);
  await edit.click();
  await page.getByRole('textbox', { name: 'Body', exact: true }).fill('The tide is coming in.');
  const update = page.waitForRequest(req => req.method() === 'PATCH');
  await button(page, 'Save changes').click();
  expect(new URL((await update).url()).search).toBe('');
  await expect(page).toHaveURL(list + selection);
  await expect(row).toBeVisible();
  await edit.click();
  await expect(page.getByRole('textbox', { name: 'Body', exact: true })).toHaveValue('The tide is coming in.');
  await link(page.getByRole('main'), 'My posts').click();
  const only = page.locator('.datagrid-table tbody tr');
  await expect(only).toHaveCount(1);
  const deletes = [];
  page.on('request', req => { if (req.method() === 'DELETE') deletes.push(req.url()); });
  await button(row, 'Move to trash').click();
  await button(page.getByRole('dialog'), 'Move to trash').click();
  await expect(only).toHaveCount(20);
  expect(deletes).toHaveLength(1);
  const params = () => Object.fromEntries(new URL(page.url()).searchParams);
  expect(params()).toMatchObject({ 'filter.search': 'Harbour journal' });
  expect(params().page ?? '1').toBe('1');
  await expect(page.getByRole('searchbox', { name: 'Search' })).toHaveValue('Harbour journal');

  await button(page.getByRole('columnheader'), 'Title').click();
  await expect(page.getByRole('columnheader')).toHaveCount(2);
  await expect(page.getByRole('columnheader', { name: 'Title' })).toHaveAttribute('aria-sort', 'ascending');
  await expect(only.first()).toContainText('Harbour journal 10');
  await button(page.getByRole('columnheader'), 'Title').click();
  await expect(only.first()).toContainText('Harbour journal 9');
  await page.getByRole('combobox', { name: 'Rows per page' }).selectOption('50');
  await expect(page).toHaveURL(/perPage=50/);
  await button(page, 'Filters').click();
  await page.getByRole('combobox', { name: 'Edited' }).selectOption('true');
  await button(page, 'Apply filters').click();
  await expect(page.getByText('No records match this search and these filters.')).toBeVisible();
  expect(params()).toEqual({ 'filter.search': 'Harbour journal', 'filter.edited': 'true', perPage: '50', sort: '-title' });
  await button(page, 'Reset filters').press('Enter');
  await expect(button(page, 'Filters')).toBeFocused();
  await expect(only).toHaveCount(20);
  await button(page, 'Filters').click();
  await page.getByRole('combobox', { name: 'Edited' }).selectOption('false');
  await button(page, 'Apply filters').click();
  await expect(button(page, 'Remove filter Edited · No')).toBeVisible();
  await capture(page, info, 'grid-controls');
  await button(page, 'Remove filter Edited · No').press('Enter');
  await expect(button(page, 'Remove filter Edited · No')).toHaveCount(0);
  await expect(button(page, 'Filters')).toBeFocused();
  await page.getByRole('searchbox', { name: 'Search' }).fill('Harbour journal 16');
  await page.getByRole('search').getByRole('button', { name: 'Search', exact: true }).click();
  await expect(only).toHaveCount(1);
  await expect(only.first()).toContainText('Harbour journal 16');
  await page.setViewportSize({ width: 320, height: 780 });
  await expect(page.getByRole('combobox', { name: 'Sort records' })).toBeVisible();
  await button(page, 'Filters').click();
  await capture(page, info, 'grid-controls-mobile');
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);
  await button(page, 'Clear search').press('Enter');
  await expect(page.getByRole('searchbox', { name: 'Search' })).toBeFocused();
  await expect(page.getByRole('searchbox', { name: 'Search' })).toHaveValue('');
  expect(params()).toEqual({ perPage: '50', sort: '-title' });
  await link(page, 'Trash').click();
  await expect(page.getByRole('heading', { name: 'Trash' })).toBeVisible();
  await page.getByRole('searchbox', { name: 'Search' }).fill('Harbour journal');
  await page.getByRole('searchbox', { name: 'Search' }).press('Enter');
  await expect(page).toHaveURL(/filter.search=Harbour/);
  expect(params()).toEqual({ 'filter.search': 'Harbour journal', trash: '1' });
  await expect(page.getByText('Harbour journal 1', { exact: true })).toBeVisible();
  await expect(button(page, 'Restore')).toHaveCount(1);
});

test('host-owned dates, times, numbers and email use one controlled payload', async ({ page }, info) => {
  await link(page, 'My posts').click();
  const values = {
    author: 'Harbour desk', email: '', fee: '', publishOn: '', publishAt: '',
    type: 'feature', approved: true, revision: '9007199254740993',
  };
  await page.route(list + '/create', async route => {
    const response = await route.fetch();
    const data = await response.json();
    data.props.form = {
      ...data.props.form, values,
      fields: [
        { key: 'author', kind: 'text', label: 'Author', readOnly: true, hint: 'Managed by the editorial team.' },
        { key: 'email', kind: 'text', inputType: 'email', label: 'Contact email', hint: 'Used for review only.' },
        { key: 'fee', kind: 'text', inputType: 'number', label: 'Fee' },
        { key: 'publishOn', kind: 'text', inputType: 'date', label: 'Publication date' },
        { key: 'publishAt', kind: 'text', inputType: 'time', label: 'Publication time' },
        { key: 'type', kind: 'select', label: 'Section', readOnly: true, choices: [{ value: 'feature', label: 'Feature' }] },
        { key: 'approved', kind: 'checkbox', label: 'Approved', readOnly: true },
      ],
    };
    await fulfillModified(route, response, { json: data });
  });
  const writes = [];
  await page.route(list, async route => {
    if (route.request().method() !== 'POST') return route.continue();
    writes.push(route.request().postDataJSON());
    if (writes.length === 1) {
      return route.fulfill({ status: 422, json: {
        message: 'Enter an email address.', errors: { email: ['Enter an email address.'] },
      } });
    }
    await route.fulfill({ status: 204 });
  });
  await link(page, 'New post').click();
  const field = label => page.getByLabel(label, { exact: true });
  const email = field('Contact email');
  await expect(field('Author')).toHaveJSProperty('readOnly', true);
  await expect(field('Author')).toHaveAccessibleDescription('Managed by the editorial team.');
  await expect(field('Section')).toBeDisabled();
  await expect(field('Approved')).toBeDisabled();
  await expect(email).toHaveAttribute('type', 'email');
  await expect(field('Fee')).toHaveAttribute('type', 'number');
  await expect(field('Publication date')).toHaveAttribute('type', 'date');
  await expect(field('Publication time')).toHaveAttribute('type', 'time');
  await email.fill('editor');
  await field('Fee').fill('12.50');
  await field('Publication date').fill('2027-01-15');
  await field('Publication time').fill('09:15:30');
  await button(page, 'Create post').click();
  await expect(email).toBeFocused();
  await expect(email).toHaveAccessibleDescription('Used for review only. Enter an email address.');
  await expect(page.getByText('Enter an email address.')).toHaveCount(1);
  const payload = { ...values, email: 'editor', fee: '12.50', publishOn: '2027-01-15', publishAt: '09:15:30' };
  expect(writes).toEqual([payload]);
  await page.setViewportSize({ width: 1280, height: 930 });
  await capture(page, info, 'native-form');
  await page.setViewportSize({ width: 320, height: 920 });
  await capture(page, info, 'native-form-mobile');
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);
  await email.fill('editor@example.test');
  await expect(email).toHaveAccessibleDescription('Used for review only.');
  await button(page, 'Create post').click();
  await expect(page).toHaveURL(list);
  expect(writes).toEqual([payload, { ...payload, email: 'editor@example.test' }]);
});
