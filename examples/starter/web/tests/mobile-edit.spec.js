import { expect, test } from '@playwright/test';
import { field, isFormSubmission, signIn } from './support.js';

const phone = { width: 390, height: 844 };
test.use({
  ...(process.env.FLINT_TEST_MOBILE_WEBKIT === '1' && { browserName: 'webkit' }),
  viewport: phone,
  isMobile: true,
  hasTouch: true,
});

test('mobile edit keeps the filter and draft through a server validation error', async ({ page }) => {
  const categories = '/admin/categories';
  const category = 'Mobile accessories ' + Date.now();
  const description = 'Checked on a narrow screen';
  const button = name => page.getByRole('button', { name, exact: true });

  await signIn(page);
  await page.goto(categories);
  const headers = {
    Accept: 'application/json',
    'X-CSRF-Token': await page.locator('meta[name="csrf-token"]').getAttribute('content'),
  };
  const created = await page.request.post(categories, { headers, data: { values: { name: category, enabled: true } } });
  expect(created.ok()).toBeTruthy();
  const { recordId } = await created.json();
  const target = categories + '/' + recordId;

  await button('Filters').tap();
  await field(page, 'Name').fill(category);
  await button('Apply filters').tap();
  await expect(page).toHaveURL(url => url.searchParams.get('filter.name') === category);
  const filtered = page.url();
  const row = page.getByRole('row').filter({ hasText: category });
  const edit = row.getByRole('link', { name: 'Edit', exact: true });
  // A host can annotate a real action link. Its help must not consume the first tap.
  await edit.evaluate(link => { link.dataset.flintTooltip = 'Edit this category'; });
  await edit.tap();
  await expect(page).toHaveURL(url => url.pathname === target + '/edit');
  await expect(page.getByRole('tooltip')).toHaveCount(0);

  const name = field(page, 'Name');
  const save = button('Save');
  await field(page, 'Description').fill(description);
  await name.fill('');
  // Approximate the space above a software keyboard while correcting the form.
  await page.setViewportSize({ width: phone.width, height: 460 });
  await expect(save).toBeInViewport({ ratio: 1 });
  const [rejected] = await Promise.all([
    page.waitForResponse(res => isFormSubmission(res.request(), 'PATCH') && new URL(res.url()).pathname === target),
    save.tap(),
  ]);
  expect(rejected.status()).toBe(303);
  await expect(name).toHaveAccessibleDescription('This field is required.');
  await expect(name).toBeFocused();
  await expect(name).toBeInViewport({ ratio: 1 });
  await expect(field(page, 'Description')).toHaveValue(description);

  await name.fill(category);
  await expect(save).toBeInViewport({ ratio: 1 });
  await save.tap();
  await expect(page).toHaveURL(filtered);
  await page.setViewportSize(phone);
  await expect(button('Remove filter Name · ' + category)).toContainText(category);
  await page.reload();
  await expect(row).toContainText(description);
  expect((await page.request.delete(target, { headers, data: { revision: '2' } })).ok()).toBeTruthy();
});
