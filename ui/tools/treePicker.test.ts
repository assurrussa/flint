import assert from 'node:assert/strict'
import test from 'node:test'

import { buildVisibleTreeRows, createTreePicker, type TreePage } from '../src/shared/treePicker.ts'

test('tree picker lazily loads branches, marks indeterminate without adding hidden kids, and guards cycles', async () => {
  const calls: Array<{ parent?: string, q?: string }> = []
  const picker = createTreePicker()
  picker.configure(async (query): Promise<TreePage> => {
    calls.push(query)
    if (query.q) {
      return {
        nodes: [{ id: '3', parentId: '2', label: 'Backend', hasChildren: false, selectable: true, path: ['Company', 'Engineering'] }],
      }
    }
    if (query.parent === '1') {
      return {
        nodes: [
          { id: '2', parentId: '1', label: 'Engineering', hasChildren: true, selectable: false },
          // Deliberate cycle node referencing ancestor '1'
          { id: '1', parentId: '1', label: 'Cycle Back', hasChildren: true, selectable: false },
        ],
      }
    }
    if (query.parent === '2') {
      return {
        nodes: [
          { id: '3', parentId: '2', label: 'Backend', hasChildren: false, selectable: true },
          { id: '4', parentId: '2', label: 'Frontend', hasChildren: false, selectable: true },
        ],
      }
    }
    return {
      nodes: [{ id: '1', label: 'Company', hasChildren: true, selectable: false }],
    }
  })

  await picker.open()
  assert.equal(calls.length, 1)
  assert.equal(picker.getState().roots.length, 1)

  await picker.toggleExpand('1')
  await picker.toggleExpand('2')
  // Cycle node '1' under '1' is filtered out by ancestor guard!
  const rows = buildVisibleTreeRows(picker.getState(), ['3'], true)
  assert.deepEqual(rows.map(r => [r.node.id, r.level, r.selected, r.indeterminate]), [
    ['1', 1, false, true],
    ['2', 2, false, true],
    ['3', 3, true, false],
    ['4', 3, false, false],
  ])

  // Selecting non-selectable branch returns undefined (leafOnly invariant).
  assert.equal(picker.selectNode(rows[1].node, ['3'], true, 10), undefined)
  // Selecting explicit leaf appends only that explicit ID.
  assert.deepEqual(picker.selectNode(rows[3].node, ['3'], true, 10), ['3', '4'])
  // Removing explicit ID keeps other IDs intact.
  assert.deepEqual(picker.removeId('3', ['3', '4'], true), ['4'])

  // Search returns flat results with ancestor path and remembers full path label.
  picker.setTerm('Back', 0)
  await new Promise(resolve => setTimeout(resolve, 10))
  const searchRows = buildVisibleTreeRows(picker.getState(), ['3'], true)
  assert.equal(searchRows.length, 1)
  assert.deepEqual(searchRows[0].node.path, ['Company', 'Engineering'])
  assert.equal(picker.getState().labels['3'], 'Company / Engineering / Backend')
  picker.dispose()
})

test('unavailable nodes keep the supplied explanation and reject malformed reasons', async () => {
  const picker = createTreePicker()
  const node = { id: '1', label: 'Pricing', selectable: false, hasChildren: false, disabledReason: 'Derived from services' }
  picker.configure(async () => ({ nodes: [node] }))
  await picker.open()
  assert.equal(picker.getState().roots[0].disabledReason, node.disabledReason)
  picker.dispose()
  const bad = createTreePicker()
  bad.configure(async () => ({ nodes: [{ ...node, disabledReason: 2 as unknown as string }] }))
  await bad.open()
  assert.ok(bad.getState().error)
  bad.dispose()
})
