import assert from 'node:assert/strict'
import { EventEmitter } from 'node:events'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { tmpdir } from 'node:os'
import test from 'node:test'
import { flintBuild } from './build.mjs'

test('flintBuild auto-discovers pagesDir, fieldsDir and widgetsDir with explicit overrides', async t => {
  const root = mkdtempSync(join(tmpdir(), 'flint-hmr-discovery-'))
  t.after(() => rmSync(root, { recursive: true, force: true }))
  mkdirSync(join(root, 'pages/reports'), { recursive: true })
  mkdirSync(join(root, 'fields/billing'), { recursive: true })
  mkdirSync(join(root, 'cells'), { recursive: true })
  mkdirSync(join(root, 'widgets'), { recursive: true })

  writeFileSync(join(root, 'pages/Analytics.tsx'), 'export default function Analytics() { return null }\n')
  writeFileSync(join(root, 'pages/reports/Summary.tsx'), 'export default function Summary() { return null }\n')
  writeFileSync(join(root, 'fields/StockCodeField.tsx'), 'export default function StockCodeField() { return null }\n')
  writeFileSync(join(root, 'fields/billing/InvoiceTag.tsx'), 'export default function InvoiceTag() { return null }\n')
  writeFileSync(join(root, 'fields/DisabledField.tsx'), 'export default function DisabledField() { return null }\n')
  writeFileSync(join(root, 'cells/OrderStatusCell.tsx'), 'export default function OrderStatusCell() { return null }\n')
  writeFileSync(join(root, 'widgets/RevenuePulseWidget.tsx'), 'export default function RevenuePulseWidget() { return null }\n')

  const config = await flintBuild('react', {
    pagesDir: './pages',
    fieldsDir: './fields',
    cellsDir: './cells',
    widgetsDir: './widgets',
    fields: { 'app.field.disabled': false },
  })
  const plugin = config.plugins.find((entry: { name: string }) => entry.name === 'flint-registry')
  assert.ok(plugin)
  assert.equal(config.base, '/vendor/flint/')
  assert.deepEqual(plugin.config({}, { command: 'serve' }), { base: '/' })
  assert.equal(plugin.config({ base: './' }, { command: 'build' }), undefined)

  plugin.configResolved({ root })
  let manifest!: { pages: string[], components: string[], slots: string[] }
  plugin.generateBundle.call({ emitFile(file: { source: string }) { manifest = JSON.parse(file.source) } })

  assert.ok(manifest.pages.includes('Analytics'))
  assert.ok(manifest.pages.includes('reports/Summary'))
  assert.ok(manifest.components.includes('app.field.stock-code'))
  assert.ok(manifest.components.includes('app.field.billing.invoice-tag'))
  assert.ok(manifest.components.includes('app.cell.order-status'))
  assert.ok(!manifest.components.includes('app.field.disabled'))
  assert.ok(manifest.slots.includes('app.widget.revenue-pulse'))
})

test('flintBuild configureServer writes and cleans up the hot file and invalidates registries on add', async t => {
  const root = mkdtempSync(join(tmpdir(), 'flint-hmr-server-'))
  t.after(() => rmSync(root, { recursive: true, force: true }))
  mkdirSync(join(root, 'pages'), { recursive: true })

  const config = await flintBuild('vue', { pagesDir: './pages', hotFile: 'public/hot' })
  const plugin = config.plugins.find((entry: { name: string }) => entry.name === 'flint-registry')
  plugin.configResolved({ root })

  const httpServer = Object.assign(new EventEmitter(), {
    address: () => ({ address: '127.0.0.1', port: 5179, family: 'IPv4' }),
  })
  const watcher = new EventEmitter()
  const invalidated: string[] = []
  const sent: unknown[] = []
  const server = {
    config: { root, server: {} },
    httpServer,
    watcher,
    moduleGraph: {
      getModuleById: (id: string) => ({ id }),
      invalidateModule: (mod: { id: string }) => { invalidated.push(mod.id) },
    },
    ws: { send: (payload: unknown) => { sent.push(payload) } },
  }

  plugin.configureServer(server)
  httpServer.emit('listening')
  const hotPath = join(root, 'public/hot')
  assert.equal(readFileSync(hotPath, 'utf8'), 'http://127.0.0.1:5179\n')

  const addedPage = join(root, 'pages/NewLive.vue')
  writeFileSync(addedPage, '<template><div /></template>\n')
  watcher.emit('add', addedPage)
  assert.ok(invalidated.includes('\0virtual:flint-pages'))
  assert.deepEqual(sent, [{ type: 'full-reload' }])
  assert.ok(plugin.load('\0virtual:flint-pages').includes('NewLive'))

  httpServer.emit('close')
  assert.equal(existsSync(hotPath), false)
})
