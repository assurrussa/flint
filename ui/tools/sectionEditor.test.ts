import { ensureLocale } from '../src/shared/locale.ts'
import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import { setImmediate } from 'node:timers/promises'

import type { FormProps, SectionState, Values } from '../src/shared/contracts.ts'
import { createEditor, editorHasChanges, editorMessage } from '../src/shared/editor.ts'
import { firstInvalidSection, formSections, invalidSection, recordTitle, shownSection } from '../src/shared/presentation.ts'
import { sectionControls, wholeFormBlocked } from '../src/shared/sectionEditor.ts'

const path = '/office/orders/42'
const url = (key: string) => path + '/sections/' + key
function baseline(revision = '1', city = 'Paris', account = 'Alice', remainderSnapshot = 'other'): SectionState {
  return {
    revision, remainderSnapshot,
    sections: {
      shipping: { key: 'shipping', values: { city, address: 'Market' }, snapshot: city, saveUrl: url('shipping') },
      billing: { key: 'billing', values: { account }, snapshot: account, saveUrl: url('billing') },
    },
  }
}

function form(sectionState = baseline()): FormProps {
  const { shipping, billing } = sectionState.sections
  const values: Values = { ...shipping.values, ...billing.values, notes: '' }
  return {
    mode: 'edit', sectionState, record: { id: '42', revision: sectionState.revision, snapshot: sectionState.snapshot, values },
    submitUrl: path, deleteUrl: path, resource: {
      key: 'orders', title: 'Orders', url: '/office/orders', canCreate: true,
      fields: Object.keys(values).map(key => ({
        key, label: key, kind: 'text', read: true, create: true, update: true, required: false, nullable: false, filter: false,
      })),
      presentation: { titleField: 'city', editLayout: { tabs: [{
        key: 'details', title: 'Details', fields: ['notes'],
        sections: Object.values(sectionState.sections).map(s => ({
          key: s.key, title: s.key, saveIndependently: true, fields: Object.keys(s.values),
        })),
      }] } },
    },
  }
}

function mock(t: TestContext, ...responses: (Response | Promise<Response>)[]) {
  const window = Object.assign(new EventTarget(), { location: { href: 'https://panel.test' + path + '/edit' } })
  const document = Object.assign(new EventTarget(), { querySelector: (name: string) =>
    name.includes('flint-base-path') ? { content: '/office' } : null })
  for (const [key, value] of Object.entries({ window, document })) {
    const previous = Object.getOwnPropertyDescriptor(globalThis, key)
    Object.defineProperty(globalThis, key, { configurable: true, value })
    t.after(() => {
      if (previous) Object.defineProperty(globalThis, key, previous)
      else Reflect.deleteProperty(globalThis, key)
    })
  }
  const requests: { path: string, method: string, body: unknown, signal?: AbortSignal }[] = []
  t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    requests.push({ path: new URL(url, window.location.href).pathname, method: init.method!,
      body: JSON.parse(String(init.body)), signal: init.signal ?? undefined })
    return responses.shift() ?? Promise.reject(new Error('Unknown write outcome'))
  })
  return { window, requests }
}

const saved = (key: string, sectionState: SectionState) => Response.json({ key, changed: true, sectionState })
const conflict = (sectionState: SectionState) => Response.json({ code: 'section_changed', sectionState }, { status: 409 })

function liveEditor() {
  const props = form()
  for (const field of props.resource.fields) field.precognitive = true
  const editor = createEditor(props, () => {})
  editor.set('city', 'Rome')
  editor.set('account', 'Bob')
  return editor
}

await ensureLocale('ru')

test('a live hint cannot clear a section rejection or interrupt validation of a different draft', async t => {
  const city = Promise.withResolvers<Response>()
  const account = Promise.withResolvers<Response>()
  const { requests } = mock(t, city.promise, account.promise,
    Response.json({ errors: { city: 'Unavailable for this order' } }, { status: 422 }))
  const editor = liveEditor()
  const first = editor.validateField('city')
  const other = editor.validateField('account')
  const saving = editor.saveSection('shipping')
  await saving
  city.resolve(new Response(null, { status: 204, headers: { 'Precognition-Success': 'true' } }))
  account.resolve(Response.json({ errors: { value: ['Unknown account'] } }, { status: 422 }))
  await Promise.all([first, other])
  assert.deepEqual(editor.getState().errors, { city: 'Unavailable for this order', account: 'Unknown account' })
  assert.equal(requests.length, 3)
  assert.equal(requests[0].signal?.aborted, true)
  assert.equal(requests[1].signal?.aborted, false)
})

