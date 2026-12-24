import assert from 'node:assert/strict'
import test from 'node:test'
import type { Router } from '@inertiajs/core'

import {
  currentLocale, ensureLocale, feedbackMessage, hostLabel, localized, localizedError, localizedTitle, normalizeLocaleTag, recordCount, registerMessages, translate,
} from '../src/shared/locale.ts'
import { richTextFormattingLabels } from '../src/shared/richTextFormattingLabels.ts'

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

test('coded validation errors change language without replacing host messages', async () => {
  await ensureLocale('ru')
  assert.equal(localizedError('en', 'Name is required.', 'field_required'), 'Name is required.')
  assert.equal(localizedError('ru', 'Name is required.', 'field_required'), 'Это поле обязательно.')
  assert.equal(localizedError('ru', 'This account is managed by the host.'), 'This account is managed by the host.')
})

test('queue action and pagination labels are translated in Russian', async () => {
  await ensureLocale('ru')
  assert.equal(translate('ru', 'Remove'), 'Удалить')
  assert.equal(translate('ru', 'Next page'), 'Следующая страница')
})

test('a built-in label cannot silently rename a host heading or shortcut', async () => {
  await ensureLocale('ru')
  const title = 'History'
  assert.equal(translate('ru-RU', title), 'История')
  assert.equal(localizedTitle('ru-RU', { title }), title)
  assert.equal(hostLabel('ru', title), title)
  registerMessages('ru-BY', { History: 'Лента событий' })
  assert.equal(localizedTitle('ru-BY', { title }), 'Лента событий')
  assert.equal(localizedTitle('ru-BY', { title, titles: { ru: 'Архив' } }), 'Архив')
  assert.equal(translate('ru-BY', 'Save'), 'Сохранить')
  assert.equal(hostLabel('ru-RU', title), title)
})

test('registerMessages supports custom locales, regional fallback, and overrides', () => {
  registerMessages('de', {
    Save: 'Speichern',
    'This field is required.': 'Dieses Feld ist erforderlich.',
    'recordCount.one': '{count} Eintrag',
    'recordCount.other': '{count} Einträge',
    'Insert table': 'Tabelle einfügen',
    'Role preview': 'Rollenvorschau',
  })
  registerMessages('pt', { Save: 'Guardar' })
  registerMessages('pt-BR', { Save: 'Salvar' })

  assert.equal(translate('de', 'Save'), 'Speichern')
  assert.equal(translate('de-AT', 'Save'), 'Speichern')
  assert.equal(translate('pt-BR', 'Save'), 'Salvar')
  assert.equal(translate('pt-PT', 'Save'), 'Guardar')
  assert.equal(localized('de-AT', 'Default', { de: 'Deutsch' }), 'Deutsch')
  assert.equal(localizedError('de', 'Name is required.', 'field_required'), 'Dieses Feld ist erforderlich.')
  assert.equal(localizedError('de', 'Custom host message.'), 'Custom host message.')
  assert.equal(recordCount('de', 1), '1 Eintrag')
  assert.equal(recordCount('de', 5), '5 Einträge')
  assert.equal(recordCount('en', 1), '1 record')
  assert.equal(recordCount('ru', 2), '2 записи')
  assert.deepEqual([1, 2, 5, 11, 21].map(n => recordCount('ru-RU', n)),
    ['1 запись', '2 записи', '5 записей', '11 записей', '21 запись'])
  assert.equal(richTextFormattingLabels('de').table.insert, 'Tabelle einfügen')
  assert.equal(translate('de', 'Role preview'), 'Rollenvorschau')
  assert.equal(normalizeLocaleTag(' pt-BR '), 'pt-BR')
  assert.equal(normalizeLocaleTag('bad locale!'), undefined)
  assert.throws(() => registerMessages('bad locale!', { Save: 'x' }))
})

test('currentLocale supports custom locales, server localeMessages, and rtl dir', async t => {
  const documentElement = { lang: 'en', dir: 'ltr' }
  Object.defineProperty(globalThis, 'document', {
    configurable: true,
    value: { documentElement, querySelector: () => null },
  })
  t.after(() => Reflect.deleteProperty(globalThis, 'document'))

  const locales = [
    { code: 'en', label: 'English', shortLabel: 'EN', dir: 'ltr' as const },
    { code: 'ar', label: 'العربية', shortLabel: 'AR', dir: 'rtl' as const },
  ]
  const arNotice = { type: 'error', title: 'خطأ', message: 'تعذر تأكيد تغيير اللغة.' } as const
  const reload: Router['reload'] = options => {
    assert.deepEqual(options?.only, ['locale', 'localeRevision', 'feedbackMessages', 'localeMessages'])
    options?.onStart?.({} as never)
    options?.onBeforeUpdate?.({
      props: {
        locale: 'ar',
        localeRevision: '9',
        locales,
        localeMessages: { Save: 'حفظ' },
        feedbackMessages: { [key]: arNotice },
      },
      onceProps: { 'flint.feedbackMessages.ar.9': { prop: 'feedbackMessages' } },
    } as never)
    options?.onFinish?.({} as never)
  }
  currentLocale.initialize({ reload }, {
    locale: 'en',
    localeRevision: '8',
    locales,
    localeMessages: {},
    feedbackMessages: { [key]: originalNotice },
  })
  t.mock.method(globalThis, 'fetch', () => Promise.resolve(Response.json({ locale: 'ar', localeRevision: '9', syncWarning })))

  await currentLocale.save('/admin/locale', 'ar')
  assert.equal(currentLocale.getState().language, 'ar')
  assert.equal(documentElement.lang, 'ar')
  assert.equal(documentElement.dir, 'rtl')
  assert.equal(translate('ar', 'Save'), 'حفظ')
})
