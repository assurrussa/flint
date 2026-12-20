import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'

const require = createRequire(new URL('../starter/web/package.json', import.meta.url))
const { chromium, expect } = require('@playwright/test')
const [state, react, vue] = process.argv.slice(2)
const expected = {
  empty: ['No data'],
  stale: ['No fresh data'],
  delayed: ['Job delayed or missing', 'Signal received'],
  missing: ['Job completed', 'No recent signal'],
  recovered: ['Job completed', 'Signal received'],
}

const browser = await chromium.launch()
try {
  for (const [client, origin] of Object.entries({ react, vue })) {
    const page = await browser.newPage({
      viewport: client === 'vue' ? { width: 390, height: 844 } : { width: 1280, height: 720 },
      locale: 'en-US', colorScheme: client === 'vue' ? 'dark' : 'light',
    })
    const widget = page.getByRole('region', { name: 'Background checks' })
    const size = client === 'react' ? '8' : '9'
    const open = async role => {
      await page.setExtraHTTPHeaders({ 'X-Test-Role': role })
      const response = await page.goto(origin + '/office')
      assert.equal(response.status(), 200)
      await expect(page.getByRole('heading', { name: 'Dashboard', exact: true })).toBeVisible()
      return JSON.parse(await page.locator('script[data-page]').first().textContent()).props
    }
    const checkHidden = async ({ workspace, ...props }) => {
      // A returning operator keeps their own layout, even after losing access.
      assert.doesNotMatch(JSON.stringify(props), /background-checks/)
      assert.doesNotMatch(JSON.stringify({ workspace, ...props }),
        /Background checks|No fresh data|Last check|Age at page load|Job completed|Job delayed|Signal received|No recent signal/)
      if (['delayed', 'missing', 'off', 'recovered'].includes(state)) {
        assert.equal(workspace.entries.dashboard.value.spans['background-checks'], Number(size))
      }
      await expect(widget).toHaveCount(0)
    }
    const props = await open('operator')
    if (state === 'off') {
      await checkHidden(props)
    } else {
      await expect(widget).toBeVisible()
      for (const text of expected[state]) await expect(widget.getByText(text, { exact: true })).toBeVisible()
      if (state !== 'empty') {
        await expect(widget).toContainText(/\d{4}-\d\d-\d\d \d\d:\d\d:\d\d UTC/)
        await expect(widget).toContainText('Age at page load')
      }
      if (state === 'stale') await expect(widget).not.toContainText(/Job completed|Signal received/)
      await page.evaluate(() => document.fonts.ready)
      if (state === 'delayed' && process.env.FLINT_UPDATE_HEALTH_IMAGES === '1') {
        await expect(page.locator('html')).toHaveAttribute('lang', 'en')
        await page.screenshot({
          path: fileURLToPath(new URL('../../docs/health-' + client + '.png', import.meta.url)),
          animations: 'disabled',
        })
      }
      await page.setViewportSize({ width: 320, height: 640 })
      expect(await widget.evaluate(el => el.scrollWidth <= el.clientWidth &&
        document.documentElement.scrollWidth <= innerWidth)).toBe(true)
      if (state === 'delayed' || state === 'recovered') {
        const editor = page.locator('.flint-widget-editor')
        await editor.locator('summary').click()
        await editor.getByRole('button', { name: 'Desktop widths' }).click()
        const width = editor.getByRole('combobox', { name: 'Width · Background checks' })
        if (state === 'delayed') {
          await width.selectOption(size)
          const saved = page.waitForResponse(r => r.url().endsWith('/office/settings/workspace') &&
            r.request().method() === 'POST' && r.request().postDataJSON().key === 'dashboard')
          await editor.getByRole('button', { name: 'Save', exact: true }).click()
          assert.equal((await saved).status(), 200)
        } else {
          await expect(width).toHaveValue(size)
        }
      }
      await checkHidden(await open('viewer'))
    }
    await page.close()
  }
} finally {
  await browser.close()
}
