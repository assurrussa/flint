import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'

import type { SectionDescriptor } from '../src/shared/contracts.ts'
import { createSectionEditorState } from '../src/shared/sectionEditor.ts'
import {
  claimPendingWrite, createWriteState, focusFirstInvalid, hasOverlappingWrite, pendingWritesSnapshot, restoreFocus,
} from '../src/shared/writeState.ts'

function setupBrowserGlobals(t: TestContext, path = '/office/training-sessions/1/edit') {
  const location = { href: 'https://panel.test' + path }
  const window = Object.assign(new EventTarget(), { location })
  const document = {
    activeElement: null as HTMLElement | null,
    querySelector: (selector: string) => selector.includes('flint-base-path') ? { content: '/office' } : null,
  }
  for (const [key, value] of Object.entries({ window, document })) {
    const previous = Object.getOwnPropertyDescriptor(globalThis, key)
    Object.defineProperty(globalThis, key, { configurable: true, value })
    t.after(() => {
      if (previous) Object.defineProperty(globalThis, key, previous)
      else Reflect.deleteProperty(globalThis, key)
    })
  }
  return { window, document, location }
}

test('writeState handles 200, 422, 409, 403 and 5xx transitions cleanly without auto-retrying writes', async t => {
  setupBrowserGlobals(t)
  const engine = createWriteState<{ serverValue: string }>({
    collectionUrl: '/office/prices',
    ids: () => ['1', '2'],
    notifyOnOutcome: false,
  })
  const unsubscribe = engine.subscribe(() => {})
  t.after(unsubscribe)

  assert.equal(engine.getState().phase, 'idle')
  engine.markDirty('price')
  assert.equal(engine.getState().phase, 'dirty')
  assert.equal(engine.getState().dirty, true)

  // 422 validation attaches field error and clears only the edited field.
  await engine.runWrite(async () => ({
    status: 422,
    data: { errors: { price: 'Must be positive.', active: 'Required.' } },
  }))
  assert.equal(engine.getState().phase, 'error')
  assert.equal(engine.getState().validation, 1)
  assert.equal(engine.getState().errors.price, 'Must be positive.')
  engine.markDirty('price')
  assert.equal(engine.getState().errors.price, undefined)
  assert.equal(engine.getState().errors.active, 'Required.')

  // 409 keeps draft, enters conflict, and resolves cleanly.
  engine.setConfirmation('signed-token')
  await engine.runWrite(async () => ({ status: 409, data: { serverValue: '9900' } as never }), {
    extractConflict: data => ({ serverValue: (data as unknown as { serverValue: string }).serverValue }),
  })
  assert.equal(engine.getState().phase, 'conflict')
  assert.equal(engine.getState().confirmation, undefined)
  assert.equal(engine.getState().conflict?.serverValue, '9900')
  engine.resolveConflict(true)
  assert.equal(engine.getState().phase, 'dirty')
  assert.equal(engine.getState().conflict, undefined)

  // 403 denial does not permanently lock subsequent writes.
  await engine.runWrite(async () => ({ status: 403, data: { message: 'Forbidden' } }))
  assert.equal(engine.getState().phase, 'error')
  assert.equal(engine.getState().denied, 403)
  assert.equal(engine.getState().stopped, false)

  // 200 clears dirty state and releases PendingWrite.
  await engine.runWrite(async () => ({ status: 200, data: { message: 'Saved' } }))
  assert.equal(engine.getState().phase, 'idle')
  assert.equal(engine.getState().dirty, false)
  assert.equal(pendingWritesSnapshot().length, 0)

  // 5xx enters unknown state, keeps PendingWrite locked, and blocks writes until acknowledged.
  engine.markDirty('price')
  let calls = 0
  await engine.runWrite(async () => { calls++; return { status: 500, data: {} } })
  assert.equal(engine.getState().phase, 'unknown')
  assert.equal(engine.getState().stopped, true)
  assert.equal(hasOverlappingWrite('/office/prices', ['2']), true)
  assert.equal(hasOverlappingWrite('/office/prices', ['3']), false)
  await engine.runWrite(async () => { calls++; return { status: 200, data: {} } })
  assert.equal(calls, 1)

  engine.acknowledge()
  assert.equal(engine.getState().stopped, false)
  assert.equal(hasOverlappingWrite('/office/prices', ['2']), false)
})

test('writeState protects against late responses via abort and edit epoch', async t => {
  setupBrowserGlobals(t)
  const engine = createWriteState({ notifyOnOutcome: false })
  const unsubscribe = engine.subscribe(() => {})
  t.after(unsubscribe)

  const delayed = Promise.withResolvers<{ status: number; data: { errors: Record<string, string> } }>()
  engine.markDirty('title')
  const write = engine.runWrite(() => delayed.promise)
  assert.equal(engine.getState().busy, true)

  // User edits in flight -> validation error from old request must not attach.
  engine.markDirty('title')
  delayed.resolve({ status: 422, data: { errors: { title: 'Stale error' } } })
  await write
  assert.equal(engine.getState().phase, 'dirty')
  assert.deepEqual(engine.getState().errors, {})

  // Unsubscribe aborts in-flight work.
  const inflight = Promise.withResolvers<{ status: number; data: Record<string, never> }>()
  let aborted = false
  const pending = engine.runWrite(signal => {
    signal.addEventListener('abort', () => { aborted = true })
    return inflight.promise
  })
  unsubscribe()
  assert.equal(aborted, true)
  inflight.resolve({ status: 200, data: {} })
  await pending
  assert.equal(engine.getState().busy, false)

  // Overlapping PendingWrite claims coordinate across controls.
  const release = claimPendingWrite('/office/orders', ['7', '8'])
  assert.equal(hasOverlappingWrite('/office/orders', ['8']), true)
  assert.equal(hasOverlappingWrite('/office/orders', ['9']), false)
  release()
  assert.equal(hasOverlappingWrite('/office/orders', ['8']), false)
})

