import assert from 'node:assert/strict'
import test from 'node:test'

import { accessSelection, assignmentURL, initialAccessTab, nextAccessTab, rememberAccessTab } from '../src/shared/accessTabs.ts'

test('assignment links retain the panel path and encode a single role without broadening invalid filters', () => {
  const path = '/office/preview/reader/access'
  const href = assignmentURL(path, 'audit & reports')
  assert.equal(href, path + '?role=audit+%26+reports#tab-assignments')
  const location = new URL(href, 'https://example.test')
  assert.deepEqual(accessSelection(location), { tab: 'assignments', role: 'audit & reports' })
  location.searchParams.append('role', 'reader')
  assert.equal(accessSelection(location).role, '')
  location.hash = 'tab-members'
  assert.deepEqual(accessSelection(location), { tab: 'members', role: undefined })
  assert.equal(assignmentURL(path + '?role=writer'), path + '#tab-assignments')
})

test('local role links keep the current Inertia history entry and clear the filter on tab changes', t => {
  const location = new URL('https://example.test/office/access?lang=en')
  const state = { page: 'existing' }
  const history = { state, replaceState(value: unknown, _: string, url: URL) {
    assert.equal(value, state)
    location.href = url.href
  } }
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { location, history } })
  t.after(() => Reflect.deleteProperty(globalThis, 'window'))
  assert.deepEqual(rememberAccessTab('assignments', 'reader'), { tab: 'assignments', role: 'reader' })
  assert.equal(location.search, '?lang=en&role=reader')
  assert.equal(location.hash, '#tab-assignments')
  assert.deepEqual(rememberAccessTab('members'), { tab: 'members', role: undefined })
  assert.equal(location.search, '?lang=en')
})

test('roles is the server fallback and keyboard navigation wraps in either direction', () => {
  assert.equal(initialAccessTab(), 'roles')
  assert.equal(nextAccessTab('roles', 'ArrowLeft'), 'assignments')
  assert.equal(nextAccessTab('assignments', 'ArrowRight'), 'roles')
  assert.equal(nextAccessTab('members', 'End'), 'assignments')
  assert.equal(nextAccessTab('assignments', 'Home'), 'roles')
  assert.equal(nextAccessTab('members', 'Tab'), undefined)
})
