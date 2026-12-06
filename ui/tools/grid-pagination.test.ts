import assert from 'node:assert/strict'
import { test } from 'node:test'
import { gridPageLinks } from '../src/datagrid/contract.ts'

test('numbered pagination uses a bounded window and an exact total', () => {
  assert.deepEqual(gridPageLinks({ page: 500, pageSize: 10, total: 10_000 }, { style: 'links' }), {
    previous: { page: 499 }, next: { page: 501 }, numbers: [1, null, 498, 499, 500, 501, 502, null, 1000],
  })
  assert.deepEqual(gridPageLinks({ page: 1, pageSize: 10, total: 20 }, { style: 'links' }).numbers, [1, 2])
  assert.deepEqual(gridPageLinks({ page: 1, pageSize: 10, total: 0 }, { style: 'links' }).numbers, [])
})

test('simple and cursor pagination do not invent totals or numbered links', () => {
  const page = { page: 1, pageSize: 25, total: -1 }
  assert.deepEqual(gridPageLinks(page, { strategy: 'simple' }, { next: true }).next, { page: 2 })
  assert.deepEqual(gridPageLinks(page, { strategy: 'cursor', style: 'load-more' }, {
    previousCursor: 'back', nextCursor: 'forward',
  }), { previous: { cursor: 'back' }, next: { cursor: 'forward' }, numbers: [] })
  assert.equal(gridPageLinks(page, { strategy: 'cursor' }).next, undefined)
})

test('a counted page derives its next link from the page count, not optional navigation metadata', () => {
  const links = gridPageLinks({ page: 1, pageSize: 25, total: 26 }, { strategy: 'counted' }, { next: false })
  assert.deepEqual(links.next, { page: 2 })
})
