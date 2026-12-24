import { expect, test } from '@playwright/test';

import { field, fulfillModified, hostHeading, isFormSubmission, signIn } from './support.js';

const categoriesURL = '/admin/categories';

function row(page, name) {
  return page.getByRole('row').filter({ hasText: name });
}

function deleteDialog(page, name) {
  return page.getByRole('dialog', { name: `Delete “${name}”?` });
}

function toast(page, type, message) {
  return page.locator(`.flint-notification[data-type="${type}"]`).getByText(message, { exact: true });
}

async function openPanelFromHost(page) {
  await page.getByRole('link', { name: 'Open Flint admin' }).click();
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
}

async function openCategories(page) {
  await page.getByRole('link', { name: 'Categories', exact: true }).first().click();
  await expect(page.getByRole('heading', { name: 'Categories' })).toBeVisible();
}

test('stock pages share the personal inbox and opening the bell keeps history intact', async ({ page }) => {
  await signIn(page);
  await openPanelFromHost(page);
  await openCategories(page);
  const bell = page.getByRole('button', { name: 'Notifications', exact: true });
  await bell.click();
  await expect(page.getByText('No notifications yet.')).toBeVisible();
  await page.getByRole('link', { name: 'All notifications' }).click();
  await expect(page).toHaveURL('/admin/notifications');
  await expect(page.getByRole('main').getByText('No notifications yet.')).toBeVisible();
});

test('isolates the application and panel across browser history', async ({ page }) => {
  const runtimeErrors = [];
  page.on('pageerror', (error) => runtimeErrors.push(error.message));

  await page.goto(categoriesURL);
  await expect(page).toHaveURL(/\/login$/);
  await signIn(page);
  await openPanelFromHost(page);
  await openCategories(page);
  await expect(row(page, 'Office')).toBeVisible();
  await page.getByRole('button', { name: 'Filters', exact: true }).click();
  await field(page, 'Name').fill('Office');
  await page.getByRole('button', { name: 'Apply filters', exact: true }).click();
  await expect(row(page, 'Office')).toBeVisible();
  await expect(row(page, 'Restricted')).toHaveCount(0);
  await page.getByRole('button', { name: 'Reset filters' }).click();
  await expect(row(page, 'Restricted')).toBeVisible();
  await page.getByRole('button', { name: 'Filters', exact: true }).click();
  await page.getByRole('checkbox', { name: 'Only active' }).check();
  await page.getByRole('button', { name: 'Apply filters', exact: true }).click();
  await expect(page).toHaveURL(/[?&]filter\.active=true(?:&|$)/);
  await expect(row(page, 'Office')).toBeVisible();
  await expect(row(page, 'Restricted')).toHaveCount(0);
  await page.getByRole('button', { name: 'Reset filters' }).click();
  await expect(row(page, 'Restricted')).toBeVisible();
  await page.getByRole('link', { name: 'Back to application' }).click();
  await expect(page.getByRole('heading', { name: hostHeading })).toBeVisible();
  await openPanelFromHost(page);
  await page.goBack();
  await expect(page.getByRole('heading', { name: hostHeading })).toBeVisible();
  await page.goForward();
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
  await page.getByRole('link', { name: 'Back to application' }).click();
  await expect(page.getByRole('heading', { name: hostHeading })).toBeVisible();
  await openPanelFromHost(page);
  await openCategories(page);
  await expect(page.getByRole('link', { name: 'New record' })).toBeVisible();
  expect(runtimeErrors).toEqual([]);
});

test('sorts Category on the server and retains the selection through filters and history', async ({ page }) => {
  await signIn(page);
  await page.goto(categoriesURL);
  const name = page.getByRole('columnheader', { name: 'Name', exact: true });
  const sort = name.getByRole('button', { name: 'Name', exact: true });
  await expect(page.getByRole('columnheader', { name: 'Description', exact: true }).getByRole('button')).toHaveCount(0);
  const first = page.locator('.datagrid-table tbody tr').first();
  await expect(name).not.toHaveAttribute('aria-sort', /.+/);
  await sort.click();
  await expect(name).toHaveAttribute('aria-sort', 'ascending');
  await sort.click();
  await expect(page).toHaveURL(/[?&]sort=-name(?:&|$)/);
  await expect(name).toHaveAttribute('aria-sort', 'descending');
  await expect(first).toContainText('Restricted');

  await page.getByRole('button', { name: 'Filters', exact: true }).click();
  await page.getByRole('checkbox', { name: 'Only active' }).check();
  await page.getByRole('button', { name: 'Apply filters', exact: true }).click();
  await expect(page).toHaveURL(/[?&]filter\.active=true(?:&|$)/);
  await expect(name).toHaveAttribute('aria-sort', 'descending');
  await expect(row(page, 'Restricted')).toHaveCount(0);
  await sort.click();
  await expect(name).toHaveAttribute('aria-sort', 'ascending');
  await expect(page).toHaveURL(/[?&]filter\.active=true(?:&|$)/);
  await page.reload();
  await expect(name).toHaveAttribute('aria-sort', 'ascending');
  await expect(row(page, 'Restricted')).toHaveCount(0);
  await page.getByRole('button', { name: 'Reset filters' }).click();
  await expect(page).toHaveURL(/\?sort=name$/);
  await expect(row(page, 'Restricted')).toBeVisible();
  await page.goBack();
  await expect(name).toHaveAttribute('aria-sort', 'ascending');
  await expect(row(page, 'Restricted')).toHaveCount(0);
});

