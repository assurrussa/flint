import assert from 'node:assert/strict'
import { test } from 'node:test'
import { richTextCount } from '../src/shared/richTextCount.ts'

test('word counts cross formatting and line boundaries without counting punctuation or emoji as words', () => {
  assert.deepEqual(richTextCount([]), { words: 0, characters: 0 })
  assert.deepEqual(richTextCount(['Первое!', 'cafe\u0301 👨‍👩‍👧\nnext']), { words: 3, characters: 17 })
})

test('the editor can load counts without Intl.Segmenter', async () => {
  const original = Object.getOwnPropertyDescriptor(Intl, 'Segmenter')
  try {
    Object.defineProperty(Intl, 'Segmenter', { configurable: true, value: undefined })
    const url = new URL('../src/shared/richTextCount.ts?no-segmenter', import.meta.url)
    const { richTextCount: approximate } = await import(url.href)
    assert.deepEqual(approximate(['Привет!', 'world 🙂\nword']), { words: 3, characters: 18 })
  } finally {
    if (original) Object.defineProperty(Intl, 'Segmenter', original)
    else Reflect.deleteProperty(Intl, 'Segmenter')
  }
})
