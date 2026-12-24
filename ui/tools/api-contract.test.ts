import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { appendFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import test, { type TestContext } from 'node:test'
import { fileURLToPath } from 'node:url'
import { checkPackedSDK, checkSDK, compare, referenceVersion } from './api-contract.mjs'

const ui = fileURLToPath(new URL('..', import.meta.url))

test('classifies additions separately from missing and changed declarations', () => {
  assert.equal(compare({ handle: 'func(int)' }, { handle: 'func(int)', optional: true }).status, 'additive')
  assert.equal(compare({ handle: 'func(int)' }, { handle: 'func(bool)' }).status, 'breaking')
  assert.equal(compare({ handle: 'func(int)' }, {}).status, 'breaking')
  assert.equal(compare({ handle: 'func(int)' }, { handle: 'func(int)' }).status, 'compatible')
})

function fixture(dir: string, props: string) {
  const write = (name: string, text: string) => {
    const path = join(dir, name)
    mkdirSync(dirname(path), { recursive: true })
    writeFileSync(path, text)
  }
  write('src/react/index.tsx', 'export function Card(props: {' + props + '}) { return null }')
  write('src/vue/index.ts', "export { default as Card } from './Card.vue'")
  write('src/react/controllers.ts', 'export function createWriteState() { return {} }')
  write('src/vue/controllers.ts', 'export function createWriteState() { return {} }')
  write('src/vue/Card.vue', `<script setup lang="ts">
defineProps<{${props}}>()
</script>
<template><div>{{ title }}</div></template>
`)
  write('src/datagrid/react/DataGrid.tsx', 'export interface GridProps<Row> { rows: Row[] }')
  write('src/datagrid/vue/index.ts', 'export interface GridProps<Row> { rows: Row[] }')
  write('src/form/react/Form.tsx', 'export interface FormProps { values: Record<string, string | boolean> }')
  write('src/form/vue/index.ts', 'export interface FormProps { values: Record<string, string | boolean> }')
  write('tools/build.d.mts', 'export declare function build(client: string): void')
  write('src/shared/virtual.d.ts', '')
}

function fixturePair(t: TestContext, ownArchive?: 'base/ui' | 'candidate') {
  const work = mkdtempSync(join(tmpdir(), 'flint-sdk-compat-'))
  t.after(() => rmSync(work, { recursive: true, force: true }))
  symlinkSync(join(ui, 'node_modules'), join(work, 'node_modules'))
  for (const dir of ['base/ui', 'candidate']) {
    const path = join(work, dir)
    fixture(path, 'title: string')
    for (const client of ['react', 'vue']) {
      const dir = join(path, 'dist', client)
      mkdirSync(dir, { recursive: true })
      writeFileSync(join(dir, 'flint-manifest.json'), JSON.stringify({
        client, contract: 9, treePicker: true, htmlEditor: true, pages: [], components: [], slots: [],
      }))
    }
    if (ownArchive === dir) mkdirSync(join(path, 'sdk'))
    else symlinkSync(join(ui, 'sdk'), join(path, 'sdk'))
  }
  return work
}

test('previous React and Vue callers accept optional props and reject a changed prop type', t => {
  const work = fixturePair(t)
  for (const client of ['react', 'vue']) {
    fixture(join(work, 'candidate'), 'title: string, label?: string')
    const ok = checkSDK(work, ui, client).result
    assert.equal(ok.status, 'compatible', ok.diagnostics?.join('\n'))
    fixture(join(work, 'candidate'), 'title: number')
    const broken = checkSDK(work, ui, client).result
    assert.equal(broken.status, 'breaking', client + ' did not reject title: number')
    assert.match(broken.diagnostics.join('\n'), /title/)
  }
})

test('previous build calls still accept their argument tuples', t => {
  const work = fixturePair(t)
  const before = join(work, 'base/ui/tools/build.d.mts')
  const after = join(work, 'candidate/tools/build.d.mts')
  writeFileSync(before, 'export declare function build(client: string, options?: object): void')
  writeFileSync(after, 'export declare function build(client: string, options?: object, debug?: boolean): void')
  const ok = checkSDK(work, ui, 'react').result
  assert.equal(ok.status, 'compatible', ok.diagnostics?.join('\n'))
  writeFileSync(after, 'export declare function build(client: string): void')
  const broken = checkSDK(work, ui, 'react').result
  assert.equal(broken.status, 'breaking')
  assert.match(broken.diagnostics.join('\n'), /options/)
})

test('client identity and previously enabled manifest capabilities are preserved', t => {
  const work = fixturePair(t)
  const file = join(work, 'candidate/dist/vue/flint-manifest.json')
  const bundle = JSON.parse(readFileSync(file, 'utf8'))
  bundle.slugEditor = true
  writeFileSync(file, JSON.stringify(bundle))
  const added = checkSDK(work, ui, 'vue').result
  assert.equal(added.status, 'additive')
  assert.deepEqual(added.added, ['capability:slugEditor'])
  bundle.client = 'react'
  delete bundle.treePicker
  bundle.htmlEditor = false
  writeFileSync(file, JSON.stringify(bundle))
  const broken = checkSDK(work, ui, 'vue').result
  assert.equal(broken.status, 'breaking')
  assert.deepEqual(broken.removed.sort(), ['capability:htmlEditor', 'capability:treePicker'])
  assert.deepEqual(broken.changed, ['client'])
})

test('a generic page preserves default arguments and accepts additional optional parameters', t => {
  const work = fixturePair(t)
  const before = join(work, 'base/ui/src/react/index.tsx')
  const after = join(work, 'candidate/src/react/index.tsx')
  writeFileSync(before, 'export interface PageProps<T = null> { data: T }')
  writeFileSync(after, 'export interface PageProps<T = null, U = string> { data: T, hint?: U }')
  const ok = checkSDK(work, ui, 'react').result
  assert.equal(ok.status, 'compatible', ok.diagnostics?.join('\n'))
  writeFileSync(after, 'export interface PageProps<T> { data: T }')
  const broken = checkSDK(work, ui, 'react').result
  assert.equal(broken.status, 'breaking')
  assert.match(broken.diagnostics.join('\n'), /PageProps.*requires/)
})

test('typed widgets and pages keep their consumer payload type', t => {
  const work = fixturePair(t)
  for (const client of ['react', 'vue']) {
    const file = client === 'react' ? 'src/react/index.tsx' : 'src/vue/index.ts'
    const name = client === 'react' ? 'CustomWidgetProps' : 'PageProps'
    appendFileSync(join(work, 'base/ui', file), '\nexport interface ' + name + '<T> { data?: T }')
    appendFileSync(join(work, 'candidate', file), '\nexport interface ' + name + '<T> { data?: T | string }')
    const { result } = checkSDK(work, ui, client)
    assert.equal(result.status, 'breaking', name + ' accepted a widened payload')
    assert.match(result.diagnostics.join('\n'), /data/)
  }
})

test('adding the standalone form entry supports earlier SDKs without form sources', t => {
  const work = fixturePair(t, 'base/ui')
  const base = join(work, 'base/ui')
  rmSync(join(base, 'src/form'), { recursive: true })
  for (const client of ['react', 'vue']) {
    const file = 'flint-' + client + '.tgz'
    const unpacked = join(work, client)
    mkdirSync(unpacked)
    execFileSync('tar', ['-xzf', join(ui, 'sdk', file), '-C', unpacked])
    const pkg = join(unpacked, 'package/package.json')
    const sdk = JSON.parse(readFileSync(pkg, 'utf8'))
    delete sdk.exports['./form']
    writeFileSync(pkg, JSON.stringify(sdk))
    execFileSync('tar', ['-czf', join(base, 'sdk', file), '--exclude=package/form', '-C', unpacked, 'package'])
    const { result } = checkSDK(work, ui, client)
    assert.equal(result.status, 'additive', result.diagnostics?.join('\n'))
    assert.ok(result.added.includes('./form:FormProps'))
    assert.ok(result.added.includes('exports:./form:types'))
  }
})

test('a declared SDK entry must resolve inside its own archive', t => {
  const work = fixturePair(t, 'candidate')
  const next = join(work, 'candidate')
  for (const client of ['react', 'vue']) {
    const file = 'flint-' + client + '.tgz'
    const unpacked = join(work, client)
    mkdirSync(unpacked)
    execFileSync('tar', ['-xzf', join(ui, 'sdk', file), '-C', unpacked])
    const pkg = join(unpacked, 'package/package.json')
    const sdk = JSON.parse(readFileSync(pkg, 'utf8'))
    // Keep both standalone mappings untouched but omit their files.
    sdk.exports['./build'].types = sdk.exports['.'].types
    writeFileSync(pkg, JSON.stringify(sdk))
    execFileSync('tar', ['-czf', join(next, 'sdk', file), '--exclude=package/datagrid', '--exclude=package/form', '-C', unpacked, 'package'])
    const { result } = checkSDK(work, ui, client)
    assert.equal(result.status, 'breaking', client + ' accepted a missing DataGrid entry')
    assert.deepEqual(result.changed, ['exports:./build:types'])
    assert.match(result.diagnostics.join('\n'), /datagrid.*types/)
    assert.match(result.diagnostics.join('\n'), /datagrid.*import/)
    assert.match(result.diagnostics.join('\n'), /form.*types/)
    assert.match(result.diagnostics.join('\n'), /form.*import/)
  }
})

test('an archive with a missing /form or incompatible change event is not an upgrade', t => {
  const work = fixturePair(t, 'candidate')
  const candidate = join(work, 'candidate')
  symlinkSync(join(ui, 'tsconfig.json'), join(candidate, 'tsconfig.json'))
  symlinkSync(join(ui, 'node_modules'), join(candidate, 'node_modules'))
  for (const client of ['react', 'vue']) {
    const file = 'flint-' + client + '-components.tgz'
    const unpacked = join(work, 'unpack-' + client)
    mkdirSync(unpacked)
    execFileSync('tar', ['-xzf', join(ui, 'sdk', file), '-C', unpacked])
    const compareArchive = (probe: string) => {
      execFileSync('tar', ['-czf', join(candidate, 'sdk', file), '-C', unpacked, 'package'])
      return checkPackedSDK(join(work, client + probe), candidate, ui, client, true).result
    }
    const manifest = join(unpacked, 'package/package.json')
    const original = readFileSync(manifest, 'utf8')
    const pkg = JSON.parse(original)
    delete pkg.exports['./form']
    writeFileSync(manifest, JSON.stringify(pkg))
    const missing = compareArchive('missing')
    assert.equal(missing.status, 'breaking')
    assert.match(missing.diagnostics.join('\n'), /missing \.\/form/)
    writeFileSync(manifest, original)
    const decl = join(unpacked, 'package/form', client, 'Form.d.ts')
    const text = readFileSync(decl, 'utf8')
    assert.match(text, /key: string, value: FormValue/)
    writeFileSync(decl, text.replaceAll('key: string, value: FormValue', 'key: number, value: FormValue'))
    const changed = compareArchive('event')
    assert.equal(changed.status, 'breaking')
    assert.match(changed.diagnostics.join('\n'), /onChange|key: number/)
  }
})

test('adding the controllers entry supports earlier SDKs without controllers sources', t => {
  const work = fixturePair(t, 'base/ui')
  const base = join(work, 'base/ui')
  for (const client of ['react', 'vue']) {
    rmSync(join(base, 'src', client, 'controllers.ts'))
    const file = 'flint-' + client + '.tgz'
    const unpacked = join(work, client)
    mkdirSync(unpacked)
    execFileSync('tar', ['-xzf', join(ui, 'sdk', file), '-C', unpacked])
    const pkg = join(unpacked, 'package/package.json')
    const sdk = JSON.parse(readFileSync(pkg, 'utf8'))
    delete sdk.exports['./controllers']
    writeFileSync(pkg, JSON.stringify(sdk))
    execFileSync('tar', ['-czf', join(base, 'sdk', file), `--exclude=package/${client}/controllers*`, '-C', unpacked, 'package'])
    const { result } = checkSDK(work, ui, client)
    assert.equal(result.status, 'additive', result.diagnostics?.join('\n'))
    assert.ok(result.added.includes('./controllers:createWriteState'))
    assert.ok(result.added.includes('exports:./controllers:types'))
    assert.ok(result.added.includes('exports:./controllers:import'))
  }
})

test('removing or breaking the controllers entry is reported as breaking', t => {
  const work = fixturePair(t, 'candidate')
  const next = join(work, 'candidate')
  for (const client of ['react', 'vue']) {
    const file = 'flint-' + client + '.tgz'
    const unpacked = join(work, client)
    mkdirSync(unpacked)
    execFileSync('tar', ['-xzf', join(ui, 'sdk', file), '-C', unpacked])
    const pkg = join(unpacked, 'package/package.json')
    const originalPkg = readFileSync(pkg, 'utf8')
    const sdk = JSON.parse(originalPkg)
    delete sdk.exports['./controllers']
    writeFileSync(pkg, JSON.stringify(sdk))
    execFileSync('tar', ['-czf', join(next, 'sdk', file), `--exclude=package/${client}/controllers*`, '-C', unpacked, 'package'])
    const removed = checkSDK(work, ui, client).result
    assert.equal(removed.status, 'breaking', client + ' accepted removing ./controllers')
    assert.ok(removed.removed.includes('./controllers:createWriteState'))
    assert.ok(removed.removed.includes('exports:./controllers:types'))
    assert.ok(removed.removed.includes('exports:./controllers:import'))

    writeFileSync(pkg, originalPkg)
    execFileSync('tar', ['-czf', join(next, 'sdk', file), `--exclude=package/${client}/controllers*`, '-C', unpacked, 'package'])
    const missingTargets = checkSDK(work, ui, client).result
    assert.equal(missingTargets.status, 'breaking', client + ' accepted missing ./controllers files')
    assert.match(missingTargets.diagnostics.join('\n'), /controllers.*types/)
    assert.match(missingTargets.diagnostics.join('\n'), /controllers.*import/)

    const brokenSpec = JSON.parse(originalPkg)
    brokenSpec.exports['./controllers'].types = './missing/controllers.d.ts'
    brokenSpec.exports['./controllers'].import = './missing/controllers.js'
    writeFileSync(pkg, JSON.stringify(brokenSpec))
    execFileSync('tar', ['-czf', join(next, 'sdk', file), '-C', unpacked, 'package'])
    const badTargets = checkSDK(work, ui, client).result
    assert.equal(badTargets.status, 'breaking', client + ' accepted invalid ./controllers targets')
    assert.ok(badTargets.removed.includes('exports:./controllers:types'))
    assert.ok(badTargets.removed.includes('exports:./controllers:import'))
    assert.match(badTargets.diagnostics.join('\n'), /controllers.*types/)
    assert.match(badTargets.diagnostics.join('\n'), /controllers.*import/)
  }
})

test('reference rejects mixed channels even without a selected SDK version', () => {
  const entry = (client: string, version: string) => ({ client, identity: { version }, bundle: { sdkVersion: version } })
  const pair = [entry('react', '1.0.0-rc.3'), entry('vue', '1.0.0-rc.3')]
  assert.equal(referenceVersion(pair), '1.0.0-rc.3')
  assert.throws(() => referenceVersion([pair[0], entry('vue', '1.0.0')]), /Mismatched SDK version for vue/)
  assert.throws(() => referenceVersion(pair, '1.0.0'), /Mismatched SDK version for react/)
  pair[1].bundle.sdkVersion = '1.0.0'
  assert.throws(() => referenceVersion(pair), /Mismatched SDK version for vue/)
})

test('React and Vue SDK entry points export RowActions and RowActionsProps', () => {
  for (const rel of [
    'src/react/index.tsx',
    'src/react/ui.ts',
    'src/vue/index.ts',
    'src/vue/ui.ts',
  ]) {
    const content = readFileSync(join(ui, rel), 'utf8')
    assert.match(content, /\bRowActions\b/, `${rel} must export RowActions`)
    assert.match(content, /\bRowActionsProps\b/, `${rel} must export RowActionsProps`)
  }
})
