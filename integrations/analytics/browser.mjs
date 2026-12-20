import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'

const require = createRequire(new URL('../../examples/starter/web/package.json', import.meta.url))
const { chromium, expect } = require('@playwright/test')
const [origin, client] = process.argv.slice(2)
const browser = await chromium.launch()
try {
  const page = await browser.newPage({
    viewport: { width: 1440, height: 1000 }, locale: 'en-US', colorScheme: 'light',
    extraHTTPHeaders: { 'X-Test-Role': 'analyst' },
  })
  const errors = []
  const outbound = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('request', request => {
    if (new URL(request.url()).origin !== origin) outbound.push(request.resourceType())
  })
  await page.route('**/*', route => new URL(route.request().url()).origin === origin ? route.continue() : route.abort())
  const url = origin + '/office/analytics'
  const privateMaterial = /fixture-secret|flint-fixture@|PRIVATE KEY|account\.json/
  const first = await page.goto(origin + '/office')
  assert.equal(first.status(), 200)
  const link = page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Analytics', exact: true })
  await expect(link).toHaveAttribute('href', '/office/analytics')
  await link.click()
  await expect(page).toHaveURL(url)
  await expect(page.getByRole('heading', { name: 'Analytics travel.example' })).toBeVisible()
  const period = page.getByRole('combobox', { name: 'Period' })
  const users = page.getByRole('region', { name: 'Active users' })
  const views = page.getByRole('region', { name: 'Views' })
  const reports = async (days, total) => {
    await expect(users.locator('strong')).toHaveText('1')
    await expect(users.getByRole('listitem')).toHaveCount(days)
    await expect(users.getByRole('listitem').nth(0).locator('span').first()).toHaveText('1')
    await expect(users.getByRole('listitem').nth(1).locator('span').first()).toHaveText('1')
    await expect(views.locator('strong')).toHaveText(String(total))
    await expect(page.getByText('Up to date', { exact: true })).toBeVisible()
    await expect(page.getByText(/Last sync/)).toBeVisible()
    for (const [name, label] of Object.entries({
      'Top pages': '/catalog', 'Session sources': 'google', 'Referring pages': 'https://news.example/travel',
      Events: 'page_view', Countries: 'France', Browsers: 'Chrome', 'Operating systems': 'Linux',
    })) await expect(page.getByRole('table', { name, exact: true })).toContainText(label)
  }
  await reports(7, 8)
  await page.evaluate(() => document.fonts.ready)
  if (process.env.FLINT_UPDATE_ANALYTICS_IMAGES === '1') {
    await page.screenshot({
      path: fileURLToPath(new URL('../../docs/analytics-' + client + '.png', import.meta.url)), animations: 'disabled',
    })
  }
  await page.setViewportSize({ width: 320, height: 740 })
  const visit = page.waitForResponse(response => response.url().includes('days=30'))
  await period.selectOption({ label: 'Last 30 days' })
  const response = await visit
  assert.equal(response.headers()['x-inertia'], 'true')
  assert.doesNotMatch(await response.text(), privateMaterial)
  await reports(30, 24)
  const reloaded = await page.reload()
  assert.doesNotMatch(await reloaded.text(), privateMaterial)
  await reports(30, 24)
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true)
  await period.selectOption({ label: 'Last 7 days' })
  await reports(7, 8)
  await page.setExtraHTTPHeaders({ 'X-Test-Role': 'guest' })
  assert.equal((await page.goto(url)).status(), 403)
  await page.goto(origin + '/office')
  await expect(page.getByRole('heading', { name: 'Dashboard', exact: true })).toBeVisible()
  await expect(link).toHaveCount(0)
  assert.deepEqual(errors, [])
  assert.deepEqual(outbound, [])
  console.log(client + ': 7 days → 30 days → reload → 7 days, denied access, external requests: 0')
} finally {
  await browser.close()
}
