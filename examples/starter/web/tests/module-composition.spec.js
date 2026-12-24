import { expect, test } from '@playwright/test';

import { signIn } from './support.js';

const panel = '/office';
const review = panel + '/change-approvals';

test('external module composition: replace landing, extend Settings, approve a scoped record', async ({ page, browser, baseURL }) => {
  test.skip(process.env.FLINT_TEST_MODULE_COMPOSITION !== '1', 'Requires the generated external starter consumer');

  expect((await page.request.get('/healthz')).status()).toBe(204);

  await page.goto(review);
  await expect(page).toHaveURL(/\/login$/);
  await signIn(page);
  await page.getByRole('link', { name: 'Open Flint admin' }).click();
  await expect(page).toHaveURL(panel);
  const inbox = page.getByRole('link', { name: 'Owner review inbox', exact: true });
  await expect(inbox).toHaveAttribute('href', review);
  if (process.env.FLINT_TEST_CUSTOM_FIELDDIR) {
    await expect(page.locator('[data-consumer-slot="Approval dashboard banner"]')).toBeVisible();
    await expect(page.locator('[data-consumer-widget="approval-summary"]')).toContainText('Locked categories awaiting review');
  }
  const searchRes = await page.request.get(panel + '/search/items?q=check', { headers: { Accept: 'application/json' } });
  expect(searchRes.status()).toBe(200);
  expect(await searchRes.json()).toEqual({
    items: [expect.objectContaining({ title: 'Approval checklist', url: review, group: 'Approvals' })],
  });
  await page.getByRole('link', { name: 'Settings', exact: true }).first().click();
  const accessReview = page.getByRole('link', { name: 'Catalog access review', exact: true });
  await expect(accessReview).toHaveAttribute('href', review);
  await expect(page.locator('.flint-settings-group').filter({ has: accessReview })).toContainText('Project settings');
  await accessReview.click();
  await expect(page).toHaveURL(review);
  await expect(page.getByRole('heading', { name: 'Change approvals' })).toBeVisible();
  await expect(page.getByRole('row').filter({ hasText: 'Office' })).toHaveCount(0);
  await expect(page.getByRole('row').filter({ hasText: 'Other team' })).toHaveCount(0);

  const item = page.getByRole('row').filter({ hasText: 'Restricted' });
  await expect(page.getByRole('columnheader', { name: 'Category number' })).toHaveCount(0);
  await expect(page.getByRole('columnheader', { name: 'Review notes' })).toBeVisible();
  if (process.env.FLINT_TEST_CUSTOM_FIELDDIR) {
    await expect(page.locator('[data-consumer-slot="Review index banner"]')).toContainText('resource:change-approvals');
    await expect(page.locator('[data-consumer-slot="Review header action"]')).toContainText('resource:change-approvals');
  }
  await item.getByRole('button', { name: 'View', exact: true }).click();
  const detail = page.getByRole('dialog', { name: 'View record' });
  await expect(detail.getByText('Category number')).toBeVisible();
  await expect(detail.getByText('Review notes')).toBeVisible();
  if (process.env.FLINT_TEST_CUSTOM_FIELDDIR) {
    await expect(detail.locator('[data-consumer-slot="Review detail panel"]')).toContainText('record:');
  }
  await expect(detail.getByText('Approved')).toHaveCount(0);
  await page.keyboard.press('Escape');
  await item.getByRole('button', { name: 'Row actions' }).click();
  await item.getByRole('button', { name: 'Approve category' }).click();
  await expect(item.getByRole('button', { name: 'Row actions' })).toHaveCount(0);
  await item.getByRole('link', { name: /edit/i }).click();
  await expect(page).toHaveURL(/\/change-approvals\/\d+\/edit$/);
  const edit = new URL(page.url()).pathname;
  if (process.env.FLINT_TEST_CUSTOM_FIELDDIR) {
    await expect(page.locator('.flint-form-aside [data-consumer-slot="Review form aside"]')).toContainText('mode:edit');
    await page.getByTestId('demo-description').fill('Checked by the review team');
  }
  await expect(page.getByRole('checkbox', { name: 'Approved' })).toBeChecked();
  await page.getByRole('checkbox', { name: 'Approved' }).uncheck();
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(review);
  await page.goto(edit);
  await expect(page.getByRole('checkbox', { name: 'Approved' })).not.toBeChecked();
  if (process.env.FLINT_TEST_CUSTOM_FIELDDIR) {
    await expect(page.getByTestId('demo-description')).toHaveValue('Checked by the review team');
  }

  const editor = await browser.newContext({ baseURL });
  try {
    const denied = await editor.newPage();
    await signIn(denied, 'editor@example.test');
    await denied.goto(panel);
    await expect(denied.getByRole('link', { name: 'Owner review inbox', exact: true })).toHaveCount(0);
    if (process.env.FLINT_TEST_CUSTOM_FIELDDIR) {
      await expect(denied.locator('[data-consumer-slot="Approval dashboard banner"]')).toHaveCount(0);
      await expect(denied.locator('[data-consumer-widget="approval-summary"]')).toHaveCount(0);
      const token = await denied.locator('meta[name="csrf-token"]').getAttribute('content');
      expect((await denied.request.get(panel + '/training-desk')).status()).toBe(403);
      for (const operation of ['preview', 'publish']) {
        const response = await denied.request.post(panel + '/training-desk/1/' + operation, {
          headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token }, data: {},
        });
        expect(response.status()).toBe(403);
      }
    }
    const deniedSearch = await denied.request.get(panel + '/search/items?q=check', { headers: { Accept: 'application/json' } });
    expect(deniedSearch.status()).toBe(200);
    expect(await deniedSearch.json()).toEqual({ items: [] });
    await denied.goto(panel + '/settings');
    await expect(denied.getByRole('link', { name: 'Catalog access review', exact: true })).toHaveCount(0);
    expect((await denied.goto(review)).status()).toBe(403);
    expect((await denied.goto(edit)).status()).toBe(403);
    expect((await denied.goto(panel + '/training-sessions/create')).status()).toBe(403);
    if (process.env.FLINT_TEST_CUSTOM_FIELDDIR) {
      expect((await denied.request.get(panel + '/training-instructors?id=1')).status()).toBe(403);
      expect((await denied.request.get(panel + '/session-title/1')).status()).toBe(403);
    }
  } finally {
    await editor.close();
  }
});

