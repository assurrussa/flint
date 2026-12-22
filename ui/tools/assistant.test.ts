import assert from 'node:assert/strict'
import test from 'node:test'

import { assistantSelection, createAssistant } from '../src/shared/assistant.ts'
import { initialChoicePicker, pickerView } from '../src/shared/choiceSearch.ts'
import { standaloneDrafts, suggestedTags, type StandaloneFormProps } from '../src/shared/standaloneForm.ts'

test('batch IDs are opt-in, bounded, unique and never interpreted as numbers', () => {
  assert.deepEqual(assistantSelection('1,2'), ['1,2'])
  assert.deepEqual(assistantSelection('001, 9007199254740993', true), ['001', '9007199254740993'])
  for (const invalid of ['one,', ',two', 'one, one', '1,2,3,4,5,6,7,8,9,10,11']) {
    assert.equal(assistantSelection(invalid, true), undefined)
  }
})

test('one batch review includes every suggestion before the only confirmation', async t => {
  const meta = { 'csrf-token': 'token', 'flint-session-binding': 'b'.repeat(64), 'flint-base-path': '/office' }
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { location: { href: 'https://example.test/office' } } })
  Object.defineProperty(globalThis, 'document', { configurable: true, value: {
    querySelector: (s: string) => ({ content: Object.entries(meta).find(([key]) => s.includes(key))?.[1] }),
  } })
  t.after(() => {
    Reflect.deleteProperty(globalThis, 'document')
    Reflect.deleteProperty(globalThis, 'window')
  })
  const tool = { resource: 'labels', field: 'name', task: 'rewrite' }
  const assistant = createAssistant({ draftURL: '/office/draft', applyURL: '/office/confirm',
    tools: [{ ...tool, canApply: true, canBatch: true }] }, () => {})
  const records = [{ id: '1', text: 'First', version: 'a' }, { id: '2', text: 'Second', version: 'b' }]
  const changes = records.map(r => ({ label: r.id, before: 'old', after: r.text }))
  const sent: unknown[] = []
  t.mock.method(globalThis, 'fetch', async (url: string, request: RequestInit) => {
    sent.push([new URL(url).pathname, JSON.parse(String(request.body))])
    return Response.json({ text: '', changes, records })
  })
  assistant.select(0, '1, 2')
  await assistant.submit(true)
  assert.equal(sent.length, 0)
  await assistant.submit(false)
  assert.deepEqual(assistant.state().result?.records, records)
  assert.deepEqual(sent, [['/office/draft', { tool, records: [{ id: '1' }, { id: '2' }] }]])
  await Promise.all([assistant.submit(true), assistant.submit(true)])
  assert.equal(sent.length, 2)
  assert.deepEqual(sent[1], ['/office/confirm', { tool, records, confirmed: true }])
})

test('form suggestions require a matching tool and an editable create-on-save target', () => {
  const tool = { resource: 'articles', field: 'text', task: 'suggest-tags' }
  const field = { key: 'tags', label: 'Tags', kind: 'multiselect' as const, maxItems: 3,
    tagCreate: { mode: 'save' as const, field: 'tags' }, choices: [{ label: 'Existing', value: '07' }] }
  const values = { text: 'Saved', tags: ['~flint:new:Draft'] }
  const props: StandaloneFormProps = {
    form: { title: 'Edit', method: 'PATCH', url: '/office/articles/1', fields: [field], submit: 'Save', values },
    assistantDrafts: [{ record: '1', target: 'tags', tool }],
    assistant: { tools: [tool], draftURL: '/office/draft', applyURL: '/office/confirm' },
  }
  const state = { disabled: false, values }
  const edits: unknown[] = []
  const change = (...args: unknown[]) => edits.push(args)
  const [draft] = standaloneDrafts(props, state, change)
  assert.equal(edits.length, 0)
  assert.equal(standaloneDrafts({ ...props, assistant: undefined }, state, change).length, 0)
  assert.equal(standaloneDrafts({ ...props, form: { ...props.form, fields: [{ ...field, readOnly: true }] } }, state, change).length, 0)
  assert.equal(standaloneDrafts(props, { ...state, disabled: true }, change).length, 0)
  assert.equal(suggestedTags('new', { ...field, tagCreate: { field: 'tags', mode: 'enter' } }, []), undefined)
  for (const bad of ['a,b,c', 'dRaFt', 'a,,b', '🙂'.repeat(101), 'bad\nline']) {
    assert.equal(draft.target.validTags?.(bad), false)
    draft.accept(bad)
  }
  assert.equal(edits.length, 0)
  draft.accept('existing, Draft, New, new')
  const ids = ['~flint:new:Draft', '07', '~flint:new:New']
  assert.deepEqual(edits, [['tags', ids]])
  assert.deepEqual(values.tags, ['~flint:new:Draft'])
  const options = { id: 'choices', multiple: true, ...field }
  assert.deepEqual(pickerView(initialChoicePicker(), options, ids, 'en').selection.map(v => v.label), ['Draft', 'Existing', 'New'])
  const [next] = standaloneDrafts(props, { ...state, values: { ...values, text: 'Changed' } }, change)
  assert.notEqual(next.target.key, draft.target.key)
})
