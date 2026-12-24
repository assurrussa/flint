import { ensureLocale } from '../src/shared/locale.ts'
import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import { setImmediate } from 'node:timers/promises'

import { initialChoicePicker, pickerLabel, pickerOptions } from '../src/shared/choiceSearch.ts'
import type { Field, FormProps, Repeater, RepeaterRow, Values } from '../src/shared/contracts.ts'
import { createEditor, editorHasChanges, editorUploadsReady, formPayload } from '../src/shared/editor.ts'
import { applyRules } from '../src/shared/formRules.ts'
import { display } from '../src/shared/list.ts'
import { formSections, invalidSection } from '../src/shared/presentation.ts'
import { createReactiveForm, moveErrors } from '../src/shared/reactiveForm.ts'
import { controlProps, editableRows, loadRepeaters, readonlyRows, requiredColumn } from '../src/shared/repeater.ts'

function field(key: string, editable = true): Field {
  return {
    key, label: key, kind: 'integer', create: editable, update: editable,
    read: true, filter: false, required: editable, nullable: false,
  }
}

const group: Repeater = {
  key: 'items', label: 'Order items', reorderable: true, min: 1, max: 3,
  initialValues: { quantity: '1' },
  fields: [{ ...field('product'), kind: 'text' }, field('quantity'), { ...field('price', false), currency: 'RUB' }],
  reactive: [{ key: 'product', searchable: true }, { key: 'price', computed: true }],
}

function row(id: string): RepeaterRow {
  return {
    id, revision: '5', values: { quantity: '2', product: '7' },
    choices: { product: [{ value: '7', label: 'Original' }] },
    computed: { price: '350' },
  }
}

function setup(items = [row('101')]): FormProps {
  return {
    resource: {
      key: 'orders', title: 'Orders', url: '/panel/orders', canCreate: true,
      fields: [field('seller'), field('note'), field('total', false)],
    },
    submitUrl: '/panel/orders/3', mode: 'edit',
    record: { id: '3', revision: '4', values: { seller: '1', note: 'never sent for previews' } },
    reactive: {
      url: '/panel/orders/3/preview', dependencies: ['seller'], fields: [{ key: 'total', computed: true }],
      repeaters: [group], initial: { computed: { total: '700' }, rows: { items } },
    },
  } as FormProps
}

function network(t: TestContext, send: (url: string, data: any, signal?: AbortSignal) => Response | Promise<Response>) {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const calls: any[] = []
  t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    const data = init.body && JSON.parse(String(init.body))
    calls.push(data)
    return send(url, data, init.signal ?? undefined)
  })
  return {
    calls,
    async tick(ms = 200) {
      t.mock.timers.tick(ms)
      await setImmediate()
    },
  }
}

await ensureLocale('ru')

test('nested All and Any apply inside and outside rows, with exact integer and string relation values', () => {
  const [product, quantity] = group.fields
  const rule = {
    visibleWhen: { all: [
      { field: 'quantity', equals: '9007199254740993' },
      { any: [{ field: 'product', equals: '007' }, { field: 'product', equals: '9' }] },
    ] },
    requiredWhen: { field: 'product', equals: '007' },
  }
  const target = { ...field('comment'), required: false }
  const check = (values: Values) => applyRules([product, quantity], target, values, 'edit', rule)
  const values = { product: '007', quantity: '+09007199254740993' }
  assert.equal(check(values).required, true)
  assert.equal(check({ ...values, product: '9' }).concealed, false)
  assert.equal(check({ ...values, product: '7' }).inactive, true)
  assert.equal(check({ ...values, quantity: '9007199254740992' }).inactive, true)
})