test('the most recent submitted section takes focus ahead of older errors', async t => {
  mock(t, Response.json({ errors: { city: 'Invalid' } }, { status: 422 }),
    Response.json({ errors: { account: 'Invalid' } }, { status: 422 }))
  const props = form()
  const tabs = props.resource.presentation!.editLayout!.tabs!
  tabs.push({ key: 'billing', title: 'Billing', fields: [], sections: [tabs[0].sections!.pop()!] })
  const editor = createEditor(props, () => {})
  editor.set('city', 'test')
  editor.set('account', 'test')
  await editor.saveSection('shipping')
  await editor.saveSection('billing')
  const state = editor.getState()
  const sections = formSections(props, 'en', {}, state.values, state)
  assert.equal(state.validation, 2)
  assert.equal(firstInvalidSection(sections, state)?.key, 'billing')
  assert.equal(firstInvalidSection(sections, { ...state, validationSection: undefined })?.key, 'details')
})

test('live validation skips the section being saved and unresolved conflicts', async t => {
  const reply = Promise.withResolvers<Response>()
  const { requests } = mock(t, reply.promise)
  const editor = liveEditor()
  const saving = editor.saveSection('shipping')
  await editor.validateField('city')
  reply.resolve(conflict(baseline('2', 'London')))
  await saving
  await editor.validateField('city')
  assert.equal(requests.length, 1)
})

test('adopting a conflicting sibling discards its pending live error', async t => {
  const late = Promise.withResolvers<Response>()
  const { requests } = mock(t, late.promise, saved('shipping', baseline('2', 'Rome', 'Carol')))
  const editor = liveEditor()
  const checking = editor.validateField('account')
  await editor.saveSection('shipping')
  assert.ok(editor.getState().section?.conflicts.has('billing'))
  editor.resolveSection('billing', false)
  late.resolve(Response.json({ errors: { value: ['Invalid Bob'] } }, { status: 422 }))
  await checking
  assert.equal(editor.getState().values.account, 'Carol')
  assert.deepEqual(editor.getState().errors, {})
  assert.equal(requests.length, 2)
  assert.equal(requests[0].signal?.aborted, true)
})

for (const late of [false, true]) {
  test(`accepting a server section replaces ${late ? 'pending' : 'visible'} slug suggestions without rewriting the slug`, async t => {
    t.mock.timers.enable({ apis: ['setTimeout'] })
    const previous = Promise.withResolvers<Response>()
    const preview = (city: string) => Response.json({ slugSuggestions: { slug: { city } } })
    const { requests } = mock(t, conflict(baseline('2', 'Berlin')), previous.promise, preview('berlin'))
    const props = form()
    props.resource.fields.push({ ...props.resource.fields[0], key: 'slug', slug: { sources: ['city'] } })
    props.reactive = { url: path + '/preview', dependencies: ['city'], initial: {} }
    const editor = createEditor(props, () => {})
    const suggestion = () => editor.getState().draft?.slugSuggestions?.slug.city

    editor.set('slug', 'my-address')
    editor.set('city', 'Rome')
    await editor.saveSection('shipping')
    t.mock.timers.tick(1)
    assert.deepEqual(requests[1].body, { revision: '2', values: { city: 'Rome' } })
    if (!late) {
      previous.resolve(preview('rome'))
      await setImmediate()
      assert.equal(suggestion(), 'rome')
    }

    editor.resolveSection('shipping', false)
    assert.equal(suggestion(), undefined)
    assert.equal(editor.getState().values.city, 'Berlin')
    t.mock.timers.tick(1)
    await setImmediate()
    assert.deepEqual(requests[2].body, { revision: '2', values: { city: 'Berlin' } })
    if (late) {
      assert.equal(requests[1].signal?.aborted, true)
      previous.resolve(preview('rome'))
      await setImmediate()
    }
    assert.equal(suggestion(), 'berlin')
    assert.deepEqual(editor.getState().changed, { slug: 'my-address' })
  })
}

