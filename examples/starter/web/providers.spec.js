import { expect, test } from '@playwright/test';
import { unlinkSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

const offline = join(process.env.FLINT_TEST_SSO_DIR, 'work-offline');

const owner = 'directory-owner@example.test';
const password = 'directory-fixture-password';
const account = '/office/auth/account';
const hub = 'AuthHub';
const work = 'Work account';
const button = (page, name) => page.getByRole('button', { name, exact: true });

async function signIn(page) {
  await page.goto(account);
  await submitPassword(page);
}

async function submitPassword(page) {
  await page.getByLabel('Email', { exact: true }).fill(owner);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await button(page, 'Sign in to your account').click();
  await expect(page).toHaveURL(/\/office\/auth\/account/);
}

async function link(page, label) {
  const form = button(page, 'Link ' + label).locator('xpath=ancestor::form');
  await form.getByLabel('Current password').fill(password);
  await button(page, 'Link ' + label).click();
  await expect(button(page, 'Link ' + label + ' account')).toBeVisible();
  expect(await page.locator('script[data-page="app"]').textContent()).not.toMatch(/csrf|_token|code_verifier/);
  await button(page, 'Link ' + label + ' account').click();
  await expect(button(page, 'Unlink ' + label)).toBeVisible();
}

async function providerLogin(page, label) {
  await page.context().clearCookies();
  await page.goto(account);
  await expect(button(page, 'Sign in with ' + hub)).toBeVisible();
  await expect(button(page, 'Sign in with ' + work)).toBeVisible();
  await button(page, 'Sign in with ' + label).click();
  await expect(page).toHaveURL(/\/office\/auth\/account$/);
  const email = page.getByRole('region', { name: 'Sign-in email', exact: true });
  await expect(email.getByText(owner, { exact: true })).toBeVisible();
  expect(await page.evaluate(() => JSON.stringify(history.state))).not.toMatch(/code_verifier|id_token|access_token|client_secret/);
}

async function unavailable(page, path) {
  await page.context().clearCookies();
  await page.goto(account);
  const failure = page.waitForResponse(r => new URL(r.url()).pathname === path && r.status() === 503);
  await button(page, 'Sign in with ' + work).click();
  await failure;
  await expect(page.getByRole('heading', { name: 'Work account sign-in is unavailable' })).toBeVisible({ timeout: 5000 });
  await expect(page.locator('body')).not.toContainText('private issuer detail');
  await page.getByRole('link', { name: 'Back to sign in' }).click();
  await expect(button(page, 'Sign in with ' + hub)).toBeVisible();
}

async function pendingInAnotherTab(page) {
  await page.context().clearCookies();
  await page.goto(account);
  const other = await page.context().newPage();
  await other.goto(account);
  // Stop the redirect before it reaches the panel. Both tabs share the original session.
  const form = await button(page, 'Sign in with ' + work).evaluate(button => ({
    url: button.form.action, values: Object.fromEntries(new FormData(button.form)),
  }));
  const started = await page.request.post(form.url, {
    form: form.values, maxRedirects: 0, headers: { Origin: new URL(page.url()).origin },
  });
  expect(started.status()).toBe(303);
  const challenge = await page.request.get(started.headers().location, { maxRedirects: 0 });
  expect(challenge.status()).toBe(303);
  const pending = new URL(challenge.headers().location);
  const otherCallback = new URL(pending);
  otherCallback.pathname = '/office/auth/sso/callback';
  expect((await page.request.get(otherCallback.href)).status()).toBe(403);
  await button(other, 'Sign in with ' + hub).click();
  await expect(other).toHaveURL(/\/office\/auth\/account$/);
  expect((await page.request.get(pending.href)).status()).toBe(403);
  await other.reload();
  await expect(button(other, 'Unlink ' + work)).toBeVisible();
  await other.close();
}

test('keep sign-in available during discovery and token endpoint outages', { tag: '@outage' }, async ({ page }) => {
  await unavailable(page, '/office/auth/sso');
  await submitPassword(page);
  await link(page, hub);
  unlinkSync(offline);
  await link(page, work);
  writeFileSync(offline, '');
  await unavailable(page, '/office/auth/sso/work/callback');
  await button(page, 'Sign in with ' + hub).click();
  await expect(page).toHaveURL(/\/office\/auth\/account$/);
  await expect(button(page, 'Unlink ' + work)).toBeVisible();
  unlinkSync(offline);
  await providerLogin(page, work);
});

test('link two issuers, sign in with either, remove one and sign in again', { tag: '@links' }, async ({ page }, info) => {
  const client = info.project.name;
  await page.setViewportSize(client === 'vue' ? { width: 390, height: 844 } : { width: 1280, height: 880 });
  await page.goto(account);
  await expect(button(page, 'Sign in with ' + hub)).toBeVisible();
  await expect(button(page, 'Sign in with ' + work)).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  if (process.env.FLINT_TEST_SSO_CAPTURE) {
    await page.evaluate(() => document.fonts.ready);
    await page.screenshot({ path: join(process.env.FLINT_TEST_SSO_CAPTURE, 'providers-' + client + '.png'), fullPage: true });
  }
  await submitPassword(page);
  await link(page, hub);
  await link(page, work);
  await expect(button(page, 'Unlink ' + hub)).toBeVisible();
  for (const label of [hub, work]) await providerLogin(page, label);
  await pendingInAnotherTab(page);
  await page.context().clearCookies();
  await signIn(page);
  const unlink = button(page, 'Unlink ' + hub);
  await unlink.locator('xpath=ancestor::form').getByLabel('Current password').fill(password);
  await unlink.click();
  await expect(page).toHaveURL(/\/office\/login/);
  await providerLogin(page, work);
  await page.context().clearCookies();
  await page.goto(account);
  await button(page, 'Sign in with ' + hub).click();
  await expect(page.getByRole('heading', { name: 'AuthHub access denied' })).toBeVisible();
  await page.goto(account);
  await expect(page).toHaveURL(/\/office\/login/);
});