test('draft identity survives reorder, explicit removals include exact revisions, undo clears dirty state', () => {
  const props = setup([row('101'), row('102')])
  const form = createReactiveForm(props, props.reactive!, () => ({}), () => {})
  const start = form.getState().rows.items
  const initial = form.payload()
  assert.equal(form.getState().dirty, false)
  form.changeRows(group, 0, 'down')
  assert.equal(form.getState().dirty, true)
  const moved = form.getState().rows.items
  assert.equal(moved[1].uid, start[0].uid)
  assert.deepEqual(moveErrors({ 'items.0.quantity': 'invalid', 'items.1': 'error', note: 'a' }, 'items', start, moved),
    { 'items.1.quantity': 'invalid', 'items.0': 'error', note: 'a' })
  form.changeRows(group, 1, 'up')
  assert.equal(form.getState().dirty, false)
  assert.deepEqual(form.payload(), initial)
  form.changeRows(group, 0, 'remove')
  form.changeRows(group, 0, 'add')
  const body = JSON.parse(JSON.stringify(form.payload()))
  assert.deepEqual(body.repeaters.items, [
    { id: '102', revision: '5', values: { product: '7', quantity: '2' }, expected: { price: '350' } },
    { values: { quantity: '1' } },
  ])
  assert.deepEqual(body.removed.items, [{ id: '101', revision: '5' }])
  const data = formPayload({}, '4', { image: new File(['image'], 'image.jpg') }, undefined, undefined, body)
  assert.ok(data instanceof FormData)
  assert.deepEqual(JSON.parse(String(data.get('mutation'))), { revision: '4', values: {}, ...body })
  form.cancel()
})

test('debounced preview posts only dependencies, ignores late replies and preserves invalid choice and quantity', async t => {
  const first = Promise.withResolvers<Response>()
  let oldest: AbortSignal | undefined
  const { calls, tick } = network(t, (_, data, signal) => {
    if (data.values.seller === '2') {
      oldest = signal
      return first.promise
    }
    return Response.json({ rows: { items: [{
      choices: { product: [{ value: '9', label: 'New' }] },
      invalid: { product: 'Select an available option.' },
    }] } })
  })
  const props = setup()
  const editor = createEditor(props, () => {})
  editor.set('note', 'hidden from preview')
  editor.set('seller', '2')
  assert.equal(editorUploadsReady(editor.getState()), false)
  await tick(199)
  assert.equal(calls.length, 0)
  await tick(1)
  assert.deepEqual(calls[0], {
    revision: '4', values: { seller: '2' }, repeaters: { items: [{ id: '101', revision: '5', values: row('101').values }] },
  })
  editor.set('seller', '3')
  assert.equal(oldest?.aborted, true)
  await tick()
  first.resolve(Response.json(props.reactive!.initial))
  await setImmediate()
  const state = editor.getState()
  assert.equal(state.draft?.pending, false)
  const item = state.draft!.rows.items[0]
  assert.deepEqual(item.values, { product: '7', quantity: '2' })
  assert.equal(item.computed?.price, undefined)
  assert.equal(pickerLabel(initialChoicePicker(), item.choices!.product, '7'), 'Original')
  assert.deepEqual(pickerOptions(initialChoicePicker(), item.choices!.product).map(c => c.value), ['9'])
  assert.equal(editableRows(group, 'ru', state, editor).rows[0].cells[0].error, 'Выберите доступный вариант.')
  const section = formSections(props, 'en')[0]
  assert.deepEqual(section.fields.map(f => f.key), ['seller', 'note', 'items', 'total'])
  assert.equal(invalidSection(section, state), true)
  await editor.submit('save')
  assert.equal(calls.length, 2)
  assert.equal(editor.getState().validation, 1)
})

test('search sends the current position and filtered results never replace totals; failed previews retry', async t => {
  const props = setup([row('101'), row('102')])
  let offline = true
  const { calls, tick } = network(t, (_, data) => {
    if (data.search) return Response.json({ computed: { total: '0' }, rows: { items: [{}, { choices: { product: [{ value: '3', label: 'Pad' }] } }] } })
    if (offline) throw new Error('offline')
    return Response.json(props.reactive!.initial)
  })
  const editor = createEditor(props, () => {})
  const uid = editor.getState().draft!.rows.items[0].uid
  editor.changeRows(group, 0, 'down')
  await tick(0)
  assert.equal(editor.getState().draft!.failed, true)
  assert.equal(editorUploadsReady(editor.getState()), false)
  offline = false
  editor.retryPreview!()
  await tick(0)
  const source = editor.search!('product', 'items', uid)
  assert.equal(typeof source, 'function')
  if (typeof source !== 'function') assert.fail()
  assert.deepEqual(await source('Pa', new AbortController().signal), [{ value: '3', label: 'Pad' }])
  assert.deepEqual(calls[2].search, { group: 'items', index: 1, field: 'product', term: 'Pa' })
  assert.equal(editor.getState().draft!.computed?.total, '700')
  assert.equal(editorUploadsReady(editor.getState()), true)
})

