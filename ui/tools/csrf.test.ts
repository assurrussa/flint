import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import type { Router } from '@inertiajs/core'

import { csrfSignInURL } from '../src/shared/csrf.ts'
import { createEditor } from '../src/shared/editor.ts'
import { currentLocale } from '../src/shared/locale.ts'
import { rejectionNotice, requestJSON } from '../src/shared/request.ts'

const pageURL = 'http://127.0.0.1:18086/admin/articles?filter.owner=mine#section'
const originalBinding = 'a'.repeat(64)
const recoveryHeaders = {
  'x-flint-csrf-mismatch': '1',
  'x-flint-csrf-recovery': 'same-session',
  'x-flint-csrf-token': 'current-token',
}

function browser(t: TestContext) {
  const token = { content: 'stale-token' }
  const binding = { content: originalBinding }
  const document = {
    documentElement: { lang: 'en' },
    querySelector(selector: string) {
      return selector.includes('flint-session-binding') ? binding : token
    },
  }
  const redirects: string[] = []
  const location = { href: pageURL, assign: (target: string) => { redirects.push(target) } }
  Object.defineProperty(globalThis, 'document', { configurable: true, value: document })
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { location } })
  t.after(() => {
    Reflect.deleteProperty(globalThis, 'document')
    Reflect.deleteProperty(globalThis, 'window')
  })
  return { binding, location, redirects, token }
}

test('JSON retries the unchanged payload once with the original session binding', async t => {
  const { token } = browser(t)
  const requests: RequestInit[] = []
  t.mock.method(globalThis, 'fetch', async (_: string, init: RequestInit) => {
    requests.push(init)
    return new Response('', { status: 419, headers: recoveryHeaders })
  })
  const { response } = await requestJSON('/admin/articles/1', 'PATCH', { name: 'Draft' })

  assert.equal(response.status, 419)
  assert.equal(requests.length, 2)
  assert.equal(requests[0]?.body, '{"name":"Draft"}')
  assert.equal(requests[0]?.body, requests[1]?.body)
  for (const request of requests) {
    assert.equal(new Headers(request.headers).get('X-Flint-Session-Binding'), originalBinding)
    assert.equal(request.method, 'PATCH')
  }
  assert.equal(new Headers(requests[0]?.headers).get('X-CSRF-TOKEN'), 'stale-token')
  assert.equal(new Headers(requests[1]?.headers).get('X-CSRF-TOKEN'), 'current-token')
  assert.equal(token.content, 'current-token')
})

test('JSON leaves a session-changed rejection unplayed and signs in from the document URL', async t => {
  const { redirects, token } = browser(t)
  const fetch = t.mock.method(globalThis, 'fetch', async () => new Response('', {
    status: 419, headers: { 'X-Flint-CSRF-Recovery': 'session-changed' },
  }))
  const { response } = await requestJSON('/admin/articles/1', 'DELETE', {})

  assert.equal(response.status, 419)
  assert.equal(fetch.mock.callCount(), 1)
  assert.equal(token.content, 'stale-token')
  assert.equal(redirects.length, 1)
  const login = new URL(redirects[0]!, pageURL)
  assert.equal(login.pathname, '/admin/login')
  assert.equal(login.searchParams.get('return_to'), '/admin/articles?filter.owner=mine#section')
})

test('expired auth forms retain safe account anchors and omit reset or other auth targets', () => {
  const target = (path: string) => new URL(csrfSignInURL(new URL(path, pageURL)), pageURL).searchParams.get('return_to')
  const existing = '/admin/articles?page=2#list'
  assert.equal(target('/admin/login?' + new URLSearchParams({ return_to: existing })), existing)
  assert.equal(target('/admin/auth/account?section=account#confirm-email'), '/admin/auth/account?section=account#confirm-email')
  assert.equal(target('/admin/auth/account#token=sensitive'), '/admin/auth/account')
  assert.equal(target('/admin/auth/reset#token=sensitive'), null)
  assert.equal(target('/admin/login?' + new URLSearchParams({ return_to: '/admin/auth/reset#token=sensitive' })), null)
  assert.equal(target('/admin/login?' + new URLSearchParams({ return_to: '//example.test/admin/profile' })), null)
})

