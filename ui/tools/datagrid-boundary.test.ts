import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join, relative, resolve, sep } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../src/datagrid/', import.meta.url))
const allowedPackages = new Set(['react', 'vue'])

test('standalone grid imports only its own files and the rendering frameworks', () => {
  for (const entry of readdirSync(root, { recursive: true, withFileTypes: true })) {
    if (!entry.isFile() || !/\.(?:tsx?|vue|css)$/.test(entry.name)) continue
    const path = join(entry.parentPath, entry.name)
    const text = readFileSync(path, 'utf8')
    for (const match of text.matchAll(/(?:\bfrom\s+|^\s*import\s+|\bimport\(\s*|@import\s+)['"]([^'"]+)['"]/gm)) {
      const module = match[1]!
      if (module.startsWith('.')) {
        const target = relative(root, resolve(dirname(path), module))
        assert.ok(target !== '..' && !target.startsWith('..' + sep), path + ': ' + module)
      } else {
        assert.ok(allowedPackages.has(module), path + ': ' + module)
      }
    }
  }
})
