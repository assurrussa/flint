import assert from 'node:assert/strict'
import test from 'node:test'

import { initialAccessTab, nextAccessTab } from '../src/shared/accessTabs.ts'

test('roles is the server fallback and keyboard navigation wraps in either direction', () => {
  assert.equal(initialAccessTab(), 'roles')
  assert.equal(nextAccessTab('roles', 'ArrowLeft'), 'assignments')
  assert.equal(nextAccessTab('assignments', 'ArrowRight'), 'roles')
  assert.equal(nextAccessTab('members', 'End'), 'assignments')
  assert.equal(nextAccessTab('assignments', 'Home'), 'roles')
  assert.equal(nextAccessTab('members', 'Tab'), undefined)
})
