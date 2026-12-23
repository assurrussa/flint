import { expect, test } from '@playwright/test';
import { fulfillModified, signInDirectory as signIn } from './support.js';

const base = '/panel';
const access = base + '/access';
const directory = access + '/administrators';
const ownerEmail = 'directory-owner@example.test';
const memberEmail = 'directory-member@example.test';

test('guest login preserves its destination across reload and uses one history entry', async ({page}) => {
  await page.goto('/');
  const initialLength = await page.evaluate(() => history.length);
  const target = base + '/settings/interface';
  await page.goto(base + '/login?lang=en&return_to=' + encodeURIComponent(target) + '&code=not-for-history');
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  expect(await page.evaluate(() => history.length)).toBe(initialLength + 1);
  const canonical = new URL(page.url());
  expect(canonical.pathname).toBe(base + '/login');
  expect(canonical.searchParams.get('lang')).toBe('en');
  expect(canonical.searchParams.get('attempt')).toBeTruthy();
  expect(canonical.searchParams.has('return_to')).toBe(false);
  expect(canonical.searchParams.has('code')).toBe(false);

  await page.goBack();
  await expect(page).toHaveURL(new URL('/', canonical).href);
  await page.goForward();
  await expect(page).toHaveURL(canonical.href);
  await page.reload();
  const attempt = canonical.searchParams.get('attempt');
  await expect(page.locator('input[name="attempt"]').first()).toHaveValue(attempt);
  await page.getByLabel('Email', {exact: true}).fill(ownerEmail);
  await page.getByLabel('Password', {exact: true}).fill('incorrect-password');
  await page.getByRole('button', {name: 'Sign in'}).click();
  await expect(page.getByRole('alert')).toContainText('Email or password is incorrect.');
  expect(new URL(page.url()).searchParams.get('attempt')).toBe(attempt);

  // The history guard revalidates native POST responses with a GET.
  await page.goto(page.url());
  await expect(page.locator('input[name="attempt"]').first()).toHaveValue(attempt);
  await page.getByLabel('Email', {exact: true}).fill(ownerEmail);
  await page.getByLabel('Password', {exact: true}).fill('directory-fixture-password');
  await page.getByRole('button', {name: 'Sign in'}).click();
  await expect(page).toHaveURL(new URL(target, canonical).href);
});

