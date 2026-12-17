import assert from 'node:assert/strict'
import test from 'node:test'

import type { BatchEditDescriptor } from '../src/shared/contracts.ts'
import { batchFillScope, batchRowsUnavailable, createBatchEditor, type BatchEditorRequestFn } from '../src/shared/batchEditor.ts'

function sampleDescriptor(): BatchEditDescriptor {
  return {
    columns: [
      { key: 'price', label: 'Price', kind: 'integer', currency: 'RUB', required: true },
      { key: 'active', label: 'Active', kind: 'boolean' },
    ],
    rows: {
      '7': { id: '7', revision: '3', values: { price: '11000', active: true } },
      '9': { id: '9', revision: '5', values: { price: '12000', active: true } },
      '10': { id: '10', revision: '2', values: { price: '12500', active: true } },
    },
    previewUrl: '/admin/store-prices/batch-edit/preview',
    applyUrl: '/admin/store-prices/batch-edit/apply',
  }
}

test('batch editor tracks drafts, column fill, escape revert, and confirmation reset', async () => {
  const calls: { url: string; body: unknown }[] = []
  const request: BatchEditorRequestFn = async (url, opts) => {
    calls.push({ url, body: opts?.body })
    if (url.endsWith('/preview')) {
      return {
        response: { status: 200, ok: true },
        data: {
          rows: [
            { id: '7', revision: '3', changes: { price: { from: '11000', to: '12500' } } },
            { id: '9', revision: '5', changes: { price: { from: '12000', to: '14300' }, active: { from: true, to: false } } },
          ],
          unchangedCount: 0,
          confirmation: 'tok-123',
        },
      }
    }
    return { response: { status: 200, ok: true }, data: { updated: 2, revisions: { '7': '4', '9': '6' } } }
  }

  const refreshed: string[] = []
  const editor = createBatchEditor(sampleDescriptor(), {
    request,
    notifyOnOutcome: false,
    onRefresh: reason => { refreshed.push(reason) },
  })

  // Column fill across selected rows 7, 9, 10: row 10 already has 12500 -> stays clean!
  const touched = editor.fillColumn('price', '12500', ['7', '9', '10'])
  assert.equal(touched, 3)
  assert.equal(editor.getState().dirtyRowCount, 2)
  assert.equal(editor.isCellDirty('10', 'price'), false)

  // Manual override on row 9
  editor.setCell('9', 'price', '14300')
  editor.setCell('9', 'active', false)
  assert.equal(editor.getState().dirtyCellCount, 3)

  // Preview freezes drafts and stores confirmation token
  const ok = await editor.requestPreview()
  assert.equal(ok, true)
  assert.equal(editor.getState().frozen, true)
  assert.equal(editor.getState().write.confirmation, 'tok-123')

  // Frozen while preview modal open: setCell is ignored
  editor.setCell('7', 'price', '99999')
  assert.equal(editor.cellValue('7', 'price'), '12500')

  // Closing preview unfreezes and clears confirmation
  editor.closePreview()
  assert.equal(editor.getState().frozen, false)
  assert.equal(editor.getState().write.confirmation, undefined)

  // Revert cell restores baseline
  editor.setCell('7', 'price', '19999')
  editor.revertCell('7', 'price')
  assert.equal(editor.isCellDirty('7', 'price'), false)

  // Restore draft, preview, and apply
  editor.setCell('7', 'price', '12500')
  assert.equal(await editor.requestPreview(), true)
  assert.equal(await editor.applyPreview(), true)
  assert.equal(editor.getState().hasDraft, false)
  assert.deepEqual(refreshed, ['applied'])
  editor.dispose()
})

test('empty fills touch nothing, omitted scope fills only currently editable rows', () => {
  const descriptor = sampleDescriptor()
  const editor = createBatchEditor(descriptor)
  assert.equal(editor.fillColumn('price', '99', []), 0)
  assert.equal(editor.getState().hasDraft, false)
  editor.setCell('7', 'price', '120')
  editor.sync({ ...descriptor, rows: { '9': descriptor.rows['9'] } })
  assert.equal(editor.fillColumn('price', '99', ['7', '9', '9', '100']), 1)
  assert.equal(editor.cellValue('7', 'price'), '120')
  assert.equal(editor.fillColumn('price', '101'), 1)
  assert.equal(editor.cellValue('9', 'price'), '101')
  editor.dispose()
})

const pricePreview = {
  response: { status: 200, ok: true },
  data: {
    rows: [{ id: '7', revision: '3', changes: { price: { from: '11000', to: '12600' } } }],
    confirmation: 'token',
  },
}

