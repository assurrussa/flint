import assert from 'node:assert/strict'
import test from 'node:test'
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
