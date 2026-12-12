import assert from 'node:assert/strict'
import { test } from 'node:test'
import { moveColumn, normalizeGridLayout, visibleGridColumns } from '../src/datagrid/layout.ts'

const columns = [{ key: 'id' }, { key: 'title' }, { key: 'store' }, { key: 'seller' }]

test('layouts follow current public field keys, pin groups and declaration order', () => {
  const layout = normalizeGridLayout(columns, { stickyHeader: true, columns: [
    { key: 'id', pin: 'right', width: 30 }, { key: 'title', hidden: true }, { key: 'unreadable' },
    { key: 'title' }, { key: 'seller', pin: 'left', width: 5000 },
  ] })
  assert.deepEqual(layout, { stickyHeader: true, columns: [
    { key: 'seller', pin: 'left', width: 960 }, { key: 'title', hidden: true },
    { key: 'store' }, { key: 'id', pin: 'right', width: 64 },
  ] })
  assert.deepEqual(visibleGridColumns(columns, layout), [columns[3], columns[2], columns[0]])
  assert.deepEqual(normalizeGridLayout(columns, layout), layout)
  assert.deepEqual(visibleGridColumns(columns, moveColumn(layout, 'id', 0)), [columns[0], columns[3], columns[2]])
  assert.deepEqual(visibleGridColumns(columns, layout), [columns[3], columns[2], columns[0]])
})

test('layout reconciles a change in available columns without hiding the entire table', () => {
  const hidden = { columns: columns.map(({ key }) => ({ key, hidden: true })) }
  assert.deepEqual(visibleGridColumns(columns, hidden), [columns[0]])
  assert.deepEqual(visibleGridColumns(columns.slice(2), hidden), [columns[2]])
  assert.deepEqual(visibleGridColumns([], hidden), [])
  assert.deepEqual(visibleGridColumns(columns), columns)
  assert.equal(normalizeGridLayout(columns).density, undefined)
})