test('malformed batch preview rows and changes cannot open a confirmation', async () => {
  const row = pricePreview.data.rows[0]
  for (const invalid of [
    null, { id: '7' }, { ...row, id: '10' }, { ...row, revision: '4' },
    ...[null, [], {}, { price: null }, { price: [] }, { price: { from: '11000' } },
      { price: { to: '12600' } }, { hidden: row.changes.price }].map(changes => ({ ...row, changes })),
  ]) {
    const editor = createBatchEditor(sampleDescriptor(), {
      notifyOnOutcome: false,
      request: async () => ({ ...pricePreview, data: { rows: [invalid], confirmation: 'token' } }),
    })
    editor.setCell('7', 'price', '12600')
    assert.equal(await editor.requestPreview(), false)
    assert.equal(editor.getState().write.phase, 'error')
    assert.equal(editor.getState().write.confirmation, undefined)
    assert.equal(editor.getState().preview, null)
    assert.equal(editor.getState().frozen, false)
    assert.equal(await editor.applyPreview(), false)
    editor.dispose()
  }
})

test('losing visibility closes the preview and ignores late results without losing the draft', async () => {
  for (const pending of [true, false]) {
    const response = Promise.withResolvers<void>()
    const editor = createBatchEditor(sampleDescriptor(), {
      notifyOnOutcome: false,
      request: async () => { await response.promise; return pricePreview },
    })
    editor.setCell('7', 'price', '12600')
    const preview = editor.requestPreview()
    if (!pending) {
      response.resolve()
      assert.equal(await preview, true)
      assert.equal(editor.getState().write.confirmation, 'token')
    }
    assert.equal(batchRowsUnavailable(editor.getState(), ['7']), false)
    assert.equal(batchRowsUnavailable(editor.getState(), ['9']), true)
    editor.closePreview()
    response.resolve()
    assert.equal(await preview, !pending)
    assert.equal(batchRowsUnavailable(editor.getState(), ['7']), false)
    assert.equal(editor.getState().preview, null)
    assert.equal(editor.getState().write.confirmation, undefined)
    assert.equal(editor.cellValue('7', 'price'), '12600')
    assert.equal(await editor.applyPreview(), false)
    assert.equal(await editor.requestPreview(), true)
    editor.dispose()
  }
})

test('a failed read-only preview leaves edits unlocked and does not retry automatically', async () => {
  for (const failure of ['network', 'server', 'malformed']) {
    let attempts = 0
    const editor = createBatchEditor(sampleDescriptor(), {
      notifyOnOutcome: false,
      request: async () => {
        if (++attempts > 1) return pricePreview
        if (failure === 'network') throw new Error('offline')
        if (failure === 'server') return { response: { status: 503, ok: false } }
        return { response: { status: 200, ok: true }, data: {} }
      },
    })
    editor.setCell('7', 'price', '12300')
    assert.equal(await editor.requestPreview(), false)
    assert.equal(attempts, 1)
    assert.equal(editor.getState().write.phase, 'error')
    assert.equal(editor.getState().write.message, 'Could not update the preview.')
    assert.equal(editor.getState().frozen, false)
    assert.equal(editor.cellValue('7', 'price'), '12300')
    editor.setCell('7', 'price', '12600')
    assert.equal(editor.getState().write.message, '')
    assert.equal(await editor.requestPreview(), true)
    assert.equal(attempts, 2)
    assert.equal(editor.getState().write.confirmation, 'token')
    editor.closePreview()
    editor.discardAll()
    assert.equal(editor.getState().hasDraft, false)
    editor.dispose()
  }
})

test('missing descriptors, rows or columns retain the entire draft and invalidate confirmation', async () => {
  const descriptor = sampleDescriptor()
  for (const incomplete of [
    undefined, null,
    { ...descriptor, rows: { '9': descriptor.rows['9'] } },
    { ...descriptor, columns: descriptor.columns.slice(1) },
  ]) {
    let attempts = 0
    const editor = createBatchEditor(descriptor, {
      notifyOnOutcome: false,
      request: async () => { attempts++; return pricePreview },
    })
    editor.setCell('7', 'price', '12600')
    editor.setCell('9', 'active', false)
    const records = editor.buildRecords()
    assert.equal(batchRowsUnavailable(editor.getState(), ['9']), true)
    assert.equal(await editor.requestPreview(), true)
    editor.sync(incomplete)
    assert.equal(editor.getState().unavailable, true)
    assert.equal(editor.getState().dirtyCellCount, 2)
    assert.equal(editor.getState().preview, null)
    assert.equal(editor.getState().write.confirmation, undefined)
    assert.deepEqual(editor.buildRecords(), [])
    assert.equal(await editor.applyPreview(), false)
    assert.equal(await editor.requestPreview(), false)
    assert.equal(attempts, 1)
    const fresh = sampleDescriptor()
    fresh.rows['7'].revision = '4'
    editor.sync(fresh)
    assert.equal(batchRowsUnavailable(editor.getState(), ['7', '9']), false)
    assert.deepEqual(editor.buildRecords(), records)
    assert.equal(await editor.applyPreview(), false)
    assert.equal(await editor.requestPreview(), true)
    editor.sync(incomplete)
    editor.discardAll()
    assert.equal(editor.getState().unavailable, false)
    assert.equal(editor.getState().hasDraft, false)
    editor.dispose()
  }
})

