import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { runInNewContext } from 'node:vm'

const script = readFileSync(new URL('../src/native/session-history.js', import.meta.url), 'utf8')
const marker = 'flint:history-session:/staff/'
type TestEvent = { persisted: boolean; stopImmediatePropagation: () => void }

function launchDocument(binding: string, storage: Map<string, string>, opts: {
  storageBlocked?: boolean; base?: string; formResponse?: boolean; module?: boolean
} = {}) {
  const { storageBlocked = false, base = '/staff' } = opts
  const handlers = new Map<string, { handle: (event: TestEvent) => void; capture: boolean }>()
  const style = { value: 'block', priority: '' }
  let reloads = 0
  const replacements: string[] = []
  const location = {
    pathname: base || '/', href: 'https://example.test' + (base || '/'), reload: () => reloads++,
    replace: (url: string) => replacements.push(url),
  }
  runInNewContext(script, {
    URL,
    document: {
      currentScript: opts.module ? null : {
        src: 'https://example.test' + base + '/csrf-native.js',
        hasAttribute: (name: string) => name === 'data-flint-history-form-response' && opts.formResponse,
      },
      documentElement: { style: {
        setProperty: (_name: string, value: string, priority: string) => Object.assign(style, { value, priority }),
      } },
      querySelector: (selector: string) => ({ content: selector.includes('flint-base-path') ? base : binding }),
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
      addEventListener: (name: string, handle: (event: TestEvent) => void, capture = false) => handlers.set(name, { handle, capture }),
      location,
    },
  })
  return {
    fire: (type: string, persisted = false, pathname = base || '/') => {
      location.pathname = pathname
      location.href = 'https://example.test' + pathname + '?lang=ru#section'
      let stopped = false
      handlers.get(type)?.handle({ persisted, stopImmediatePropagation: () => { stopped = true } })
      return stopped
    },
    captures: (type: string) => handlers.get(type)?.capture,
    style,
    replacements,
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

test('the module keeps host history and storage intact, and does not install twice for independent sessions', () => {
  const storage = new Map([['historyKey', 'host-key'], ['historyIv', 'host-iv']])
  const host = launchDocument('', storage, { module: true })
  assert.equal(host.captures('popstate'), true)
  assert.equal(host.fire('popstate'), false)
  assert.equal(host.captures('pageshow'), undefined)
  assert.equal(host.reloads(), 0)
  const duplicate = launchDocument('independent', storage, { module: true })
  assert.equal(duplicate.captures('popstate'), undefined)
  assert.deepEqual([...storage], [['historyKey', 'host-key'], ['historyIv', 'host-iv']])
})

test('history traversal revalidates panel pages before Inertia, regardless of tab storage', () => {
  const storage = new Map<string, string>()
  const page = launchDocument('first', storage)
  storage.set('historyKey', 'current')
  assert.equal(page.captures('popstate'), true)
  assert.equal(page.fire('popstate', false, '/site'), false)
  assert.equal(page.fire('popstate', false, '/staffing'), false)
  assert.equal(page.reloads(), 0)
  assert.equal(page.fire('popstate', false, '/staff'), true)
  assert.deepEqual(page.style, { value: 'block', priority: '' })
  assert.equal(page.reloads(), 1)
  assert.equal(storage.get('historyKey'), 'current')
})

test('the root panel enforces revalidation and pages without its binding do not', () => {
  const page = launchDocument('first', new Map(), { base: '' })
  const host = launchDocument('', new Map(), { base: '' })
  assert.equal(page.fire('popstate', false, '/'), true)
  assert.equal(page.reloads(), 1)
  assert.equal(host.fire('popstate', false, '/'), false)
  assert.equal(host.reloads(), 0)
})

test('a restored document stays hidden until the server responds, even with tab storage blocked', () => {
  for (const storageBlocked of [false, true]) {
    const page = launchDocument('first', new Map(), { storageBlocked })
    assert.equal(page.captures('pageshow'), true)
    page.fire('pagehide', false)
    assert.deepEqual(page.style, { value: 'block', priority: '' })
    assert.equal(page.fire('pageshow', false), false)
    assert.equal(page.reloads(), 0)
    page.fire('pagehide', true)
    assert.deepEqual(page.style, { value: 'none', priority: 'important' })
    assert.equal(page.fire('pageshow', true), true)
    assert.deepEqual(page.style, { value: 'none', priority: 'important' })
    assert.equal(page.reloads(), 1)
  }
})

test('a restored native form response replaces its slot with a GET instead of resubmitting', () => {
  const page = launchDocument('first', new Map(), { formResponse: true })
  assert.equal(page.fire('pageshow', true, '/staff/login'), true)
  assert.equal(page.reloads(), 0)
  assert.deepEqual(page.replacements, ['https://example.test/staff/login?lang=ru'])
})
