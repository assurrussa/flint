import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'

import type { Field, SectionDescriptor, SectionForm } from '../src/shared/contracts.ts'
import { createSectionEditorState, sectionIdentity } from '../src/shared/sectionEditor.ts'
import { sectionView } from '../src/shared/sectionFields.ts'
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

test('SectionForm keeps its typed controls and static choices after validation, rebase and save', async t => {
  setupBrowserGlobals(t)
  const code: Field = {
    key: 'code', label: 'Code', kind: 'text', component: 'catalog.code',
    read: true, create: true, update: true, required: true, filter: false, nullable: false,
  }
  const section: SectionForm = {
    key: 'details', saveUrl: '/office/products/5/sections/details', targetKey: '5', snapshot: 'v1',
    values: { code: 'A', category: 'red', active: true, stock: '9007199254740993' },
    fields: [
      code,
      { ...code, component: undefined, key: 'stock', label: 'Stock', kind: 'integer' },
      { ...code, component: undefined, key: 'active', label: 'Active', kind: 'boolean' },
      { ...code, component: undefined, key: 'category', label: 'Category', kind: 'select' },
    ],
    choices: { category: [{ value: 'red', label: 'Red', labels: { ru: 'Красный' }, disabled: true }] },
  }
  // The stock save endpoint returns plain descriptors without fields or choices.
  function reply(status: number, snapshot: string, value: string) {
    const details = { key: section.key, saveUrl: section.saveUrl, snapshot, values: { ...section.values, code: value } }
    return Response.json({ sectionState: { sections: { details } } }, { status })
  }
  const responses = [
    Response.json({ errors: { code: 'Invalid code', other: 'Outside this section' } }, { status: 422 }),
    reply(409, 'v2', 'B'),
    reply(200, 'v3', 'C'),
  ]
  t.mock.method(globalThis, 'fetch', async () => responses.shift()!)
  const committed: unknown[] = []
  const editor = createSectionEditorState(section, {
    onRebased: current => committed.push(current.values.code),
    onSaved: current => committed.push(current.values.code),
  })
  t.after(editor.subscribe(() => {}))
  const view = () => sectionView(editor.getState(), 'ru')
  assert.deepEqual(view().automatic?.map(row => row.value), ['A', '9007199254740993', true, 'red'])
  editor.setValue('code', '')
  await editor.save()
  assert.equal(view().automatic?.[0].error, 'Invalid code')
  assert.equal(view().generalError, 'Outside this section')
  editor.setValue('code', 'C')
  await editor.save()
  assert.deepEqual(view().conflict, [{ key: 'code', label: 'Code', current: 'B', mine: 'C' }])
  editor.resolveConflict(true)
  assert.equal(view().conflict, undefined)
  assert.deepEqual(committed, ['B'])
  assert.equal(editor.getState().section.snapshot, 'v2')
  assert.equal(view().automatic?.[0].value, 'C')
  await editor.save()
  assert.deepEqual(committed, ['B', 'C'])
  assert.equal(editor.getState().section.snapshot, 'v3')
  assert.equal(editor.getState().section.targetKey, '5')
  assert.equal(view().automatic?.[0].field.component, 'catalog.code')
  assert.equal(view().automatic?.[3].choices?.[0].label, 'Красный')
  assert.equal(view().automatic?.[3].choices?.[0].disabled, true)
  assert.equal(section.choices?.category[0].label, 'Red')
})

test('section comparisons localize choices, distinguish null and blanks and reflect edits while resolving a conflict', async () => {
  const text: Field = {
    key: 'name', label: 'Name', kind: 'text', labels: { ru: 'Название' },
    read: true, create: true, update: true, required: false, filter: false, nullable: true,
  }
  const initial: SectionForm = {
    key: 'item', targetKey: '1', saveUrl: '/item', snapshot: 'v1',
    fields: [text, { ...text, kind: 'select', key: 'color', label: 'Color', labels: { ru: 'Цвет' } },
      { ...text, key: 'private', read: false }],
    choices: { color: [
      { value: 'red', label: 'Red', labels: { ru: 'Красный' } },
      { value: 'blue', label: 'Blue', labels: { ru: 'Синий' } },
    ] },
    values: { name: 'initial', color: 'red', private: 'private', extra: 'extra' },
  }
  const editor = createSectionEditorState(initial, {
    save: async () => ({ status: 409, data: {
      version: 'v2', values: { name: null, color: 'blue', private: 'new private', extra: 'new extra' },
    } }),
  })
  const rows = () => sectionView(editor.getState(), 'ru').conflict
  editor.setValue('name', '')
  await editor.save()
  assert.deepEqual(rows(), [
    { key: 'name', label: 'Название', current: '—', mine: '""' },
    { key: 'color', label: 'Цвет', current: 'Синий', mine: 'Красный' },
  ])
  editor.setValue('name', 'draft')
  editor.setValue('color', 'blue')
  assert.deepEqual(rows(), [{ key: 'name', label: 'Название', current: '—', mine: 'draft' }])
  editor.resolveConflict(false)
  assert.equal(rows(), undefined)
})

