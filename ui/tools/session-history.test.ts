import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { runInNewContext } from 'node:vm'

const script = readFileSync(new URL('../src/native/session-history.js', import.meta.url), 'utf8')
const marker = 'flint:history-session:/staff/'

function launchDocument(binding: string, storage: Map<string, string>, storageBlocked = false) {
  const handlers = new Map<string, (event: { persisted: boolean }) => void>()
  const style = { value: 'block', priority: '' }
  let reloads = 0
  runInNewContext(script, {
    URL,
    document: {
      currentScript: { src: 'https://example.test/staff/session-history.js' },
      documentElement: { style: {
        getPropertyValue: () => style.value,
        getPropertyPriority: () => style.priority,
        setProperty: (_name: string, value: string, priority: string) => Object.assign(style, { value, priority }),
      } },
      querySelector: () => ({ content: binding }),
    },
    sessionStorage: {
      getItem: (name: string) => {
        if (storageBlocked) throw new Error('tab storage unavailable')
        return storage.get(name) ?? null
      },
      removeItem: (name: string) => storage.delete(name),
      setItem: (name: string, value: string) => storage.set(name, value),
    },
    window: {
      addEventListener: (name: string, handler: (event: { persisted: boolean }) => void) => handlers.set(name, handler),
      location: { reload: () => reloads++ },
    },
  })
  return {
    fire: (type: string, persisted: boolean) => handlers.get(type)?.({ persisted }),
    style,
    reloads: () => reloads,
  }
}

test('the first document and session changes rotate only Inertia history keys', () => {
  const storage = new Map([['historyKey', 'legacy'], ['historyIv', 'legacy'], ['host', 'keep']])
  launchDocument('first', storage)
  assert.deepEqual([...storage], [['host', 'keep'], [marker, 'first']])

  storage.set('historyKey', 'current')
  storage.set('historyIv', 'current')
  launchDocument('first', storage)
  assert.equal(storage.get('historyKey'), 'current')
  assert.equal(storage.get('historyIv'), 'current')
  launchDocument('next', storage)
  assert.deepEqual([...storage], [['host', 'keep'], [marker, 'next']])
})

test('a document restored from cache becomes visible only in its original session', () => {
  const storage = new Map<string, string>()
  const page = launchDocument('first', storage)
  page.fire('pagehide', false)
  assert.deepEqual(page.style, { value: 'block', priority: '' })
  page.fire('pagehide', true)
  assert.deepEqual(page.style, { value: 'none', priority: 'important' })
  page.fire('pageshow', true)
  assert.deepEqual(page.style, { value: 'block', priority: '' })
  assert.equal(page.reloads(), 0)

  page.fire('pagehide', true)
  launchDocument('next', storage)
  page.fire('pageshow', true)
  assert.deepEqual(page.style, { value: 'none', priority: 'important' })
  assert.equal(page.reloads(), 1)
  assert.equal(storage.get(marker), 'next')
})

test('a document still revalidates when tab storage is blocked on initial load', () => {
  const page = launchDocument('first', new Map(), true)
  page.fire('pagehide', true)
  assert.deepEqual(page.style, { value: 'none', priority: 'important' })
  page.fire('pageshow', true)
  assert.deepEqual(page.style, { value: 'none', priority: 'important' })
  assert.equal(page.reloads(), 1)
})
