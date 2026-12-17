import { Editor, Mark } from '@tiptap/core'
import Bold from '@tiptap/extension-bold'
import Document from '@tiptap/extension-document'
import HardBreak from '@tiptap/extension-hard-break'
import Italic from '@tiptap/extension-italic'
import Paragraph from '@tiptap/extension-paragraph'
import Text from '@tiptap/extension-text'
import { DOMParser } from '@tiptap/pm/model'
import { EditHistory } from './editHistory.ts'
import { BulletList, ListItem, OrderedList } from './richTextFormatting.ts'
import { richTextGroup, richTextIcon, richTextLabel, richTextOverflow } from './richTextToolbar.ts'

export interface HtmlEditorOptions<T extends string | null = string | null> {
  id: string
  label: string
  value?: T
  disabled?: boolean
  required?: boolean
  errorId?: string
  translate?: (key: string) => string
  change: (value: string | T) => void
}

const Underline = Mark.create({
  name: 'underline',
  parseHTML: () => [{ tag: 'u' }],
  renderHTML: () => ['u', 0],
  addKeyboardShortcuts() {
    return { 'Mod-u': () => this.editor.isEditable && this.editor.commands.toggleMark(this.name) }
  },
})

// Only compare the subset the visual schema can represent. Never attach source
// nodes to the document. The host still validates HTML before storage or display.
function visualInput(source: string) {
  // Fragment parsing can silently drop document wrappers, attributes or
  // unmatched tags. Admit only the editor's attribute-free tag alphabet and
  // compare the original tag sequence before normalizing supported aliases.
  const tag = /<\/?(?:p|b|strong|i|em|u|ul|ol|li)[\t\n\f\r ]*>|<br[\t\n\f\r ]*\/?>/gi
  if (source.replace(tag, '').includes('<')) return
  const tags = (source.match(tag) ?? []).map(token => token.toLowerCase().replace(/[\t\n\f\r ]*\/?>$/, '>'))
  const template = document.createElement('template')
  template.innerHTML = source
  if (tags.join('') !== (template.innerHTML.match(tag) ?? []).join('')) return
  const children = template.content.childNodes
  // Ignore indentation between blocks for comparison only. Preserve it in
  // the original string until the first real edit.
  if (template.content.querySelector('p, ul, ol')) {
    for (const block of [template.content, ...Array.from(template.content.querySelectorAll('ul, ol'))]) {
      for (const child of Array.from(block.childNodes)) {
        if (child.nodeType === Node.TEXT_NODE && /^[\t\n\f\r ]*$/.test(child.textContent ?? '')) child.remove()
      }
    }
  } else if (children.length) {
    const p = template.content.ownerDocument.createElement('p')
    p.append(...Array.from(children))
    template.content.append(p)
  }
  for (const li of Array.from(template.content.querySelectorAll('li'))) {
    if (li.querySelector('p')) continue
    const p = li.ownerDocument.createElement('p')
    p.append(...Array.from(li.childNodes))
    li.append(p)
  }
  for (const mark of Array.from(template.content.querySelectorAll('b, i'))) {
    const tag = mark.ownerDocument.createElement(mark.localName === 'b' ? 'strong' : 'em')
    tag.append(...Array.from(mark.childNodes))
    mark.replaceWith(tag)
  }
  return template
}

// ProseMirror orders marks by schema rank and can split a surrounding
// mark into several spans. Compare the formatting on each run of text,
// retaining every block boundary, line break and character.
function formattedContent(root: DocumentFragment) {
  const parts: (string | [number, string])[] = []
  function visit(parent: Node, marks: number): boolean {
    for (const node of Array.from(parent.childNodes)) {
      if (node.nodeType === Node.TEXT_NODE) {
        const text = node.textContent ?? ''
        const last = parts.at(-1)
        if (Array.isArray(last) && last[0] === marks) last[1] += text
        else parts.push([marks, text])
        continue
      }
      const tag = (node as Element).localName
      const mark = tag === 'strong' ? 1 : tag === 'em' ? 2 : tag === 'u' ? 4 : 0
      if (mark) {
        if ((marks & mark) || !node.hasChildNodes() || !visit(node, marks | mark)) return false
      } else {
        if (marks && tag !== 'br') return false
        parts.push(tag + ':' + marks)
        if (!visit(node, marks)) return false
        parts.push('/' + tag)
      }
    }
    return true
  }
  return visit(root, 0) ? JSON.stringify(parts) : undefined
}

function equivalentMarkup(template: HTMLTemplateElement, html: string) {
  if (template.innerHTML === html) return true
  const expected = formattedContent(template.content)
  if (!expected) return false
  const actual = document.createElement('template')
  actual.innerHTML = html
  return expected === formattedContent(actual.content)
}

function button() {
  const element = document.createElement('button')
  element.type = 'button'
  return element
}