test('a scoped empty list announces neither hidden rows nor a failed refresh as a result', async ({ page }) => {
  await signIn(page);
  const response = await page.goto(categoriesURL + '?filter.name=Other+team&sort=-name');
  expect(await response.text()).not.toContain('Outside the panel scope');
  const empty = page.locator('.flint-list .datagrid-empty[role="status"]');
  const message = 'No records match these filters.';
  await expect(empty).toContainText(message);
  await expect(page.locator('.flint-list .flint-count')).toHaveText('0 records');
  await expect(row(page, 'Other team')).toHaveCount(0);

  const language = page.locator('.flint-locale summary');
  await language.click();
  await page.getByRole('button', { name: 'Русский', exact: true }).click();
  const filtered = 'Нет записей с такими фильтрами.';
  await expect(empty).toHaveText(filtered);
  const pending = Promise.withResolvers();
  await page.route('**/admin/categories?*', async route => {
    await pending.promise;
    await route.fulfill({ status: 503, contentType: 'text/html', body: 'raw upstream error' });
  }, { times: 1 });
  try {
    await page.getByRole('button', { name: 'Обновить', exact: true }).click();
    await expect(page.locator('.flint-list .datagrid-scroll')).toHaveAttribute('aria-busy', 'true');
    await expect(page.getByText(filtered)).toHaveCount(0);
  } finally {
    pending.resolve();
  }
  const failure = page.locator('.flint-list-message');
  await expect(toast(page, 'error', 'Не удалось обновить список.')).toBeVisible();
  await expect(failure).toHaveText('Не удалось обновить список.');
  await expect(page.getByText('raw upstream error')).toHaveCount(0);
  await expect(page.getByText(filtered)).toHaveCount(0);
  await language.click();
  await page.getByRole('button', { name: 'English', exact: true }).click();
  await expect(failure).toHaveText('Could not refresh the list.');
  await expect(page.getByText(message)).toHaveCount(0);
  await page.getByRole('button', { name: 'Refresh', exact: true }).click();
  await expect(empty).toContainText(message);
  await page.getByRole('button', { name: 'Reset filters' }).press('Enter');
  await expect(page).toHaveURL(/\/admin\/categories\?sort=-name$/);
  await expect(row(page, 'Office')).toBeVisible();
  await expect(row(page, 'Other team')).toHaveCount(0);
});

test('a CRUD draft survives cancelled menu, breadcrumb, reload and history exits', async ({ page }) => {
  await signIn(page);
  await page.goto(categoriesURL);
  await page.getByRole('link', { name: 'New record' }).click();
  const name = field(page, 'Name');
  await name.fill('Unsaved category');
  const url = page.url();
  const discard = page.getByRole('dialog', { name: 'Discard unsaved changes?' });
  for (const link of [
    page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Home', exact: true }),
    page.getByRole('navigation', { name: 'Breadcrumbs' }).getByRole('link', { name: 'Categories', exact: true }),
    page.getByRole('link', { name: 'Back to application' }),
  ]) {
    await link.click();
    await discard.getByRole('button', { name: 'Cancel', exact: true }).click();
    await expect(page).toHaveURL(url);
    await expect(name).toHaveValue('Unsaved category');
  }
  const kept = page.waitForEvent('dialog').then(async prompt => {
    expect(prompt.type()).toBe('beforeunload');
    await prompt.dismiss();
  });
  await page.evaluate(() => window.location.reload());
  await kept;
  await expect(name).toHaveValue('Unsaved category');

  await page.evaluate(() => history.back());
  await expect(discard).toBeVisible();
  await expect(page).toHaveURL(url);
  await page.keyboard.press('Escape');
  await expect(discard).toBeHidden();
  await expect(name).toHaveValue('Unsaved category');
  await page.evaluate(() => history.back());
  await discard.getByRole('button', { name: 'Discard changes' }).click();
  await expect(page.getByRole('heading', { name: 'Categories' })).toBeVisible();
  await page.getByRole('link', { name: 'New record' }).click();
  await expect(name).toHaveValue('');
  await name.fill('Another draft');
  await page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Home', exact: true }).click();
  await discard.getByRole('button', { name: 'Discard changes' }).click();
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
});

