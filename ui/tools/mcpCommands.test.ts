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