test('an independent section omits an untouched slug and sends an explicit clear', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  function shipping(revision: string, city: string, slug: string | null) {
    const state = baseline(revision, city)
    state.sections.shipping.values.slug = slug
    return state
  }
  const props = form(shipping('1', 'Paris', 'original'))
  const field = props.resource.fields.find(f => f.key === 'slug')!
  field.slug = { sources: ['city'] }
  field.nullable = true
  props.reactive = { url: path + '/preview', dependencies: ['city'], initial: {} }
  const { requests } = mock(t, Response.json({ slugSuggestions: { slug: { city: 'rome' } } }),
    saved('shipping', shipping('2', 'Rome', 'original')), saved('shipping', shipping('3', 'Rome', null)))
  const editor = createEditor(props, () => {})
  editor.set('city', 'Rome')
  t.mock.timers.tick(200)
  await setImmediate()
  assert.equal(editor.getState().draft?.slugSuggestions?.slug.city, 'rome')
  await editor.saveSection('shipping')
  assert.deepEqual(requests[1].body, { snapshot: 'Paris', values: { city: 'Rome' } })
  assert.equal(editor.getState().values.slug, 'original')
  editor.set('slug', '')
  await editor.saveSection('shipping')
  assert.deepEqual(requests[2].body, { snapshot: 'Rome', values: { slug: '' } })
  assert.equal(editor.getState().values.slug, null)
  assert.deepEqual(editor.getState().changed, {})
})

test('a partial save preserves adjacent errors, selected files and drafts, then releases the navigation guard', async t => {
  const { window, requests } = mock(t,
    Response.json({ errors: { account: 'Invalid' }, code: 'check_fields' }, { status: 422 }),
    saved('shipping', baseline('2', 'Rome')), saved('billing', baseline('3', 'Rome', 'Carol')))
  const props = form()
  const editor = createEditor(props, () => assert.fail('unexpected navigation'), { visit() {}, on: () => () => {} })
  const close = editor.subscribe(() => {})
  const canLeave = () => window.dispatchEvent(new Event('beforeunload', { cancelable: true }))
  const photo = new File(['data'], 'picture.jpg')
  editor.setFile('photo', photo)
  editor.set('city', 'Rome')
  editor.set('account', '')
  await editor.saveSection('billing')
  await editor.saveSection('shipping')
  const state = editor.getState()
  assert.equal(canLeave(), false)
  assert.equal(state.files.photo, photo)
  assert.deepEqual(state.changed, { account: '' })
  assert.equal(state.errors.account, 'Invalid')
  assert.equal(state.section?.notices.get('billing')?.error, true)
  assert.equal(state.section?.base.revision, '2')
  assert.equal(recordTitle(props.resource, props.record, state.section), 'Rome')
  assert.equal(props.record?.values.city, 'Paris')
  assert.equal(requests[1].path, url('shipping'))
  assert.equal(requests[1].method, 'PATCH')
  assert.deepEqual(requests[1].body, { snapshot: 'Paris', values: { city: 'Rome' } })
  editor.setFile('photo')
  editor.set('account', 'Carol')
  await editor.saveSection('billing')
  assert.deepEqual(requests[2].body, { snapshot: 'Alice', values: { account: 'Carol' } })
  assert.deepEqual(editor.getState().errors, {})
  assert.equal(editorHasChanges('edit', editor.getState()), false)
  assert.equal(canLeave(), true)
  close()
})

test('a hidden section draft guards exit without enabling a whole-form save', t => {
  const { window } = mock(t)
  const props = form()
  props.resource.presentation!.rules = { address: { visibleWhen: { field: 'city', equals: 'Rome' } } }
  const editor = createEditor(props, () => assert.fail('unexpected navigation'), { visit() {}, on: () => () => {} })
  t.after(editor.subscribe(() => {}))
  const canLeave = () => window.dispatchEvent(new Event('beforeunload', { cancelable: true }))
  assert.equal(editor.shouldGuardExit(), false)
  editor.set('city', 'Rome')
  editor.set('address', 'New address')
  editor.set('city', 'Paris')
  assert.equal(editor.getState().values.address, 'New address')
  assert.deepEqual(editor.getState().changed, {})
  assert.equal(editorHasChanges('edit', editor.getState()), false)
  assert.equal(editor.shouldGuardExit(), true)
  assert.equal(canLeave(), false)
  editor.cancelSection('shipping')
  assert.equal(editor.getState().values.address, 'Market')
  assert.equal(editor.shouldGuardExit(), false)
  assert.equal(canLeave(), true)
})

