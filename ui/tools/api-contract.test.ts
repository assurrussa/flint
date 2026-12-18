import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { checkSDK, compare } from './api-contract.mjs'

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
  write('src/vue/Card.vue', `<script setup lang="ts">
defineProps<{${props}}>()
</script>
<template><div>{{ title }}</div></template>
`)
  write('src/datagrid/react/DataGrid.tsx', 'export interface GridProps<Row> { rows: Row[] }')
  write('src/datagrid/vue/index.ts', 'export interface GridProps<Row> { rows: Row[] }')
  write('tools/build.d.mts', 'export declare function build(client: string): void')
  write('src/shared/virtual.d.ts', '')
}

test('previous React and Vue callers accept optional props and reject a changed prop type', t => {
  const work = mkdtempSync(join(tmpdir(), 'flint-sdk-compat-'))
  t.after(() => rmSync(work, { recursive: true, force: true }))
  symlinkSync(join(ui, 'node_modules'), join(work, 'node_modules'))
  for (const dir of ['base/ui', 'candidate']) {
    const path = join(work, dir)
    fixture(path, 'title: string')
    for (const folder of ['sdk', 'dist']) symlinkSync(join(ui, folder), join(path, folder))
  }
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