test('JSON starts a fresh login after the server rejects the session at admission', async t => {
  const { redirects } = browser(t)
  const fetch = t.mock.method(globalThis, 'fetch', async () => new Response('', {
    status: 401, headers: { 'X-Flint-CSRF-Recovery': 'session-changed' },
  }))
  await requestJSON('/admin/articles/1', 'PATCH', {})
  assert.equal(fetch.mock.callCount(), 1)
  const login = new URL(redirects[0]!, pageURL)
  assert.equal(login.searchParams.get('return_to'), '/admin/articles?filter.owner=mine#section')
})

test('JSON skips replay after an unmarked failure, network failure or lost page ownership', async t => {
  const { binding, location, redirects } = browser(t)
  const responses = [
    () => new Response('', { status: 419, headers: {
      'x-flint-csrf-recovery': 'same-session', 'x-flint-csrf-token': 'current-token',
    } }),
    () => { throw new TypeError('timeout') },
    () => {
      location.href = 'http://127.0.0.1:18086/admin/settings/profile'
      return new Response('', { status: 419, headers: recoveryHeaders })
    },
    () => {
      binding.content = 'b'.repeat(64)
      return new Response('', { status: 419, headers: recoveryHeaders })
    },
  ]
  let calls = 0
  t.mock.method(globalThis, 'fetch', async () => {
    const send = responses[calls++]
    assert.ok(send)
    return send()
  })
  await requestJSON('/admin/articles/1', 'PATCH', {})
  assert.equal(calls, 1)
  await assert.rejects(requestJSON('/admin/articles/1', 'PATCH', {}), /timeout/)
  assert.equal(calls, 2)
  await requestJSON('/admin/articles/1', 'PATCH', {})
  assert.equal(calls, 3)
  await requestJSON('/admin/articles/1', 'PATCH', {})
  assert.equal(calls, 4)
  assert.deepEqual(redirects, [])
})

test('Inertia waits for the rejected visit to finish and retains its form correlation on retry', async t => {
  const { token } = browser(t)
  const visits: NonNullable<Parameters<Router['visit']>[1]>[] = []
  const visit: Router['visit'] = (url, options) => {
    assert.equal(url, '/admin/articles/1?filter.status=draft&page=2')
    assert.ok(options)
    options.onStart?.({} as never)
    visits.push(options)
    if (visits.length === 2) {
      options.onSuccess?.({
        flash: { flintForm: { formId: options.headers?.['X-Flint-Form-Id'], success: true } },
      } as never)
      options.onFinish?.({} as never)
    }
  }
  const editor = createEditor({
    mode: 'edit', submitUrl: '/admin/articles/1', nativeForms: true, backUrl: '/admin/articles?filter.status=draft&page=2',
    resource: { key: 'articles', title: 'Articles', url: '/admin/articles', fields: [], canCreate: true },
    record: { id: '1', revision: '1', values: { name: 'Old' } },
  }, () => {}, { visit })
  editor.subscribe(() => {})
  editor.set('name', 'New')

  const submission = editor.submit('save')
  const first = visits[0]!
  assert.equal(first.onHttpException?.({ status: 419, headers: recoveryHeaders, data: '' }), false)
  assert.equal(visits.length, 1)
  first.onFinish?.({} as never)
  await submission

  assert.equal(visits.length, 2)
  const second = visits[1]!
  assert.deepEqual(second.data, first.data)
  assert.equal(first.headers?.['X-Flint-Form-Id'], second.headers?.['X-Flint-Form-Id'])
  assert.equal(second.headers?.['X-Flint-Session-Binding'], originalBinding)
  assert.equal(second.headers?.['X-CSRF-TOKEN'], 'current-token')
  assert.equal(token.content, 'current-token')
  assert.equal(editor.getState().busy, true)
})