test('remote billing changes cannot inherit a fresh full-save revision under a local draft', async t => {
  const { requests } = mock(t,
    saved('shipping', baseline('3', 'Rome', 'Bob')), conflict(baseline('4', 'Rome', 'Dana')),
    Response.json({ location: '/office/orders' }))
  const props = form()
  const editor = createEditor(props, () => {})
  editor.set('city', 'Rome')
  editor.set('account', 'Carol')
  await editor.saveSection('shipping')
  const state = editor.getState()
  assert.equal(state.section?.base.sections.billing.snapshot, 'Alice')
  assert.equal(state.section?.conflicts.get('billing')?.values.account, 'Bob')
  const section = formSections(props, 'en', state.tus, state.values, state)[0]
  assert.ok(invalidSection(section, state))
  assert.deepEqual(section.groups.at(-1)?.controls?.conflict, [{ key: 'account', label: 'account', current: 'Bob', mine: 'Carol' }])
  await editor.submit('save')
  await editor.submit('delete')
  await editor.saveSection('billing')
  assert.equal(requests.length, 1)
  editor.resolveSection('billing', true)
  assert.equal(requests.length, 1)
  assert.equal(wholeFormBlocked(editor.getState()), false)
  assert.equal(editor.getState().values.account, 'Carol')
  await editor.saveSection('billing')
  assert.deepEqual(requests[1].body, { snapshot: 'Bob', values: { account: 'Carol' } })
  assert.equal(editor.getState().section?.conflicts.get('billing')?.values.account, 'Dana')
  editor.set('notes', 'Keep')
  editor.resolveSection('billing', false)
  assert.equal(editor.getState().values.account, 'Dana')
  await editor.submit('save')
  assert.deepEqual(requests[2].body, { revision: '4', values: { notes: 'Keep' } })
})

test('the section request serializes mutations while allowing input, including undo to an earlier baseline', async t => {
  const delayed = Promise.withResolvers<Response>()
  const { requests } = mock(t, delayed.promise, saved('shipping', baseline('3', 'Paris', 'Bob')))
  const editor = createEditor(form(), () => {})
  editor.set('city', 'Rome')
  const saving = editor.saveSection('shipping')
  assert.equal(editor.getState().busy, false)
  assert.equal(editor.getState().section?.pending, 'shipping')
  editor.set('city', 'Paris')
  editor.set('account', 'Carol')
  await editor.saveSection('billing')
  await editor.submit('save')
  await editor.submit('delete')
  assert.equal(requests.length, 1)
  delayed.resolve(saved('shipping', baseline('2', 'Rome', 'Bob')))
  await saving
  assert.deepEqual(editor.getState().changed, { city: 'Paris', account: 'Carol' })
  assert.ok(editor.getState().section?.conflicts.has('billing'))
  await editor.saveSection('shipping')
  assert.deepEqual(requests[1].body, { snapshot: 'Rome', values: { city: 'Paris' } })
  assert.deepEqual(editor.getState().changed, { account: 'Carol' })
  assert.ok(editor.getState().section?.conflicts.has('billing'))
})

test('an unrelated change outside sections blocks whole-form writes but does not discard drafts', async t => {
  const { requests } = mock(t, saved('shipping', baseline('3', 'Rome', 'Alice', 'different')),
    saved('billing', baseline('4', 'Rome', 'Bob', 'different')))
  const editor = createEditor(form(), () => {})
  editor.set('city', 'Rome')
  editor.set('account', 'Bob')
  editor.set('notes', 'Keep')
  await editor.saveSection('shipping')
  await editor.saveSection('billing')
  assert.deepEqual(editor.getState().changed, { notes: 'Keep' })
  assert.match(editorMessage('en', editor.getState()), /Reopen/)
  await editor.submit('save')
  await editor.submit('delete')
  assert.equal(requests.length, 2)
})

test('SSO rejection keeps sibling drafts and allows a manual retry of just that section', async t => {
  const { requests } = mock(t,
    new Response(null, { status: 503, headers: { 'X-Flint-Auth-Rejected': 'sso-unavailable' } }),
    saved('shipping', baseline('2', 'Rome')))
  const editor = createEditor(form(), () => {})
  editor.set('city', 'Rome')
  editor.set('account', 'Bob')
  await editor.saveSection('shipping')
  assert.equal(requests.length, 1)
  const state = editor.getState()
  assert.match(sectionControls(state, 'shipping', [], 'ru')?.message ?? '', /Проверка SSO/)
  assert.deepEqual(state.changed, { city: 'Rome', account: 'Bob' })
  await editor.saveSection('shipping')
  assert.equal(requests.length, 2)
  assert.deepEqual(editor.getState().changed, { account: 'Bob' })
})

