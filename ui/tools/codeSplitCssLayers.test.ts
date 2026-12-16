import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import ts from 'typescript'
import { basename, dirname, join } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

const distRoot = fileURLToPath(new URL('../dist/', import.meta.url))
const maxInitialBundleBytes = 250 * 1024
const requiredChunks = ['richtext-tiptap', 'tus-upload', 'access-security', 'mcp', 'monitors', 'gallery', 'flint-core', 'vendor']
const expectedLayerHeader = /^@layer\s+datagrid\s*,\s*flint\.tokens\s*,\s*flint\.base\s*,\s*flint\.layout\s*,\s*flint\.components\s*,\s*flint\.utilities\s*;/

function findTopLevelUnlayeredRules(css: string): string[] {
  const unlayered: string[] = []
  let depth = 0
  let i = 0
  let inComment = false
  let inString: string | null = null
  let buffer = ''

  while (i < css.length) {
    const ch = css[i]!
    const next = css[i + 1]
    if (inComment) {
      if (ch === '*' && next === '/') {
        inComment = false
        i += 2
        continue
      }
      i++
      continue
    }
    if (inString) {
      if (ch === '\\') {
        i += 2
        continue
      }
      if (ch === inString) inString = null
      i++
      continue
    }
    if (ch === '/' && next === '*') {
      inComment = true
      i += 2
      continue
    }
    if (ch === '"' || ch === "'") {
      inString = ch
      if (depth === 0) buffer += ch
      i++
      continue
    }
    if (ch === '{') {
      if (depth === 0) {
        const prelude = buffer.trim()
        if (prelude && !/^@(?:layer|keyframes|property)\b/i.test(prelude)) {
          unlayered.push(prelude)
        }
        buffer = ''
      }
      depth++
      i++
      continue
    }
    if (ch === '}') {
      depth = Math.max(0, depth - 1)
      i++
      continue
    }
    if (ch === ';' && depth === 0) {
      const statement = buffer.trim()
      if (statement && !/^@(?:layer|charset|import)\b/i.test(statement)) {
        unlayered.push(statement)
      }
      buffer = ''
      i++
      continue
    }
    if (depth === 0) buffer += ch
    i++
  }
  return unlayered
}

for (const client of ['react', 'vue'] as const) {
  test(`${client} bundle splits lazy chunks without importing unversioned app.js`, () => {
    const dir = join(distRoot, client)
    const entrySize = statSync(join(dir, 'app.js')).size
    assert.ok(entrySize > 0 && entrySize < maxInitialBundleBytes, `${client} app.js size ${entrySize} exceeds ${maxInitialBundleBytes}`)

    const assetsDir = join(dir, 'assets')
    const chunkFiles = readdirSync(assetsDir).filter(name => name.endsWith('.js'))
    assert.ok(chunkFiles.length >= requiredChunks.length, `${client} expected lazy chunks in assets/`)

    for (const chunkName of requiredChunks) {
      assert.ok(
        chunkFiles.some(file => file.startsWith(`${chunkName}-`)),
        `${client} missing expected chunk prefix ${chunkName}- in [${chunkFiles.join(', ')}]`,
      )
    }

    for (const file of chunkFiles) {
      const source = readFileSync(join(assetsDir, file), 'utf8')
      assert.ok(
        !/["']\.\.\/app\.js["']/.test(source),
        `${client} lazy chunk assets/${file} must not import unversioned ../app.js`,
      )
    }

    // Check the whole synchronous import graph. A lazy feature may be pulled
    // in through a shared chunk even if neither entry mentions it directly.
    const seen = new Set<string>()
    function measure(path: string): number {
      if (seen.has(path)) return 0
      seen.add(path)
      assert.doesNotMatch(basename(path), /^(richtext-tiptap|tus-upload)-/)
      const source = readFileSync(path, 'utf8')
      const file = ts.createSourceFile(path, source, ts.ScriptTarget.Latest, false, ts.ScriptKind.JS)
      let size = Buffer.byteLength(source)
      for (const statement of file.statements) {
        if (!ts.isImportDeclaration(statement) && !ts.isExportDeclaration(statement)) continue
        const specifier = statement.moduleSpecifier
        if (specifier && ts.isStringLiteral(specifier) && specifier.text.startsWith('.')) {
          size += measure(join(dirname(path), specifier.text))
        }
      }
      return size
    }
    const budget = client === 'react' ? 600_000 : 450_000
    const size = measure(join(dir, 'app.js'))
    assert.ok(size <= budget, client + ' static imports total ' + size + ' bytes, limit ' + budget)
    // The first list visit loads more code than the application entry does.
    // Merely importing a form control must not mount or preload an editor.
    for (const name of chunkFiles.filter(name => /^(IndexPage|FormPage)-/.test(name))) {
      measure(join(assetsDir, name))
    }
  })

  test(`${client} stylesheet declares flint @layer cascade order with zero unlayered top-level rules`, () => {
    const css = readFileSync(join(distRoot, client, 'style.css'), 'utf8').trimStart()
    assert.match(css, expectedLayerHeader, `${client} style.css must begin with @layer declaration`)
    const unlayered = findTopLevelUnlayeredRules(css)
    assert.deepEqual(unlayered, [], `${client} style.css has unlayered top-level rules: ${unlayered.slice(0, 5).join(' | ')}`)
  })
}
