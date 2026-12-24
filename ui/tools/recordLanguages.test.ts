import { ensureLocale } from '../src/shared/locale.ts'
import assert from 'node:assert/strict'
import test from 'node:test'

import type { Field, ListRecord } from '../src/shared/contracts.ts'
import type { EditorState } from '../src/shared/editor.ts'
import { translatedControl, writableValues } from '../src/shared/formRules.ts'
import type { FormSection } from '../src/shared/presentation.ts'
import { invalidLanguage, recordLanguages, recordLanguagesView } from '../src/shared/recordLanguages.ts'

const name: Field = {
  key: 'name', label: 'Product', kind: 'text', read: true, create: true, update: true,
  nullable: false, required: true, filter: false,
  translationInput: { source: 'name', sourceLocale: 'ru', locale: 'ru' },
}
const english: Field = {
  ...name, key: 'name_en', hideOnIndex: true, hideOnDetail: true, required: false,
  translationInput: { source: 'name', sourceLocale: 'ru', locale: 'en', fallback: 'name', fallbackLocale: 'ru' },
}
const row: ListRecord = { id: '7', values: { name: 'Куртка', name_en: '', price: 123 } }

await ensureLocale('ru')

test('list and detail projection never replace the raw source, draft or patch', () => {
  const fields = [name, english]
  assert.deepEqual(recordLanguages(fields), ['ru', 'en'])
  assert.deepEqual(recordLanguages(fields, [english, name]), ['ru', 'en'])
  assert.deepEqual(recordLanguages(fields, [english]), ['en'])
  const view = recordLanguagesView(fields, 'en', 'ru-RU')
  assert.equal(view.display(row, 'name'), 'Куртка · RU')
  assert.equal(view.secondary('name'), true)
  assert.deepEqual(view.detail(row)?.values, { name: 'Куртка · RU', name_en: '', price: 123 })
  assert.equal(translatedControl(english, row.values).translationHint, 'Куртка')
  const updated = { ...row, values: { ...row.values, name_en: 'Winter coat' } }
  assert.equal(view.display(updated, 'name'), 'Winter coat')
  assert.equal(recordLanguagesView(fields, '', 'en').display(updated, 'name'), 'Куртка')
  assert.deepEqual(row.values, { name: 'Куртка', name_en: '', price: 123 })
  assert.deepEqual(writableValues({ resource: { fields } } as never, row.values, { price: 234 }), { price: 234 })
})

test('missing, required and unavailable originals stay empty in the editor', () => {
  const absent = { ...row, values: { name_en: '' } }
  const fields = [name, english]
  assert.equal(recordLanguagesView(fields, 'en', 'ru-RU').display(absent, 'name'), 'Нет перевода')
  assert.equal(translatedControl(english, absent.values).translationHint, '')
  for (const required of [true, false]) {
    const field = { ...english, required, translationInput: { source: 'name', sourceLocale: 'ru', locale: 'en' } }
    assert.equal(recordLanguagesView([name, field], 'en', 'en').display(row, 'name'), 'Translation missing')
    assert.equal(translatedControl(field, row.values).translationHint, '')
  }
  const hidden = { ...name, hideOnIndex: true, hideOnDetail: true }
  assert.deepEqual(recordLanguagesView([hidden, english], 'en', 'en').locales, [])
  assert.equal(recordLanguagesView([name, { ...english, read: false }], 'en', 'en').secondary('name'), false)
})

test('section validation switches to the language with the error, ignoring sibling errors', () => {
  const section = { fields: [name, english], groups: [{ saveKey: 'translation', fields: [english] }] } as FormSection
  const state = { errors: { name: 'Old error', name_en: 'Required' }, errorCodes: {} } as EditorState
  assert.equal(invalidLanguage(section, state), 'ru')
  assert.equal(invalidLanguage(section, { ...state, validationSection: 'translation' }), 'en')
})
