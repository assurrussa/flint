import assert from 'node:assert/strict'
import test from 'node:test'

import { currentLocale, localizedError } from '../src/shared/locale.ts'

test('language revisions reject a late response and preserve the document language', async t => {
  const documentElement = { lang: 'en' }
  Object.defineProperty(globalThis, 'document', {
    configurable: true,
    value: { documentElement, querySelector: () => null },
  })
  t.after(() => Reflect.deleteProperty(globalThis, 'document'))
  let finish!: (response: Response) => void
  const delayed = new Promise<Response>(resolve => { finish = resolve })
  t.mock.method(globalThis, 'fetch', () => delayed)

  const write = currentLocale.save('/admin/locale', 'ru')
  currentLocale.receive({ locale: 'en', localeRevision: '2' })
  finish(Response.json({ locale: 'ru', localeRevision: '1' }))
  await write
  assert.equal(currentLocale.getState().language, 'en')
  assert.equal(documentElement.lang, 'en')

  currentLocale.receive({ locale: 'ru', localeRevision: '3' })
  currentLocale.receive({ locale: 'en', localeRevision: '0' })
  assert.equal(documentElement.lang, 'ru')
})

test('coded validation errors change language without replacing host messages', () => {
  assert.equal(localizedError('en', 'Name is required.', 'field_required'), 'Name is required.')
  assert.equal(localizedError('ru', 'Name is required.', 'field_required'), 'Это поле обязательно.')
  assert.equal(localizedError('ru', 'This account is managed by the host.'), 'This account is managed by the host.')
})