test('manual section comparisons exclude masked, hidden, nested and omitted values', () => {
  const initial = {
    key: 'item', saveUrl: '/item', snapshot: 'v1',
    values: { name: 'mine', password: 'secret', token: 'proof', meta: { value: 'secret' }, extra: 'private' },
  }
  const state = createSectionEditorState(initial).getState()
  const conflict = { ...initial, values: { name: 'theirs', password: 'xxx', token: 'yyy', meta: null, extra: 'zzz' } }
  const fields = [
    { key: 'name', label: 'Name' }, { key: 'password', label: 'Password', type: 'PASSWORD' },
    { key: 'token', label: 'Token', type: 'hidden' }, { key: 'meta', label: 'Metadata' },
  ]
  const view = sectionView({ ...state, conflict }, 'en', fields)
  assert.deepEqual(view.conflict, [{ key: 'name', label: 'Name', current: 'theirs', mine: 'mine' }])
})

test('manual SectionEditor fields remain explicit and take precedence over the server form', () => {
  const initial = { key: 'name', saveUrl: '/office/name', snapshot: 'v1', values: { constructor: 'A' } }
  const editor = createSectionEditorState(initial)
  const specs = [{ key: 'constructor', label: 'Title', labels: { ru: 'Название' }, placeholder: 'Enter title' }]
  assert.throws(() => sectionView(editor.getState(), 'ru'), /explicit fields/)
  const manual = sectionView(editor.getState(), 'ru', specs)
  assert.equal(manual.manual?.[0].value, 'A')
  assert.equal(manual.manual?.[0].label, 'Название')
  assert.equal(manual.manual?.[0].error, undefined)
  const form: SectionForm = { ...initial, targetKey: '5', fields: [] }
  editor.sync(form)
  assert.deepEqual(sectionView(editor.getState(), 'ru', specs), manual)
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

test('custom section handlers isolate drafts, freeze nested input and rebase changed fields on explicit conflict resolution', async () => {
  const base = { key: 'one', saveUrl: '', snapshot: 'v1', values: { title: 'A', tags: ['x'] } }
  const other = createSectionEditorState({ ...base, key: 'two' })
  other.setValue('title', 'other')
  const requests: unknown[] = []
  const editor = createSectionEditorState(base, {
    load: async ({ key, signal }) => {
      assert.equal(key, 'one')
      assert.equal(signal.aborted, false)
      return { status: 200, data: { version: 'v2', values: base.values } }
    },
    save: async ({ values, changes, version }) => {
      assert.ok(Object.isFrozen(values) && Object.isFrozen(values.tags) && Object.isFrozen(changes))
      requests.push({ values, changes, version })
      return version === 'v2'
        ? { status: 409, data: { version: 'v3', values: { title: 'remote', tags: ['y'] } } }
        : { status: 200, data: { version: 'v4', values: { title: 'B', tags: ['y'] } } }
    },
  })
  await editor.load()
  base.values.tags.push('outside')
  editor.setValue('title', 'B')
  await editor.load()
  await editor.save()
  assert.equal(editor.getState().conflict?.snapshot, 'v3')
  editor.resolveConflict(true)
  await editor.save()
  assert.deepEqual(requests, [
    { values: { title: 'B', tags: ['x'] }, changes: { title: 'B' }, version: 'v2' },
    { values: { title: 'B', tags: ['y'] }, changes: { title: 'B' }, version: 'v3' },
  ])
  assert.equal(editor.getState().dirty, false)
  assert.equal(other.getState().values.title, 'other')
  assert.equal(other.getState().dirty, true)
})

test('malformed section replies cannot advance the version or authorize another save', async () => {
  const initial = { key: 'one', saveUrl: '', snapshot: 'v1', values: { title: 'A' } }
  for (const status of [200, 409]) {
    for (const data of [{ version: 'v2', values: {} }, { values: initial.values }, { key: 'two', values: initial.values, version: 'v2' }]) {
      const editor = createSectionEditorState(initial, { save: async () => ({ status, data }) })
      editor.setValue('title', 'B')
      await editor.save()
      assert.equal(editor.getState().section.snapshot, 'v1')
      assert.equal(editor.getState().values.title, 'B')
      assert.equal(editor.getState().stopped, true)
    }
  }
})

test('sync aborts an obsolete load and ignores a late response', async () => {
  const base = { key: 'one', saveUrl: '', snapshot: 'v1', values: { title: 'A' } }
  const delayed = Promise.withResolvers<void>()
  let aborted = false
  const editor = createSectionEditorState(base, {
    load: async ({ signal }) => {
      signal.addEventListener('abort', () => { aborted = true })
      await delayed.promise
      return { status: 200, data: { version: 'v2', values: { title: 'late' } } }
    },
  })
  const loading = editor.load()
  assert.equal(editor.getState().loading, true)
  editor.sync({ ...base, key: 'two' })
  delayed.resolve()
  await loading
  assert.equal(aborted, true)
  assert.equal(editor.getState().section.key, 'two')
  assert.equal(editor.getState().values.title, 'A')
})

test('targetKey separates records with the same section URL and ignores a late save for the previous record', async () => {
  const first = { key: 'title', targetKey: 'A', saveUrl: '', snapshot: '1', values: { title: 'First' } }
  const second = { ...first, targetKey: 'B', values: { title: 'Second' } }
  assert.equal(sectionIdentity(first), sectionIdentity({ ...first, snapshot: '2' }))
  assert.notEqual(sectionIdentity(first), sectionIdentity(second))
  const delayed = Promise.withResolvers<void>()
  const requests: (string | undefined)[] = []
  const saved: (string | undefined)[] = []
  let oldSignal: AbortSignal | undefined
  const editor = createSectionEditorState(first, {
    save: async ({ targetKey, values, signal }) => {
      requests.push(targetKey)
      if (targetKey === 'A') {
        oldSignal = signal
        await delayed.promise
      }
      return { status: 200, data: { targetKey, values, version: '2' } }
    },
    onSaved: section => saved.push(section.targetKey),
  })
  editor.setValue('title', 'First draft')
  const saving = editor.save()
  editor.sync(second)
  assert.equal(oldSignal?.aborted, true)
  editor.setValue('title', 'Second draft')
  delayed.resolve()
  await saving
  assert.equal(editor.getState().values.title, 'Second draft')
  assert.equal(editor.getState().section.snapshot, '1')
  assert.equal(editor.getState().canSave, true)
  await editor.save()
  assert.deepEqual(requests, ['A', 'B'])
  assert.deepEqual(saved, ['B'])
  assert.equal(editor.getState().section.snapshot, '2')
})

test('a custom save or conflict cannot adopt data for another target', async () => {
  const initial = { key: 'one', targetKey: 'A', saveUrl: '', snapshot: '1', values: { title: 'Original' } }
  for (const status of [200, 409]) {
    const editor = createSectionEditorState(initial, {
      save: async () => ({ status, data: { targetKey: 'B', version: '2', values: { title: 'Other' } } }),
    })
    editor.setValue('title', 'Local')
    await editor.save()
    assert.equal(editor.getState().values.title, 'Local')
    assert.equal(editor.getState().section.targetKey, 'A')
    assert.equal(editor.getState().stopped, true)
    assert.equal(editor.getState().conflict, undefined)
  }
})

test('keeping a draft preserves an explicit reversal during save or conflict', async () => {
  for (const duringSave of [true, false]) {
    const initial = { key: 'one', saveUrl: '', snapshot: 'v1', values: { title: 'A', other: 'old' } }
    const editor = createSectionEditorState(initial, {
      save: async () => ({ status: 409, data: { values: { title: 'C', other: 'new' }, version: 'v2' } }),
    })
    editor.setValue('title', 'B')
    const saving = editor.save()
    if (duringSave) editor.setValue('title', 'A')
    await saving
    if (!duringSave) editor.setValue('title', 'A')
    assert.equal(editor.getState().dirty, true)
    editor.resolveConflict(true)
    assert.deepEqual(editor.getState().values, { title: 'A', other: 'new' })
    assert.equal(editor.getState().canSave, true)
  }
})

test('discarding a save reply stops another write unless a new descriptor has replaced it', async t => {
  const { location } = setupBrowserGlobals(t)
  for (const replace of [false, true]) {
    const base = { key: 'one', saveUrl: '', snapshot: 'v1', values: { title: 'A' } }
    let calls = 0
    const editor = createSectionEditorState(base, {
      save: async () => {
        calls++
        return { status: 200, data: { version: 'v2', values: { title: 'B' } } }
      },
    })
    editor.setValue('title', 'B')
    const saving = editor.save()
    location.href += '#other'
    if (replace) editor.sync({ ...base, key: 'two' })
    await saving
    assert.equal(editor.getState().stopped, !replace)
    assert.equal(editor.getState().canSave, false)
    await editor.save()
    assert.equal(calls, 1)
  }
})
