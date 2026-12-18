import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

for (const client of ['react', 'vue']) {
  test(client + ' inventory covers the final CSS, lazy pages, shared chunks and assets', () => {
    const root = fileURLToPath(new URL('../dist/' + client, import.meta.url))
    const manifest = 'flint-manifest.json'
    const { assetHashes } = JSON.parse(readFileSync(join(root, manifest), 'utf8'))
    const files = readdirSync(root, { recursive: true, withFileTypes: true })
      .filter(entry => entry.isFile() && entry.name !== manifest)
    const expected: Record<string, string> = Object.create(null)
    for (const file of files) {
      const path = join(file.parentPath, file.name)
      const key = path.slice(root.length + 1).replaceAll('\\', '/')
      expected[key] = createHash('sha256').update(readFileSync(path)).digest('hex')
    }
    assert.deepEqual(assetHashes, { ...expected })
    assert.ok(Object.keys(assetHashes).some(name => /^assets\/IndexPage-.*\.js$/.test(name)))
    const notices = readFileSync(join(root, 'third-party-notices.md'), 'utf8')
    for (const family of ['inter', 'manrope', 'fira-code']) {
      assert.ok(notices.includes('## ' + family + ' (OFL-1.1)'), family + ' license')
      for (const subset of ['latin', 'cyrillic']) {
        const prefix = 'assets/' + family + '-' + subset + '-'
        assert.ok(Object.keys(assetHashes).some(name => name.startsWith(prefix) && name.endsWith('.woff2')), prefix)
      }
    }
  })
}
