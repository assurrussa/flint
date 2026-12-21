import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'

import type { FormProps, Values } from '../src/shared/contracts.ts'
import { createEditor } from '../src/shared/editor.ts'
import { controlState } from '../src/shared/formRules.ts'
import { formSections } from '../src/shared/presentation.ts'
import { wizardView } from '../src/shared/wizard.ts'

async function fixture(t: TestContext, replies: object[], initial?: Values, showOn = 'true',
  driver?: { kind: string, value: string, nullable: boolean }) {
  const tab = new EventTarget()
  const document = Object.assign(new EventTarget(), { querySelector: () => null })
  for (const [name, value] of [['window', tab], ['document', document]] as const) {
    const original = Object.getOwnPropertyDescriptor(globalThis, name)
    Object.defineProperty(globalThis, name, { configurable: true, value })
    t.after(() => {
      if (original) Object.defineProperty(globalThis, name, original)
      else Reflect.deleteProperty(globalThis, name)
    })
  }
  const sent: Values[] = []
  const drafts = !!initial
  if (drafts) replies.unshift({ revision: 'r1', ...initial })
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    if (init.body) sent.push(JSON.parse(String(init.body)).values)
    const reply = replies.shift()
    assert.ok(reply)
    return reply instanceof Response ? reply : Response.json(reply)
  })
  const keys = ['contacts', 'phone', 'owner']
  const props: FormProps = {
    resource: {
      key: 'venues', title: 'Venues', url: '/venues', canCreate: true,
      fields: keys.map((key, index) => ({
        key, label: key, kind: [driver?.kind ?? 'boolean', 'text', 'select'][index]!, read: true, create: true, update: true,
        nullable: key === 'owner' || key === 'contacts' && !!driver?.nullable, required: false, filter: false,
      })),
      presentation: {
        createLayout: { tabs: keys.map(key => ({ key, title: key, fields: [key] })) },
        rules: { phone: { visibleWhen: { field: 'contacts', equals: showOn } } },
      },
    },
    choices: { owner: [{ value: '1', label: 'Private owner' }, { value: '2', label: 'Available owner' }] },
    initialValues: { contacts: driver?.value ?? true },
    mode: 'create', submitUrl: '/venues',
    wizard: { checkUrl: '/check', optional: ['contacts'], ...(drafts && { draftUrl: '/draft', draftFields: keys }) },
  }
  const editor = createEditor(props, () => assert.fail('unexpected navigation'), { visit() {}, on: () => () => {} })
  const wizard = editor.wizard!
  await wizard.load()
  t.after(editor.subscribe(() => {}))
  const view = () => {
    const state = editor.getState()
    const sections = formSections(props, 'en', state.tus, state.values, state)
    return wizardView(props, state, sections, 'en', wizard.move)!
  }
  return { editor, sent, props, view, canLeave: () => tab.dispatchEvent(new Event('beforeunload', { cancelable: true })) }
}

test('Skip immediately passes the step hidden by clearing its controller', async t => {
  const { editor, sent, view } = await fixture(t, [{ valid: true }])
  editor.set('phone', '123')
  assert.equal(view().controls.steps[1]?.key, 'phone')
  await view().controls.onAction('skip')
  assert.equal(view().step, 'owner')
  assert.deepEqual(sent, [{ contacts: false }])
})

test('Skip reveals a step that depends on an unchecked boolean', async t => {
  const { view } = await fixture(t, [{ valid: true }], undefined, 'false')
  assert.equal(view().controls.steps[1]?.key, 'owner')
  await view().controls.onAction('skip')
  assert.equal(view().step, 'phone')
})

for (const [kind, value, zero] of [['integer', '3', '0'], ['text', 'abc', '']] as const) {
  for (const nullable of [false, true]) {
    test(`Skip uses the server's ${nullable ? 'null' : 'zero'} value for ${kind} conditions`, async t => {
      const { editor, sent, props, view } = await fixture(t, [{ valid: true }], undefined, zero, { kind, value, nullable })
      assert.equal(view().controls.steps[1]?.key, 'owner')
      await view().controls.onAction('skip')
      assert.deepEqual(sent, [nullable ? { contacts: null } : {}])
      assert.equal(view().step, nullable ? 'owner' : 'phone')
      const phone = props.resource.fields[1]!
      const { values } = editor.getState()
      assert.equal(controlState({ ...props, wizard: undefined }, phone, values).concealed, true)
    })
  }
}

test('a draft re-read must confirm each value before clearing the unsaved changes guard', async t => {
  const { editor, sent, view, canLeave } = await fixture(t, [
    { revision: 'r2' }, { revision: 'r2', step: 'phone', values: { contacts: true } },
    { revision: 'r3' }, { revision: 'r3', step: 'phone', values: { contacts: true, phone: '123' } },
  ], { step: 'phone' })
  editor.set('phone', '123')
  await view().controls.onAction('saveDraft')
  assert.equal(sent[0]?.phone, '123')
  assert.equal(editor.getState().changed.phone, '123')
  assert.equal(canLeave(), false)
  assert.match(view().notice!, /unsaved changes/)
  await view().controls.onAction('saveDraft')
  assert.equal(canLeave(), true)
  assert.equal(view().notice, 'Draft saved.')
})