test('server price confirmation refreshes displayed amounts before a second explicit save, 409 blocks overwrite', async t => {
  const props = setup()
  let amount = '350'
  const { calls, tick } = network(t, url => {
    if (url.endsWith('preview')) return Response.json({
      computed: { total: String(Number(amount) * 3) }, rows: { items: [{ computed: { price: amount } }] },
    })
    if (amount === '350') {
      amount = '400'
      return Response.json({ errors: { 'items.0.price': 'review' }, errorCodes: { 'items.0.price': 'price_changed' } }, { status: 422 })
    }
    return Response.json({ record: { id: '3', revision: '5', values: {}, repeaters: { items: [row('101')] } } }, { status: 409 })
  })
  const editor = createEditor(props, () => {})
  editor.setRow(group, '0', 'quantity', '3')
  assert.equal(editorHasChanges('edit', editor.getState()), true)
  await tick()
  await editor.submit('save')
  assert.deepEqual(calls[1].values, {})
  assert.deepEqual(calls[1].repeaters.items[0].expected, { price: '350' })
  assert.deepEqual(calls[1].expected, { total: '1050' })
  assert.equal(editor.getState().errorCodes['items.0.price'], 'price_changed')
  await editor.submit('save')
  assert.equal(calls.length, 2)
  await tick(0)
  assert.equal(editor.getState().draft!.computed!.total, '1200')
  assert.equal(calls.length, 3)
  await editor.submit('save')
  assert.deepEqual(calls[3].repeaters.items[0].expected, { price: '400' })
  assert.equal(editor.getState().conflict?.record.revision, '5')
  assert.equal(editor.getState().draft!.rows.items[0].values.quantity, '3')
  await editor.submit('save', true)
  assert.equal(calls.length, 4)
})

test('read-only rows load on demand and money formatting preserves exact minor units', async t => {
  const { calls } = network(t, () => Response.json({
    repeaters: [group], rows: { items: [{ values: { product: 'Phone', quantity: '2', price: '953499999996798215' } }] },
  }))
  const data = await loadRepeaters('/orders/1/items', new AbortController().signal)
  assert.equal(calls.length, 1)
  const view = readonlyRows(group, 'en', data.rows.items)
  assert.equal(view.actions, undefined)
  assert.equal(requiredColumn(view, 0), false)
  assert.equal(view.rows[0].cells[0].text, 'Phone')
  assert.match(view.rows[0].cells[2].text!, /9,534,999,999,967,982\.15/)
  assert.equal(display('-5', 'en', 'USD'), '-$0.05')
  assert.equal(display('57', 'en', 'JPY'), '¥57')
})

test('scalar reactive choices, disabled controls and preview-only computed fields work without a repeater', async t => {
  const props = setup()
  props.mode = 'create'
  delete props.record
  props.initialValues = { seller: '1', note: 'private', total: 'not writable' }
  props.reactive = {
    url: '/create/preview', dependencies: ['seller', 'total'],
    fields: [{ key: 'seller', searchable: true }, { key: 'total', computed: true }],
    initial: { computed: { total: '150' } },
  }
  const { calls, tick } = network(t, (url, data) => {
    if (!url.endsWith('/preview')) return Response.json({ saved: true, location: '/panel/orders' })
    if (data.search) return Response.json({ choices: { seller: [{ value: '2', label: 'Supplier' }] } })
    return Response.json({ computed: { total: '300' }, disabled: ['seller'] })
  })
  const editor = createEditor(props, () => {})
  const search = editor.search!('seller')
  if (typeof search !== 'function') assert.fail()
  assert.deepEqual(await search('Sup', new AbortController().signal), [{ value: '2', label: 'Supplier' }])
  assert.deepEqual(calls[0], { values: { seller: '1' }, search: { field: 'seller', term: 'Sup' } })
  editor.set('seller', '2')
  await tick()
  assert.deepEqual(editor.getState().draft!.disabled, ['seller'])
  await editor.submit('save')
  assert.deepEqual(calls[2], { values: { seller: '2', note: 'private' }, expected: { total: '300' } })
})

