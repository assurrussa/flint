import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { checkBundleSizes } from './bundleSizes.mjs'

const distRoot = fileURLToPath(new URL('../dist/', import.meta.url))
const maxInitialBundleBytes = 250 * 1024
const requiredChunks = ['locale-ru', 'richtext-tiptap', 'tus-upload', 'access-security', 'mcp', 'monitors', 'gallery', 'flint-core', 'vendor']
const expectedLayerHeader = /^@layer\s+theme\s*,\s*base\s*,\s*datagrid\s*,\s*flint\.tokens\s*,\s*flint\.base\s*,\s*flint\.layout\s*,\s*flint\.components\s*,\s*flint\.utilities\s*,\s*components\s*,\s*utilities\s*;/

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

    checkBundleSizes(dir)
  })

  test(`${client} stylesheet declares Tailwind-safe flint @layer cascade order with zero unlayered top-level rules`, () => {
    const css = readFileSync(join(distRoot, client, 'style.css'), 'utf8').trimStart()
    assert.match(css, expectedLayerHeader, `${client} style.css must begin with @layer declaration`)
    const header = css.slice(0, css.indexOf(';'))
    const layers = header.replace(/^@layer\s+/, '').split(',').map(name => name.trim())
    assert.ok(layers.indexOf('base') < layers.indexOf('flint.components'), 'Tailwind base/Preflight must precede flint.components')
    assert.ok(layers.indexOf('flint.components') < layers.indexOf('utilities'), 'Tailwind utilities must follow flint.components')
    const unlayered = findTopLevelUnlayeredRules(css)
    assert.deepEqual(unlayered, [], `${client} style.css has unlayered top-level rules: ${unlayered.slice(0, 5).join(' | ')}`)
  })
}
