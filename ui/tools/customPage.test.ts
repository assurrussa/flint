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
    configResolved(config: { root: string }): void
    resolveId(id: string): string
    load(id: string): string
    generateBundle(this: { emitFile(file: { source: string }): void }): void
  }
  plugin.configResolved({ root })
  const source = plugin.load(plugin.resolveId('virtual:flint-pages'))
  let pages: string[] = []
  plugin.generateBundle.call({ emitFile(file) { pages = JSON.parse(file.source).pages } })
  return { pages, source }
}

for (const client of ['react', 'vue'] as const) {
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