test('a destroyed editor aborts a pending preview and never publishes a stale conflict', async t => {
  const pending = Promise.withResolvers<Response>()
  let active: AbortSignal | undefined
  const { tick } = network(t, (_url, _body, signal) => {
    active = signal
    return pending.promise
  })
  const editor = createEditor(setup(), () => {})
  const unsubscribe = editor.subscribe(() => {})
  editor.set('seller', '2')
  await tick()
  unsubscribe()
  await setImmediate()
  assert.equal(active?.aborted, true)
  pending.resolve(Response.json({ record: { id: '3', revision: '5', values: {} } }, { status: 409 }))
  await setImmediate()
  assert.equal(editor.getState().conflict, undefined)
})

test('422 preview errors target the edited cell and the next 409 preserves its draft', async t => {
  const { calls, tick } = network(t, (_, data) => {
    if (data.repeaters.items[0].values.quantity === '0') {
      return Response.json({ errors: { 'items.0.quantity': 'Quantity must be between 1 and 10,000.' } }, { status: 422 })
    }
    return Response.json({ record: { id: '3', revision: '5', values: {}, repeaters: { items: [row('101')] } } }, { status: 409 })
  })
  const editor = createEditor(setup(), () => {})
  editor.setRow(group, '0', 'quantity', '0')
  await tick()
  const failed = editableRows(group, 'en', editor.getState(), editor)
  assert.equal(requiredColumn(failed, 1), true)
  assert.equal(requiredColumn(failed, 2), false)
  assert.equal(failed.rows[0].cells[1].error, 'Quantity must be between 1 and 10,000.')
  assert.equal(failed.rows[0].cells[2].text, '—')
  editor.setRow(group, '0', 'quantity', '4')
  await tick()
  assert.equal(editor.getState().conflict?.record.revision, '5')
  assert.equal(editor.getState().draft!.rows.items[0].values.quantity, '4')
  await editor.submit('save')
  assert.equal(calls.length, 2)
})

test('a parent-only edit submits the revisions and refreshed expected amounts of untouched rows', async t => {
  const props = setup()
  const { calls, tick } = network(t, url => {
    if (url.endsWith('/preview')) return Response.json({
      rows: { items: [{ computed: { price: '500' } }] }, computed: { total: '1000' },
    })
    return Response.json({ location: '/panel/orders' })
  })
  const editor = createEditor(props, () => {})
  editor.set('seller', '2')
  await tick()
  const state = editor.getState()
  assert.equal(state.draft!.dirty, false)
  assert.equal(editorHasChanges('edit', state), true)
  await editor.submit('save')
  assert.deepEqual(calls[1], {
    values: { seller: '2' }, revision: '4', expected: { total: '1000' },
    repeaters: { items: [{ id: '101', revision: '5', values: row('101').values, expected: { price: '500' } }] },
  })
})

test('a hidden dependent select keeps its draft, refreshes validation and omits its value on save', async t => {
  const props = setup()
  props.mode = 'create'
  delete props.record
  props.resource.fields = [
    field('country'), { ...field('region'), kind: 'select', required: false },
    { ...field('local'), kind: 'boolean' }, { ...field('override'), kind: 'boolean' },
  ]
  props.resource.presentation = { rules: { region: { visibleWhen: { any: [
    { field: 'local', equals: 'true' }, { field: 'override', equals: 'true' },
  ] } } } }
  props.initialValues = { local: true, override: false, country: '1', region: 'North' }
  props.reactive = {
    url: '/create/preview', dependencies: ['country', 'region', 'local', 'override'],
    fields: [{ key: 'region' }], initial: { choices: { region: [{ value: 'North', label: 'North' }] } },
  }
  const { calls, tick } = network(t, (url, body) => {
    if (!url.endsWith('/preview')) return Response.json({ location: '/panel/orders' })
    if (body.values.region) return Response.json({ invalid: { region: 'Select an available option.' } })
    return Response.json({})
  })
  const editor = createEditor(props, () => {})
  const region = () => formSections(props, 'en', {}, editor.getState().values)[0].fields[1]
  editor.set('country', '2')
  await tick()
  const control = controlProps(props, editor.getState(), editor, region(), 'en')
  assert.equal(control.error, 'Select an available option.')
  assert.deepEqual(control.choices, [{ value: 'North', label: 'North', disabled: true }])
  editor.set('local', false)
  await tick()
  assert.equal(region().concealed, true)
  assert.equal(editor.getState().values.region, 'North')
  assert.deepEqual(editor.getState().draft!.problems, {})
  assert.deepEqual(calls[1].values, { country: '2', local: false, override: false })
  await editor.submit('save')
  assert.deepEqual(calls[2], { values: { country: '2', local: false, override: false } })
})