test('losing rows cancels a pending preview but leaves an in-flight apply protected', async () => {
  for (const applying of [false, true]) {
    const descriptor = sampleDescriptor()
    const pending = Promise.withResolvers<void>()
    const editor = createBatchEditor(descriptor, {
      notifyOnOutcome: false,
      request: async url => {
        const write = url.endsWith('/apply')
        if (write === applying) await pending.promise
        return write ? { response: { status: 503, ok: false } } : pricePreview
      },
    })
    editor.setCell('7', 'price', '12600')
    if (applying) await editor.requestPreview()
    const operation = applying ? editor.applyPreview() : editor.requestPreview()
    editor.sync(null)
    assert.equal(editor.getState().write.busy, applying)
    pending.resolve()
    assert.equal(await operation, false)
    assert.equal(editor.getState().preview, null)
    assert.equal(editor.getState().write.confirmation, undefined)
    if (applying) {
      editor.sync(descriptor)
      assert.equal(editor.getState().write.phase, 'unknown')
      assert.equal(editor.getState().frozen, true)
    }
    editor.sync(sampleDescriptor())
    assert.equal(editor.getState().write.phase, 'dirty')
    assert.equal(editor.cellValue('7', 'price'), '12600')
    editor.dispose()
  }
})

test('batch editor handles 409 conflict resolution, 422 cell errors, and 5xx unknown without auto-retry', async () => {
  let mode: '422' | '409' | '500' = '422'
  let applyAttempts = 0
  const request: BatchEditorRequestFn = async url => {
    if (url.endsWith('/preview')) {
      if (mode === '422') {
        return {
          response: { status: 422, ok: false },
          data: {
            code: 'check_fields',
            message: 'Check the submitted fields.',
            errors: { '7': { price: 'Price must be positive.' } },
          },
        }
      }
      return {
        response: { status: 200, ok: true },
        data: {
          rows: [{ id: '9', revision: mode === '409' ? '5' : '6', changes: { price: { from: '12000', to: '14300' } } }],
          confirmation: 'tok-conflict',
        },
      }
    }
    applyAttempts++
    if (mode === '409') {
      return {
        response: { status: 409, ok: false },
        data: {
          code: 'records_changed',
          message: 'One or more records changed since they were opened.',
          conflicts: [{ id: '9', revision: '6', values: { price: '19900', active: true } }],
        },
      }
    }
    return { response: { status: 500, ok: false }, data: {} }
  }

  let refreshedCount = 0
  const editor = createBatchEditor(sampleDescriptor(), {
    request,
    notifyOnOutcome: false,
    onRefresh: async () => {
      if (++refreshedCount === 1) throw new Error('offline')
      if (refreshedCount === 2) return
      const fresh = sampleDescriptor()
      fresh.rows['9'].revision = '7'
      return fresh
    },
  })

  // 422 cell error
  editor.setCell('7', 'price', '0')
  assert.equal(await editor.requestPreview(), false)
  assert.equal(editor.getState().cellErrors['7']?.price, 'Price must be positive.')
  assert.equal(editor.getState().write.validation, 1)

  // Editing cell clears its error
  editor.revertCell('7', 'price')
  assert.equal(editor.getState().cellErrors['7'], undefined)

  // 409 conflict during apply
  mode = '409'
  editor.setCell('9', 'price', '14300')
  assert.equal(await editor.requestPreview(), true)
  assert.equal(await editor.applyPreview(), false)
  assert.equal(editor.getState().conflicts.length, 1)
  assert.equal(editor.getState().conflicts[0].revision, '6')
  assert.equal(editor.getState().preview, null)
  assert.equal(editor.getState().write.confirmation, undefined)

  // Keep user value adopts fresh revision 6
  editor.resolveConflictRow('9', 'keep')
  assert.equal(editor.getState().conflicts.length, 0)
  assert.equal(editor.buildRecords()[0].revision, '6')
  assert.equal(editor.buildRecords()[0].values.price, '14300')

  // 500 unknown enters unknown phase with no auto-retry
  mode = '500'
  assert.equal(await editor.requestPreview(), true)
  const prevAttempts = applyAttempts
  assert.equal(await editor.applyPreview(), false)
  assert.equal(applyAttempts, prevAttempts + 1)
  assert.equal(editor.getState().write.phase, 'unknown')
  assert.equal(editor.getState().frozen, true)
  // Further apply attempts while unknown are blocked!
  assert.equal(await editor.applyPreview(), false)
  assert.equal(applyAttempts, prevAttempts + 1)

  // Failure and void callbacks do not confirm a refresh.
  await editor.reloadAfterUnknown()
  assert.equal(refreshedCount, 1)
  assert.equal(editor.getState().write.phase, 'unknown')
  await editor.reloadAfterUnknown()
  editor.discardAll()
  assert.equal(editor.getState().write.phase, 'unknown')
  assert.equal(await editor.requestPreview(), false)
  await editor.reloadAfterUnknown()
  assert.equal(editor.getState().write.phase, 'dirty')
  assert.equal(editor.getState().descriptor?.rows['9'].revision, '7')
  assert.equal(editor.buildRecords()[0].revision, '6')
  assert.equal(applyAttempts, prevAttempts + 1)
  editor.dispose()
})

