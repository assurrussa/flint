import { Node as TiptapNode } from '@tiptap/core'
import type { Node as ProseMirrorNode } from '@tiptap/pm/model'
import type { Editor } from '@tiptap/core'
import { richTextIcon, richTextLabel } from './richTextToolbar.ts'
import type { RichTextImageOption } from './contracts.ts'

export interface RichTextImageLabels {
  insert: string
  empty: string
  close: string
  unavailable: string
  previous: string
  next: string
  remove: string
}

interface ImageControls {
  items?: RichTextImageOption[]
  labels: RichTextImageLabels
  disabled: boolean
}

export const richTextImage = 'flintImage'

function action(label: string, select: () => void) {
  const button = document.createElement('button')
  button.type = 'button'
  button.className = 'flint-button flint-button-secondary'
  button.textContent = label
  button.addEventListener('pointerdown', event => event.preventDefault())
  button.addEventListener('click', select)
  return button
}

function preview(image: RichTextImageOption, alt: string) {
  const element = document.createElement('img')
  const url = new URL(image.url, window.location.href)
  if (url.origin === window.location.origin) element.src = url.href
  element.alt = alt
  element.loading = 'lazy'
  return element
}

// The same chooser is used by both shells. Images carry record-scoped URLs,
// not persisted document URLs; only the selected ID enters the editor.
export function richTextImagePicker(controls: () => ImageControls, choose: (option: RichTextImageOption) => void) {
  const dialog = document.createElement('dialog')
  dialog.className = 'flint-richtext-picker'
  const trigger = action('', () => {
    const { items, labels, disabled } = controls()
    if (disabled || !items || dialog.open) return
    dialog.setAttribute('aria-label', labels.insert)
    const close = action(labels.close, () => dialog.close())
    const choices = document.createElement('div')
    choices.className = 'flint-richtext-choices'
    if (!items.length) {
      const empty = document.createElement('p')
      empty.className = 'flint-richtext-hint'
      empty.textContent = labels.empty
      choices.append(empty)
    }
    for (const image of items) {
      const pick = action(image.label, () => { dialog.close(); choose(image) })
      pick.prepend(preview(image, ''))
      choices.append(pick)
    }
    dialog.replaceChildren(close, choices)
    dialog.showModal()
  })
  richTextIcon(trigger, 'image')
  return { trigger, dialog, update() {
    const { items, labels, disabled } = controls()
    richTextLabel(trigger, labels.insert)
    trigger.hidden = !items
    trigger.disabled = disabled || !items
    if (dialog.open && trigger.disabled) dialog.close()
  } }
}

function moveImage(editor: Editor, at: number, image: ProseMirrorNode, direction: -1 | 1) {
  const { doc, tr } = editor.state
  const pos = doc.resolve(at)
  if (pos.depth !== 0 || !editor.isEditable) return
  const adjacent = direction === -1 ? pos.nodeBefore : doc.resolve(at + image.nodeSize).nodeAfter
  if (!adjacent) return
  const start = direction === -1 ? at - adjacent.nodeSize : at
  const blocks = direction === -1 ? [image, adjacent] : [adjacent, image]
  editor.view.dispatch(tr.replaceWith(start, start + image.nodeSize + adjacent.nodeSize, blocks).scrollIntoView())
}

export function imageExtension(controls: () => ImageControls, refresh: Set<() => void>) {
  return TiptapNode.create({
    name: richTextImage,
    group: 'block',
    atom: true,
    addAttributes: () => ({ id: { default: null }, alt: { default: '' } }),
    // Serialization outside the live NodeView must not carry a preview URL.
    renderHTML: ({ node }) => ['span', {}, String(node.attrs.alt || '')],
    addNodeView() {
      return ({ node, editor, getPos }) => {
        let current = node
        const dom = document.createElement('figure')
        dom.className = 'flint-richtext-image'
        dom.contentEditable = 'false'
        const imageArea = document.createElement('div')
        let shownID: string | undefined
        let shownURL: string | undefined
        let shownAlt: string | undefined
        const previous = action('', () => {
          const at = getPos()
          if (at !== undefined) moveImage(editor, at, current, -1)
        })
        const next = action('', () => {
          const at = getPos()
          if (at !== undefined) moveImage(editor, at, current, 1)
        })
        const remove = action('', () => {
          const at = getPos()
          if (at !== undefined && editor.isEditable) {
            editor.view.dispatch(editor.state.tr.delete(at, at + current.nodeSize))
          }
        })
        const buttons = document.createElement('div')
        buttons.className = 'flint-richtext-toolbar'
        buttons.append(previous, next, remove)
        dom.append(imageArea, buttons)

        const updateDisplay = () => {
          const { items, labels, disabled } = controls()
          const option = items?.find(item => item.id === current.attrs.id)
          const alt = String(current.attrs.alt || option?.label || labels.unavailable)
          if (shownID !== current.attrs.id || shownURL !== option?.url || shownAlt !== alt) {
            const fallback = () => document.createTextNode(labels.unavailable)
            if (option) {
              const image = preview(option, alt)
              image.addEventListener('error', () => image.replaceWith(fallback()), { once: true })
              imageArea.replaceChildren(image)
            } else {
              imageArea.replaceChildren(fallback())
            }
            shownID = current.attrs.id
            shownURL = option?.url
            shownAlt = alt
          }
          previous.textContent = labels.previous
          next.textContent = labels.next
          remove.textContent = labels.remove
          previous.disabled = next.disabled = remove.disabled = disabled
        }
        updateDisplay()
        refresh.add(updateDisplay)
        return {
          dom,
          update(nextNode) {
            if (nextNode.type !== current.type) return false
            current = nextNode
            updateDisplay()
            return true
          },
          stopEvent: event => event.target instanceof Node && buttons.contains(event.target),
          ignoreMutation: () => true,
          destroy: () => { refresh.delete(updateDisplay) },
        }
      }
    },
  })
}
