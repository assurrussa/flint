import assert from 'node:assert/strict'
import test from 'node:test'

import type { Field, FormProps, SectionForm } from '../src/shared/contracts.ts'
import { createEditor } from '../src/shared/editor.ts'
import { inlineSummary } from '../src/shared/inlineSection.ts'
import { starCount } from '../src/shared/rating.ts'
import { createSectionEditorState, resolveSectionConflict, sectionDraft } from '../src/shared/sectionEditor.ts'
import { sectionView } from '../src/shared/sectionFields.ts'

const field = (key: string, kind = 'integer'): Field => ({
  key, kind, label: key, update: true, create: false, read: true,
  required: true, nullable: false, filter: false,
})

function car(): SectionForm {
  return {
    key: 'car', title: 'Car', titles: { ru: 'Автомобиль' }, inline: true,
    fields: ['make', 'model', 'year'].map(key => field(key)), targetKey: '1',
    saveUrl: '/office/clients/1/sections/car', searchUrl: '/office/clients/1/sections/car/choices',
    values: { make: '11', model: '17', year: '2013' }, snapshot: 'car-v1',
    relations: { make: [], model: ['make'] },
    relationChoices: { make: [{ value: '11', label: 'Hyundai' }], model: [{ value: '17', label: 'Santa Fe' }] },
  }
}

test('a standalone group invalidates stale models and never displays raw relation IDs', t => {
  const editor = createSectionEditorState(car())
  t.after(editor.subscribe(() => {}))
  const view = () => sectionView(editor.getState(), 'ru')
  const summary = () => inlineSummary(view().inline!, 'ru')
  assert.equal(view().inline?.title, 'Автомобиль')
  assert.equal(summary().text, 'Hyundai Santa Fe 2013')
  const source = view().automatic![1].searchUrl
  assert.equal(typeof source, 'function')
  editor.setValue('year', '2022')
  assert.equal(view().automatic![1].searchUrl, source)
  editor.setValue('make', '15')
  assert.deepEqual(editor.getState().values, { make: '15', model: null, year: '2022' })
  assert.notEqual(view().automatic![1].searchUrl, source)
  assert.deepEqual(view().automatic![1].choices, [])
  assert.equal(summary().text, 'Hyundai Santa Fe 2013')
  const updated = car()
  updated.relationChoices = {}
  editor.sync(updated)
  assert.equal(summary().text, '2013')
})

test('cancelling one inline edit restores only its own values and invalidated choices', () => {
  const card = car()
  const name = { key: 'name', values: { name: 'Alex' }, saveUrl: '/office/clients/1/sections/name', snapshot: 'n1' }
  const props = {
    mode: 'edit', record: { id: '1', revision: '1', values: { ...card.values, ...name.values } },
    resource: { key: 'clients', title: 'Clients', url: '/office/clients', fields: [field('name','text'), ...card.fields] },
    submitUrl: '/office/clients/1', sectionState: { revision: '1', remainderSnapshot: 'other', sections: { car: card, name } },
  } as FormProps
  const editor = createEditor(props, () => {})
  editor.set('name', 'My draft')
  editor.set('make', '22')
  assert.equal(editor.getState().values.model, null)
  editor.cancelSection('car')
  assert.deepEqual(editor.getState().changed, { name: 'My draft' })
  assert.equal(editor.getState().values.model, '17')
  editor.set('year', '2022')
  editor.cancelSection('name')
  assert.deepEqual(editor.getState().changed, { year: '2022' })
})

test('the rating uses server lock metadata and distinguishes an unrated item', () => {
  const form: SectionForm = {
    key: 'rating', targetKey: '8', title: 'Rating', inline: true, snapshot: 'r1', saveUrl: '/office/ratings/8',
    fields: [{ ...field('quality'), rating: { stars: 7, once: true, confirm: true } }], values: { quality: '0' },
  }
  const editor = createSectionEditorState(form)
  const stars = () => inlineSummary(sectionView(editor.getState(), 'en').inline!, 'en').rating!
  assert.equal(stars().disabled, false)
  editor.sync({ ...form, values: { quality: '4' }, lockedRatings: { quality: true } })
  assert.equal(stars().value, '4')
  assert.equal(stars().disabled, true)
  assert.equal(starCount(stars().stars), 7)
  assert.equal(starCount(), 5)
})

test('keeping a draft never restores a rating another user has locked', () => {
  const base = { key: 'review', values: { quality: '0', note: '' }, saveUrl: '/office/review', snapshot: 'v1' }
  const current = { ...base, snapshot: 'v2', values: { quality: '4', note: '' }, lockedRatings: { quality: true } }
  const draft = sectionDraft({ sections: { review: base }, remainderSnapshot: 'rest' })
  draft.conflicts.set('review', current)
  const initial = { ...base.values }
  const mine = { quality: '1', note: 'My note' }
  resolveSectionConflict(draft, current, true, initial, mine)
  assert.deepEqual(initial, current.values)
  assert.deepEqual(mine, { note: 'My note' })
})
