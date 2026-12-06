import assert from 'node:assert/strict'
import { test } from 'node:test'
import { gridImageURL } from '../src/datagrid/media.ts'

test('grid media allows local paths and HTTPS without URL credentials', () => {
  for (const source of ['/assets/test.svg', 'https://cdn.example.test/avatar.jpg']) {
    assert.equal(gridImageURL(source), source)
  }
  for (const source of [null, '', 'http://unsafe.test/a', '//other.test/a', '/\\other.test/a',
    ' https://example.test/avatar.jpg', 'https://user:pass@example.test/avatar.jpg', 'javascript:alert(1)',
    'data:image/png;base64,abcd', 'https://', '/assets/line\nfeed.svg']) {
    assert.equal(gridImageURL(source), undefined)
  }
})
