import assert from 'node:assert/strict'
import test from 'node:test'
import { fieldConsent, grantPresets } from '../src/shared/mcpSettings.ts'

test('MCP writes keep review, direct and queued fields distinct when a resource is removed', () => {
  const options = [{ key: 'products', proposeUpdate: ['name', 'price', 'secret'] }]
  const form = new FormData()
  const set = (field: string, kind: string, value: string) => form.set(JSON.stringify(['products', field, kind]), value)
  set('name', 'mode', 'direct')
  set('name', 'batch', 'queue')
  set('price', 'mode', 'review')
  set('secret', 'mode', 'none')
  set('secret', 'batch', 'bulk')
  assert.deepEqual(fieldConsent(form, options, ['products']), {
    updateFields: { products: ['name', 'price'] }, directUpdate: { products: ['name'] },
    bulkUpdate: { products: ['name'] }, queueUpdate: { products: ['name'] },
  })
  assert.deepEqual(fieldConsent(form, options, []), {})
  set('name', 'mode', 'none')
  set('price', 'mode', 'none')
  assert.equal(fieldConsent(form, options, ['products']), null)
  assert.deepEqual(grantPresets({ maxDays: 29, defaultDays: 6 }), [1, 7])
})

test('create grants omit excluded fields and never inherit update permission', () => {
  const options = [{ key: 'posts', proposeCreate: ['name', 'note'], requiredCreate: ['name'], directCreate: ['name'] }]
  const form = new FormData()
  const create = (field: string) => JSON.stringify(['posts', field, 'create'])
  form.set(create('name'), 'direct')
  form.set(create('note'), 'none')
  assert.deepEqual(fieldConsent(form, options, [], ['posts']), {
    createFields: { posts: ['name'] }, directCreate: { posts: ['name'] },
  })
  assert.deepEqual(fieldConsent(form, options, [], []), {})
  form.set(create('name'), 'none')
  form.set(create('note'), 'review')
  assert.equal(fieldConsent(form, options, [], ['posts']), null)
})
