import assert from 'node:assert/strict'
import test from 'node:test'

import { recordFieldHref, recordMediaSource } from '../src/shared/recordDetail.ts'

test('field links keep the anchor while media requests omit it', t => {
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'window')
  Object.defineProperty(globalThis, 'window', {
    configurable: true,
    value: { location: new URL('https://flint.test/office/files') },
  })
  t.after(() => {
    if (previous) Object.defineProperty(globalThis, 'window', previous)
    else Reflect.deleteProperty(globalThis, 'window')
  })
  const target = '/office/posts/36/view?source=files#details'
  assert.equal(recordFieldHref(target), target)
  assert.equal(recordMediaSource(target), '/office/posts/36/view?source=files')
  for (const value of [undefined, '//external.test/path', '/\\external.test/path', 'https://flint.test/office', 'javascript:alert(1)']) {
    assert.equal(recordFieldHref(value), '')
  }
})