test('keeps the string relation ID "none" distinct from clearing a choice', async ({ page }) => {
  await signIn(page);
  // Supply a string-key relation through the ordinary form contract. The starter uses integer IDs.
  await page.route('**/admin/categories/create', async route => {
    const response = await route.fetch();
    const data = await response.json();
    const description = data.props.resource.fields.find(field => field.key === 'description');
    Object.assign(description, { kind: 'text', nullable: true, required: false });
    data.props.choices = { description: [{ value: 'none', label: 'Team None' }] };
    data.props.initialValues.description = 'none';
    await fulfillModified(route, response, { json: data });
  });
  const choice = field(page, 'Description');
  for (const [label, expected] of [['No selection', null], ['Team None', 'none']]) {
    await page.goto(categoriesURL);
    await page.getByRole('link', { name: 'New record' }).click();
    await expect(choice.locator('option:checked')).toHaveText('Team None');
    await choice.selectOption({ label: 'No selection' });
    if (expected !== null) await choice.selectOption({ label });
    await expect(choice.locator('option:checked')).toHaveText(label);
    const submitted = page.waitForRequest(req => isFormSubmission(req, 'POST') && new URL(req.url()).pathname === categoriesURL);
    await page.getByRole('button', { name: 'Save' }).click();
    expect((await submitted).postDataJSON().values.description).toBe(expected);
    await expect(field(page, 'Name')).toBeFocused();
  }
});

