import { openLanguageMenu } from './settings-navigation.js';
import { expect } from '@playwright/test';
import { fulfillModified } from './support.js';

// The independent starter registers only access.manage and appearance.update. Exercise the
// honest multi-action client view with a larger read fixture, without submitting mock rights.
async function checkGroupedPicker(page, roles, info) {
  await page.route('**/admin/access', async route => {
    const response = await route.fetch();
    const data = await response.json();
    const extra = ['list', 'create', 'update', 'delete'].map(action => 'resource.categories.' + action);
    await fulfillModified(route, response, { json: { ...data, permissions: [...data.permissions, ...extra],
      registeredPermissions: [...data.registeredPermissions, ...extra] } });
  }, { times: 1 });
  await page.getByRole('button', { name: 'Refresh', exact: true }).click();
  await roles.getByRole('button', { name: 'Create role', exact: true }).click();
  const group = roles.getByRole('checkbox', { name: 'Resource: Categories', exact: true });
  const list = roles.getByRole('checkbox', { name: /resource\.categories\.list$/ });
  await expect(group).not.toBeChecked();
  await list.check();
  await expect(group).toHaveJSProperty('indeterminate', true);
  await group.press('Space');
  await expect(group).toBeChecked();
  await group.press('Space');
  await expect(list).not.toBeChecked();
  await list.check();
  await roles.getByRole('checkbox', { name: /appearance\.update$/ }).check();
  await expect(roles.getByText('1 of 4 selected')).toBeVisible();

  const picker = roles.getByRole('group', { name: 'Permissions', exact: true });
  await picker.evaluate(element => element.scrollIntoView({ block: 'center' }));
  const mobile = info.outputPath('mobile-permission-picker.png');
  await picker.screenshot({ path: mobile });
  await info.attach('mobile-permission-picker', { path: mobile, contentType: 'image/png' });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.setViewportSize({ width: 1280, height: 800 });
  await picker.evaluate(element => element.scrollIntoView({ block: 'center' }));
  const desktop = info.outputPath('desktop-permission-picker.png');
  await picker.screenshot({ path: desktop });
  await info.attach('desktop-permission-picker', { path: desktop, contentType: 'image/png' });
  await page.setViewportSize({ width: 390, height: 844 });

  const search = roles.getByRole('searchbox', { name: 'Find a permission' });
  await roles.getByLabel('Role ID').fill('picker-preview');
  await roles.getByLabel('Role name').fill('Picker preview');
  // Capture any unintended submission locally; a search must never commit a role.
  await search.evaluate(input => {
    input.form.dataset.submitted = 'no';
    input.form.addEventListener('submit', event => {
      event.preventDefault();
      event.stopImmediatePropagation();
      input.form.dataset.submitted = 'yes';
    }, { capture: true });
  });
  await search.fill('resource.categories.update');
  await search.press('Enter');
  await expect(roles.locator('form')).toHaveAttribute('data-submitted', 'no');
  await expect(group).toBeDisabled(); // never select unseen permissions as a side effect of filtering
  await expect(list).toHaveCount(0);
  await search.fill('no-such-permission');
  await expect(roles.getByText('No matching permissions. Your selection is unchanged.')).toBeVisible();
  expect(await roles.locator('form').evaluate(form => new FormData(form).getAll('permission').sort()))
    .toEqual(['appearance.update', 'resource.categories.list']);
  await roles.getByRole('button', { name: 'Cancel', exact: true }).click();
  await expect(roles.getByRole('button', { name: 'Create role', exact: true })).toBeFocused();
  await page.reload(); // after the fixture all mutations below go to the actual local catalogue
}

async function checkInactivePermissions(page, roles, row, id) {
  const inactive = 'resource.categories.update';
  await page.route('**/admin/access', async route => {
    const response = await route.fetch();
    const data = await response.json();
    const saved = data.snapshot.roles.map(role => role.id === id
      ? { ...role, permissions: [...role.permissions, inactive] }
      : role);
    await fulfillModified(route, response, { json: { ...data, snapshot: { ...data.snapshot, roles: saved } } });
  }, { times: 1 });
  await page.getByRole('button', { name: 'Refresh', exact: true }).click();
  await row.getByRole('button', { name: 'Edit', exact: true }).click();
  const available = roles.getByRole('group', { name: 'Permissions', exact: true });
  await expect(available.getByRole('checkbox', { name: /resource\.categories\.update$/ })).toHaveCount(0);
  const revoke = roles.getByRole('group', { name: 'Inactive permissions', exact: true })
    .getByRole('checkbox', { name: /Remove from role.*resource\.categories\.update/ });
  await expect(revoke).toBeVisible();
  await expect(row.getByLabel('Role name')).toBeVisible();
  await expect(revoke).not.toBeChecked();
  const removals = () => revoke.evaluate(input => new FormData(input.form).getAll('removeDormantPermission'));
  expect(await removals()).toEqual([]);
  await revoke.check();
  expect(await removals()).toEqual([inactive]);
  await roles.getByRole('button', { name: 'Cancel', exact: true }).click();
  await expect(row.getByRole('button', { name: 'Edit', exact: true })).toBeFocused();
  await page.reload(); // no fixture grant is ever submitted
}

