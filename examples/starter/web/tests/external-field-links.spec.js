import { expect, test } from '@playwright/test';
import { signIn } from './support.js';

test('renders external HTTPS only for opt-in fields in list and detail', async ({ page }) => {
  await signIn(page);
  const website = 'https://example.test/services?source=flint#hours';
  const list = '**/admin/categories';
  for (const allowed of [false, true]) {
    await page.goto('/admin');
    const fixture = async route => {
      const response = await route.fetch();
      const data = await response.json();
      const field = data.props.resource.fields.find(item => item.key === 'name');
      field.externalLink = allowed;
      const row = data.props.rows[0];
      row.values.name = 'Fixture website';
      row.fieldLinks = { name: website };
      // Keep the Inertia headers, but let Playwright measure the changed JSON.
      const headers = response.headers();
      delete headers['content-length'];
      delete headers['content-encoding'];
      await route.fulfill({ status: response.status(), headers, json: data });
    };
    await page.route(list, fixture);
    const categories = page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Categories', exact: true });
    // Wait for the intercepted visit before checking rows on the destination.
    const [response] = await Promise.all([
      page.waitForResponse(res => new URL(res.url()).pathname === '/admin/categories' && res.request().headers()['x-inertia'] === 'true'),
      categories.click(),
    ]);
    expect(response.status()).toBe(200);
    expect(Number(response.headers()['content-length'])).toBe((await response.body()).byteLength);
    await page.waitForURL(list);

    const row = page.getByRole('row').filter({ hasText: 'Fixture website' });
    await expect(row).toHaveCount(1);
    // Removing interception during the visit can stall Chromium's module preloads.
    await page.unroute(list, fixture);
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
