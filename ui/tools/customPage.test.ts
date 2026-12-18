import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test, { type TestContext } from 'node:test'

import { pageShell } from '../src/shared/page.ts'
import { flintBuild, type FlintBuildOptions } from './build.mjs'

function fixture(t: TestContext) {
  const root = mkdtempSync(join(tmpdir(), 'flint-pages-'))
  t.after(() => rmSync(root, { recursive: true, force: true }))
  return root
}

async function registry(client: 'react' | 'vue', root: string, options: FlintBuildOptions) {
  const config = await flintBuild(client, options)
  const plugin = config.plugins?.[1] as {
    api: { componentImports(): string[] }
    configResolved(config: { root: string }): void
    resolveId(id: string): string
    load(id: string): string
    generateBundle(this: { emitFile(file: { source: string }): void }): void
  }
  plugin.configResolved({ root })
  const source = plugin.load(plugin.resolveId('virtual:flint-pages'))
  let manifest!: {
    pages: string[], components: string[], slots: string[],
    extensions?: string[], owners?: Record<string, Record<string, string>>,
  }
  plugin.generateBundle.call({ emitFile(file) { manifest = JSON.parse(file.source) } })
  return { ...manifest, source, imports: plugin.api.componentImports() }
}

for (const client of ['react', 'vue'] as const) {
  test(client + ' installs package components alongside local pages and rejects ambiguous ownership', async t => {
    const root = fixture(t)
    mkdirSync(join(root, 'pages'))
    writeFileSync(join(root, 'pages', client === 'react' ? 'Home.tsx' : 'Home.vue'), '')
    const catalog = {
      id: 'catalog',
      fields: { 'catalog.code': '@example/catalog/code' },
      pages: { 'Catalog/Desk': '@example/catalog/desk' },
      slots: { 'catalog.banner': '@example/catalog/banner' },
    }
    const options = { pagesDir: './pages', extensions: [catalog], slots: { 'flint.search': false } } as const
    const config = await flintBuild(client, options)
    const groups = config.build.rolldownOptions.output.codeSplitting.groups
    const vendor = groups.find(group => group.name === 'vendor').test
    assert.equal(vendor('/app/node_modules/react/index.js'), true)
    assert.equal(vendor('/app/node_modules/@example/catalog/Desk.tsx'), false)
    assert.equal(vendor('/app/node_modules/.pnpm/x/node_modules/@example/catalog/Code.vue'), false)
    assert.equal(vendor('/app/node_modules/@example/catalog-tools/a.js'), true)
    const result = await registry(client, root, options)
    assert.deepEqual(result.components, ['catalog.code'])
    assert.ok(result.slots.includes('catalog.banner'))
    assert.ok(!result.slots.includes('flint.search'))
    assert.ok(result.pages.includes('Catalog/Desk'))
    assert.ok(result.source.includes('automaticPages = ["Catalog/Desk","Home"]'))
    assert.ok(result.source.includes('() => import("@example/catalog/desk")'))
    const extra = (spec: object) => registry(client, root, { ...options, extensions: [catalog, { id: 'orders', ...spec }] })
    await assert.rejects(extra({ id: 'catalog' }), /Duplicate Flint extension: catalog/)
    await assert.rejects(extra({ fields: catalog.fields }), /catalog.code.*catalog and orders/)
    await assert.rejects(extra({ slots: catalog.slots }), /catalog.banner.*catalog and orders/)
    await assert.rejects(extra({ pages: { Home: 'x' } }), /Home.*application and orders/)
    await assert.rejects(extra({ pages: { 'Flint/New': 'x' } }), /Flint\/New.*Flint and orders/)
    await assert.rejects(extra({ fields: { price: './local' } }), /package import/)
    await assert.rejects(registry(client, root, { ...options, fields: catalog.fields }), /application and catalog/)
  })

  test(client + ' tracks two packages and applies explicit host overrides after conflict checks', async t => {
    const root = fixture(t)
    const catalog = {
      id: 'catalog', fields: { code: 'catalog/code' }, pages: { Desk: 'catalog/desk' },
      messages: { en: { 'catalog.name': 'Catalog' } },
    }
    const hints = {
      id: 'hints', slots: { hint: 'hints/hint' },
      messages: { en: { 'hints.code': 'Code' }, RU: { 'hints.code': 'Код' } },
    }
    const overrides = {
      fields: { code: './Code' }, pages: { Desk: './Desk' },
      messages: { EN: { 'hints.code': 'Product code' } },
    }
    const result = await registry(client, root, { extensions: [catalog, hints], overrides })
    assert.deepEqual(result.imports, ['./Code', './Desk', 'catalog/code', 'catalog/desk', 'hints/hint'])
    assert.deepEqual(result.extensions, ['catalog', 'hints'])
    assert.deepEqual(result.owners, {
      pages: { Desk: 'application' }, fields: { code: 'application' }, slots: { hint: 'hints' },
      messages: { 'en:catalog.name': 'catalog', 'en:hints.code': 'application', 'ru:hints.code': 'hints' },
    })
    assert.match(result.source, /automaticPages = \["Desk"\]/)
    assert.match(result.source, /\/Desk"/)
    assert.match(result.source, /"hints.code":"Product code"/)
    assert.match(result.source, /"hints.code":"Код"/)
    const other = (spec: object) => registry(client, root, { extensions: [catalog, hints, { id: 'extra', ...spec }], overrides })
    await assert.rejects(other({ id: 'application' }), /Reserved Flint extension/)
    await assert.rejects(other({ fields: catalog.fields }), /catalog and extra/)
    await assert.rejects(other({ messages: { EN: { 'hints.code': 'Overwritten' } } }), /hints and extra/)
    await assert.rejects(other({ messages: { en: { Save: 'Overwritten' } } }), /namespaced key/)
    await assert.rejects(other({ messages: { en: { 'error.missing': 'Overwritten' } } }), /namespaced key/)
    await assert.rejects(other({ messages: { 'en_uk': {} } }), /Invalid Flint locale/)
    await assert.rejects(registry(client, root, { extensions: [catalog], overrides }), /Unknown Flint message override/)
    await assert.rejects(registry(client, root, { extensions: [hints], overrides }), /Unknown Flint fields override/)
    const removed = await registry(client, root, { extensions: [catalog] })
    assert.deepEqual(removed.extensions, ['catalog'])
    assert.doesNotMatch(removed.source, /hints.code/)
    assert.ok(!removed.slots.includes('hint'))
  })

  test(client + ' page discovery uses relative names and keeps explicit pages and exclusions', async t => {
    const root = fixture(t)
    const options = { pagesDir: './pages', pages: { Explicit: './MyPage', Disabled: false } } as const
    const original = await registry(client, root, options)
    assert.ok(original.pages.includes('Explicit'))
    const suffix = client === 'react' ? 'tsx' : 'vue'
    mkdirSync(join(root, 'pages/Reports'), { recursive: true })
    for (const name of ['Overview', 'Reports/Detail', 'Explicit', 'Disabled']) {
      writeFileSync(join(root, 'pages', name + '.' + suffix), '')
    }
    writeFileSync(join(root, client === 'react' ? 'pages/Other.vue' : 'pages/Other.tsx'), '')
    const result = await registry(client, root, options)
    assert.deepEqual(result.pages.filter(page => !original.pages.includes(page)).sort(), ['Overview', 'Reports/Detail'])
    assert.deepEqual(result.imports, [
      './MyPage', join(root, 'pages', 'Overview.' + suffix), join(root, 'pages', 'Reports/Detail.' + suffix),
    ].sort())
    assert.match(result.source, /export const automaticPages = \["Overview","Reports\/Detail"\]/)
    assert.match(result.source, /\/MyPage"/)
    assert.doesNotMatch(result.source, /\/Explicit\.|Disabled|Other\./)
    const manual = await registry(client, root, { pages: options.pages })
    assert.deepEqual(manual.pages, original.pages)
    mkdirSync(join(root, 'pages/Flint'))
    writeFileSync(join(root, 'pages/Flint/Guest.' + suffix), '')
    await assert.rejects(registry(client, root, options), /Reserved Flint page name/)
  })
}

test('page layout shares shell props with slots and keeps screen data local', () => {
  const navigation = [{ title: 'Reports', url: '/panel/reports' }]
  const slotProps = { 'host.header': { label: 'Ready' } }
  const props = {
    page: { title: 'Reports' }, data: { private: true }, errors: { reason: 'invalid' },
    navigation, slotProps, title: 'Override', other: 'host-prop',
  }
  assert.deepEqual(pageShell(props), { title: 'Reports', navigation, slotProps })
  assert.equal(pageShell({ breadcrumbs: [{ title: 'Host page' }] }).title, 'Host page')
})
