import { fileURLToPath } from 'node:url';
import { expect, test } from '@playwright/test';
import { field, signInDirectory } from './support.js';

test.use({ locale: 'en-US', deviceScaleFactor: 1, reducedMotion: 'reduce' });

const products = '/panel/demo-products';
const photo = fileURLToPath(new URL('../testdata/signal-lamp.png', import.meta.url));
const button = (source, name) => source.getByRole('button', { name, exact: true });

async function capture(page, name) {
  await expect(page.locator('html')).toHaveAttribute('lang', 'en');
  await expect(page.locator('body')).not.toContainText(/\p{Script=Cyrillic}/u, { useInnerText: true });
  await page.evaluate(() => document.fonts.ready);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.mouse.move(0, 0);
  await page.screenshot({
    path: fileURLToPath(new URL('../../../../docs/starter-' + name + '.png', import.meta.url)),
    animations: 'disabled', caret: 'hide',
  });
}

async function productPreview(scope) {
  const preview = scope.getByRole('img', { name: 'Product photo', exact: true });
  await expect(preview).toBeVisible();
  await preview.evaluate(image => image.decode());
}

async function savedProduct(page) {
  const lamp = page.getByRole('row').filter({ hasText: 'Signal Lamp' });
  await lamp.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(field(page, 'Product')).toHaveValue('Signal Lamp');
  await page.getByLabel('Product photo', { exact: true }).setInputFiles(photo);
  await button(page, 'Save all changes').click();
  await expect(page).toHaveURL(new RegExp(products + '$'));
  await page.reload();
  await button(page, 'Customize view').click();
  const layout = page.getByRole('dialog', { name: 'Customize view' });
  for (const name of ['SKU', 'Stores', 'Related products', 'Product video']) {
    await layout.getByRole('checkbox', { name, exact: true }).uncheck();
  }
  await button(layout, 'Done').click();
  await button(lamp, 'View').click();
  const drawer = page.getByRole('dialog', { name: 'Signal Lamp' });
  await expect(drawer).toHaveAttribute('data-surface', 'drawer');
  await productPreview(drawer);
  await capture(page, 'product-drawer-react');
  await drawer.getByRole('link', { name: 'Edit' }).click();
  await expect(field(page, 'Product')).toHaveValue('Signal Lamp');
  await productPreview(page);
  await capture(page, 'product-edit-react');
}

async function newProduct(page) {
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.getByRole('link', { name: 'New record', exact: true }).click();
  await expect(page.getByRole('dialog', { name: 'New record' })).toHaveAttribute('data-surface', 'modal');
  await field(page, 'Price').fill('250000');
  await field(page, 'Product').fill('Signal Lamp');
  await page.getByLabel('Product photo', { exact: true }).setInputFiles(photo);
  await productPreview(page);
  await capture(page, 'product-create-vue');

  // The fixture is discarded with the test server. Drop the draft and
  // move the three seeded products to trash through the normal UI.
  await page.goto(products);
  const rows = page.locator('.flint-list .datagrid-table tbody tr');
  await expect(rows).toHaveCount(3);
  for (let remaining = 2; remaining >= 0; remaining--) {
    await button(rows.first(), 'Move to trash').click();
    await button(page.getByRole('dialog'), 'Move to trash').click();
    await expect(rows).toHaveCount(remaining);
  }
  await page.setViewportSize({ width: 390, height: 847 });
  await page.reload();
  await expect(page.getByText('No products to show yet')).toBeVisible();
  await capture(page, 'resource-empty-mobile-vue');
}

async function newCollection(page, client) {
  await page.setViewportSize(client === 'vue' ? { width: 390, height: 844 } : { width: 1216, height: 780 });
  await page.goto('/panel/demo-collections/create');
  await field(page, 'Collection name').fill('Studio essentials');
  for (const [label, name] of [['Seller', 'Northwind Works'], ['Products', 'Desk Mat'], ['Products', 'Cable Clip']]) {
    await page.getByRole('combobox', { name: label, exact: true }).fill(name);
    await page.getByRole('option', { name, exact: true }).click();
  }
  await expect(button(page, 'Remove Cable Clip')).toBeVisible();
  const picker = page.getByRole('combobox', { name: 'Products', exact: true });
  await expect(picker).toBeEnabled();
  await picker.fill('Signal');
  await expect(page.getByRole('option', { name: 'Signal Lamp' })).toBeVisible();
  if (client === 'vue') {
    await picker.press('ArrowDown');
    await picker.press('Enter');
    await expect(button(page, 'Remove Signal Lamp')).toBeVisible();
    await expect(picker).toBeEnabled();
    await picker.blur();
  }
  await capture(page, 'collection-' + client);
}

test('English dashboard, collection, product and profile documentation', async ({ page }, { project }) => {
  const mobile = project.name === 'vue';
  await page.emulateMedia({ colorScheme: mobile ? 'dark' : 'light' });
  await page.setViewportSize(mobile ? { width: 390, height: 844 } : { width: 1280, height: 820 });
  await page.goto('/panel/login?lang=en&theme=system');
  await expect(page.locator('.auth-card')).toBeVisible();
  await capture(page, mobile ? 'login-mobile-vue' : 'login-react');
  await signInDirectory(page);
  await expect(page.locator('.flint-dashboard-overview')).toBeVisible();
  await capture(page, mobile ? 'dashboard-mobile-vue' : 'dashboard-react');
  await page.keyboard.press('Control+k');
  const search = page.getByRole('dialog', { name: 'Search administration' });
  await search.getByRole('combobox').fill('DEMO-LAMP');
  await expect(search.getByRole('option', { name: /Signal Lamp/ })).toBeVisible();
  await capture(page, 'search-' + project.name);
  await page.keyboard.press('Escape');

  await page.goto('/panel/ui-gallery');
  await button(page, 'Show notification').click();
  const notice = page.locator('.flint-notification[data-type="success"]');
  await expect(notice).toBeVisible();
  await capture(page, 'notification-' + project.name);
  await button(notice, 'Close notification').click();

  await page.emulateMedia({ colorScheme: 'light' });
  await newCollection(page, project.name);
  await page.setViewportSize({ width: 1487, height: 1058 });
  await page.goto(products);
  if (mobile) await newProduct(page);
  else await savedProduct(page);

  await page.emulateMedia({ colorScheme: 'light' });
  await page.setViewportSize(mobile ? { width: 390, height: 859 } : { width: 1392, height: 893 });
  await page.goto('/panel/settings/profile');
  await field(page, 'Display name').fill('Alex Morgan');
  await field(page, 'Patronymic').fill('Petrovich');
  await field(page, 'Job title').fill('Sales Director');
  await button(page, 'Save profile').click();
  await expect(page.getByRole('heading', { name: 'Alex Morgan' })).toBeVisible();
  await page.reload();
  await expect(field(page, 'Job title')).toHaveValue('Sales Director');
  await capture(page, 'profile-editor-' + project.name);

  await page.setViewportSize({ width: 1440, height: 960 });
  await page.goto('/panel/settings/appearance');
  const preset = button(page, 'Editorial Dual');
  await expect(preset).toBeVisible();
  if (mobile) {
    await capture(page, 'appearance-vue');
  } else {
    await preset.click();
    await expect(preset).toHaveAttribute('aria-pressed', 'true');
    await page.locator('.flint-gradients').evaluate(el => el.scrollIntoView({ block: 'center' }));
    await capture(page, 'gradient-react');
  }
});
