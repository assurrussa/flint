import { expect, test } from '@playwright/test';

// This host is built at test time from the actual page and widget generators.
if (process.env.FLINT_GENERATED_URL) {
  test.use({ baseURL: process.env.FLINT_GENERATED_URL });

  for (const viewer of ['reader', 'manager']) {
    test.describe(viewer, () => {
      test.use({ extraHTTPHeaders: { 'X-Test-Viewer': viewer } });
      test('page, API and dashboard honor the selected policy', async ({ page }) => {
        const manager = viewer === 'manager';
        await page.goto('/office');
        const widget = name => page.getByRole('region', { name, exact: true });
        const link = name => page.getByRole('link', { name, exact: true });
        await expect(widget('Welcome')).toContainText('0 Welcome');
        for (const name of ['Pulse', 'Stats']) {
          if (manager) await expect(widget(name)).toContainText('0 ' + name);
          else await expect(widget(name)).toHaveCount(0);
        }
        for (const name of ['Insights', 'Forecast', 'Guide']) {
          const allowed = manager || name === 'Guide';
          const path = '/office/' + name.toLowerCase();
          expect((await page.request.get(path + '/data')).status()).toBe(allowed ? 200 : 403);
          if (!allowed) {
            await expect(link(name)).toHaveCount(0);
            expect((await page.request.get(path)).status()).toBe(403);
            continue;
          }
          await link(name).click();
          await expect(page).toHaveURL(path);
          await expect(page.getByText('Replace this loader with your application data.')).toBeVisible();
          await expect(page.getByRole('button', { name: 'Refresh' })).toBeVisible();
        }
      });
    });
  }
}
