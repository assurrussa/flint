import { createRequire } from 'node:module'
import { mkdir } from 'node:fs/promises'
import { join } from 'node:path'

const require = createRequire(new URL('../../examples/starter/web/package.json', import.meta.url))
const { chromium, expect } = require('@playwright/test')
const [, , origin] = process.argv
const report = process.env.FLINT_REPORT_DIR
if (report) await mkdir(join(report, 'docs-ui'), { recursive: true })

const browser = await chromium.launch()
try {
  for (const client of ['react', 'vue']) {
    for (const [width, theme] of [[320, 'dark'], [800, 'light']]) {
      const page = await browser.newPage({ viewport: { width, height: 540 } })
      const failures = []
      page.on('pageerror', error => failures.push(error.message))
      page.on('response', response => {
        if (!response.ok() && response.status() !== 304) failures.push(response.status() + ' ' + response.url())
      })
      await page.goto(origin + '/' + client + '/?theme=' + theme)
      const field = page.getByRole('textbox', { name: 'Post title' })
      const submit = page.getByRole('button', { name: 'Add draft' })
      await expect(page.getByRole('cell', { name: 'A weekend by the coast' })).toBeVisible()
      await expect(page.locator('.flint-standalone-form')).toHaveCSS('display', 'grid')
      await expect(page.locator('main .datagrid-scroll')).toHaveCSS('overflow-x', 'auto')
      await field.fill('  ')
      await submit.click()
      await expect(field).toHaveAccessibleDescription('Enter a title.')
      await field.fill('  The last train to Lisbon  ')
      await field.press('Enter')
      await expect(field).toHaveValue('')
      await expect(page.getByText('Enter a title.')).toHaveCount(0)
      await expect(page.getByRole('cell', { name: 'The last train to Lisbon', exact: true })).toBeVisible()
      if (report) await page.locator('main').screenshot({ path: join(report, 'docs-ui', client + '-' + width + '.png') })
      await field.fill('x'.repeat(256))
      await submit.click()
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
      await page.reload()
      await expect(page.locator('main').getByRole('cell')).toHaveCount(1)
      if (process.argv.includes('--upgrade')) {
        const grid = page.locator('#probe')
        const inactive = grid.getByRole('row').filter({ hasText: 'Archived draft' })
        await expect(inactive).toBeVisible()
        await expect(inactive.getByRole('button')).toHaveCount(0)
        await expect(inactive.getByRole('link')).toHaveCount(0)
        const open = grid.getByRole('button', { name: 'Open', exact: true })
        await open.scrollIntoViewIfNeeded()
        await expect(open).toBeInViewport({ ratio: 1 })
        await open.press('Enter')
        await expect(page).toHaveTitle('open-4')
      }
      if (process.argv.includes('--wizard')) {
        await page.goto(origin + '/' + client + '/?theme=' + theme + '#wizard')
        await page.reload()
        const action = name => page.getByRole('button', { name, exact: true })
        await page.getByLabel('Venue name').fill('Orchard Hall')
        await action('Next').press('Enter')
        await page.getByLabel('Phone number').fill('555-0110')
        await action('Skip').click()
        await expect(page.locator('main p')).toHaveText('Orchard Hall')
        await action('Back').click()
        await expect(page.getByLabel('Phone number')).toHaveValue('')
        await action('Back').click()
        await expect(page.getByLabel('Venue name')).toHaveValue('Orchard Hall')
        await page.getByLabel('Add phone').uncheck()
        await action('Next').press('Space')
        await expect(page.getByRole('listitem')).toHaveCount(2)
        await expect(page.getByRole('heading', { name: /Review/ })).toBeFocused()
        await action('Confirm').dblclick()
        await expect(page.locator('output')).toHaveText('Saved 1')
        await expect(action('Confirm')).toBeDisabled()
        expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
        console.log('PASS', client, width, theme, 'controlled wizard, skip, conditional step and double click')
      }
      expect(failures).toEqual([])
      await page.close()
      console.log('PASS', client, width, theme, 'validation, submit, reset')
    }
  }
} finally {
  await browser.close()
}