test('only a veto before dispatch releases a native form with its draft intact', async t => {
  browser(t)
  let attempts = 0
  const visit: Router['visit'] = (_, options) => {
    if (++attempts === 1) return
    options?.onStart?.({} as never)
    options?.onCancel?.()
    options?.onFinish?.({} as never)
  }
  const editor = createEditor({
    mode: 'edit', submitUrl: '/admin/articles/1', nativeForms: true,
    resource: { key: 'articles', title: 'Articles', url: '/admin/articles', fields: [], canCreate: true },
    record: { id: '1', revision: '1', values: { name: 'Old' } },
  }, () => {}, { visit })
  editor.subscribe(() => {})
  editor.set('name', 'Draft')
  await editor.submit('save')
  assert.equal(editor.getState().busy, false)
  assert.equal(editor.getState().values.name, 'Draft')
  await editor.submit('save')
  assert.equal(editor.getState().code, 'unconfirmed_mutation')
  await editor.submit('save')
  assert.equal(attempts, 2)
})

test('only an explicit SSO rejection lets the user retry an Inertia write after a 503', async t => {
  const { redirects } = browser(t)
  let attempts = 0
  const visit: Router['visit'] = (_, options) => {
    options?.onStart?.({} as never)
    attempts++
    const headers: Record<string, string> = attempts === 1 ? { 'x-flint-auth-rejected': 'sso-unavailable' } : {}
    options?.onHttpException?.({ status: 503, headers, data: '' })
    options?.onFinish?.({} as never)
  }
  const editor = createEditor({
    mode: 'edit', submitUrl: '/admin/articles/1', nativeForms: true,
    resource: { key: 'articles', title: 'Articles', url: '/admin/articles', fields: [], canCreate: true },
    record: { id: '1', revision: '1', values: { name: 'Old' } },
  }, () => {}, { visit })
  editor.subscribe(() => {})
  editor.set('name', 'Draft')
  await editor.submit('save')
  assert.equal(attempts, 1)
  assert.deepEqual(redirects, [])
  assert.equal(editor.getState().code, 'sso_unavailable')
  assert.equal(editor.getState().busy, false)
  assert.equal(editor.getState().values.name, 'Draft')
  await editor.submit('save')
  assert.equal(editor.getState().code, 'unconfirmed_mutation')
  await editor.submit('save')
  assert.equal(attempts, 2)
})

test('sign-in recovery stays inside the configured panel', t => {
  let base = '/panel'
  Object.defineProperty(globalThis, 'document', {
    configurable: true,
    value: {querySelector: () => ({content: base})},
  })
  t.after(() => Reflect.deleteProperty(globalThis, 'document'))
  const recovery = (path: string) => new URL(csrfSignInURL(new URL(path, pageURL)), pageURL)
  const visit = recovery('/panel/articles?page=2#list')
  assert.equal(visit.pathname, '/panel/login')
  assert.equal(visit.searchParams.get('return_to'), '/panel/articles?page=2#list')
  assert.equal(recovery('/panel-other/articles').search, '')
  assert.equal(recovery('/api/status').search, '')
  base = '/'
  assert.equal(recovery('/articles').pathname, '/login')
  assert.equal(recovery('/articles').searchParams.get('return_to'), '/articles')
  assert.equal(recovery('/api/status').search, '')
})

test('a marked Laravel 403 is a form rejection, not an authorization denial', async t => {
  browser(t)
  const expired = 'This page expired. Reload it before retrying.'
  const notice = { type: 'error', title: 'Error', message: expired } as const
  currentLocale.receive({ locale: 'en', localeRevision: '1', feedbackMessages: {
    [expired]: notice,
    'Access denied.': { type: 'error', title: 'Error', message: 'Access denied.' },
  } })
  let sends = 0
  t.mock.method(globalThis, 'fetch', () => {
    sends++
    return Promise.resolve(new Response('', {
      status: 403, headers: sends === 1 ? { 'X-CSRF-Error': 'token-mismatch' } : {},
    }))
  })
  const stale = await requestJSON('/admin/articles/1', 'PATCH', {})
  assert.equal(stale.response.status, 403)
  assert.deepEqual(stale.data.notification, notice)
  assert.deepEqual(rejectionNotice(403, stale.response.headers), notice)
  assert.notDeepEqual(stale.data.notification, rejectionNotice(403))
  const forbidden = await requestJSON('/admin/articles/1', 'PATCH', {})
  assert.equal(forbidden.response.status, 403)
  assert.equal(forbidden.data.notification, undefined)
  assert.equal(sends, 2, 'host requests must not be replayed automatically')
})