test('a failed or incomplete reply never unlocks a retry or a full save', async t => {
  const { requests } = mock(t,
    Response.json({ key: 'shipping', changed: true }), Response.json({ key: 'shipping', changed: true, sectionState: {} }),
    new Response(null, { status: 500 }))
  for (let count = 1; count <= 4; count++) {
    const editor = createEditor(form(), () => {})
    editor.set('city', 'Rome')
    await editor.saveSection('shipping')
    assert.ok(editor.getState().section?.stopped)
    assert.deepEqual(editor.getState().changed, { city: 'Rome' })
    await editor.saveSection('shipping')
    await editor.submit('save')
    assert.equal(requests.length, count)
  }
})

test('a section and a reactive preview use the new full snapshot after saving, including after stale props', async t => {
  const first = { ...baseline(), revision: undefined, snapshot: 'full-old' }
  const next = { ...baseline('2', 'Rome'), revision: undefined, snapshot: 'full-new' }
  const { requests } = mock(t, saved('shipping', next), Response.json({}), Response.json({ location: '/office/orders' }))
  const props = form(first)
  props.reactive = { url: path + '/preview', dependencies: ['notes'], initial: {} }
  const editor = createEditor(props, () => {})
  editor.set('city', 'Rome')
  await editor.saveSection('shipping')
  assert.deepEqual(editor.getState().changed, {})
  props.record!.snapshot = 'old-redirect'
  await editor.search!('notes')!('term', new AbortController().signal)
  assert.equal((requests[1].body as any).snapshot, 'full-new')
  editor.set('account', 'Bob')
  await editor.submit('save')
  assert.deepEqual(requests[2].body, { snapshot: 'full-new', values: { account: 'Bob' } })
})

test('a late reply cannot modify an abandoned editor', async t => {
  const delayed = Promise.withResolvers<Response>()
  const { requests } = mock(t, delayed.promise)
  const editor = createEditor(form(), () => {})
  const close = editor.subscribe(() => {})
  editor.set('city', 'Rome')
  const saving = editor.saveSection('shipping')
  close()
  await Promise.resolve()
  assert.equal(requests[0].signal?.aborted, true)
  delayed.resolve(saved('shipping', baseline('2', 'Rome')))
  await saving
  assert.equal(editor.getState().section?.base.revision, '1')
})

test('create and nested forms cannot use a top-level section route', async t => {
  const { requests } = mock(t)
  const create = createEditor({ ...form(), mode: 'create' }, () => {})
  const nested = createEditor(form(), () => {}, undefined, { dismiss() {}, saved() {} })
  for (const editor of [create, nested]) {
    editor.set('city', 'Rome')
    await editor.saveSection('shipping')
    assert.equal(editor.getState().section, undefined)
  }
  assert.equal(requests.length, 0)
})

test('keeping a conflict retains edits made in flight but does not overwrite untouched fields', async t => {
  const remote = baseline('2', 'Berlin')
  remote.sections.shipping.values.address = 'Park'
  const { requests } = mock(t, conflict(remote), saved('shipping', baseline('3', 'Paris')))
  const editor = createEditor(form(), () => {})
  editor.set('address', 'Reverted')
  editor.set('address', 'Market')
  editor.set('city', 'Rome')
  const operation = editor.saveSection('shipping')
  editor.set('city', 'Paris')
  await operation
  editor.resolveSection('shipping', true)
  assert.deepEqual(editor.getState().changed, { city: 'Paris' })
  assert.equal(editor.getState().values.address, 'Park')
  await editor.saveSection('shipping')
  assert.deepEqual(requests[1].body, { snapshot: 'Berlin', values: { city: 'Paris' } })
})