test('settings and administrators share one document through sidebar clicks', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await signIn(page, ownerEmail);
  const nav = page.getByRole('navigation', { name: 'Administration' });
  const settings = nav.getByRole('link', { name: 'Settings', exact: true });
  const administrators = nav.getByRole('link', { name: 'Administrators', exact: true });
  const documentRequests = [];
  page.on('request', req => {
    if (req.isNavigationRequest() && req.frame() === page.mainFrame()) {
      documentRequests.push(new URL(req.url()).pathname);
    }
  });
  const settingsURL = new RegExp(base + '/settings/interface$');
  await settings.click();
  await expect(page).toHaveURL(settingsURL);
  await administrators.click();
  await expect(page.getByRole('heading', { name: 'Administrators', exact: true })).toBeVisible();
  await settings.click();
  await expect(page).toHaveURL(settingsURL);
  expect(documentRequests).toEqual([]);

  const sections = page.getByRole('navigation', { name: 'Settings' });
  await sections.getByRole('link', { name: 'Project appearance', exact: true }).click();
  const emerald = page.getByRole('radio', { name: 'Emerald', exact: true });
  await emerald.check();
  const confirm = page.getByRole('dialog', { name: 'Leave without applying appearance changes?' });
  await administrators.click();
  await confirm.getByRole('button', { name: 'Cancel', exact: true }).click();
  await expect(emerald).toBeChecked();
  await administrators.click();
  await confirm.getByRole('button', { name: 'Leave page', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Administrators', exact: true })).toBeVisible();
  await settings.click();
  await expect(page).toHaveURL(settingsURL);
  await sections.getByRole('link', { name: 'Project appearance', exact: true }).click();
  await expect(emerald).not.toBeChecked();
  await expect(page.getByRole('button', { name: 'Apply', exact: true })).toBeDisabled();
  expect(documentRequests).toEqual([]);
});

test('groups local administrators and roles without making the catalogue public', async ({page, browser}) => {
  await page.setViewportSize({width: 390, height: 844});
  await page.goto(directory);
  await expect(page).toHaveURL(/\/panel\/login\?attempt=/);
  await signIn(page, ownerEmail);
  await page.getByRole('button', {name: 'Open navigation'}).click();
  const group = page.getByRole('dialog').getByRole('group', {name: 'Access', exact: true});
  await expect(group.getByRole('link', {name: 'Roles', exact: true})).toHaveAttribute('href', access);
  await group.getByRole('link', {name: 'Administrators', exact: true}).click();
  await expect(page).toHaveURL(new RegExp(directory + '$'));
  await expect(page.getByRole('heading', {name: 'Administrators', exact: true})).toBeVisible();
  const people = page.getByRole('region', {name: 'Administrators'});
  await expect(people.getByRole('columnheader', {name: 'ID', exact: true})).toBeVisible();
  await expect(people.locator('th[data-grid-column]').first()).toHaveText('Display name');
  await expect(people.getByRole('row').filter({hasText: ownerEmail}).locator('[data-grid-column="id"]')).toHaveText('1');
  await expect(people.getByRole('row').filter({hasText: ownerEmail})).toContainText('Owner');
  await expect(people.getByRole('row').filter({hasText: memberEmail})).toContainText('No RBAC membership');
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  // The built-in directory uses its own destination and the custom panel prefix.
  await page.getByRole('button', {name: 'Customize view'}).click();
  const saved = page.waitForResponse(response => response.url().endsWith(base + '/settings/workspace') &&
    response.request().method() === 'POST' && response.request().postDataJSON().key === 'grid:flint.access.administrators');
  await page.getByRole('combobox', {name: 'Density', exact: true}).selectOption('spacious');
  expect((await saved).status()).toBe(200);
  await page.reload();
  await expect(people.locator('.datagrid-scroll')).toHaveAttribute('data-density', 'spacious');

  await people.getByRole('button', {name: 'Filters', exact: true}).click();
  const accountFilter = people.getByRole('textbox', {name: 'Email or name', exact: true});
  await accountFilter.fill('DIRECTORY-MEMBER');
  await people.getByRole('button', {name: 'Apply filters', exact: true}).click();
  await expect(people.getByRole('row').filter({hasText: memberEmail})).toBeVisible();
  await expect(people.getByRole('row').filter({hasText: ownerEmail})).toHaveCount(0);
  // The directory's "search" key denotes a text filter, not a toolbar search.
  const invitation = page.locator('.flint-heading').getByText(/^(Invite administrator|Administrator invitations are disabled\.)/);
  const titleAction = await invitation.innerText();
  await expect(people.getByRole('button', {name: 'Remove filter Email or name · DIRECTORY-MEMBER', exact: true})).toBeVisible();
  await people.getByRole('button', {name: 'Filters 1', exact: true}).click();
  await accountFilter.fill('no-such-administrator');
  await people.getByRole('button', {name: 'Apply filters', exact: true}).click();
  await expect(people.locator('.datagrid-empty[role="status"]')).toContainText('No records match these filters.');
  await expect(invitation).toHaveText(titleAction);
  await expect(page.getByRole('link', {name: 'New record', exact: true})).toHaveCount(0);
  await people.getByRole('button', {name: 'Filters 1', exact: true}).click();
  await people.getByRole('button', {name: 'Reset filters'}).press('Enter');
  await expect(people.getByRole('button', {name: 'Filters', exact: true})).toBeFocused();
  await expect(people.getByRole('row').filter({hasText: ownerEmail})).toBeVisible();

  await page.setViewportSize({width: 1280, height: 800});
  await page.locator('.flint-locale summary').click();
  await page.getByRole('button', {name: 'Русский', exact: true}).click();
  await expect(page.getByRole('heading', {name: 'Администраторы', exact: true})).toBeVisible();
  await expect(page.getByRole('row').filter({hasText: ownerEmail})).toContainText('Владелец');
  await expect(page.getByRole('row').filter({hasText: memberEmail})).toContainText('Роли не назначены.');
  await expect(page).toHaveURL(new RegExp(directory + '$'));
  await page.locator('.flint-locale summary').click();
  await page.getByRole('button', {name: 'English', exact: true}).click();
  await expect(people.getByRole('row').filter({hasText: ownerEmail})).toContainText('Owner');

  const desktop = page.getByRole('navigation', {name: 'Administration'}).getByRole('group', {name: 'Access', exact: true});
  await expect(desktop.getByRole('link', {name: 'Administrators', exact: true})).toHaveAttribute('aria-current', 'page');
  await page.getByRole('button', {name: 'Close navigation'}).click();
  await expect(desktop.getByRole('link', {name: 'Roles', exact: true})).toHaveAttribute('title', 'Roles');
  await desktop.getByRole('link', {name: 'Roles', exact: true}).click();
  await expect(page).toHaveURL(new RegExp(access + '$'));
  await page.getByRole('button', {name: 'Create role'}).click();
  await page.getByLabel('Role ID').fill('editor');
  await page.getByLabel('Role name').fill('Editor');
  await page.getByRole('checkbox', {name: /appearance\.update$/}).check();
  await page.getByRole('button', {name: 'Save', exact: true}).click();
  await expect(page.getByText('Editor', {exact: false}).first()).toBeVisible();

  await page.getByRole('tab', {name: 'Members'}).click();
  await page.getByLabel('Member namespace', {exact: true}).fill('flint-admin');
  await page.getByLabel('Member subject', {exact: true}).fill('2');
  await page.getByRole('button', {name: 'Add member'}).click();
  await expect(page.getByRole('region', {name: 'Members', exact: true}).getByText('flint-admin/2', {exact: true})).toBeVisible();
  await page.getByRole('tab', {name: 'Assignments'}).click();
  await page.getByLabel('Member', {exact: true}).selectOption({label: 'flint-admin/2'});
  await page.getByLabel('Role', {exact: true}).selectOption('editor');
  await page.getByLabel('Scope', {exact: true}).selectOption('limited');
  await page.getByLabel('Scope kind').fill('team');
  await page.getByLabel('Scope ID').fill('42');
  await page.getByRole('button', {name: 'Assign role'}).click();
  await expect(page.getByRole('region', {name: 'Assigned roles'}).getByText('Editor · team/42', {exact: true})).toBeVisible();
  await desktop.getByRole('link', {name: 'Administrators', exact: true}).click();
  await expect(people.getByRole('row').filter({hasText: memberEmail})).toContainText('Editor · team/42');
  await expect(page.getByRole('button', {name: 'Search administration'})).toBeVisible();
  await page.getByRole('button', {name: 'Search administration'}).click();
  await expect(page.getByRole('dialog').getByText('Administrators', {exact: true})).toBeVisible();

  const client = await browser.newPage({baseURL: new URL(page.url()).origin});
  try {
    await signIn(client, memberEmail);
    await expect(client.getByRole('navigation', {name: 'Administration'}).getByRole('group', {name: 'Access', exact: true})).toHaveCount(0);
    await client.locator('.flint-locale summary').click();
    await client.getByRole('button', {name: 'Русский', exact: true}).click();
    await expect(client.locator('html')).toHaveAttribute('lang', 'ru');
    await client.reload();
    await expect(client.locator('html')).toHaveAttribute('lang', 'ru');
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    await client.locator('.flint-locale summary').click();
    await client.getByRole('button', {name: 'English', exact: true}).click();
    await expect(client.locator('html')).toHaveAttribute('lang', 'en');
    const blocked = await client.goto(directory);
    expect(blocked.status()).toBe(403);
    await expect(client.getByText(ownerEmail, {exact: true})).toHaveCount(0);

    await page.keyboard.press('Escape');
    const owner = people.getByRole('row').filter({hasText: ownerEmail});
    const member = people.getByRole('row').filter({hasText: memberEmail});
    await expect(owner.getByRole('button', {name: 'Move to trash'})).toHaveCount(0);
    await member.getByRole('button', {name: 'Move to trash'}).click();
    await page.getByRole('dialog').getByRole('button', {name: 'Move to trash'}).click();
    await expect(member).toHaveCount(0);
    await client.goto(base);
    await expect(client).toHaveURL(/\/panel\/login/);

    const deleted = people.getByRole('checkbox', {name: 'Deleted', exact: true});
    if (!(await deleted.isVisible())) {
      await people.getByRole('button', {name: 'Filters', exact: true}).click();
    }
    await deleted.check();
    await people.getByRole('button', {name: 'Apply filters', exact: true}).click();
    await expect(page).toHaveURL(/filter\.deleted=true/);
    await expect(owner).toHaveCount(0);
    await expect(member).toContainText('Editor · team/42');
    await member.getByRole('button', {name: 'Restore', exact: true}).click();
    await expect(member).toHaveCount(0);

    await people.getByRole('button', {name: 'Reset filters'}).click();
    await expect(member).toContainText('Editor · team/42');
    await client.goto(base);
    await expect(client).toHaveURL(/\/panel\/login/);
    await signIn(client, memberEmail);

  } finally {
    await client.close();
  }
});

test('edits and restores a demo product using the full starter', async ({page}) => {
  await signIn(page, ownerEmail);
  const products = base + '/demo-products';
  const name = 'Browser fixture product';
  const renamed = 'Browser fixture product renamed';
  const photos = process.env.FLINT_DEMO_PRODUCT_UPLOADS !== 'false';
  const sellers = base + '/demo-sellers';
  await page.goto(sellers);
  await page.getByRole('link', {name: 'New record', exact: true}).click();
  await expect(page.getByRole('dialog', {name: 'New record'})).toHaveAttribute('data-surface', 'modal');
  await page.getByLabel('Seller', {exact: true}).fill('Browser seller');
  await page.getByRole('button', {name: 'Save', exact: true}).click();
  await expect(page).toHaveURL(new RegExp(sellers + '$'));
  const sellerRow = page.getByRole('row').filter({has: page.getByRole('cell', {name: 'Browser seller', exact: true})});
  await sellerRow.getByRole('link', {name: 'Edit', exact: true}).click();
  await expect(page.getByRole('dialog', {name: /Browser seller/})).toHaveAttribute('data-surface', 'drawer');
  await page.getByLabel('Seller', {exact: true}).fill('Renamed browser seller');
  await page.getByRole('button', {name: 'Save', exact: true}).click();
  await expect(page.getByRole('cell', {name: 'Renamed browser seller', exact: true})).toBeVisible();
  await page.goto(products);
  await page.getByRole('link', {name: 'New record', exact: true}).click();
  const product = page.getByRole('textbox', {name: 'Product', exact: true});
  const productTab = page.getByRole('tab', {name: 'Product', exact: true});
  const relations = page.getByRole('tab', {name: /Relations/});
  await expect(page.getByRole('dialog', {name: 'New record'})).toBeVisible();
  await product.fill(name);
  await productTab.press('ArrowRight');
  await expect(relations).toBeFocused();
  const seller = page.getByRole('combobox', {name: 'Seller account'});
  await seller.fill('nothing to match');
  await expect(page.getByRole('status').filter({hasText: 'No matching options.'})).toBeVisible();
  await seller.press('Enter');
  await expect(page).toHaveURL(new RegExp(products + '/create$'));
  const lookup = page.waitForResponse(response => new URL(response.url()).searchParams.get('q') === 'renamed browser');
  await seller.fill('renamed browser');
  expect((await lookup).status()).toBe(200);
  await expect(page.getByRole('option', {name: 'Renamed browser seller', exact: true})).toBeVisible();
  await seller.press('ArrowDown');
  await expect(seller).toHaveAttribute('aria-activedescendant', /-choices-0$/);
  await seller.press('Enter');
  await expect(seller).toHaveValue('Renamed browser seller');
  await expect(seller).toHaveAttribute('aria-expanded', 'false');
  await seller.fill('unfinished query');
  await seller.press('Escape');
  await expect(seller).toHaveValue('Renamed browser seller');

  await productTab.click();
  await expect(product).toHaveValue(name);
  if (photos) {
    const photo = Buffer.from(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aWQ0AAAAASUVORK5CYII=', 'base64'
    );
    const upload = page.getByLabel('Product photo', {exact: true});
    const fileCard = page.locator('.flint-file-field').filter({has: upload});
    await expect(fileCard).toContainText('JPEG, PNG, WebP · Up to 2 MiB');
    await upload.setInputFiles({name: 'product.png', mimeType: 'image/png', buffer: photo});
    await expect(fileCard).toContainText('product.png');
    await relations.click();
    await expect(seller).toHaveValue('Renamed browser seller');
    await productTab.click();
    await expect(fileCard).toContainText('product.png');
  } else {
    await expect(page.getByLabel('Product photo', {exact: true})).toHaveCount(0);
  }
  await page.getByRole('button', {name: 'Save', exact: true}).click();
  await expect(page).toHaveURL(new RegExp(products + '$'));
  const row = page.getByRole('row').filter({has: page.getByRole('cell', {name, exact: true})});
  await row.getByRole('link', {name: 'Edit', exact: true}).click();
  await expect(product).toHaveValue(name);
  await expect(page.getByRole('dialog')).toHaveCount(0);
  if (photos) {
    const preview = page.getByRole('img', {name: 'Product photo', exact: true});
    await expect(preview).toBeVisible();
    expect((await page.request.get(await preview.getAttribute('src'))).status()).toBe(200);
  }
  const editSeller = page.getByRole('combobox', {name: 'Seller account'});
  await product.fill(renamed);
  if (process.env.FLINT_STARTER_VIDEO !== 'false') {
    await page.getByLabel('Product video', {exact: true}).setInputFiles({
      name: 'empty.mp4', mimeType: 'video/mp4', buffer: Buffer.alloc(0),
    });
    await relations.click();
    const failedTab = page.getByRole('tab', {name: /Product.*Upload failed/});
    await expect(failedTab).toHaveAttribute('aria-selected', 'false');
    const save = page.getByRole('button', {name: 'Save all changes', exact: true});
    await expect(save).toBeDisabled();
    await failedTab.click();
    await page.getByRole('button', {name: 'Clear selection', exact: true}).click();
    await expect(productTab).toBeVisible();
    await expect(save).toBeEnabled();
  }
  await relations.click();
  await expect(editSeller).toHaveValue('Renamed browser seller');
  await editSeller.fill('north');
  await page.getByRole('option', {name: 'Northwind Works', exact: true}).click();
  await expect(editSeller).toHaveValue('Northwind Works');
  await productTab.click();
  await expect(product).toHaveValue(renamed);
  await page.getByRole('button', {name: 'Save all changes', exact: true}).click();
  const updated = page.getByRole('row').filter({has: page.getByRole('cell', {name: renamed, exact: true})});
  await expect(updated.getByRole('cell', {name: 'Northwind Works', exact: true}).first()).toBeVisible();
  await updated.getByRole('button', {name: 'Move to trash', exact: true}).click();
  await page.getByRole('dialog').getByRole('button', {name: 'Move to trash', exact: true}).click();
  await expect(updated).toHaveCount(0);
  await page.goto(base + '/demo-sellers');
  await expect(page.getByText(renamed, {exact: false})).toHaveCount(0);

  await page.goto(products);
  await page.getByRole('button', {name: 'Filters', exact: true}).click();
  await page.getByLabel('Deleted', {exact: true}).selectOption('only');
  await page.getByRole('button', {name: 'Apply filters', exact: true}).click();
  await updated.getByRole('button', {name: 'Restore', exact: true}).click();
  await expect(updated).toHaveCount(0);
  await page.goto(products);
  await expect(updated).toBeVisible();
});

test('resource dialogs retain the listing, guard changes and reveal errors across tabs', async ({page}) => {
  await signIn(page, ownerEmail);
  const list = base + '/demo-products?filter.search=Signal';
  await page.goto(list);
  const lamp = page.getByRole('row').filter({hasText: 'Signal Lamp'}).first();
  const view = lamp.getByRole('button', {name: 'View', exact: true});
  await view.press('Enter');
  const detail = page.getByRole('dialog', {name: 'Signal Lamp'});
  await expect(detail).toHaveAttribute('data-surface', 'drawer');
  await expect(detail).toContainText('Northwind Works');
  await expect(detail.getByRole('link', {name: 'Edit'})).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(view).toBeFocused();

  const create = page.getByRole('link', {name: 'New record'});
  const direct = await create.getAttribute('href');
  await create.click();
  const dialog = page.getByRole('dialog', {name: 'New record'});
  await expect(dialog).toBeVisible();
  const product = dialog.getByRole('textbox', {name: 'Product', exact: true});
  await product.evaluate(input => { input.required = true; });
  await dialog.getByRole('tab', {name: 'Product', exact: true}).press('ArrowRight');
  await expect(dialog.getByRole('tab', {name: 'Relations'})).toBeFocused();
  await dialog.getByRole('button', {name: 'Save', exact: true}).click();
  await expect(product).toBeFocused();
  await product.fill('Unsaved product');
  await dialog.getByRole('button', {name: 'Save', exact: true}).click();
  await expect(dialog.getByRole('tab', {name: /Relations/})).toHaveAttribute('aria-selected', 'true');
  await expect(dialog.getByRole('combobox', {name: 'Seller account'})).toBeFocused();
  await dialog.getByRole('tab', {name: 'Product', exact: true}).click();
  await expect(product).toHaveValue('Unsaved product');
  await page.keyboard.press('Escape');
  const discard = page.getByRole('dialog', {name: 'Discard unsaved changes?'});
  await expect(discard).toBeVisible();
  await discard.getByRole('button', {name: 'Cancel'}).click();
  await expect(product).toHaveValue('Unsaved product');
  await dialog.getByRole('button', {name: 'Close', exact: true}).click();
  await discard.getByRole('button', {name: 'Discard changes'}).click();
  await expect(page).toHaveURL(new RegExp(list.replace('?', '\\?') + '$'));
  await expect(create).toBeFocused();

  await page.goto(direct);
  await expect(page.getByRole('heading', {name: 'New record'})).toBeVisible();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await page.getByRole('link', {name: 'Cancel', exact: true}).click();
  for (const width of [390, 1024, 1440]) {
    await page.setViewportSize({width, height: 844});
    await create.click();
    await expect(dialog).toBeVisible();
    expect(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBeTruthy();
    if (width === 390) expect((await dialog.boundingBox()).width).toBe(390);
    await page.keyboard.press('Escape');
    await expect(create).toBeFocused();
  }
  await test.step('keeps a live inline product draft across layout changes', () => checkInlineLayout(page, list));
  await test.step('copies an allowed product draft, edits its title in the list and retains the original',
    () => copyAndEditProduct(page, list));
});

async function checkInlineLayout(page, listing) {
  // Exercise a host that enables summaries on an inline-editable resource.
  // Keep the preference local so other product-list scenarios use their usual layout.
  await page.goto(listing);
  await page.route(url => url.pathname === base + '/demo-products', async route => {
    const response = await route.fetch();
    const json = await response.json();
    json.props.resource.presentation.grid.summaryFields = ['name'];
    delete json.props.workspace;
    await fulfillModified(route, response, { json });
  }, {times: 1});
  await page.setViewportSize({width: 390, height: 844});
  await page.getByRole('button', {name: 'Refresh', exact: true}).click();
  const mode = page.getByRole('group', {name: 'Record layout'});
  const summary = mode.getByRole('button', {name: 'Summary'});
  const table = mode.getByRole('button', {name: 'Table', exact: true});
  const trigger = page.getByTitle('Edit Product in table').first();
  const title = page.getByRole('textbox', {name: 'Product', exact: true});
  await expect(summary).toBeEnabled();
  await trigger.click();
  await title.fill('Table draft');
  const customize = page.getByRole('button', {name: 'Customize view', exact: true});
  await expect(customize).toBeDisabled();
  await page.getByRole('navigation', {name: 'Breadcrumbs'}).getByRole('link', {name: 'Home', exact: true}).click();
  const discard = page.getByRole('dialog', {name: 'Discard unsaved changes?'});
  await discard.getByRole('button', {name: 'Cancel'}).click();
  await expect(title).toHaveValue('Table draft');
  await expect(summary).toBeDisabled();
  await expect(mode.getByRole('status')).toContainText('Save or cancel cell edits');
  await title.press('Escape');
  await expect(customize).toBeEnabled();
  await summary.click();
  await expect(page.locator('.datagrid-summary')).toBeVisible();
  await trigger.click();
  await title.fill('Summary draft');
  await expect(table).toBeDisabled();
  await page.setViewportSize({width: 1440, height: 844});
  // Allow the grid's ResizeObserver and its next-frame measurement to run.
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  await expect(title).toHaveValue('Summary draft');
  await expect(page.locator('.datagrid-summary')).toBeVisible();
  await title.press('Escape');
  await expect(page.locator('.datagrid-summary')).toBeHidden();
  await expect(page.getByRole('row').filter({hasText: 'Signal Lamp'}).first()).toBeVisible();
}

async function copyAndEditProduct(page, listing) {
  await page.goto(listing);
  const row = name => page.getByRole('row').filter({has: page.getByRole('cell', {name, exact: true})});
  const original = row('Signal Lamp');
  const copy = row('Signal duplicate');
  const title = page.getByRole('textbox', {name: 'Product', exact: true});
  await original.getByRole('link', {name: 'Create from record'}).click();
  await expect(title).toHaveValue('Signal Lamp');
  await page.getByRole('tab', {name: 'Relations'}).click();
  await expect(page.getByRole('combobox', {name: 'Seller account'})).toHaveValue('Northwind Works');
  await page.getByRole('tab', {name: 'Product', exact: true}).click();
  await title.fill('Signal duplicate');
  await page.getByRole('button', {name: 'Save', exact: true}).click();
  await expect(page).toHaveURL(new RegExp(listing.replace('?', '\\?') + '$'));
  await expect(original).toBeVisible();
  await copy.getByTitle('Edit Product in table').click();
  await title.fill('Cancelled');
  await title.press('Escape');
  await expect(copy).toBeVisible();
  await original.getByTitle('Edit Product in table').click();
  await title.fill('Unsubmitted draft');
  await copy.getByTitle('Edit Product in table').click();
  const focusedTitle = title.and(page.locator('input:focus'));
  await expect(focusedTitle).toHaveValue('Signal duplicate');
  await focusedTitle.fill('Signal inline');
  await focusedTitle.press('Enter');
  const renamed = row('Signal inline');
  await expect(renamed).toBeVisible();
  await expect(title).toHaveValue('Unsubmitted draft');
  await title.press('Escape');
  await page.reload();
  await expect(original).toBeVisible();
  await renamed.getByRole('link', {name: 'Edit', exact: true}).click();
  await expect(title).toHaveValue('Signal inline');
  if (process.env.FLINT_DEMO_PRODUCT_UPLOADS !== 'false' || process.env.FLINT_STARTER_VIDEO !== 'false') {
    const group = page.locator('details.flint-field-group');
    await group.locator('summary').click();
    await expect(group).not.toHaveAttribute('open', '');
    await page.getByRole('tab', {name: 'Relations'}).click();
    await page.getByRole('tab', {name: 'Product', exact: true}).click();
    await expect(group).not.toHaveAttribute('open', '');
    await group.locator('summary').click();
    await expect(group).toHaveAttribute('open', '');
  }
}
