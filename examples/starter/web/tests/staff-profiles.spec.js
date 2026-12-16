import { expect, test } from '@playwright/test';
import { signInDirectory } from './support.js';

const staffPath = '/panel/staff';

test('delegated staff profiles: scoped directory, validation, CAS edit, and denied cross-department target', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 860 });
  await signInDirectory(page);
  await page.goto(staffPath);

  // Only Engineering staff are visible (Clara Ruiz from Finance is hidden).
  await expect(page.locator('[data-staff-row="emp-1"]')).toBeVisible();
  await expect(page.locator('[data-staff-row="emp-2"]')).toBeVisible();
  await expect(page.locator('[data-staff-row="emp-3"]')).toHaveCount(0);

  // Owner has administrator directory permission -> Administrators link is visible.
  await expect(page.locator('[data-staff-admin-link]')).toBeVisible();

  // Open Alice Chen drawer.
  await page.locator('[data-staff-open="emp-1"]').click();
  await expect(page.locator('[data-staff-form]')).toBeVisible();
  const extInput = page.locator('#staff-field-extension');
  await extInput.fill('1234567890');

  // 422 validation error focuses invalid field.
  const badResp = page.waitForResponse(r => r.url().endsWith('/staff/emp-1') && r.request().method() === 'PATCH');
  await page.locator('[data-staff-save]').click();
  expect((await badResp).status()).toBe(422);
  await expect(extInput).toBeFocused();

  // Valid CAS update succeeds and updates directory row.
  await extInput.fill('404');
  await page.locator('#staff-field-job_title').fill('Staff Engineer');
  const okResp = page.waitForResponse(r => r.url().endsWith('/staff/emp-1') && r.request().method() === 'PATCH');
  await page.locator('[data-staff-save]').click();
  expect((await okResp).status()).toBe(200);
  await expect(page.locator('[data-staff-row="emp-1"]')).toContainText('Staff Engineer');
  await expect(page.locator('[data-staff-row="emp-1"]')).toContainText('404');

  // Direct PATCH against out-of-scope Finance employee emp-3 or reserved field email is rejected with 403.
  const csrf = await page.locator('meta[name="csrf-token"]').getAttribute('content');
  const crossDept = await page.request.patch('/panel/staff/emp-3', {
    headers: { Accept: 'application/json', 'X-CSRF-TOKEN': csrf },
    data: { expectedVersion: '1', values: { job_title: 'Injected' } },
  });
  expect(crossDept.status()).toBe(403);
  const reservedField = await page.request.patch('/panel/staff/emp-1', {
    headers: { Accept: 'application/json', 'X-CSRF-TOKEN': csrf },
    data: { expectedVersion: '2', values: { email: 'evil@example.test' } },
  });
  expect(reservedField.status()).toBe(403);
});
