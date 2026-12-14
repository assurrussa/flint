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

test('normalized record paths remain same-origin when resolved a second time', t => {
  const location = new URL('https://flint.test/office/files')
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'window')
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { location } })
  t.after(() => {
    if (previous) Object.defineProperty(globalThis, 'window', previous)
    else Reflect.deleteProperty(globalThis, 'window')
  })

  for (const resolve of [recordFieldHref, recordMediaSource]) {
    for (const path of ['/office/./files?size=1#info', '/office/..//files/36?size=1#info', '/office/%2e%2e//files/36']) {
      const href = resolve(path)
      if (href) assert.equal(new URL(href, location).origin, location.origin)
    }
    assert.equal(resolve('/office/..//files/36'), '')
    assert.equal(resolve('/office/%2e%2e//files/36'), '')
  }
})
