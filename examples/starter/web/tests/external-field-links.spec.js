import { expect, test } from '@playwright/test';
import { signIn, visitCategoriesWith } from './support.js';

test('renders external HTTPS only for opt-in fields in list and detail', async ({ page }) => {
  await signIn(page);
  const website = 'https://example.test/services?source=flint#hours';
  for (const allowed of [false, true]) {
    await page.goto('/admin');
    await visitCategoriesWith(page, ({ resource, rows }) => {
      const field = resource.fields.find(item => item.key === 'name');
      field.externalLink = allowed;
      const row = rows[0];
      row.values.name = 'Fixture website';
      row.fieldLinks = { name: website };
    });

    const row = page.getByRole('row').filter({ hasText: 'Fixture website' });
    await expect(row).toHaveCount(1);
    await checkWebsite(row, allowed, website);
    await row.getByRole('button', { name: 'View', exact: true }).click();
    await checkWebsite(page.getByRole('dialog', { name: 'View record' }), allowed, website);
  }
});

async function checkWebsite(scope, allowed, website) {
  await expect(scope).toContainText('Fixture website');
  const link = scope.getByRole('link', { name: 'Fixture website', exact: true });
  if (!allowed) {
    await expect(link).toHaveCount(0);
    return;
  }
  await expect(link).toHaveAttribute('href', website);
  await expect(link).toHaveAttribute('referrerpolicy', 'no-referrer');
  expect(await link.getAttribute('target')).toBeNull();
}
