import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import react from '@vitejs/plugin-react'
import vue from '@vitejs/plugin-vue'
import { createServer } from 'vite'

const { chromium, expect } = createRequire(new URL('../../examples/starter/web/package.json', import.meta.url))('@playwright/test')
const server = await createServer({
  root: fileURLToPath(new URL('..', import.meta.url)),
  configFile: false,
  plugins: [react(), vue()],
  server: { host: '127.0.0.1', port: 0, hmr: false },
})
let browser
try {
  await server.listen()
  browser = await chromium.launch()
  const { port } = server.httpServer.address()
  for (const client of ['react', 'vue']) {
    const page = await browser.newPage()
    try {
      await page.goto(`http://127.0.0.1:${port}/testdata/datagrid/${client}.html`)
      const grid = page.getByRole('table', { name: 'Directory example' })
      await expect(grid.getByRole('cell', { name: 'Owner', exact: true })).toBeVisible()
      await expect(page.getByRole('button', { name: 'Edit' })).toHaveCount(0)
      await page.getByRole('button', { name: 'Next' }).click()
      await expect(grid.getByRole('cell', { name: 'Member', exact: true })).toBeVisible()
      await page.getByRole('button', { name: 'Edit' }).click()
      await expect(page.locator('output')).toHaveText('edit:9007199254740993')
      await page.getByRole('button', { name: 'Previous' }).click()
      await grid.getByRole('button', { name: 'Name' }).click()
      await expect(grid.getByRole('columnheader', { name: 'Name' })).toHaveAttribute('aria-sort', 'ascending')
      await expect(grid.getByRole('cell', { name: 'Member', exact: true })).toBeVisible()
      await page.getByRole('checkbox', { name: 'City' }).uncheck()
      await expect(grid.getByRole('columnheader', { name: 'City' })).toHaveCount(0)
      await page.getByRole('button', { name: 'Move up · Team' }).click()
      await page.getByRole('button', { name: 'Move up · Team' }).click()
      await expect(grid.getByRole('columnheader').first()).toHaveText('Team')
      await page.getByRole('checkbox', { name: 'City' }).check()
      await page.locator('.datagrid-grip').last().dragTo(page.locator('.datagrid-column-list li').first())
      await expect(grid.getByRole('columnheader').first()).toHaveText('City')
      await page.getByRole('combobox', { name: 'Density' }).selectOption('compact')
      await page.getByRole('checkbox', { name: 'Sticky header' }).check()
      await expect(page.locator('.datagrid-scroll')).toHaveAttribute('data-density', 'compact')
      await expect(grid.getByRole('columnheader').first()).toHaveCSS('position', 'sticky')
      const width = page.getByRole('spinbutton', { name: 'Width in pixels · City' })
      await width.fill('160')
      await width.press('Enter')
      const handle = grid.getByRole('separator', { name: 'Resize City' })
      const bounds = await handle.boundingBox()
      await page.mouse.move(bounds.x + 4, bounds.y + 4)
      await page.mouse.down()
      await page.mouse.move(bounds.x + 44, bounds.y + 4)
      await page.mouse.up()
      await expect(width).toHaveValue('200')
      await handle.press('ArrowLeft')
      await expect(width).toHaveValue('192')
      await handle.press('Delete')
      await expect(width).toHaveValue('')
      await page.setViewportSize({ width: 460, height: 780 })
      for (const [key, size] of [['City', 88], ['Name', 96], ['Team', 720]]) {
        const input = page.getByRole('spinbutton', { name: 'Width in pixels · ' + key })
        await input.fill(String(size))
        await input.press('Enter')
      }
      await page.getByRole('combobox', { name: 'Pin column · City' }).selectOption('left')
      await page.getByRole('combobox', { name: 'Pin column · Name' }).selectOption('right')
      const city = grid.getByRole('columnheader', { name: 'City' })
      const name = grid.getByRole('columnheader', { name: 'Name' })
      await expect(city).toHaveCSS('left', '0px')
      await expect(name).toHaveCSS('right', '0px')
      const start = await city.boundingBox()
      const end = await name.boundingBox()
      const scroll = page.locator('.datagrid-scroll')
      await expect(scroll).toHaveAttribute('data-scroll-right', '')
      await expect(scroll).toHaveAttribute('tabindex', '0')
      await scroll.press('ArrowRight')
      await expect.poll(() => scroll.evaluate(el => el.scrollLeft)).toBeGreaterThan(0)
      await expect(scroll).toHaveAttribute('data-scroll-left', '')
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
      expect((await city.boundingBox()).x).toBeCloseTo(start.x)
      expect((await name.boundingBox()).x).toBeCloseTo(end.x)
      const mode = page.getByRole('group', { name: 'Record layout' })
      await mode.getByRole('button', { name: 'Summary' }).click()
      const summary = page.locator('.datagrid-summary')
      await expect(summary.locator('dt:visible')).toHaveText(['Name', 'Team'])
      await expect(summary.getByText('Nice')).toBeHidden()
      await summary.locator('summary').click()
      await expect(summary.getByText('Nice')).toBeVisible()
      await summary.getByRole('button', { name: 'Edit' }).click()
      await mode.getByRole('combobox').selectOption({ label: 'Name ↓' })
      await expect(summary).toContainText('Owner')
      await expect(summary.getByRole('button', { name: 'Edit' })).toHaveCount(0)
      await page.setViewportSize({ width: 1280, height: 800 })
      await expect(mode).toBeHidden()
      await expect(grid.getByRole('columnheader', { name: 'Name' })).toHaveAttribute('aria-sort', 'descending')
      await page.setViewportSize({ width: 390, height: 800 })
      await expect(summary).toBeVisible()
      await mode.getByRole('button', { name: 'Table', exact: true }).click()
      await expect(city).toHaveCSS('left', '0px')
      await page.getByRole('textbox', { name: 'Search' }).fill('Unknown')
      await expect(page.getByText('No matches')).toBeVisible()
      console.log(`${client}: standalone DataGrid passed`)
    } finally {
      await page.close()
    }
  }
} finally {
  await browser?.close()
  await server.close()
}