test('simple repeater fields need no reactions, conditional edits stay local while hidden', async t => {
  const props = setup([])
  const options = [{ value: '1', label: 'Indoor' }, { value: '2', label: 'Outdoor' }]
  const simple: Repeater = {
    key: 'items', label: 'Locations', min: 0, max: 3,
    fields: [{ ...field('type'), kind: 'select' }, { ...field('room'), required: false }],
    initialValues: { type: '1' }, rules: { room: { visibleWhen: { field: 'type', equals: '1' } } },
  }
  props.reactive = { url: '/edit/preview', repeaters: [simple], initial: {} }
  const { calls, tick } = network(t, () => Response.json({ rows: { items: [{ choices: { type: options } }] } }))
  const editor = createEditor(props, () => {})
  editor.changeRows(simple, 0, 'add')
  await tick(0)
  const cells = () => editableRows(simple, 'en', editor.getState(), editor).rows[0].cells
  assert.deepEqual(cells()[0].choices, options)
  editor.setRow(simple, '0', 'room', '3')
  editor.setRow(simple, '0', 'type', '2')
  await tick()
  assert.equal(cells()[1].field.concealed, true)
  assert.deepEqual(calls[1].repeaters.items, [{ values: { type: '2' } }])
  editor.setRow(simple, '0', 'type', '1')
  await tick()
  assert.equal(cells()[1].field.concealed, false)
  assert.equal(cells()[1].value, '3')
  assert.deepEqual(calls[2].repeaters.items, [{ values: { type: '1', room: '3' } }])
})

test('dependent multiple selections keep invalid labels and the initial snapshot until the draft is closed', async t => {
  const props = setup([])
  props.resource.fields = [field('campus'), { ...field('instructors'), kind: 'multiselect', relationMany: true }]
  props.record = { id: '3', snapshot: 'opening', values: { campus: '1', instructors: ['7', '8'] } }
  const retained = { value: '7', label: 'Casey' }
  const incompatible = { value: '8', label: 'Jules' }
  const next = { value: '9', label: 'Ray' }
  props.reactive = {
    url: '/sessions/3/preview', dependencies: ['campus', 'instructors'], fields: [{ key: 'instructors', searchable: true }],
    initial: { choices: { instructors: [retained, incompatible] } },
  }
  const { calls, tick } = network(t, (url, body) => {
    if (body.search) return Response.json({ choices: { instructors: [next] } })
    if (url.endsWith('/preview')) return Response.json({
      choices: { instructors: [retained, next] },
      ...(body.values.instructors.includes('8') && { invalid: { instructors: 'Review the selection.' } }),
    })
    return Response.json({ record: { id: '3', snapshot: 'another', values: { instructors: ['7'] } } }, { status: 409 })
  })
  const editor = createEditor(props, () => {})
  props.record = { ...props.record, snapshot: 'redirect' }
  editor.set('campus', '2')
  await tick()
  const draft = editor.getState().draft!
  assert.deepEqual(draft.choices!.instructors, [{ ...incompatible, disabled: true }, retained, next])
  assert.deepEqual(editor.getState().values.instructors, ['7', '8'])
  const source = editor.search!('instructors')
  assert.equal(typeof source, 'function')
  if (typeof source === 'function') assert.deepEqual(await source('Ray', new AbortController().signal), [next])
  await editor.submit('save')
  assert.equal(calls.length, 2)
  editor.set('instructors', ['7', '9'])
  await tick()
  await editor.submit('save')
  assert.deepEqual(calls[3].values, { campus: '2', instructors: ['7', '9'] })
  assert.deepEqual(calls.map(call => call.snapshot), ['opening', 'opening', 'opening', 'opening'])
  assert.equal(editor.getState().conflict?.record.snapshot, 'another')
  assert.equal(editor.getState().conflict?.reopen, true)
  assert.deepEqual(editor.getState().values.instructors, ['7', '9'])
  await editor.submit('save', true)
  assert.equal(calls.length, 4)
})

