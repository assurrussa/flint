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