export async function checkAccessRoles(page, info) {
  await page.goto('/admin/access');
  const roles = page.getByRole('region', { name: 'Roles', exact: true });
  const tabs = page.getByRole('tablist', { name: 'Access sections' });
  const rolesTab = tabs.getByRole('tab', { name: 'Roles', exact: true });
  const membersTab = tabs.getByRole('tab', { name: 'Members', exact: true });
  const assignmentsTab = tabs.getByRole('tab', { name: 'Assignments', exact: true });
  await expect(rolesTab).toHaveAttribute('aria-selected', 'true');
  await rolesTab.focus();
  await rolesTab.press('ArrowRight');
  await expect(membersTab).toBeFocused();
  await expect(roles).toBeHidden();
  const members = page.getByRole('region', { name: 'Members', exact: true });
  await expect(members.getByText('Owner', { exact: true })).toBeVisible();
  const help = members.locator('summary[aria-label="Help: Member namespace"]');
  await help.press('Enter');
  await expect(members.getByText(/such as flint-admin/)).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize().width);
  await help.click();
  await members.getByRole('button', { name: 'Remove membership' }).click();
  const confirmation = page.getByRole('dialog');
  await expect(confirmation.getByText(/The account is not deleted/)).toBeVisible();
  await confirmation.getByRole('button', { name: 'Cancel' }).click();
  await membersTab.press('Home');
  await expect(rolesTab).toBeFocused();
  await checkGroupedPicker(page, roles, info);

  const id = 'appearance-editor';
  const row = roles.getByRole('listitem').filter({ has: page.getByText(id, { exact: true }) });
  const save = roles.getByRole('button', { name: 'Save', exact: true });
  const create = roles.getByRole('button', { name: 'Create role', exact: true });
  await create.click();
  await expect(roles.getByLabel('Role ID')).toBeFocused();
  await roles.getByLabel('Role ID').fill(id);
  await roles.getByLabel('Role name').fill('Appearance editor');
  await roles.getByRole('checkbox', { name: /appearance\.update$/ }).check();
  // Saving even with no search matches must keep the explicitly chosen permission.
  await roles.getByRole('searchbox', { name: 'Find a permission' }).fill('no-such-permission');
  await save.click();
  await expect(row).toContainText('Appearance editor');
  await row.locator('summary').click();
  await expect(row.getByText('Appearance', { exact: true })).toBeVisible();
  await expect(row.getByText('appearance.update')).toBeVisible();
  const refresh = page.getByRole('button', { name: 'Refresh', exact: true });
  const discard = page.getByRole('dialog', { name: 'Discard unsaved changes?' });
  await row.getByRole('button', { name: 'Edit', exact: true }).click();
  await roles.getByLabel('Role name').fill('Keep this draft');
  await row.getByRole('link', { name: 'Assignments 0 for Appearance editor' }).press('Enter');
  await expect(assignmentsTab).toBeFocused();
  await refresh.click();
  await discard.getByRole('button', { name: 'Cancel' }).click();
  await rolesTab.click();
  await expect(roles.getByLabel('Role name')).toHaveValue('Keep this draft');
  await refresh.click();
  await discard.getByRole('button', { name: 'Discard changes' }).click();
  await expect(roles.getByLabel('Role name')).toHaveCount(0);
  await expect(row).toContainText('Appearance editor');

  await create.click();
  await roles.getByLabel('Role ID').fill(id);
  await roles.getByLabel('Role name').fill('Another editor');
  await save.click();
  await expect(page.getByRole('alert')).toHaveText('A role with this ID already exists.');
  await expect(row).toContainText('Appearance editor');
  await expect(row).toContainText('appearance.update');
  await expect(roles.getByLabel('Role ID')).toHaveValue(id);
  await expect(roles.getByLabel('Role name')).toHaveValue('Another editor');

  await row.getByRole('button', { name: 'Edit', exact: true }).click();
  await discard.getByRole('button', { name: 'Discard changes' }).click();
  await expect(roles.getByLabel('Role ID')).toHaveAttribute('readonly', '');
  await expect(roles.getByLabel('Role name')).toBeFocused();
  await roles.getByLabel('Role name').fill('Renamed editor');
  await expect(row.getByRole('button', { name: 'Edit', exact: true })).toBeDisabled();
  await save.click();
  await expect(row).toContainText('Renamed editor');
  await expect(row).toContainText('appearance.update');
  await checkInactivePermissions(page, roles, row, id);

  await assignmentsTab.click();
  const assignments = page.getByRole('region', { name: 'Assigned roles' });
  const scopeHelp = assignments.locator('summary[aria-label="Help: Scope"]');
  await scopeHelp.click();
  await expect(assignments.getByText(/Entire panel applies everywhere/)).toBeVisible();
  await scopeHelp.click();
  await expect(assignments.getByLabel('Scope kind')).toBeHidden();
  await assignments.getByLabel('Member', { exact: true }).selectOption({ index: 1 });
  await assignments.getByLabel('Role', { exact: true }).selectOption(id);
  const scope = assignments.getByLabel('Scope', { exact: true });
  await expect(scope).toHaveValue('');
  await scope.selectOption('limited');
  await assignments.getByLabel('Scope kind').fill('team');
  const scopeID = assignments.getByLabel('Scope ID');
  await assignments.getByRole('button', { name: 'Assign role' }).click();
  await expect(scopeID).toBeFocused();
  await scopeID.fill('   ');
  await assignments.getByRole('button', { name: 'Assign role' }).click();
  await expect(scopeID).toBeFocused();
  expect(await scopeID.evaluate(input => input.validity.patternMismatch)).toBe(true);
  await scopeID.fill('42');
  await assignments.getByRole('button', { name: 'Assign role' }).click();
  const grant = assignments.getByRole('listitem').filter({ hasText: 'Renamed editor' });
  await expect(grant).toContainText('team/42');
  await expect(grant).not.toContainText('Entire panel');
  await page.reload();
  await expect(grant).toContainText('team/42');
  await scope.selectOption('limited');
  await assignments.getByLabel('Scope kind').fill('team');
  await expect(assignments.locator('#access-known-ids option[value="42"]')).toHaveCount(1);
  await scope.selectOption('panel');
  await expect(scopeID).toHaveCount(0);
  await assignments.getByLabel('Member', { exact: true }).selectOption({ index: 1 });
  await assignments.getByLabel('Role', { exact: true }).selectOption(id);
  await assignments.getByRole('button', { name: 'Assign role' }).click();
  const global = grant.filter({ hasText: 'Entire panel' });
  const scoped = grant.filter({ hasText: 'team/42' });
  await expect(global).toBeVisible();
  await rolesTab.click();
  const byRole = row.getByRole('link', { name: 'Assignments 2 for Renamed editor' });
  await expect(byRole).toHaveAttribute('href', '/admin/access?role=appearance-editor#tab-assignments');
  await row.locator('summary').press('Enter');
  await expect(row.getByText('appearance.update')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  if (process.env.FLINT_REVIEW_SHOTS && ['react', 'vue'].includes(info.project.name)) {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.evaluate(() => window.scrollTo(0, 0));
    await page.mouse.move(1, 1);
    await page.screenshot({
      path: process.env.FLINT_REVIEW_SHOTS + '/roles-' + info.project.name + '.png',
      animations: 'disabled',
    });
    await page.setViewportSize({ width: 390, height: 844 });
  }
  await byRole.click();
  await expect(page).toHaveURL(/\/admin\/access\?role=appearance-editor#tab-assignments$/);
  await expect(assignments.getByRole('listitem')).toHaveCount(2);
  await page.reload();
  await expect(scoped).toBeVisible();
  await refresh.click();
  await expect(refresh).toBeEnabled();
  await expect(global).toBeVisible();
  await openLanguageMenu(page);
  await page.getByRole('button', { name: 'Русский', exact: true }).click();
  await expect(page.getByRole('link', { name: 'Показать все назначения' })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await openLanguageMenu(page);
  await page.getByRole('button', { name: 'English', exact: true }).click();
  await assignments.getByRole('link', { name: 'Show all assignments' }).click();
  await expect(page).toHaveURL(/\/admin\/access#tab-assignments$/);
  await scoped.getByRole('button', { name: 'Revoke role' }).click();
  await expect(confirmation.getByText(/only this role assignment in the selected scope/)).toBeVisible();
  await confirmation.getByRole('button', { name: 'Revoke role' }).click();
  await expect(scoped).toHaveCount(0);
  await expect(global).toBeVisible();

  await page.evaluate(() => { window.location.hash = 'tab-members'; });
  const owner = members.getByRole('listitem').filter({ hasText: 'Owner' });
  await expect(owner).toContainText('Renamed editor · Entire panel');
  await expect(owner).not.toContainText('team/42');
  await rolesTab.click();
  await row.getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(confirmation.getByText(/removes all its assignments/)).toBeVisible();
  await confirmation.getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(row).toHaveCount(0);
  await assignmentsTab.click();
  await expect(global).toHaveCount(0);
}
