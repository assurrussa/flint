import assert from 'node:assert/strict'
import test from 'node:test'
import type { Router } from '@inertiajs/core'

import { currentLocale, feedbackMessage, localizedError, translate } from '../src/shared/locale.ts'

const key = 'Could not confirm the language change.'
const originalNotice = { type: 'error', title: 'Error', message: key } as const
const russianNotice = { type: 'error', title: 'Ошибка', message: 'Не удалось подтвердить изменение языка.' } as const
const syncWarning = { type: 'warning', title: 'Warning', message: 'Language saved. Could not update the panel.' } as const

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

  currentLocale.receive({ locale: 'ru', localeRevision: '3', feedbackMessages: { [key]: russianNotice } })
  currentLocale.receive({ locale: 'en', localeRevision: '0' })
  assert.equal(documentElement.lang, 'ru')
})

test('language save reads its once prop even when a form keeps validation errors', async t => {
  const documentElement = { lang: 'en' }
  Object.defineProperty(globalThis, 'document', {
    configurable: true,
    value: { documentElement, querySelector: () => null },
  })
  t.after(() => Reflect.deleteProperty(globalThis, 'document'))
  t.mock.method(globalThis, 'fetch', (_url: string, options: RequestInit) => {
    assert.equal(new Headers(options.headers).get('X-Flint-Feedback-Catalog'), 'inertia')
    return Promise.resolve(Response.json({ locale: 'ru', localeRevision: '5', syncWarning }))
  })
  const reload: Router['reload'] = options => {
    assert.deepEqual(options?.only, ['locale', 'localeRevision', 'feedbackMessages'])
    assert.equal(options?.preserveErrors, true)
    assert.equal(currentLocale.getState().language, 'en')
    options?.onStart?.({} as never)
    options?.onBeforeUpdate?.({
      props: { locale: 'ru', localeRevision: '5', feedbackMessages: { [key]: russianNotice } },
      onceProps: { 'flint.feedbackMessages.ru.5': { prop: 'feedbackMessages' } },
    } as never)
    options?.onError?.({ name: 'This field is required.' })
    options?.onFinish?.({} as never)
  }
  currentLocale.initialize({ reload }, { locale: 'en', localeRevision: '4', feedbackMessages: { [key]: originalNotice } })

  await currentLocale.save('/admin/locale', 'ru')
  assert.equal(documentElement.lang, 'ru')
  assert.equal(currentLocale.getState().revision, '5')
  assert.deepEqual(feedbackMessage(key), russianNotice)
  assert.equal(currentLocale.getState().error, '')
})

test('failed catalog refresh preserves the previous locale and reports a confirmed save', async t => {
  const documentElement = { lang: 'en' }
  Object.defineProperty(globalThis, 'document', {
    configurable: true,
    value: { documentElement, querySelector: () => null },
  })
  t.after(() => Reflect.deleteProperty(globalThis, 'document'))
  const reload: Router['reload'] = options => {
    options?.onStart?.({} as never)
    assert.equal(options?.onHttpException?.({ status: 500 } as never), false)
    options?.onFinish?.({} as never)
  }
  currentLocale.initialize({ reload }, { locale: 'en', localeRevision: '6', feedbackMessages: { [key]: originalNotice } })
  t.mock.method(globalThis, 'fetch', () => Promise.resolve(Response.json({ locale: 'ru', localeRevision: '7', syncWarning })))

  await currentLocale.save('/admin/locale', 'ru')
  assert.equal(documentElement.lang, 'en')
  assert.equal(currentLocale.getState().revision, '6')
  assert.deepEqual(feedbackMessage(key), originalNotice)
  assert.equal(currentLocale.getState().error, syncWarning.message)

  currentLocale.receive({ locale: 'ru', localeRevision: '7', feedbackMessages: { [key]: russianNotice } })
  assert.equal(documentElement.lang, 'ru')
  assert.equal(currentLocale.getState().error, '')
})

test('coded validation errors change language without replacing host messages', () => {
  assert.equal(localizedError('en', 'Name is required.', 'field_required'), 'Name is required.')
  assert.equal(localizedError('ru', 'Name is required.', 'field_required'), 'Это поле обязательно.')
  assert.equal(localizedError('ru', 'This account is managed by the host.'), 'This account is managed by the host.')
})

test('queue action and pagination labels are translated in Russian', () => {
  assert.equal(translate('ru', 'Remove'), 'Удалить')
  assert.equal(translate('ru', 'Next page'), 'Следующая страница')
})