test('a cleared parent blocks new choices but allows removing a retained selection', async t => {
  const props = setup([])
  const members = { ...field('members'), kind: 'multiselect', relationMany: true, required: false }
  props.resource.fields = [{ ...field('team'), nullable: true, required: false }, members]
  props.record = { id: '3', snapshot: 'initial', values: { team: '1', members: ['8'] } }
  props.reactive = {
    url: '/projects/3/preview', dependencies: ['team', 'members'], fields: [{ key: 'members', searchable: true }],
    initial: { choices: { members: [{ value: '8', label: 'Casey' }, { value: '9', label: 'Kai' }] } },
  }
  const { calls, tick } = network(t, url => url.endsWith('/preview')
    ? Response.json({ disabled: ['members'] }) : Response.json({ location: '/projects' }))
  const editor = createEditor(props, () => {})
  const control = () => controlProps(props, editor.getState(), editor, members, 'en')
  editor.set('team', null)
  assert.equal(control().disabled, true)
  await tick()
  assert.equal(control().searchDisabled, true)
  assert.equal(control().disabled, false)
  assert.deepEqual(control().choices, [{ value: '8', label: 'Casey', disabled: true }])
  assert.equal(controlProps({ ...props, submitUrl: undefined }, editor.getState(), editor, members, 'en').disabled, true)
  editor.set('members', [])
  await tick()
  await editor.submit('save')
  assert.deepEqual(calls.at(-1), { values: { team: null, members: [] }, snapshot: 'initial' })
})

test('a search-only snapshot rejection identifies the required recovery in the form', async t => {
  const props = setup([])
  const message = 'Reopen the record before saving.'
  network(t, () => Response.json({ errors: { _form: message } }, { status: 422 }))
  const editor = createEditor(props, () => {})
  const source = editor.search!('product')
  assert.equal(typeof source, 'function')
  if (typeof source === 'function') await assert.rejects(source('Pen', new AbortController().signal))
  assert.equal(editor.getState().draft?.problems._form, message)
})

test('a fast parent change keeps the off-page selection label without offering it as a new choice', async t => {
  const props = setup([])
  const members = { ...field('members'), kind: 'multiselect', relationMany: true }
  props.resource.fields = [field('team'), members]
  props.record = { id: '3', snapshot: 'initial', values: { team: '1', members: [] } }
  props.reactive = {
    url: '/projects/3/preview', dependencies: ['team', 'members'], fields: [{ key: 'members', searchable: true }],
    initial: { choices: { members: [] } },
  }
  const { tick } = network(t, (_, data) => data.search
    ? Response.json({ choices: { members: [{ value: '55', label: 'Rob' }, { value: '89', label: 'Robert' }] } })
    : Response.json({ choices: { members: [] }, invalid: { members: 'Select an available option.' } }))
  const editor = createEditor(props, () => {})
  const source = editor.search!('members')
  assert.equal(typeof source, 'function')
  if (typeof source === 'function') await source('rob', new AbortController().signal)
  editor.set('members', ['55'])
  editor.set('team', '2')
  await tick()
  const control = controlProps(props, editor.getState(), editor, members, 'en')
  assert.deepEqual(control.choices, [{ value: '55', label: 'Rob', disabled: true }])
  assert.deepEqual(pickerOptions(initialChoicePicker(), control.choices!), [])
})

function slugForm(mode: 'create' | 'edit' = 'create'): FormProps {
  const fields: Field[] = ['name', 'uid', 'code', 'slug'].map(key => ({ ...field(key), kind: 'text' }))
  fields[0].labels = { ru: 'Название' }
  fields[3].slug = { sources: ['name', 'uid', 'code'], prefix: '/shop/' }
  return {
    resource: { key: 'items', title: 'Items', url: '/items', fields, canCreate: true },
    submitUrl: '/items', mode,
    ...(mode === 'edit' && { record: { id: '3', revision: '1', values: { name: 'Lamp', slug: 'existing' } } }),
    reactive: {
      url: '/items/preview', dependencies: ['name', 'uid', 'code'],
      initial: { slugSuggestions: { slug: { name: '', uid: 'uid-007', code: 'xyz' } } },
    },
  }
}