if (process.env.FLINT_TEST_MODULE_COMPOSITION === '1') {
  const sessions = panel + '/training-sessions';

  async function createSession(page, title) {
    await signIn(page);
    await page.goto(sessions + '/create');
    await page.getByRole('textbox', { name: 'Session title', exact: true }).fill(title);
    if (process.env.FLINT_TEST_CUSTOM_FIELDDIR) {
      await expect(page.getByRole('textbox', { name: 'Directions' })).toHaveAttribute('data-testid', 'demo-description');
    }
    await page.getByRole('combobox', { name: 'Campus' }).fill('Down');
    await page.getByRole('option', { name: 'Downtown' }).click();
    const instructors = page.getByRole('combobox', { name: 'Instructors' });
    await instructors.fill('Jordan');
    await page.getByRole('option', { name: 'Jordan Bell' }).click();
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page).toHaveURL(sessions);
    return page.getByRole('row').filter({ hasText: title });
  }

  test('external module composition: detect a links-only conflict in a second database', async ({ page, context }) => {
    const row = await createSession(page, 'Typography');
    const save = page.getByRole('button', { name: 'Save all changes', exact: true });
    const sessionTitle = page.getByRole('textbox', { name: 'Session title', exact: true });
    await row.getByRole('link', { name: 'Edit', exact: true }).click();
    const remove = page.getByRole('button', { name: 'Remove Jordan Bell' });
    await expect(remove).toBeVisible();
    const stale = await context.newPage();
    try {
      await stale.goto(page.url());
      const title = stale.getByRole('textbox', { name: 'Session title', exact: true });
      await title.fill('Typography for designers');
      await remove.click();
      await save.click();
      await expect(page).toHaveURL(sessions);
      await stale.getByRole('button', { name: 'Save all changes', exact: true }).click();
      await expect(stale.getByText('Reopen the record to edit the latest version.')).toBeVisible();
      await expect(stale.getByRole('button', { name: 'Apply my changes' })).toHaveCount(0);
      await expect(title).toHaveValue('Typography for designers');
    } finally {
      await stale.close();
    }
    await row.getByRole('link', { name: 'Edit', exact: true }).click();
    await expect(sessionTitle).toHaveValue('Typography');
    await expect(remove).toHaveCount(0);
  });

  if (process.env.FLINT_TEST_CUSTOM_FIELDDIR) {
    test('external module composition: edit two sections and publish a session from a personal grid', async ({ page, context }) => {
      await createSession(page, 'Layout basics');
      await page.goto(panel + '/training-desk');
      const width = page.getByRole('separator', { name: 'Resize Title' });
      const original = await width.getAttribute('aria-valuenow');
      await width.press('ArrowRight');
      await expect(width).toHaveAttribute('aria-valuenow', /^[0-9]+$/);
      const savedWidth = await width.getAttribute('aria-valuenow');
      expect(savedWidth).not.toBe(original);
      await page.getByRole('button', { name: 'Save schedule layout' }).click();
      await expect(page.getByText('Schedule layout saved.', { exact: true })).toBeVisible();
      await page.reload();
      await expect(width).toHaveAttribute('aria-valuenow', savedWidth);

      const grid = page.getByRole('table', { name: 'Schedule' });
      await grid.getByRole('row').filter({ hasText: 'Layout basics' }).getByRole('link', { name: 'Edit' }).click();
      const title = page.getByRole('textbox', { name: 'Session title' });
      const room = page.getByRole('textbox', { name: 'Room' });
      const directions = page.getByRole('textbox', { name: 'Directions' });
      const capacity = page.getByRole('textbox', { name: 'Capacity' });
      const projector = page.getByRole('checkbox', { name: 'Projector' });
      const seating = page.getByRole('combobox', { name: 'Seating' });
      const saveTitle = page.getByRole('button', { name: 'Save title' });
      await expect(title).toHaveValue('Layout basics');
      await expect(title).toHaveAttribute('aria-required', 'true');
      await expect(directions).toHaveAttribute('data-testid', 'demo-description');
      await expect(capacity).toHaveAttribute('inputmode', 'numeric');
      await expect(capacity).toHaveValue('20');
      await expect(projector).not.toBeChecked();
      await expect(seating).toHaveValue('rows');
      const selected = page.url();
      await title.fill('');
      await room.fill('Studio 2');
      await directions.fill('Use the side entrance');
      await capacity.fill('32');
      await projector.check();
      await seating.selectOption({ label: 'Circle' });
      const invalid = page.waitForResponse(result => result.url().endsWith('/sections/heading'));
      await saveTitle.click();
      expect((await invalid).status()).toBe(422);
      await expect(title).toHaveAttribute('aria-invalid', 'true');
      await expect(title).toBeFocused();
      await title.fill('Responsive layouts');
      await page.evaluate(() => history.back());
      const discard = page.getByRole('dialog', { name: 'Discard unsaved changes?' });
      await discard.getByRole('button', { name: 'Cancel' }).click();
      await expect(page).toHaveURL(selected);
      await expect(title).toHaveValue('Responsive layouts');
      await expect(room).toHaveValue('Studio 2');

      const other = await context.newPage();
      try {
        await other.goto(selected);
        await other.getByRole('textbox', { name: 'Session title' }).fill('Changed elsewhere');
        await other.getByRole('button', { name: 'Save title' }).click();
        await expect(other.getByRole('table', { name: 'Schedule' })).toContainText('Changed elsewhere');
      } finally {
        await other.close();
      }
      const conflict = page.waitForResponse(result => result.url().endsWith('/sections/heading'));
      await saveTitle.click();
      expect((await conflict).status()).toBe(409);
      const comparison = page.getByRole('alert').filter({ hasText: 'Section changed' });
      await expect(comparison.getByRole('cell')).toHaveText(['Changed elsewhere', 'Responsive layouts']);
      await comparison.getByRole('button', { name: 'Keep my changes' }).click();
      await expect(comparison).toHaveCount(0);
      await expect(grid).toContainText('Changed elsewhere');
      await expect(title).toHaveValue('Responsive layouts');
      await saveTitle.click();
      await expect(grid).toContainText('Responsive layouts');
      await expect(room).toHaveValue('Studio 2');
      const preview = page.getByRole('button', { name: 'Preview publication' });
      const confirm = page.getByRole('button', { name: 'Confirm publication' });
      await preview.click();
      await expect(page.getByText('Publish Responsive layouts?', { exact: true })).toBeVisible();
      const venue = page.waitForRequest(request => request.url().endsWith('/sections/venue') && request.method() === 'PATCH');
      await page.getByRole('button', { name: 'Save room' }).click();
      expect((await venue).postDataJSON().values).toEqual({
        room: 'Studio 2', directions: 'Use the side entrance', capacity: '32', projector: true, seating: 'circle',
      });
      await expect(grid).toContainText('Studio 2');
      const stale = page.waitForResponse(result => result.url().endsWith('/publish'));
      await confirm.click();
      expect((await stale).status()).toBe(409);
      await expect(page.getByText('Session changed. Preview again.', { exact: true })).toBeVisible();
      const row = grid.getByRole('row').filter({ hasText: 'Responsive layouts' });
      await expect(row).toContainText('Draft');
      await preview.click();
      await confirm.click();
      await expect(row).toContainText('Published');
      await page.reload();
      await expect(row).toContainText('Published');
      await expect(room).toHaveValue('Studio 2');
      await expect(directions).toHaveValue('Use the side entrance');
      await expect(capacity).toHaveValue('32');
      await expect(projector).toBeChecked();
      await expect(seating).toHaveValue('circle');
    });

    test('external module composition: rename a session with the packaged section API', async ({ page, context }) => {
      const row = await createSession(page, 'Design systems');
      const edit = await row.getByRole('link', { name: 'Edit', exact: true }).getAttribute('href');
      await row.getByRole('link', { name: 'Design systems' }).click();
      await expect(page).toHaveURL(/\/office\/session-title\/\d+$/);
      const input = tab => tab.getByRole('textbox', { name: 'Session title' });
      const save = tab => tab.getByRole('button', { name: 'Save title' });
      await expect(input(page)).toHaveValue('Design systems');
      const other = await context.newPage();
      try {
        // Change the membership after the title snapshot was issued.
        await other.goto(edit);
        await other.getByRole('button', { name: 'Remove Jordan Bell' }).click();
        await other.getByRole('button', { name: 'Save all changes', exact: true }).click();
        await expect(other).toHaveURL(sessions);
        await other.goto(page.url());
        await expect(input(other)).toHaveValue('Design systems');

        const error = page.locator('.flint-field-error');
        await input(page).fill('');
        await save(page).click();
        await expect(error).toBeVisible();
        await input(page).fill('Corrected title');
        await expect(error).toHaveCount(0);

        // Hold the real validation response until a new draft exists.
        const validated = Promise.withResolvers();
        const release = Promise.withResolvers();
        await page.route('**/sections/heading', async route => {
          const response = await route.fetch();
          validated.resolve(response.status());
          await release.promise;
          await route.fulfill({ response });
        }, { times: 1 });
        const writes = [];
        page.on('request', request => {
          if (request.method() === 'PATCH') writes.push(request);
        });
        await input(page).fill('');
        await save(page).click();
        try {
          expect(await validated.promise).toBe(422);
          await expect(save(page)).toBeDisabled();
          await input(page).fill('Library design');
        } finally {
          release.resolve();
        }
        await expect(save(page)).toBeEnabled();
        await expect(input(page)).toHaveValue('Library design');
        await expect(error).toHaveCount(0);
        await save(page).click();
        await expect(page.getByText('Session title saved.', { exact: true })).toBeVisible();
        expect(writes).toHaveLength(2);
        expect(writes[1].url()).toMatch(/\/office\/training-sessions\/\d+\/sections\/heading$/);
        expect(writes[1].postDataJSON()).toEqual({ snapshot: expect.any(String), values: { title: 'Library design' } });

        await input(other).fill('Design patterns');
        await save(other).click();
        await expect(other.getByText('Current title: Library design')).toBeVisible();
        await expect(input(other)).toHaveValue('Design patterns');
        await other.getByRole('button', { name: 'Keep my draft' }).click();
        await expect(save(other)).toBeEnabled();
        await save(other).click();
        await expect(other.getByText('Session title saved.', { exact: true })).toBeVisible();

        await input(page).fill('Design basics');
        await save(page).click();
        await page.getByRole('button', { name: 'Use current title' }).click();
        await expect(input(page)).toHaveValue('Design patterns');
        await expect(save(page)).toBeDisabled();
        expect(writes).toHaveLength(3);
        await page.getByRole('link', { name: 'Back to sessions' }).click();
        await expect(page).toHaveURL(sessions);
        await page.goto(edit);
        await expect(input(page)).toHaveValue('Design patterns');
        await expect(page.getByRole('button', { name: 'Remove Jordan Bell' })).toHaveCount(0);
      } finally {
        await other.close();
      }
    });

    test('external module composition: shortlist instructors in a standalone SDK picker', async ({ page }) => {
      await signIn(page);
      await page.goto(panel + '/training-planner');
      const picker = page.getByRole('combobox', { name: 'Shortlist' });
      const remove = page.getByRole('button', { name: 'Remove Jordan Bell' });
      await expect(remove).toBeVisible();
      await picker.fill('Ari');
      await expect(page.getByRole('option', { name: 'Ari Fox' })).toBeVisible();
      await picker.press('ArrowDown');
      await picker.press('Enter');
      await expect(page.getByRole('button', { name: 'Remove Ari Fox' })).toBeVisible();
      await remove.click();
      await expect(remove).toHaveCount(0);
      await expect(picker).toBeFocused();
    });
  }
}
