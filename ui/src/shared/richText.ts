import { Editor, Extension } from '@tiptap/core'
import Bold from '@tiptap/extension-bold'
import Document from '@tiptap/extension-document'
import HardBreak from '@tiptap/extension-hard-break'
import Italic from '@tiptap/extension-italic'
import Paragraph from '@tiptap/extension-paragraph'
import Text from '@tiptap/extension-text'
import { history, redo, undo } from '@tiptap/pm/history'
import { NodeSelection, TextSelection } from '@tiptap/pm/state'
import type { RichTextImageOption } from './contracts.ts'
import { imageExtension, richTextImage, richTextImagePicker, type RichTextImageLabels } from './richTextImages.ts'

export interface RichTextOptions {
  id: string
  value?: string | null
  disabled: boolean
  required: boolean
  errorId?: string
  images?: RichTextImageOption[]
  labels: { format: string, bold: string, italic: string, unavailable: string, images: RichTextImageLabels }
  change: (value: string) => void
}

const EditHistory = Extension.create({
  name: 'flintEditHistory',
  addProseMirrorPlugins: () => [history()],
  addKeyboardShortcuts() {
    const run = (action: typeof undo) => this.editor.isEditable && action(this.editor.state, this.editor.view.dispatch)
    return { 'Mod-z': () => run(undo), 'Shift-Mod-z': () => run(redo), 'Mod-y': () => run(redo) }
  },
})

const emptyDoc = { type: 'doc', content: [{ type: 'paragraph' }] }

export function mountRichText(root: HTMLElement, initial: RichTextOptions) {
  const toolbar = document.createElement('div')
  toolbar.className = 'flint-richtext-toolbar'
  toolbar.setAttribute('role', 'group')
  const bold = document.createElement('button')
  const italic = document.createElement('button')
  const field = document.createElement('div')
  const issue = document.createElement('p')
  issue.className = 'flint-field-error'
  issue.setAttribute('role', 'status')
  issue.hidden = true
  let options = initial
  let value: string | null | undefined
  let loaded = false
  let invalid = false
  const views = new Set<() => void>()
  const imageControls = () => ({ items: options.images, labels: options.labels.images, disabled: invalid || options.disabled })
  const picker = richTextImagePicker(imageControls, image => {
    if (!editor.isEditable) return
    const chain = editor.chain().focus()
    const content = { type: richTextImage, attrs: { id: image.id, alt: [...image.label].slice(0, 160).join('') } }
    const selection = editor.state.selection
    if (selection instanceof NodeSelection && selection.node.type.name === richTextImage) {
      chain.insertContentAt(selection.to, content)
    } else {
      chain.insertContent(content)
    }
    chain.command(({ tr, state }) => {
      // Keep a place to type or insert again after an image at the document end.
      const paragraph = state.schema.nodes.paragraph
      if (paragraph && tr.doc.lastChild?.type.name === richTextImage) {
        const end = tr.doc.content.size
        tr.insert(end, paragraph.create())
        tr.setSelection(TextSelection.create(tr.doc, end + 1))
      }
      return true
    }).run()
  })
  toolbar.append(bold, italic, picker.trigger)
  root.replaceChildren(toolbar, field, issue, picker.dialog)

  const editor = new Editor({
    element: field,
    content: emptyDoc,
    editable: !options.disabled,
    enableInputRules: false,
    enablePasteRules: false,
    injectCSS: false,
    extensions: [Document, Paragraph, Text, Bold, Italic, HardBreak, EditHistory, imageExtension(imageControls, views)],
    editorProps: {
      attributes: { id: options.id, role: 'textbox', 'aria-multiline': 'true', 'aria-labelledby': options.id + '-label' },
      // Parse clipboard text, never pasted HTML; the supported marks are supplied by the editor.
      handleDOMEvents: {
        paste(_view, event) {
          event.preventDefault()
          if (!editor.isEditable) return true
          const text = event.clipboardData?.getData('text/plain') ?? ''
          if (!text || text.length > 32 * 1024) return true
          const lines = text.split(/\r\n?|\n/)
          editor.commands.insertContent(lines.length === 1 ? { type: 'text', text } : lines.map(line => ({
            type: 'paragraph',
            content: line ? [{ type: 'text', text: line }] : [],
          })))
          return true
        },
        drop(_view, event) {
          event.preventDefault()
          return true
        },
      },
    },
    onUpdate({ editor }) {
      if (invalid || options.disabled) return
      value = JSON.stringify(editor.getJSON())
      options.change(value)
    },
    onTransaction() {
      updateButtons()
    },
  })

  function updateButtons() {
    // Defer reading editor state until its constructor has returned.
    queueMicrotask(() => {
      if (editor.isDestroyed) return
      bold.setAttribute('aria-pressed', String(editor.isActive('bold')))
      italic.setAttribute('aria-pressed', String(editor.isActive('italic')))
    })
  }
  for (const [button, toggle] of [
    [bold, () => editor.chain().focus().toggleBold().run()],
    [italic, () => editor.chain().focus().toggleItalic().run()],
  ] as const) {
    button.type = 'button'
    button.className = 'flint-button flint-button-secondary'
    button.addEventListener('pointerdown', event => event.preventDefault())
    button.addEventListener('click', () => { toggle() })
  }

  function update(next: RichTextOptions) {
    options = next
    if (!loaded || value !== next.value) {
      loaded = true
      value = next.value
      try {
        editor.chain().setMeta('addToHistory', false)
          .setContent(value ? JSON.parse(value) : emptyDoc, { emitUpdate: false, errorOnInvalidContent: true }).run()
        invalid = false
      } catch {
        editor.chain().setMeta('addToHistory', false).setContent(emptyDoc, { emitUpdate: false }).run()
        invalid = true
      }
    }
    const blocked = invalid || next.disabled
    if (editor.isEditable === blocked) editor.setEditable(!blocked, false)
    const control = editor.view.dom
    control.setAttribute('aria-required', String(next.required))
    control.setAttribute('aria-invalid', String(invalid || !!next.errorId))
    control.setAttribute('aria-readonly', String(blocked))
    issue.id = next.id + '-unavailable'
    const described = [next.errorId, invalid ? issue.id : undefined].filter(Boolean).join(' ')
    if (described) control.setAttribute('aria-describedby', described)
    else control.removeAttribute('aria-describedby')
    bold.disabled = italic.disabled = blocked
    toolbar.setAttribute('aria-label', next.labels.format)
    bold.textContent = next.labels.bold
    italic.textContent = next.labels.italic
    issue.textContent = next.labels.unavailable
    issue.hidden = !invalid
    picker.update()
    for (const refresh of views) refresh()
    updateButtons()
  }
  update(initial)

  return { update, destroy() { editor.destroy(); root.replaceChildren() } }
}