test('an unknown apply waits for a fresh descriptor of the same target, including prop refreshes', async () => {
  const descriptor = sampleDescriptor()
  for (const onRefresh of [undefined, () => {}]) {
    const editor = createBatchEditor(descriptor, {
      onRefresh, notifyOnOutcome: false,
      request: async url => url.endsWith('/preview')
        ? pricePreview
        : { response: { status: 503, ok: false } },
    })
    editor.setCell('7', 'price', '12600')
    assert.equal(await editor.requestPreview(), true)
    assert.equal(await editor.applyPreview(), false)
    await editor.reloadAfterUnknown()
    for (const invalid of [null, descriptor, { ...descriptor, applyUrl: '/other' }, { ...descriptor, rows: {} }]) {
      editor.sync(invalid)
      assert.equal(editor.getState().write.phase, 'unknown')
      assert.equal(editor.getState().frozen, true)
    }
    editor.sync(sampleDescriptor())
    assert.equal(editor.getState().write.phase, 'dirty')
    assert.equal(editor.cellValue('7', 'price'), '12600')
    assert.equal(editor.getState().write.confirmation, undefined)
    editor.dispose()
  }
})

test('group fills intersect authorised rows and selection in prices and shift capacities', () => {
  const rows = [{ id: '1', group: 'A' }, { id: '2', group: 'B' }, { id: '3', group: 'A' }, { id: '4', group: 'hidden' }]
  const editable = ['1', '2', '3']
  assert.deepEqual(batchFillScope(rows, editable, undefined, 'A'), { groups: ['A', 'B'], targets: ['1', '3'], skipped: 0 })
  const scope = batchFillScope(rows, editable, ['2', '3', '4'], 'A')
  assert.deepEqual(scope.targets, ['3'])
  assert.equal(scope.skipped, 2)
  assert.equal(batchFillScope(rows, editable, undefined, '').skipped, 1)
  assert.deepEqual(batchFillScope(rows, editable, ['4'], '').targets, [])
  assert.deepEqual(batchFillScope(rows, editable, undefined, 'removed').targets, [])
})

test('manual checks retain the draft and original revision, and never submit or overlap', async () => {
  const fresh = Promise.withResolvers<BatchEditDescriptor>()
  let checks = 0
  const editor = createBatchEditor(sampleDescriptor(), {
    request: async () => assert.fail('a manual check only reads'),
    onRefresh: async reason => {
      assert.equal(reason, 'manual')
      if (++checks === 1) throw new Error('offline')
      return fresh.promise
    },
  })
  editor.setCell('7', 'price', '12345')
  editor.sync(null)
  await editor.checkAgain()
  assert.equal(editor.getState().unavailable, true)
  const pending = editor.checkAgain()
  await editor.checkAgain()
  assert.equal(checks, 2)
  assert.equal(editor.getState().checking, true)
  const next = sampleDescriptor()
  next.rows['7'].revision = '4'
  fresh.resolve(next)
  await pending
  assert.equal(editor.getState().checking, false)
  assert.equal(editor.getState().unavailable, false)
  assert.equal(editor.cellValue('7', 'price'), '12345')
  assert.equal(editor.buildRecords()[0].revision, '3')
  editor.dispose()
})