test('restoreFocus prefers connected enabled primary target and falls back safely', t => {
  const { document } = setupBrowserGlobals(t)
  const createEl = (connected: boolean, disabled = false) => {
    const el: Record<string, unknown> = {
      isConnected: connected,
      hasAttribute: (name: string) => name === 'disabled' && disabled,
      focused: false,
    }
    el.focus = () => {
      el.focused = true
      document.activeElement = el as unknown as HTMLElement
    }
    return el as unknown as HTMLElement & { focused: boolean }
  }

  const disconnected = createEl(false)
  const disabled = createEl(true, true)
  const fallback = createEl(true)
  assert.equal(restoreFocus(disconnected, fallback), true)
  assert.equal(fallback.focused, true)

  const primary = createEl(true)
  assert.equal(restoreFocus(() => disabled, () => primary), true)
  assert.equal(primary.focused, true)

  const invalidInput = createEl(true)
  const container = {
    querySelector: (selector: string) => selector === '[data-field-invalid]' ? {
      closest: () => null,
      querySelector: (inner: string) => inner === 'label' ? { control: invalidInput } : null,
    } : null,
  } as unknown as HTMLElement
  assert.equal(focusFirstInvalid(container), true)
  assert.equal(invalidInput.focused, true)
})

test('createSectionEditorState mirrors SessionTitle 422/409/in-flight edit invariants', async t => {
  setupBrowserGlobals(t)
  const base: SectionDescriptor = {
    key: 'heading',
    saveUrl: '/office/training-sessions/1/sections/heading',
    snapshot: 'snap-1',
    values: { title: 'Design systems' },
  }
  const responses: Response[] = [
    Response.json({ errors: { title: 'Required.' } }, { status: 422 }),
    Response.json({ errors: { title: 'Still invalid.' } }, { status: 422 }),
    Response.json({
      key: 'heading', changed: true,
      sectionState: {
        remainderSnapshot: 'rem-1',
        sections: { heading: { ...base, snapshot: 'snap-2', values: { title: 'Library design' } } },
      },
    }),
    Response.json({
      code: 'section_changed',
      sectionState: {
        remainderSnapshot: 'rem-1',
        sections: { heading: { ...base, snapshot: 'snap-3', values: { title: 'Remote title' } } },
      },
    }, { status: 409 }),
  ]
  t.mock.method(globalThis, 'fetch', async () => responses.shift()!)

  const savedTitles: string[] = []
  const editor = createSectionEditorState(base, {
    onSaved: latest => savedTitles.push(String(latest.values.title)),
  })
  const off = editor.subscribe(() => {})
  t.after(off)

  editor.setValue('title', '')
  await editor.save()
  assert.equal(editor.getState().errors.title, 'Required.')

  // Editing clears error.
  editor.setValue('title', 'Corrected')
  assert.equal(editor.getState().errors.title, undefined)

  // Editing during an in-flight 422 keeps the newer draft clean and saveable.
  editor.setValue('title', '')
  const inflight = editor.save()
  assert.equal(editor.getState().canSave, false)
  editor.setValue('title', 'Library design')
  await inflight
  assert.equal(editor.getState().errors.title, undefined)
  assert.equal(editor.getState().canSave, true)
  assert.equal(editor.getState().values.title, 'Library design')

  await editor.save()
  assert.deepEqual(savedTitles, ['Library design'])
  assert.equal(editor.getState().canSave, false)

  // 409 preserves user draft and allows adopting or keeping.
  editor.setValue('title', 'Local draft')
  await editor.save()
  assert.equal(editor.getState().conflict?.values.title, 'Remote title')
  editor.resolveConflict(true)
  assert.equal(editor.getState().values.title, 'Local draft')
  assert.equal(editor.getState().section.snapshot, 'snap-3')
  assert.equal(editor.getState().canSave, true)
})

test('standalone save keeps edits back to the original and adopts normalized untouched fields', async t => {
  setupBrowserGlobals(t)
  const initial = { key: 'heading', saveUrl: '/office/heading', snapshot: 'v1', values: { title: 'A', note: 'old' } }
  const latest = { ...initial, snapshot: 'v2', values: { title: 'B', note: 'trimmed' } }
  t.mock.method(globalThis, 'fetch', async () => Response.json({ sectionState: { sections: { heading: latest } } }))
  const editor = createSectionEditorState(initial)
  t.after(editor.subscribe(() => {}))
  editor.setValue('title', 'B')
  editor.setValue('note', ' trimmed ')
  const saving = editor.save()
  editor.setValue('title', 'A')
  await saving
  assert.deepEqual(editor.getState().values, { title: 'A', note: 'trimmed' })
  assert.deepEqual(editor.getState().section, latest)
  assert.equal(editor.getState().canSave, true)
})
