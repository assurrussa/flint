import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'

const require = createRequire(new URL('../../examples/starter/web/package.json', import.meta.url))
const { chromium, expect } = require('@playwright/test')
const [origin, client] = process.argv.slice(2)
const browser = await chromium.launch()
const office = origin + '/office'
const url = office + '/analytics'
const settings = url + '/connections'
try {
  const page = await browser.newPage({
    viewport: { width: 1280, height: 900 }, locale: 'en-US',
    extraHTTPHeaders: { 'X-Test-Role': 'owner' },
  })
  const errors = []
  const consent = []
  page.on('pageerror', error => errors.push(error.message))
  page.setDefaultTimeout(7000)
  page.on('response', res => {
    const path = new URL(res.url()).pathname
    if (res.status() >= 400 && res.status() !== 403) console.log(path, res.status())
  })
  await page.route('**/*', async route => {
    const request = route.request()
    const address = new URL(request.url())
    if (address.origin !== origin) {
      errors.push(address.host)
      return route.abort()
    }
    if (address.pathname !== '/office/analytics/connections/start') return route.continue()
    // A redirect is part of the original navigation. Inspect the real POST
    // response before the browser can follow it to an external origin.
    const response = await route.fetch({ maxRedirects: 0 })
    assert.equal(response.status(), 302)
    const target = new URL(response.headers().location)
    assert.equal(target.origin, 'https://accounts.google.com')
    const q = target.searchParams
    assert.equal(q.get('redirect_uri'), settings + '/callback')
    assert.equal(q.get('code_challenge_method'), 'S256')
    assert.equal(q.has('client_secret'), false)
    consent.push(q.get('scope'))
    return route.fulfill({
      response, headers: { ...response.headers(), location: q.get('redirect_uri') + '?state=' + q.get('state') + '&code=browser' },
    })
  })
  const select = name => page.getByRole('combobox', { name, exact: true })
  const button = name => page.getByRole('button', { name, exact: true })
  const snapshot = async name => {
    if (process.env.FLINT_UPDATE_ANALYTICS_IMAGES !== '1') return
    await page.evaluate(() => document.fonts.ready)
    await page.screenshot({path:fileURLToPath(new URL('../../docs/' + name + '-' + client + '.png', import.meta.url)), animations:'disabled'})
  }
  await page.goto(url)
  const secretPage = page.getByText('/confidential', { exact: true })
  await expect(page.getByText('/catalog', { exact: true })).toBeVisible()
  await select('Site').selectOption({label:'agency.example'})
  await expect(secretPage).toBeVisible()
  await select('Source').selectOption({label:'Search Console'})
  const table = page.getByRole('table',{name:'Search queries'})
  await expect(table).toContainText('19%')
  await expect(table).toContainText('2.8')
  await snapshot('analytics-search')
  await page.setViewportSize({width: 320, height: 740})
  await page.reload()
  await expect(table).toContainText('booking')
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true)
  await page.setExtraHTTPHeaders({'X-Test-Role':'manager'})
  const denied = await page.goto(page.url())
  assert.equal(denied.status(),403)
  const first = await page.goto(url)
  assert.doesNotMatch(await first.text(),/agency\.example|confidential|booking/)
  await expect(select('Site')).toHaveCount(0)
  await expect(select('Source')).toHaveCount(0)
  await expect(page.getByText('/catalog', { exact: true })).toBeVisible()
  assert.equal((await page.goto(settings)).status(),403)
  await page.setExtraHTTPHeaders({'X-Test-Role':'owner'})
  await page.setViewportSize({width: 1280, height: 900})
  await page.goto(settings)
  await expect(page.getByText(settings + '/callback', { exact:true })).toBeVisible()
  await button('Disconnect').click()
  await expect(button('Connect Google')).toBeVisible()
  await button('Connect Google').click()
  await select('Google property').selectOption('12345')
  await snapshot('analytics-connect')
  await button('Use this property').click()
  await expect(page.getByText('Waiting for the first report',{exact:true})).toBeVisible()
  await expect(secretPage).toHaveCount(0)
  await page.goto(settings+'?site=agency&source=search')
  await page.getByText('Revoke Google access',{exact:true}).first().click()
  await button('Revoke Google access').click()
  await button('Connect Google').click()
  await select('Google property').selectOption('sc-domain:agency.example')
  await button('Use this property').click()
  await expect(page.getByText('Waiting for the first report',{exact:true})).toBeVisible()
  await expect(table).toHaveCount(0)
  assert.deepEqual(consent,['https://www.googleapis.com/auth/analytics.readonly','https://www.googleapis.com/auth/webmasters.readonly'])
  assert.deepEqual(errors,[])
  console.log(client + ': scoped GA4 and Search Console, role revocation, separate consent and reconnection passed')
} finally {
  await browser.close()
}