export function mountHtmlEditor<T extends string | null>(root: HTMLElement, initial: HtmlEditorOptions<T>) {
  let options = initial
  let value: string | T = initial.value === undefined ? '' : initial.value
  let sourceOriginal = value
  let editor: Editor | undefined
  const surface = document.createElement('div')
  surface.className = 'flint-richtext-surface'
  const toolbar = document.createElement('div')
  toolbar.className = 'flint-richtext-toolbar'
  toolbar.setAttribute('role', 'group')
  const source = button()
  const visual = button()
  source.dataset.htmlMode = 'source'
  visual.dataset.htmlMode = 'visual'
  source.className = visual.className = 'flint-richtext-tool'
  const input = document.createElement('textarea')
  input.rows = 8
  input.spellcheck = false
  input.value = value ?? ''
  const field = document.createElement('div')
  const issue = document.createElement('p')
  issue.className = 'flint-richtext-hint'
  issue.setAttribute('role', 'status')
  issue.hidden = true

  const commands = [
    ['bold', 'Bold', 'bold', (e: Editor) => e.chain().focus().toggleBold().run()],
    ['italic', 'Italic', 'italic', (e: Editor) => e.chain().focus().toggleItalic().run()],
    ['underline', 'Underline', 'underline', (e: Editor) => e.chain().focus().toggleMark('underline').run()],
    ['bullets', 'Bullet list', 'bulletList', (e: Editor) => e.chain().focus().toggleList('bulletList', 'listItem').run()],
    ['numbered', 'Numbered list', 'orderedList', (e: Editor) => e.chain().focus().toggleList('orderedList', 'listItem').run()],
    ['clear', 'Clear formatting', '', (e: Editor) => e.chain().focus().unsetAllMarks().clearNodes().run()],
  ] as const
  const actions = commands.map(([key, , , run]) => {
    const action = button()
    action.dataset.htmlAction = key
    richTextIcon(action, key)
    action.onmousedown = event => event.preventDefault()
    action.onclick = () => { if (editor?.isEditable) run(editor) }
    return action
  })
  const tools = richTextGroup(...actions.slice(0, 3))
  toolbar.append(richTextGroup(source, visual), tools)
  const updateOverflow = richTextOverflow(toolbar, ...actions.slice(3))
  surface.append(toolbar, input, field)
  root.classList.add('flint-richtext', 'flint-html-editor')
  root.replaceChildren(surface, issue)

  function refreshMarks() {
    actions.forEach((action, index) => {
      const mark = commands[index][2]
      if (mark) action.setAttribute('aria-pressed', String(editor?.isActive(mark) ?? false))
    })
  }

  function display() {
    const t = options.translate ?? (key => key)
    source.textContent = t('HTML source')
    visual.textContent = t('Visual editor')
    toolbar.setAttribute('aria-label', options.label)
    source.setAttribute('aria-pressed', String(!editor))
    visual.setAttribute('aria-pressed', String(!!editor))
    issue.textContent = t('This markup cannot be edited visually without changes. Continue in HTML source.')
    tools.hidden = !editor
    updateOverflow(options.id, t('More formatting tools'), !!editor)
    input.hidden = !!editor
    input.disabled = !!options.disabled || !!editor
    input.required = !!options.required && !editor
    input.removeAttribute('id')
    if (editor && editor.isEditable === !!options.disabled) editor.setEditable(!options.disabled, false)
    const control = editor?.view.dom ?? input
    control.id = options.id
    control.setAttribute('aria-label', options.label + ' · ' + (editor ? visual.textContent : source.textContent))
    control.setAttribute('aria-required', String(!!options.required))
    control.setAttribute('aria-invalid', String(!!options.errorId))
    if (options.errorId) control.setAttribute('aria-describedby', options.errorId)
    else control.removeAttribute('aria-describedby')
    actions.forEach((action, index) => {
      richTextLabel(action, t(commands[index][1]))
      action.disabled = !!options.disabled
    })
    refreshMarks()
  }

  function change(next: string | T) {
    if (next === value || options.disabled) return
    issue.hidden = true
    value = next
    options.change(value)
  }
  input.oninput = () => change(sourceOriginal === null && input.value === '' ? sourceOriginal : input.value)

  function closeVisual() {
    editor?.destroy()
    editor = undefined
    sourceOriginal = value
    input.value = value ?? ''
    issue.hidden = true
    display()
  }
  source.onclick = () => {
    closeVisual()
    input.focus()
  }
  visual.onclick = () => {
    if (editor) return editor.commands.focus()
    const template = visualInput(value ?? '')
    if (!template) {
      issue.hidden = false
      return
    }
    const original = value
    const candidate = new Editor({
      element: field, editable: !options.disabled, injectCSS: false,
      extensions: [Document, Paragraph, Text, Bold, Italic, Underline, HardBreak, BulletList, OrderedList, ListItem, EditHistory],
      enableInputRules: false, enablePasteRules: false,
      editorProps: {
        attributes: { role: 'textbox', 'aria-multiline': 'true' },
        handleDOMEvents: {
          paste(view, event) {
            event.preventDefault()
            const text = event.clipboardData?.getData('text/plain')
            if (view.editable && text) view.pasteText(text)
            return true
          },
          drop(_view, event) {
            event.preventDefault()
            return true
          },
        },
      },
    })
    const doc = DOMParser.fromSchema(candidate.schema).parse(template.content, { preserveWhitespace: true })
    candidate.chain().setMeta('addToHistory', false).setContent(doc, { emitUpdate: false }).run()
    if (value && !equivalentMarkup(template, candidate.getHTML())) {
      candidate.destroy()
      issue.hidden = false
      return
    }
    editor = candidate
    editor.on('transaction', refreshMarks)
    editor.on('update', () => {
      if (editor !== candidate) return
      // Opening the visual view or undoing all edits must preserve original bytes.
      change(editor.state.doc.eq(doc) ? original : editor.isEmpty ? '' : editor.getHTML())
    })
    issue.hidden = true
    display()
    editor.commands.focus()
  }

  display()
  return {
    update(next: HtmlEditorOptions<T>) {
      options = next
      const incoming = next.value === undefined ? '' : next.value
      if (value !== incoming) {
        value = incoming
        closeVisual()
      } else display()
    },
    destroy() {
      editor?.destroy()
      root.replaceChildren()
    },
  }
}
