import { copyFileSync, cpSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { join } from 'node:path'
import react from '@vitejs/plugin-react'
import vue from '@vitejs/plugin-vue'
import { createServer } from 'vite'

const { chromium, expect } = createRequire(new URL('../../examples/starter/web/package.json', import.meta.url))('@playwright/test')

const [stage, oldUI, ui] = process.argv.slice(2)
await checkGridWorkspace()

async function checkGridWorkspace() {
  for (const [version, source] of [['previous', oldUI], ['candidate', ui]]) {
    const dir = join(stage, version)
    cpSync(join(source, 'src'), join(dir, 'src'), { recursive: true })
    copyFileSync(join(ui, 'tools/api-grid-host.mjs'), join(dir, 'host.mjs'))
    writeFileSync(join(dir, 'index.html'), `<!doctype html><html lang="en"><body>
      <div id="root"></div><button id="save">Save</button><output></output>
      <script type="module" src="./host.mjs"></script></body></html>`)
  }
  const server = await createServer({
    root: stage, configFile: false, cacheDir: join(stage, '.vite-grid'),
    plugins: [react(), vue()],
    server: { host: '127.0.0.1', port: 0, hmr: false },
  })
  let browser
  try {
    await server.listen()
    const origin = 'http://127.0.0.1:' + server.httpServer.address().port
    console.log('Grid workspace fixture:', origin)
    browser = await chromium.launch()
    for (const client of ['react', 'vue']) {
      const page = await browser.newPage({ viewport: { width: 390, height: 800 } })
      try {
        await checkReopen(page, origin, client)
        console.log(client + ': reopened grid preferences passed')
      } finally {
        await page.close()
      }
    }
  } finally {
    await browser?.close()
    await server.close()
  }
}

async function checkReopen(page, origin, client) {
  // Only the workspace endpoint is simulated. Keep its state across documents.
  const entries = {}
  const key = 'grid:directory'
  await page.route(origin + '/workspace', route => {
    const request = route.request()
    if (request.method() === 'GET') return route.fulfill({ json: { url: '/workspace', entries } })
    const body = request.postDataJSON()
    const revision = entries[key]?.revision ?? '0'
    if (request.method() !== 'POST' || body.key !== key || body.revision !== revision) {
      return route.fulfill({ status: 409, json: {} })
    }
    entries[key] = { revision: String(Number(revision) + 1), value: body.value }
    return route.fulfill({ json: entries[key] })
  })
  const save = async narrowMode => {
    await page.getByRole('button', { name: 'Save' }).click()
    await expect(page.locator('output')).toHaveText('Saved')
    expect(entries[key].value.narrowMode).toBe(narrowMode)
  }
  const resize = async width => {
    const input = page.getByRole('spinbutton', { name: 'Width in pixels · City' })
    await input.fill(String(width))
    await input.press('Enter')
  }
  const mode = page.getByRole('group', { name: 'Record layout' })
  const table = page.getByRole('table', { name: 'Directory' })
  const city = table.getByRole('columnheader', { name: 'City' })
  await page.goto(origin + '/previous/?' + client)
  await page.getByRole('checkbox', { name: 'Team' }).uncheck()
  await page.getByRole('button', { name: 'Move up · City' }).click()
  await resize(123)
  await mode.getByRole('button', { name: 'Summary' }).click()
  await save('summary')

  await page.goto(origin + '/candidate/?' + client)
  await expect(mode.getByRole('button', { name: 'Summary' })).toHaveAttribute('aria-pressed', 'true')
  const summary = page.getByRole('list', { name: 'Directory' })
  await expect(summary.locator('dt:visible')).toHaveText(['Name', 'Name'])
  await expect(summary).toContainText('Owner')
  await mode.getByRole('button', { name: 'Table', exact: true }).click()
  await expect(table.getByRole('columnheader')).toHaveText(['City', 'Name'])
  await expect(city).toHaveCSS('max-width', '123px')
  await resize(170)
  await save('table')
  await page.reload()
  await expect(mode.getByRole('button', { name: 'Table', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await expect(table.getByRole('columnheader')).toHaveText(['City', 'Name'])
  await expect(city).toHaveCSS('max-width', '170px')
}
