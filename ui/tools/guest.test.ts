import assert from 'node:assert/strict'
import test from 'node:test'

import { guestLocales, guestView, initializeGuestDocument } from '../src/shared/guest.ts'

test('guestLocales prefers server-configured locales and falls back to legacy english/russian links', () => {
  assert.deepEqual(guestLocales({
    locales: [
      { code: 'en', label: 'English', shortLabel: 'EN', url: '?lang=en' },
      { code: 'de', label: 'Deutsch', shortLabel: 'DE', url: '?lang=de' },
    ],
    theme: '?theme=dark',
    themeLabel: 'Theme',
  }), [
    { code: 'en', label: 'English', shortLabel: 'EN', url: '?lang=en' },
    { code: 'de', label: 'Deutsch', shortLabel: 'DE', url: '?lang=de' },
  ])
  assert.deepEqual(guestLocales({
    english: '?lang=en',
    russian: '?lang=ru',
    theme: '?theme=dark',
    themeLabel: 'Theme',
  }), [
    { code: 'en', label: 'English', shortLabel: 'EN', url: '?lang=en' },
    { code: 'ru', label: 'Русский', shortLabel: 'RU', url: '?lang=ru' },
  ])
})

test('guest password guidance remains in private form data when an invitation proof is consumed', t => {
  const proof = 'a'.repeat(64)
  const view = { forms: [{ fields: [{ name: 'proof' }, { name: 'password', hint: 'Password limits' }] }] }
  let removed = false
  let nextURL = ''
  const carrier = { textContent: JSON.stringify({ screen: 'invitation', view }), remove() { removed = true } }
  const globals = {
    document: { getElementById: (id: string) => id === 'flint-document-data' ? carrier : null, querySelector: () => null },
    location: { pathname: '/panel/invitation', search: '?lang=en', hash: '#proof=' + proof },
    history: { state: {}, replaceState(_state: unknown, _title: string, url: string) { nextURL = url } },
  }
  Object.assign(globalThis, globals)
  t.after(() => { for (const key of Object.keys(globals)) Reflect.deleteProperty(globalThis, key) })
  initializeGuestDocument()
  assert.equal(removed, true)
  assert.equal(nextURL, '/panel/invitation?lang=en')
  const [credential, password] = guestView().screen.forms[0].fields
  assert.equal(credential.concealed, true)
  assert.equal(credential.value, proof)
  assert.equal(password.hint, 'Password limits')
  assert.equal(password.value, undefined)
})
