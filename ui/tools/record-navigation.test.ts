import assert from 'node:assert/strict'
import test from 'node:test'

import { searchOptions, selectedResultIndex, workspaceShortcut } from '../src/shared/recordNavigation.ts'

test('an explicit selection follows the page when recent records arrive', () => {
  const props = { searchItems: [
    { title: 'Demo products', url: '/products' },
    { title: 'Demo sellers', url: '/sellers' },
  ] }
  const records = [{ title: 'Lamp', group: 'Products', url: '/products/1' }]
  const selected = props.searchItems[1].url
  const recent = searchOptions(props, 'en', '', records)
  assert.equal(selectedResultIndex(recent, selected), 2)
  assert.equal(selectedResultIndex(recent), 0)
  const matches = searchOptions(props, 'en', 'demo', records)
  assert.equal(selectedResultIndex(matches, selected), 1)
  assert.equal(selectedResultIndex(matches, '/gone'), 0)
})

test('save only reaches the dialog containing both focus and the keyboard event', t => {
  let clicks = 0
  class Dialog {
    matches(selector: string) { return selector.includes('dialog') }
    closest() { return this }
    querySelector() { return this === editor ? { closest: () => editor, click: () => { clicks++ } } : null }
  }
  const editor = new Dialog()
  const preview = new Dialog()
  const doc = { querySelector: () => editor, activeElement: preview }
  Object.assign(globalThis, { document: doc, HTMLElement: Dialog })
  t.after(() => {
    Reflect.deleteProperty(globalThis, 'document')
    Reflect.deleteProperty(globalThis, 'HTMLElement')
  })
  function save(dialog: Dialog) {
    workspaceShortcut({
      key: 's', ctrlKey: true, composedPath: () => [dialog], preventDefault() {},
    } as unknown as KeyboardEvent, () => assert.fail('unexpected help'))
  }
  save(preview)
  save(editor)
  assert.equal(clicks, 0)
  doc.activeElement = editor
  save(editor)
  assert.equal(clicks, 1)
})
