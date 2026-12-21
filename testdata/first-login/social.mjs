import { readFileSync, existsSync, unlinkSync } from 'node:fs';
import { chromium, expect } from '@playwright/test';

const [origin, base, start, mode, mailbox] = process.argv.slice(2);
const browser = await chromium.launch();
const open = async () => (await browser.newContext({ baseURL: origin, ignoreHTTPSErrors: true, locale: 'en-US' })).newPage();
const button = (page, name) => page.getByRole('button', { name, exact: true });
const callback = start + '/callback';
const login = mode === 'site' ? '/staff/sign-in' : base + '/login';

async function exchange(page, subject) {
  const begin = await page.request.get(start, { maxRedirects: 0 });
  expect(begin.status()).toBe(302);
  const location = new URL(begin.headers().location);
  location.searchParams.set('subject', subject);
  const auth = await page.request.get(location.href, { maxRedirects: 0 });
  expect(auth.status()).toBe(303);
  const result = new URL(auth.headers().location);
  expect(result.pathname).toBe(callback);
  return result.href;
}

async function denied(page, target) {
  expect((await page.request.get(target, { maxRedirects: 0 })).status()).toBe(403);
}

const localFactor = mode === 'independent' && base === '/office';
let recoveryCodes = [];

async function emailCode(page) {
  await button(page, 'Send a new email code').click();
  await expect.poll(() => existsSync(mailbox), { timeout: 10000 }).toBe(true);
  const code = readFileSync(mailbox, 'utf8');
  unlinkSync(mailbox);
  await page.locator('input[name=code]').fill(code);
  await button(page, 'Verify').click();
}

async function binding(page, operation) {
  const submit = button(page, operation + ' Company');
  const form = submit.locator('xpath=ancestor::form');
  await form.getByLabel('Current password').fill('local-test-password');
  if (localFactor) await form.locator('input[name=code]').fill(recoveryCodes.shift());
  await submit.click();
}

// Both windows share the same Laravel session. Pause the older link on
// the issuer and finish its callback only after the second link has begun.
async function parallelLinks(page) {
  const tab = await page.context().newPage();
  await tab.goto(base + '/auth/account');
  const hold = async window => {
    await binding(window, 'Link');
    const approve = window.getByRole('link', { name: 'Approve' });
    const url = new URL(await approve.getAttribute('href'), window.url());
    const reply = await window.request.get(url.href, { maxRedirects: 0 });
    expect(reply.status()).toBe(303);
    return reply.headers().location;
  };
  const old = await hold(tab);
  const latest = await hold(page);
  await denied(tab, old);
  await tab.goto(base + '/auth/account');
  await expect(button(tab, 'Link Company')).toBeVisible();
  await tab.close();
  await page.goto(latest);
}

try {
  const page = await open();
  await page.goto(base);
  await expect(page).toHaveURL(origin + login);
  await expect(page.getByText('Sign in with Company', { exact: true })).toBeVisible();
  await expect(page.getByText('Sign in with Google')).toHaveCount(0);
  for (const sub of ['cancel', 'broken', 'unknown']) {
    await denied(page, await exchange(page, sub));
  }
  const stale = await exchange(page, 'employee');
  const current = await exchange(page, 'employee');
  const stranger = await open();
  await denied(stranger, current);
  await denied(page, stale);
  if (mode === 'site') {
    await denied(page, await exchange(page, 'blocked'));
    const reader = await page.goto(await exchange(page, 'reader'));
    expect(reader.status()).toBe(403);
    await page.context().clearCookies();
  } else {
    await denied(page, current);
    await page.goto(base + '/auth/account');
    await page.getByLabel('Email', { exact: true }).fill('owner@example.test');
    await page.getByLabel('Password', { exact: true }).fill('local-test-password');
    await button(page, 'Sign in to your account').click();
    await expect(page).toHaveURL(origin + base + '/auth/verify-email');
    expect((await page.request.get(base, { maxRedirects: 0 })).status()).toBe(302);
    await emailCode(page);
    if (localFactor) {
      await expect(page).toHaveURL(origin + base + '/auth/factor');
      expect((await page.request.get(base, { maxRedirects: 0 })).status()).toBe(302);
      await page.getByLabel('Verification method').selectOption('email');
      await button(page, 'Continue').click();
      await emailCode(page);
      const codes = page.locator('.auth-codes code');
      await expect(codes.first()).toBeVisible();
      recoveryCodes = await codes.allTextContents();
      await page.getByRole('link', { name: 'Continue', exact: true }).click();
    }
    await expect(page).toHaveURL(origin + base + '/auth/account');
    await parallelLinks(page);
    await expect(button(page, 'Unlink Company')).toBeVisible();
    await page.context().clearCookies();
  }
  await page.goto(base);
  const finished = page.waitForResponse(r => new URL(r.url()).pathname === callback);
  await page.getByText('Sign in with Company', { exact: true }).click();
  await page.getByRole('link', { name: 'Approve' }).click();
  const response = await finished;
  if (localFactor) {
    await expect(page).toHaveURL(origin + base + '/auth/factor');
    expect((await page.request.get(base, { maxRedirects: 0 })).status()).toBe(302);
    await emailCode(page);
  }
  await expect(page).toHaveURL(origin + base);
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
  await denied(page, response.url());
  expect(await page.evaluate(() => document.documentElement.outerHTML + JSON.stringify(history.state)))
    .not.toMatch(/raw-profile-sentinel|private-access-|fixture-secret|code_verifier/);
  if (mode === 'independent') {
    await denied(page, await exchange(page, 'unknown'));
    await page.goto(base + '/auth/account');
    await binding(page, 'Unlink');
    await expect(page).toHaveURL(origin + login);
    await denied(page, await exchange(page, 'employee'));
  } else {
    expect((await page.context().cookies()).some(c => c.name === 'flint_admin_session')).toBe(false);
  }
} finally {
  await browser.close();
}
