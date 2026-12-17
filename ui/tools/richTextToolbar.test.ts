import assert from 'node:assert/strict'
import test from 'node:test'
import { richTextOverflow } from '../src/shared/richTextToolbar.ts'

class Tool extends EventTarget {
  attrs = new Map<string, string>()
  children: Tool[] = []
  classList = new Set<string>()
  focused = false
  hidden = false
  id = ''
  getAttribute(key: string) { return this.attrs.get(key) }
  setAttribute(key: string, value: string) { this.attrs.set(key, value) }
  append(...children: Tool[]) { this.children.push(...children) }
  replaceChildren(...children: Tool[]) { this.children = children }
  focus() { this.focused = true }
  getClientRects() { return this.hidden ? [] : [{}] }
}

test('formatting disclosure preserves selection and existing controls across updates and consumes Escape only when open', t => {
  const original = Object.getOwnPropertyDescriptor(globalThis, 'document')
  Object.defineProperty(globalThis, 'document', {
    configurable: true,
    value: { createElement: () => new Tool(), createElementNS: () => new Tool() },
  })
  t.after(() => {
    if (original) Object.defineProperty(globalThis, 'document', original)
    else Reflect.deleteProperty(globalThis, 'document')
  })
  const toolbar = new Tool()
  const action = new Tool()
  const update = richTextOverflow(toolbar as unknown as HTMLElement, action as unknown as HTMLButtonElement)
  const [more, extra] = toolbar.children
  const escape = () => toolbar.dispatchEvent(Object.assign(new Event('keydown', { cancelable: true }), { key: 'Escape' }))
  update('body', 'More')
  assert.equal(more.getAttribute('aria-controls'), extra.id)
  assert.equal(escape(), true)
  assert.equal(more.dispatchEvent(new Event('pointerdown', { cancelable: true })), false)
  more.dispatchEvent(new Event('click'))
  update('body', 'Ещё')
  assert.equal(extra.children[0], action)
  assert.equal(more.getAttribute('aria-label'), 'Ещё')
  assert.equal(more.getAttribute('aria-expanded'), 'true')
  assert.equal(escape(), false)
  assert.equal(more.focused, true)
  assert.equal(escape(), true)
  more.dispatchEvent(new Event('click'))
  update('body', 'More', false)
  assert.equal(more.hidden, true)
  assert.equal(extra.hidden, true)
  assert.equal(more.getAttribute('aria-expanded'), 'false')
})
