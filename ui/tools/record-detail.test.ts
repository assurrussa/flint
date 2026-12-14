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

test('only explicitly opted-in fields accept absolute HTTPS destinations', () => {
  const valid = 'https://example.test:65535/services?source=flint#hours'
  assert.equal(recordFieldHref(valid), '')
  assert.equal(recordMediaSource(valid), '')
  assert.equal(recordFieldHref(valid, true), valid)
  for (const value of [
    undefined, '', '/office/records', '//example.test/path', 'http://example.test',
    'https:/example.test', 'https:///example.test', 'https://:443/path', 'https://@example.test',
    'https://alice@example.test', 'https://alice:secret@example.test', 'https://%61lice@example.test',
    'javascript:alert(1)', 'https://example.test/a\r\nb', ' https://example.test',
    String.raw`https://example.test\elsewhere.test`, 'https://example.test:invalid/path',
    'https://example.test:/path', 'https://example.test:65536/path',
  ]) assert.equal(recordFieldHref(value, true), '')
})