test('creates, edits, and deletes with validation and revision recovery', async ({ page, browser, baseURL }) => {
  await signIn(page);
  const selection = '?filter.active=true&sort=-name';
  const list = categoriesURL + selection;
  await page.goto(list);
  const create = page.getByRole('link', { name: 'New record' });
  await create.click();
  await expect(field(page, 'Enabled')).toBeChecked();
  // An untouched initial value must not trigger the draft guard.
  await page.getByRole('link', { name: 'Cancel', exact: true }).click();
  await expect(page).toHaveURL(list);
  await create.click();
  await expect(page).toHaveURL(categoriesURL + '/create' + selection);
  // A bookmarked form can have the same query in a different order from the redirect.
  await page.goto(categoriesURL + '/create?sort=-name&filter.active=true');

  await field(page, 'Description').fill('A description without a name');
  // A host can cancel the native Inertia write before it starts. The
  // editor must remain usable and the draft must survive that veto.
  const submissions = [];
  page.on('request', request => {
    if (isFormSubmission(request, 'POST') && new URL(request.url()).pathname === categoriesURL) submissions.push(request.method());
  });
  await page.evaluate(() => {
    document.addEventListener('inertia:before', event => event.preventDefault(), { once: true });
  });
  const save = page.getByRole('button', { name: 'Save' });
  await save.click();
  await expect(save).toBeEnabled();
  await expect(field(page, 'Description')).toHaveValue('A description without a name');
  expect(submissions).toHaveLength(0);
  const failedSave = page.waitForResponse(res =>
    isFormSubmission(res.request(), 'POST') && new URL(res.url()).pathname === categoriesURL
  );
  const validationPage = page.waitForResponse(res =>
    res.request().method() === 'GET' && res.request().redirectedFrom()?.method() === 'POST' &&
    new URL(res.url()).pathname === categoriesURL + '/create'
  );
  await save.click();
  const rejected = await failedSave;
  expect(submissions).toHaveLength(1);
  expect(rejected.status()).toBe(303);
  expect(rejected.request().headers()).toMatchObject({ 'x-inertia': 'true', 'x-flint-form': '1' });
  const validation = await (await validationPage).json();
  expect(validation.props.errors).toHaveProperty('name');
  expect(validation.flash.notification).toMatchObject({ type: 'warning', message: 'Check the highlighted field.' });
  await expect(page).toHaveURL(categoriesURL + '/create' + selection);
  await expect(field(page, 'Enabled')).toBeChecked();
  await expect(field(page, 'Name').locator('..').getByText(/required/i)).toBeVisible();
  await expect(field(page, 'Description')).toHaveValue('A description without a name');
  await expect(field(page, 'Name')).toBeFocused();
  await expect(field(page, 'Name')).toHaveAccessibleDescription('This field is required.');
  await expect(toast(page, 'warning', 'Check the highlighted field.')).toHaveCount(1);
  await page.getByRole('link', { name: 'Cancel', exact: true }).click();
  const discard = page.getByRole('dialog', { name: 'Discard unsaved changes?' });
  await expect(discard.getByRole('button', { name: 'Cancel', exact: true })).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(discard).toBeHidden();
  await expect(field(page, 'Description')).toHaveValue('A description without a name');

  await field(page, 'Name').fill('Browser example');
  await field(page, 'Description').fill('Original description');
  const savedPage = page.waitForResponse(res =>
    res.request().method() === 'GET' && res.request().redirectedFrom()?.method() === 'POST' &&
    new URL(res.url()).pathname === categoriesURL
  );
  await save.click();
  const saved = await savedPage;
  expect(saved.headers()['x-inertia']).toBe('true');
  expect((await saved.json()).flash.notification).toMatchObject({ type: 'success', message: 'Record created.' });
  await expect(page).toHaveURL(list);
  await expect(row(page, 'Restricted')).toHaveCount(0);
  await expect(row(page, 'Browser example')).toBeVisible();
  await expect(toast(page, 'success', 'Record created.')).toHaveCount(1);
  await row(page, 'Browser example').getByRole('link', { name: 'Edit' }).click();
  await expect(field(page, 'Enabled')).toBeChecked();

  const editURL = new URL(page.url()).pathname;
  await expect(page).toHaveURL(editURL + selection);
  const updates = [];
  page.on('request', request => {
    if (isFormSubmission(request, 'PATCH') && new URL(request.url()).pathname === editURL.replace(/\/edit$/, '')) {
      updates.push(request.postDataJSON());
    }
  });
  await expect(save).toBeDisabled();
  await page.locator('form.flint-form').dispatchEvent('submit');
  await field(page, 'Name').fill('Temporary draft');
  await expect(save).toBeEnabled();
  await field(page, 'Name').fill('Browser example');
  await expect(save).toBeDisabled();
  await page.locator('form.flint-form').dispatchEvent('submit');
  expect(updates).toHaveLength(0);

  const secondSession = await browser.newContext({ baseURL });
  try {
    const second = await secondSession.newPage();
    await signIn(second, 'editor@example.test');
    await second.goto(page.url());
    await field(page, 'Name').fill('Browser renamed');
    await field(second, 'Description').fill('Concurrent description');
    await second.getByRole('button', { name: 'Save' }).click();
    await expect(second).toHaveURL(list);
    await expect(row(second, 'Browser example')).toBeVisible();
  } finally {
    await secondSession.close();
  }

  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('heading', { name: 'Record changed' })).toBeVisible();
  await expect(page).toHaveURL(editURL + selection);
  await expect(field(page, 'Name')).toHaveValue('Browser renamed');
  await page.getByRole('button', { name: 'Apply my changes' }).click();
  await expect(page).toHaveURL(list);
  await expect(row(page, 'Browser renamed')).toBeVisible();
  await expect(toast(page, 'success', 'Record updated.')).toHaveCount(1);
  expect(updates.map(update => update.values)).toEqual([{ name: 'Browser renamed' }, { name: 'Browser renamed' }]);
  await row(page, 'Browser renamed').getByRole('link', { name: 'Edit' }).click();
  await expect(field(page, 'Description')).toHaveValue('Concurrent description');

  const recordURL = new URL(page.url()).pathname.replace(/\/edit$/, '');
  await page.reload();
  const initial = JSON.parse(await page.locator('script[data-page]').first().textContent()).props.record;
  expect((await page.request.patch(recordURL, {
    headers: await panelHeaders(page), data: { values: { description: 'A later change' }, revision: initial.revision },
  })).ok()).toBeTruthy();
  await page.getByRole('button', { name: 'Delete', exact: true }).click();
  await deleteDialog(page, 'Browser renamed').getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Record changed' })).toBeVisible();
  await expect(page.getByRole('cell', { name: 'A later change' })).toBeVisible();
  await page.getByRole('button', { name: 'Delete current record' }).click();
  await expect(deleteDialog(page, 'Browser renamed')).toBeVisible();
  await deleteDialog(page, 'Browser renamed').getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(page).toHaveURL(list);
  await expect(row(page, 'Browser renamed')).toHaveCount(0);
  await expect(toast(page, 'success', 'Record deleted.')).toHaveCount(1);
});

