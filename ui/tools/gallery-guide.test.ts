import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import test from 'node:test'
import ts from 'typescript'
import { compileTemplate, parse } from 'vue/compiler-sfc'
import { exampleLanguages, galleryGuide } from '../src/shared/galleryGuide.ts'

test('each gallery link has one target and one example per client and Go', () => {
  const entries = galleryGuide(true)
  assert.equal(new Set(entries.map(entry => entry.target)).size, entries.length)
  assert.deepEqual(exampleLanguages.map(language => language.key), ['go', 'react', 'vue'])
  for (const entry of entries) {
    for (const { key } of exampleLanguages) assert.ok(entry[key].trim().length, entry.target)
  }
  const grid = entries.find(entry => entry.target === 'gallery-table')!
  for (const { key } of exampleLanguages) assert.match(grid[key], /product.*stock/)
  assert.deepEqual(galleryGuide(false), entries.filter(entry => entry.target !== 'gallery-stock'))
  assert.match(entries.find(entry => entry.target === 'gallery-delivery')!.go, /instructions/)
})

// Public UI components are the PascalCase runtime exports. Exclude type-only
// declarations and helpers, and include the separate standalone grid entry.
function publicComponents(path: string) {
  const source = readFileSync(new URL('../src/' + path, import.meta.url), 'utf8')
  const file = ts.createSourceFile(path, source, ts.ScriptTarget.Latest)
  const names: string[] = []
  for (const node of file.statements) {
    if (ts.isExportDeclaration(node) && !node.isTypeOnly && node.exportClause && ts.isNamedExports(node.exportClause)) {
      for (const item of node.exportClause.elements) {
        if (!item.isTypeOnly) names.push(item.name.text)
      }
    }
    if (ts.isFunctionDeclaration(node) && node.name && node.modifiers?.some(m => m.kind === ts.SyntaxKind.ExportKeyword)) {
      names.push(node.name.text)
    }
  }
  return names.filter(name => /^[A-Z]/.test(name))
}

test('each public component has its own runnable and copyable example for both clients', () => {
  const directory = new URL('../src/shared/examples/', import.meta.url)
  for (const client of ['react', 'vue'] as const) {
    const entries = client === 'react'
      ? ['react/index.tsx', 'datagrid/react/DataGrid.tsx', 'form/react/Form.tsx']
      : ['vue/index.ts', 'datagrid/vue/index.ts', 'form/vue/index.ts']
    const extension = client === 'react' ? '.tsx' : '.vue'
    const files = readdirSync(directory).filter(name => name.endsWith(extension))
    const components = entries.flatMap(publicComponents)
    assert.deepEqual(files.sort(), components.map(name => name + extension).sort())
    for (const name of components) {
      const source = readFileSync(new URL(name + extension, directory), 'utf8')
      assert.ok(source.includes('<' + name + ' '), name)
      assert.ok(source.includes('@assurrussa/flint-' + client), name)
      assert.doesNotMatch(source, /from ['"]\./)
    }
  }
})

test('the guide covers only public components and keeps optional commands separate from the grid SDK', () => {
  const guide = galleryGuide(false)
  for (const client of ['react', 'vue'] as const) {
    const components = client === 'react'
      ? [...publicComponents('react/index.tsx'), ...publicComponents('datagrid/react/DataGrid.tsx')]
      : [...publicComponents('vue/index.ts'), ...publicComponents('datagrid/vue/index.ts')]
    const code = guide.map(item => item[client]).join('\n')
    const tags = [...code.matchAll(/<([A-Z]\w*)\b/g)].map(match => match[1])
    assert.deepEqual(new Set(tags), new Set(components), client)
    assert.ok(code.includes('@assurrussa/flint-' + client + '/datagrid'))
    assert.match(code, /selectedIds\.length/)
  }
  const go = guide.map(item => item.go).join('\n')
  for (const name of ['fields.Slug(', 'fields.SlugFrom(', 'fields.Tree(', 'fields.Gallery(', 'fields.FileFromProfile(', 'flint.EditSections(',
    'flint.DescribeBatchEdit(', 'flint.DescribeAction(', 'resource.Drawer', 'resource.Modal']) {
    assert.ok(go.includes(name), name)
  }
})

test('React snippets parse as component bodies and Vue snippets as templates or setup scripts', () => {
  for (const entry of galleryGuide(true)) {
    const react = ts.transpileModule('function Example() {\n' + entry.react + '\n}', {
      fileName: entry.target + '.tsx', reportDiagnostics: true,
      compilerOptions: { jsx: ts.JsxEmit.ReactJSX, target: ts.ScriptTarget.ESNext },
    })
    assert.deepEqual(react.diagnostics, [], entry.target)
    const filename = entry.target + '.vue'
    const source = entry.vue.startsWith('<script') ? entry.vue : '<template>' + entry.vue + '</template>'
    const { descriptor, errors } = parse(source, { filename })
    assert.deepEqual(errors, [], entry.target)
    if (descriptor.scriptSetup) {
      const setup = ts.transpileModule(descriptor.scriptSetup.content, { reportDiagnostics: true })
      assert.deepEqual(setup.diagnostics, [], entry.target)
    }
    if (descriptor.template) {
      const result = compileTemplate({ source: descriptor.template.content, id: entry.target, filename })
      assert.deepEqual(result.errors, [], entry.target)
    }
  }
})