test('section comparison distinguishes empty text from null and preserves zero and false', async t => {
  const first = baseline()
  first.sections.shipping.values = { city: 'Rome', address: 'Park', count: '1', active: true }
  const remote = baseline('2', 'Changed')
  remote.sections.shipping.values = { city: null, address: '', count: '0', active: false }
  mock(t, conflict(remote))
  const props = form(first)
  const editor = createEditor(props, () => {})
  editor.set('city', '')
  editor.set('address', null)
  editor.set('count', 0)
  editor.set('active', false)
  await editor.saveSection('shipping')
  const state = editor.getState()
  const tab = formSections(props, 'en', state.tus, state.values, state)[0]
  const rows = tab.groups.find(group => group.saveKey === 'shipping')?.controls?.conflict
  assert.deepEqual(rows?.map(row => [row.current, row.mine]), [
    ['—', '""'], ['""', '—'], ['0', '0'], ['No', 'No'],
  ])
})

test('the section token detects changed drivers even when the visible values are identical', async t => {
  const remote = baseline('3', 'Rome')
  remote.sections.billing.snapshot = 'Alice+new-driver'
  mock(t, saved('shipping', remote))
  const props = form()
  props.resource.presentation!.rules = { account: { visibleWhen: { field: 'city', equals: 'Paris' } } }
  const tabs = props.resource.presentation!.editLayout!.tabs!
  tabs.push({ key: 'account', title: 'Account', fields: [], sections: [tabs[0].sections!.pop()!] })
  const editor = createEditor(props, () => {})
  editor.set('account', 'Bob')
  editor.set('city', 'Rome')
  assert.deepEqual(editor.getState().changed, { city: 'Rome' })
  await editor.saveSection('shipping')
  assert.equal(editor.getState().values.account, 'Bob')
  assert.equal(editor.getState().section?.conflicts.get('billing')?.snapshot, 'Alice+new-driver')
  assert.equal(wholeFormBlocked(editor.getState()), true)
  const billingTab = () => {
    const state = editor.getState()
    return formSections(props, 'en', state.tus, state.values, state)[1]
  }
  assert.ok(billingTab().fields.every(field => field.concealed))
  assert.equal(shownSection(billingTab()), true)
  editor.resolveSection('billing', true)
  assert.equal(shownSection(billingTab()), false)
  editor.set('city', 'Paris')
  assert.deepEqual(editor.getState().changed, { city: 'Paris', account: 'Bob' })
})

test('stale claims and lost access require reopening before allowing more writes', async t => {
  const { requests } = mock(t, Response.json({ errors: { _form: 'Reopen' }, errorCodes: { _form: 'invalid_snapshot' } }, { status: 422 }),
    Response.json({}, { status: 403 }), Response.json({}, { status: 404 }))
  for (let count = 1; count <= 3; count++) {
    const editor = createEditor(form(), () => {})
    editor.set('city', 'Rome')
    await editor.saveSection('shipping')
    editor.set('account', 'Bob')
    await editor.saveSection('billing')
    await editor.submit('save')
    assert.equal(requests.length, count)
    assert.equal(wholeFormBlocked(editor.getState()), true)
    assert.deepEqual(editor.getState().changed, { city: 'Rome', account: 'Bob' })
  }
})

test('a late search for the prior revision cannot open a stale conflict after the section saves', async t => {
  const delayed = Promise.withResolvers<Response>()
  const { requests } = mock(t, delayed.promise, saved('shipping', baseline('2', 'Rome')), Response.json({}))
  const props = form()
  props.reactive = { url: path + '/preview', dependencies: ['notes'], initial: {} }
  const editor = createEditor(props, () => {})
  const search = editor.search!('notes')!
  const pending = search('previous', new AbortController().signal)
  editor.set('city', 'Rome')
  await editor.saveSection('shipping')
  delayed.resolve(Response.json({ record: props.record }, { status: 409 }))
  await assert.rejects(pending, /canceled/)
  assert.equal(editor.getState().conflict, undefined)
  await search('now', new AbortController().signal)
  assert.equal((requests[2].body as {revision: string}).revision, '2')
})

test('a validation reply does not attach an outdated error to newer input', async t => {
  const { requests } = mock(t, Response.json({ errors: { city: 'Required' } }, { status: 422 }),
    saved('shipping', baseline('2', 'Rome')))
  const editor = createEditor(form(), () => assert.fail('the dialog closed during the request'))
  editor.set('city', '')
  const pending = editor.saveSection('shipping')
  editor.dismiss()
  editor.set('city', 'Rome')
  await pending
  assert.deepEqual(editor.getState().errors, {})
  assert.equal(editor.getState().section?.notices.size, 0)
  await editor.saveSection('shipping')
  assert.deepEqual(requests[1].body, { snapshot: 'Paris', values: { city: 'Rome' } })
})