test('external SDK renders custom sidebar, field, and appearance setting', async ({ page }, info) => {
  test.skip(!info.project.name.startsWith('custom-'), 'requires a consumer bundle');
  await signIn(page);
  await page.goto(categoriesURL);
  await expect(page.locator('#flint-sidebar').getByTestId('consumer-sidebar')).toHaveText('Consumer navigation');
  await page.getByRole('button', { name: 'View', exact: true }).first().click();
  const detail = page.getByRole('dialog', { name: 'View record' });
  const customDetail = detail.getByTestId('consumer-category-detail');
  await expect(customDetail).toBeVisible();
  await expect(customDetail).toHaveAttribute('data-record-id', /.+/);
  await expect(detail.locator('dl')).toHaveCount(0);
  await page.mouse.click(2, 2);
  await expect(detail).toBeHidden();
  await page.getByRole('link', { name: 'New record' }).click();
  await expect(page.locator('#flint-sidebar').getByTestId('consumer-sidebar')).toHaveText('Consumer navigation');
  const customField = page.getByTestId('demo-description');
  await expect(customField).toBeVisible();
  await customField.fill('Consumer description');
  await expect(customField).toHaveValue('Consumer description');

  // The SDK can refresh one badge while the same editor holds invalid input.
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  const required = field(page, 'Name').locator('..').getByText(/required/i);
  await expect(required).toBeVisible();
  await page.route('**/admin/categories/create', async route => {
    expect(route.request().headers()['x-inertia-partial-data']).toBe('navigationBadges');
    const response = await route.fetch();
    const data = await response.json();
    expect(data.props).not.toHaveProperty('resource');
    // Simulate the count changing while the host catalog remains read-only.
    data.props.navigationBadges['flint.resource.demo-products'].count = 14;
    await fulfillModified(route, response, { json: data });
  }, { times: 1 });
  const refresh = page.getByRole('button', { name: /Refresh products/ });
  await refresh.click();
  await expect(refresh).toHaveText('Refresh products (14)');
  await expect(customField).toHaveValue('Consumer description');
  await expect(required).toBeVisible();

  const account = page.locator('.flint-account');
  const settingsLink = account.getByRole('link', { name: 'Settings', exact: true });
  const discard = page.getByRole('dialog', { name: 'Discard unsaved changes?' });
  await account.locator('summary').click();
  await settingsLink.click();
  await discard.getByRole('button', { name: 'Cancel', exact: true }).click();
  await expect(customField).toHaveValue('Consumer description');
  if (!await settingsLink.isVisible()) await account.locator('summary').click();
  await settingsLink.click();
  await discard.getByRole('button', { name: 'Discard changes' }).click();
  await expect(page).toHaveURL(/\/admin\/settings\/interface$/);
  const settings = page.getByRole('navigation', { name: 'Settings' });
  await settings.getByRole('link', { name: 'Project appearance' }).click();
  await expect(page.getByTestId('consumer-appearance')).toHaveText('Custom control for Project appearance');
  await expect(page.getByRole('group', { name: 'Project palette' })).toHaveCount(0);
});

async function panelHeaders(page) {
  const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
  return { Accept: 'application/json', 'X-CSRF-TOKEN': token };
}

