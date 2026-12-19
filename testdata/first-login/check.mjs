import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { chromium, expect } from '@playwright/test';

const [origin, panel, mode, digest] = process.argv.slice(2);
const password = readFileSync(0, 'utf8');
const browser = await chromium.launch();

async function checkOffice(page, panel, manager) {
  await page.goto(panel + '/support');
  await expect(page.getByRole('heading', { name: 'Support' })).toBeVisible();
  await expect(page.getByText('Contact the service desk for access changes.')).toBeVisible();
  const sales = panel + '/sales';
  const api = await page.request.get(sales + '/period');
  if (!manager) {
    await expect(page.locator('a[href="' + sales + '"]')).toHaveCount(0);
    expect(api.status()).toBe(403);
    for (const path of [sales, sales + '/today']) {
      expect((await page.request.get(path)).status()).toBe(403);
    }
    return;
  }
  expect(api.status()).toBe(200);
  expect(await api.json()).toEqual({ period: 'today' });
  await page.goto(panel);
  await page.getByRole('link', { name: 'Sales', exact: true }).last().click();
  await expect(page).toHaveURL(origin + sales);
  await expect(page.getByRole('heading', { name: 'Sales' })).toBeVisible();
  await page.goto(sales + '/today');
  await expect(page.getByRole('heading', { name: 'Today' })).toBeVisible();
  await expect(page.locator('a[href="' + sales + '"]').first()).toBeVisible();
}

async function visit(email, expected, access) {
  const page = await browser.newPage({ baseURL: origin, locale: 'en-US' });
  await page.route('**/*', route => new URL(route.request().url()).origin === origin
    ? route.continue() : route.abort());
  const guest = await page.goto(panel);
  expect(guest.status()).toBe(200);
  const path = mode === 'independent' ? panel + '/login' : '/staff/sign-in';
  expect(new URL(page.url()).pathname).toBe(path);
  await page.getByLabel('Email', { exact: true }).fill(email + '@example.test');
  await page.getByLabel('Password', { exact: true }).fill(password);
  const submitted = page.waitForResponse(response => response.request().isNavigationRequest()
    && new URL(response.url()).pathname === panel);
  await page.getByRole('button', { name: 'Sign in' }).click();
  expect((await submitted).status()).toBe(expected);
  await expect(page).toHaveURL(origin + panel);
  if (expected === 200) {
    await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
    const script = await page.locator('script[type="module"][src*="/app.js"]').getAttribute('src');
    const bundle = await page.request.get(script);
    expect(createHash('sha256').update(await bundle.body()).digest('hex')).toBe(digest);
    if (mode !== 'independent') await checkOffice(page, panel, email === 'manager');
    if (access) expect((await page.request.get(panel + '/access')).status()).toBe(access);
  }
  const cookies = await page.context().cookies();
  const panelPaths = cookies.filter(cookie => cookie.name === 'flint_admin_session').map(cookie => cookie.path);
  expect(panelPaths).toEqual(mode === 'independent' ? [panel] : []);
  if (mode !== 'independent') {
    expect((await page.goto('/')).status()).toBe(200);
    await expect(page.getByRole('heading', { name: "Let's get started" })).toBeVisible();
    const api = await page.request.get('/api/version');
    expect(await api.json()).toEqual({ laravel: '0.4.0' });
  }
  await page.close();
}

try {
  if (mode === 'independent') {
    await visit('owner', 200);
  } else {
    await visit('manager', 200, mode === 'access' ? 200 : undefined);
    await visit('staff', 200, mode === 'access' ? 403 : undefined);
    await visit('reader', 403);
  }
} finally {
  await browser.close();
}