test('a previous draft value omitted from a later save remains an unsaved edit', async t => {
  const { editor, view, canLeave } = await fixture(t, [
    { revision: 'r2' }, { revision: 'r2', step: 'phone', values: { contacts: true } },
  ], { step: 'phone', values: { contacts: true, phone: '123' } })
  await view().controls.onAction('saveDraft')
  assert.equal(editor.getState().values.phone, '123')
  assert.equal(editor.getState().changed.phone, '123')
  assert.equal(canLeave(), false)
})

for (const restoring of [false, true]) {
  test('review uses the authorized selection outside the initial choices after ' + (restoring ? 'restore' : 'Next'), async t => {
    const choices = { owner: [{ value: '51', label: 'Outside first page' }] }
    const { editor, view } = await fixture(t, restoring ? [] : [{ valid: true, choices }],
      restoring ? { step: '__review', values: { owner: '51' }, choices } : { step: 'owner' })
    if (!restoring) {
      editor.set('owner', '51')
      await view().controls.onAction('next')
    }
    assert.equal(view().summary?.find(field => field.key === 'owner')?.text, 'Outside first page')
    assert.deepEqual(editor.getState().wizardChoices?.owner, choices.owner)
  })
}

test('a draft confirmation does not clear a later search result outside its choice list', async t => {
  const { editor, view } = await fixture(t, [
    { revision: 'r2' }, { revision: 'r2', step: 'owner', values: { owner: '51' },
      choices: { owner: [{ value: '51', label: 'Earlier choice' }] } },
  ], { step: 'owner', values: { owner: '51' } })
  const saving = view().controls.onAction('saveDraft')
  editor.set('owner', '52')
  await saving
  assert.equal(editor.getState().values.owner, '52')
  assert.equal(editor.getState().changed.owner, '52')
})

for (const edit of [false, true]) {
  test('revoked owner during save ' + (edit ? 'preserves a new permitted choice' : 'is cleared and flagged'), async t => {
    const { editor, view, canLeave } = await fixture(t, [
      { revision: 'r2' }, {
        revision: 'r2', step: 'owner', values: { contacts: true }, unavailable: ['owner'],
        choices: { owner: [{ value: '2', label: 'Available owner' }] },
      },
    ], { step: edit ? 'owner' : '__review', values: { contacts: true, owner: '1' } })
    const saving = view().controls.onAction('saveDraft')
    if (edit) editor.set('owner', '2')
    await saving
    const state = editor.getState()
    assert.equal(state.wizard?.revision, 'r2')
    assert.equal(view().step, 'owner')
    assert.notEqual(view().notice, 'Draft saved.')
    assert.equal(JSON.stringify(state.wizardChoices).includes('Private owner'), false)
    if (edit) {
      assert.equal(state.values.owner, '2')
      assert.equal(state.errors.owner, undefined)
      assert.equal(canLeave(), false)
    } else {
      assert.equal(state.values.owner, null)
      assert.ok(state.errors.owner)
    }
  })
}

for (const response of ['confirmation', 'rejection', 'multiple errors']) {
  test(`an old owner's ${response} keeps a newer remote selection until the server checks it`, async t => {
    const choices = { owner: [{ value: '2', label: 'Available owner' }] }
    const multiple = response === 'multiple errors'
    const replies = response === 'confirmation'
      ? [{ revision: 'r2' }, { revision: 'r2', step: 'owner', unavailable: ['owner'], choices }]
      : [Response.json({
        choices, errors: { owner: 'Unavailable', ...(multiple && { phone: 'Required' }) },
        errorCodes: { owner: 'invalid_choice', ...(multiple && { phone: 'required' }) },
      }, { status: 422 })]
    const { editor, props, view, canLeave, sent } = await fixture(t, [
      ...replies, { valid: true, choices: { owner: [{ value: '52', label: 'Second page' }] } },
    ], { step: 'owner', values: { owner: '1' } })
    if (multiple) props.treeChoiceUrls = { owner: '/tree' }
    else props.choiceSearchUrls = { owner: '/search' }
    const saving = view().controls.onAction('saveDraft')
    editor.set('owner', '52')
    await saving
    const state = editor.getState()
    assert.equal(state.values.owner, '52')
    assert.equal(state.changed.owner, '52')
    assert.equal(canLeave(), false)
    assert.deepEqual(state.wizardChoices?.owner, choices.owner)
    assert.equal(state.errors.owner, undefined)
    assert.equal(state.errorCodes.owner, undefined)
    if (multiple) {
      assert.equal(state.errors.phone, 'Required')
      assert.equal(state.errorCodes.phone, 'required')
      return
    }
    await view().controls.onAction('next')
    assert.equal(sent[1]?.owner, '52')
    assert.equal(view().summary?.find(field => field.key === 'owner')?.text, 'Second page')
  })
}