test('new slugs follow ordered server suggestions, discard stale previews and honor manual edits', async t => {
  const first = Promise.withResolvers<Response>()
  const { calls, tick } = network(t, (_, data) => data.values.name === 'first'
    ? first.promise : Response.json({ slugSuggestions: { slug: { name: 'server-spelling', code: 'code-0007' } } }))
  const props = slugForm()
  const editor = createEditor(props, () => {})
  const slug = () => controlProps(props, editor.getState(), editor, props.resource.fields[3], 'ru').slug!
  assert.equal(editor.getState().values.slug, 'uid-007')
  assert.equal(slug().preview, '/shop/uid-007')
  assert.equal(slug().choices[0].label, 'Создать из «Название»')
  editor.set('name', 'first')
  assert.equal(editor.getState().values.slug, undefined)
  assert.ok(slug().choices.every(item => !item.value))
  await tick()
  assert.deepEqual(calls[0], { values: { name: 'first' } })
  editor.set('name', 'second')
  await tick()
  first.resolve(Response.json({ slugSuggestions: { slug: { name: 'stale' } } }))
  await setImmediate()
  assert.equal(editor.getState().values.slug, 'server-spelling')
  editor.set('slug', slug().choices[2].value)
  assert.equal(editor.getState().values.slug, 'code-0007')
  editor.set('name', 'third')
  editor.set('slug', 'mine')
  await tick()
  assert.equal(slug().preview, '/shop/mine')
})

test('existing and preset slugs survive a rename, regeneration is explicit and errors preserve the draft', async t => {
  const { tick } = network(t, (_, data) => data.values.name === 'error'
    ? Response.json({ errors: { name: 'Invalid' } }, { status: 422 })
    : Response.json({ slugSuggestions: { slug: { name: 'renamed' } } }))
  const props = slugForm('edit')
  const editor = createEditor(props, () => {})
  editor.set('name', 'next')
  await tick()
  assert.equal(editor.getState().values.slug, 'existing')
  assert.deepEqual(editor.getState().changed, { name: 'next' })
  const slug = () => controlProps(props, editor.getState(), editor, props.resource.fields[3], 'en').slug!
  editor.set('slug', slug().choices[0].value)
  assert.deepEqual(editor.getState().changed, { name: 'next', slug: 'renamed' })
  editor.set('name', 'error')
  await tick()
  assert.equal(slug().preview, '/shop/renamed')
  assert.ok(slug().choices.every(item => !item.value))

  const preset = createEditor({ ...slugForm(), initialValues: { slug: 'preset' } }, () => {})
  preset.set('name', 'another')
  await tick()
  assert.equal(preset.getState().values.slug, 'preset')
})

test('slug writes send the visible suggestion without the prefix and keep manual text on rejection', async t => {
  const props = slugForm()
  const { calls, tick } = network(t, (url, data) => {
    if (url.endsWith('/preview')) return Response.json({ slugSuggestions: { slug: { name: 'new-name' } } })
    return Response.json({
      code: 'check_fields', errors: { slug: 'Invalid' },
      errorCodes: { slug: data.values.slug === 'uid-007' ? 'duplicate_value' : 'invalid_slug' },
    }, { status: 422 })
  })
  const editor = createEditor(props, () => {})
  const control = () => controlProps(props, editor.getState(), editor, props.resource.fields[3], 'ru')
  await editor.submit('save')
  assert.deepEqual(calls[0].values, { slug: 'uid-007' })
  assert.equal(control().error, 'Этот адрес уже используется.')
  editor.set('name', 'Next')
  await tick()
  assert.ok(!control().error)
  editor.set('slug', 'My slug')
  await editor.submit('save')
  assert.equal(control().error, 'Используйте строчные буквы, цифры и одиночные дефисы.')
  assert.equal(editor.getState().values.slug, 'My slug')
})
