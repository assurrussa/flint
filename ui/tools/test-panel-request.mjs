import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import vue from '@vitejs/plugin-vue'
import { createServer } from 'vite'

const { chromium, expect } = createRequire(new URL('../../examples/starter/web/package.json', import.meta.url))('@playwright/test')
const server = await createServer({
  root: fileURLToPath(new URL('..', import.meta.url)),
  configFile: false,
  plugins: [vue()],
  server: { host: '127.0.0.1', port: 0, hmr: false },
})
let browser
try {
  await server.listen()
  browser = await chromium.launch()
  const { port } = server.httpServer.address()
  for (const client of ['react', 'vue']) {
    const page = await browser.newPage()
    const errors = []
    page.on('pageerror', error => errors.push(error.message))
    await page.goto(`http://127.0.0.1:${port}/testdata/panel-request/?${client}`)
    await page.waitForFunction(() => window.request, null, { timeout: 8000 })
    await page.evaluate(() => {
      // Let the test decide when a cancelled transport finishes, even out of order.
      window.calls = []
      window.fetch = (_, { signal }) => new Promise((resolve, reject) => {
        window.calls.push({ signal, reply: data => resolve(Response.json(data)), reject })
      })
      window.start = () => {
        const control = new AbortController()
        const result = window.request.execute('/testdata/result', { signal: control.signal })
        return { control, result }
      }
    })
    const state = () => page.evaluate(() => {
      const { loading, data, status, error } = window.request
      return [loading, data, status, error]
    })
    const idle = [false, undefined, undefined, '']
    const loading = [true, undefined, undefined, '']
    await page.evaluate(() => { window.first = window.start() })
    await expect.poll(state).toEqual(loading)
    await page.evaluate(() => window.first.control.abort())
    await expect.poll(state).toEqual(idle)
    assert.equal(await page.evaluate(async () => {
      window.calls[0].reject(window.calls[0].signal.reason)
      return window.first.result
    }), undefined)

    await page.evaluate(() => {
      window.old = window.start()
      window.latest = window.start()
      window.old.control.abort()
      window.calls[1].reply('stale')
      return window.old.result
    })
    await expect.poll(state).toEqual(loading)
    assert.equal(await page.evaluate(() => window.calls[1].signal.aborted), true)
    await page.evaluate(() => {
      window.calls[2].reply('current')
      return window.latest.result.then(() => {})
    })
    await expect.poll(state).toEqual([false, 'current', 200, ''])
    await page.evaluate(() => window.request.execute('/testdata/result', { signal: AbortSignal.abort() }))
    assert.equal(await page.evaluate(() => window.calls.length), 3)
    await expect.poll(state).toEqual([false, 'current', 200, ''])
    await page.evaluate(() => {
      window.start()
      window.request.reset()
      window.calls[3].reply('discarded')
    })
    await expect.poll(state).toEqual(idle)
    await page.evaluate(() => {
      window.start()
      window.unmount()
      window.calls[4].reply('late')
    })
    assert.equal(await page.evaluate(() => window.calls[4].signal.aborted), true)
    assert.deepEqual(errors, [])
    await page.close()
    console.log(`${client}: usePanelRequest cancellation and replacement passed`)
  }
} finally {
  await browser?.close()
  await server.close()
}