test('opens a read-only row and refreshes after a stale table deletion', async ({ page }) => {
  await signIn(page);
  await page.goto(categoriesURL);
  const headers = await panelHeaders(page);
  const name = 'Table conflict fixture';
  expect((await page.request.post(categoriesURL, {
    headers, data: { values: { name, description: 'Before update', enabled: true } },
  })).ok()).toBeTruthy();
  await page.getByRole('button', { name: 'Refresh', exact: true }).click();
  const record = row(page, name);
  const view = record.getByRole('button', { name: 'View', exact: true });
  await view.press('Enter');
  const detail = page.getByRole('dialog', { name: 'View record' });
  await expect(detail.getByText(name)).toBeVisible();
  await expect(detail.getByText('Before update')).toBeVisible();
  await detail.getByText('Before update').click();
  await expect(detail).toBeVisible();
  await page.mouse.click(2, 2);
  await expect(detail).toBeHidden();
  await expect(view).toBeFocused();
  await view.press('Enter');
  await expect(detail).toBeVisible();
  // Reopen synchronously, before the browser delivers the previous close event.
  await view.evaluate(trigger => new Promise(resolve => {
    const dialog = document.querySelector('dialog.flint-record-detail[open]');
    dialog.addEventListener('close', () => requestAnimationFrame(() => resolve()), { once: true });
    dialog.close();
    trigger.click();
  }));
  await expect(detail.getByText('Before update')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(detail).toBeHidden();
  await expect(view).toBeFocused();
  await expect(row(page, 'Restricted').getByRole('button', { name: 'Delete', exact: true })).toHaveCount(0);

  await page.goto(categoriesURL + '?filter.name=' + encodeURIComponent(name));
  const { props } = JSON.parse(await page.locator('script[data-page]').first().textContent());
  const [current] = props.rows;
  expect((await page.request.patch(current.deleteUrl, {
    headers, data: { values: { description: 'Concurrent update' }, revision: current.revision },
  })).ok()).toBeTruthy();
  const deleteRow = record.getByRole('button', { name: 'Delete', exact: true });
  let deletes = 0;
  page.on('request', request => { if (request.method() === 'DELETE') deletes++; });
  await deleteRow.click();
  const dialog = deleteDialog(page, name);
  await expect(dialog.getByRole('button', { name: 'Cancel', exact: true })).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(deleteRow).toBeFocused();
  expect(deletes).toBe(0);
  const stale = page.waitForResponse(response => response.request().method() === 'DELETE');
  await deleteRow.click();
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click();
  expect((await stale).status()).toBe(409);
  const warning = 'The record changed. Review it before deleting.';
  await expect(toast(page, 'warning', warning)).toHaveCount(1);
  const comparison = page.getByRole('region', { name: 'Record changed' });
  await expect(comparison.getByRole('cell', { name: 'Before update' })).toBeVisible();
  await expect(comparison.getByRole('cell', { name: 'Concurrent update' })).toBeVisible();
  await expect(record.getByText('Concurrent update')).toBeVisible();
  expect(new URL(page.url()).searchParams.get('filter.name')).toBe(name);
  const deleted = page.waitForResponse(response => response.request().method() === 'DELETE');
  await deleteRow.click();
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click();
  expect((await deleted).ok()).toBeTruthy();
  await expect(record).toHaveCount(0);
  await expect(toast(page, 'success', 'Record deleted.')).toHaveCount(1);
  expect(new URL(page.url()).searchParams.get('filter.name')).toBe(name);
});

test('sorted pagination survives navigation, refresh and deletion on the final page', async ({ page }) => {
  await signIn(page);
  await page.goto(categoriesURL);
  const headers = await panelHeaders(page);
  const name = 'Table pagination fixture';
  for (let index = 0; index < 25; index++) {
    expect((await page.request.post(categoriesURL, { headers, data: { values: { name } } })).ok()).toBeTruthy();
  }
  const params = new URLSearchParams({ sort: '-name', 'filter.name': name });
  await page.goto(categoriesURL + '?' + params);
  await page.getByRole('link', { name: 'New record' }).click();
  await expect(field(page, 'Enabled')).toBeChecked();
  await field(page, 'Enabled').uncheck();
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(field(page, 'Name')).toHaveAccessibleDescription('This field is required.');
  await expect(field(page, 'Enabled')).not.toBeChecked();
  await field(page, 'Name').fill(name);
  const create = page.waitForRequest(request =>
    isFormSubmission(request, 'POST') && new URL(request.url()).pathname === categoriesURL
  );
  await page.getByRole('button', { name: 'Save' }).click();
  expect((await create).postDataJSON().values.enabled).toBe(false);
  const record = row(page, name);
  await expect(record).toHaveCount(25);
  await page.getByRole('link', { name: 'Next', exact: true }).click();
  await expect(record).toHaveCount(1);
  const selection = { 'filter.name': name, sort: '-name', page: '2' };
  await page.goto(categoriesURL + '?' + new URLSearchParams({ ...selection, page: '999' }));
  await expect(page.locator('.flint-list .datagrid-empty[role="status"]')).toContainText('No records on this page.');
  const back = page.getByRole('link', { name: 'Back to results', exact: true });
  await expect(back).toBeVisible();
  const listRequests = '**/admin/categories?*';
  await page.route(listRequests, route => route.fulfill({ status: 503, body: 'unavailable' }), { times: 1 });
  await page.getByRole('button', { name: 'Refresh', exact: true }).click();
  await expect(page.locator('.flint-list-message')).toHaveText('Could not refresh the list.');
  await back.press('Enter');
  await expect(record).toHaveCount(1);
  expect(Object.fromEntries(new URL(page.url()).searchParams)).toEqual(selection);
  const edit = record.getByRole('link', { name: 'Edit' });
  await edit.click();
  await expect(field(page, 'Enabled')).not.toBeChecked();
  await page.getByRole('navigation', { name: 'Breadcrumbs' }).getByRole('link', { name: 'Categories', exact: true }).click();
  await expect(record).toHaveCount(1);
  expect(Object.fromEntries(new URL(page.url()).searchParams)).toEqual(selection);
  await edit.click();
  await field(page, 'Description').fill('Edited on page two');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(record).toContainText('Edited on page two');
  expect(Object.fromEntries(new URL(page.url()).searchParams)).toEqual(selection);
  await page.getByRole('link', { name: 'Previous', exact: true }).click();
  await expect(record).toHaveCount(25);
  await page.getByRole('link', { name: 'Next', exact: true }).click();
  await expect(record).toHaveCount(1);
  expect(new URL(page.url()).searchParams.get('sort')).toBe('-name');
  await expect(page.getByRole('columnheader', { name: 'Name', exact: true })).toHaveAttribute('aria-sort', 'descending');
  await expect(page.getByRole('button', { name: 'Filters 1', exact: true })).toHaveAttribute('aria-expanded', 'false');
  let resumeRefresh;
  const waitForProgress = new Promise(resolve => { resumeRefresh = resolve; });
  await page.route(listRequests, async route => {
    await waitForProgress;
    await route.continue();
  }, { times: 1 });
  const refreshed = page.waitForResponse(response => response.request().method() === 'GET' &&
    response.request().headers()['x-flint-refresh'] === '1');
  try {
    await page.getByRole('button', { name: 'Refresh', exact: true }).click();
    await expect(page.locator('.flint-request-progress')).toBeVisible();
    await expect(toast(page, 'info', 'Data refreshed.')).toHaveCount(0);
  } finally {
    resumeRefresh();
  }
  expect((await refreshed).ok()).toBeTruthy();
  await expect(page.locator('.flint-request-progress')).toBeHidden();
  await expect(record).toHaveCount(1);
  await expect(toast(page, 'info', 'Data refreshed.')).toHaveCount(1);
  await page.locator('.flint-notification[data-type="info"]').getByRole('button', { name: 'Close notification', exact: true }).click();
  expect(new URL(page.url()).searchParams.get('page')).toBe('2');
  expect(new URL(page.url()).searchParams.get('filter.name')).toBe(name);
  expect(new URL(page.url()).searchParams.get('sort')).toBe('-name');
  await record.getByRole('button', { name: 'Delete', exact: true }).click();
  await deleteDialog(page, name).getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(record).toHaveCount(25);
  await expect(toast(page, 'success', 'Record deleted.')).toHaveCount(1);
  await expect(toast(page, 'info', 'Data refreshed.')).toHaveCount(0);
  expect(new URL(page.url()).searchParams.get('page') ?? '1').toBe('1');
  expect(new URL(page.url()).searchParams.get('filter.name')).toBe(name);
  expect(new URL(page.url()).searchParams.get('sort')).toBe('-name');

  // An edit can also remove the only result on page two.
  expect((await page.request.post(categoriesURL, { headers, data: { values: { name } } })).ok()).toBeTruthy();
  await page.goto(categoriesURL + '?' + new URLSearchParams(selection));
  await edit.click();
  await expect(page.getByRole('heading', { name: 'Edit record' })).toBeVisible();
  await field(page, 'Name').fill('Moved out of the selection');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(record).toHaveCount(25);
  await expect(toast(page, 'success', 'Record updated.')).toHaveCount(1);
  expect(new URL(page.url()).searchParams.get('page') ?? '1').toBe('1');
  expect(new URL(page.url()).searchParams.get('filter.name')).toBe(name);
  expect(new URL(page.url()).searchParams.get('sort')).toBe('-name');

  // Another writer can remove the final row while the editor is open.
  const extra = await page.request.post(categoriesURL, { headers, data: { values: { name } } });
  const { recordId } = await extra.json();
  await page.goto(categoriesURL + '?' + new URLSearchParams(selection));
  await edit.click();
  await expect(page.getByRole('heading', { name: 'Edit record' })).toBeVisible();
  const target = categoriesURL + '/' + recordId;
  expect(new URL(page.url()).pathname).toBe(target + '/edit');
  expect((await page.request.delete(target, { headers, data: { revision: '1' } })).ok()).toBeTruthy();
  await page.getByRole('navigation', { name: 'Breadcrumbs' }).getByRole('link', { name: 'Categories', exact: true }).click();
  await expect(record).toHaveCount(25);
  expect(new URL(page.url()).searchParams.get('page') ?? '1').toBe('1');
  expect(new URL(page.url()).searchParams.get('filter.name')).toBe(name);
});

test('reports successful table deletion if the automatic reload fails', async ({ page }) => {
  await signIn(page);
  await page.goto(categoriesURL);
  const name = 'Delete then reload fixture';
  expect((await page.request.post(categoriesURL, {
    headers: await panelHeaders(page), data: { values: { name } },
  })).ok()).toBeTruthy();
  await page.goto(categoriesURL + '?filter.name=' + encodeURIComponent(name));
  const record = row(page, name);
  await expect(record).toHaveCount(1);
  const listRequests = '**/admin/categories?*';
  await page.route(listRequests, route => {
    if (route.request().method() !== 'GET') return route.continue();
    return route.fulfill({ status: 503, contentType: 'text/html', body: '<h1>raw upstream error</h1>' });
  });

  await record.getByRole('button', { name: 'Delete', exact: true }).click();
  await deleteDialog(page, name).getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(toast(page, 'warning', 'Record deleted. Could not refresh the list.')).toHaveCount(1);
  await expect(record.getByRole('button', { name: 'Delete', exact: true })).toBeDisabled();
  await expect(page.getByText('raw upstream error')).toHaveCount(0);
  await expect(toast(page, 'info', 'Data refreshed.')).toHaveCount(0);

  await page.unroute(listRequests);
  await page.getByRole('button', { name: 'Refresh', exact: true }).click();
  await expect(toast(page, 'info', 'Data refreshed.')).toHaveCount(1);
  await expect(record).toHaveCount(0);
});

test('annotation counts Unicode and rejects strict overflow without losing the draft', async ({ page }) => {
  await signIn(page);
  await page.goto(categoriesURL);
  await page.getByRole('link', { name: 'New record' }).click();
  const name = field(page, 'Name');
  const summary = field(page, 'Description');
  await expect(name).toHaveAttribute('placeholder', 'Enter a category name');
  await expect(summary).toHaveAttribute('placeholder', 'Describe the category briefly');
  await expect(page.locator('.flint-length')).toHaveText('300 left · Limit 300');
  await name.fill('я'.repeat(254) + '🪶');
  await name.press('End');
  await name.press('a');
  await expect(name).toHaveValue('я'.repeat(254) + '🪶');
  await expect(page.getByText('Text rejected. Limit 255.')).toBeVisible();
  await name.press('Backspace');
  await expect(page.getByText('Text rejected. Limit 255.')).toHaveCount(0);
  await summary.fill('🪶'.repeat(300) + 'я');
  await expect(summary).toHaveValue('🪶'.repeat(300) + 'я');
  await expect(page.locator('.flint-length')).toContainText('Shorten by 1 · Limit 300');
  await expect(summary).toHaveAttribute('aria-invalid', 'true');
  await summary.fill('я🪶a');
  await expect(page.locator('.flint-length')).toHaveText('297 left · Limit 300');
  await page.locator('.flint-field-tip').first().focus();
  const help = page.getByRole('tooltip').filter({ hasText: 'Shown in the catalog' });
  await expect(help).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(help).toBeHidden();
});

test('Go field help is plain text and dismisses on Escape or outside touch', async ({ page }) => {
  await signIn(page);
  await page.goto(categoriesURL);
  const heading = page.getByRole('columnheader', { name: 'Name' }).first();
  await expect(heading).toHaveAttribute('data-flint-tooltip', 'Shown in the catalog');
  const tip = page.getByRole('tooltip');
  await heading.hover();
  await expect(tip).toHaveText('Shown in the catalog');
  await page.keyboard.press('Escape');
  await expect(tip).toHaveCount(0);

  // Simulate an annotation containing literal markup and an existing description.
  await page.locator('td[data-flint-tooltip="Shown in the catalog"]').first().evaluate(node => {
    node.setAttribute('aria-describedby', 'existing-description');
    node.dataset.flintTooltip = '<em>Keep as text</em>';
  });
  const cell = page.locator('td[aria-describedby~="existing-description"]');
  await cell.focus();
  await expect(tip).toHaveText('<em>Keep as text</em>');
  await expect(tip.locator('em')).toHaveCount(0);
  await expect(cell).toHaveAttribute('aria-describedby', /existing-description flint-shell-help/);
  await page.keyboard.press('Escape');
  await expect(cell).toHaveAttribute('aria-describedby', 'existing-description');
  await cell.dispatchEvent('pointerdown', { pointerType: 'touch' });
  await cell.dispatchEvent('pointerout', { pointerType: 'touch' });
  await expect(tip).toBeVisible();
  await page.locator('body').dispatchEvent('pointerdown', { pointerType: 'touch' });
  await expect(tip).toHaveCount(0);
  await page.mouse.move(0, 0);
  const port = page.locator('.datagrid-scroll').filter({ has: cell });
  await port.evaluate(el => {
    el.style.maxHeight = '150px';
    el.style.overflow = 'auto';
    // Keep enough room to scroll past the last cell even with one fixture row.
    el.querySelector('table').style.marginBottom = '350px';
  });
  await cell.focus();
  await cell.dispatchEvent('pointerdown', { pointerType: 'touch' });
  await expect(tip).toBeVisible();
  await port.evaluate(el => { el.scrollTop = el.scrollHeight; });
  await expect.poll(() => cell.evaluate(el =>
    el.getBoundingClientRect().bottom <= el.closest('.datagrid-scroll').getBoundingClientRect().top)).toBe(true);
  await expect(tip).toHaveCount(0);
});
