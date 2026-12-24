import { Editor } from '@tiptap/core'
import Bold from '@tiptap/extension-bold'
import Document from '@tiptap/extension-document'
import HardBreak from '@tiptap/extension-hard-break'
import Italic from '@tiptap/extension-italic'
import Paragraph from '@tiptap/extension-paragraph'
import Text from '@tiptap/extension-text'
import { redo, redoDepth, undo, undoDepth } from '@tiptap/pm/history'
import type { Node as ProseMirrorNode } from '@tiptap/pm/model'
import { isInTable } from '@tiptap/pm/tables'
import { NodeSelection, TextSelection } from '@tiptap/pm/state'
import type { Field, RichTextImageOption, RichTextUpload } from './contracts.ts'
import { EditHistory } from './editHistory.ts'
import { richTextCount } from './richTextCount.ts'
import { richTextGroup, richTextIcon, richTextLabel, richTextOverflow } from './richTextToolbar.ts'
import { Blockquote, BulletList, CodeBlock, Heading, headingLevels, LinkMark, ListItem, OrderedList, validateRichTextLinkHref } from './richTextFormatting.ts'
import { richTextTableNodes, richTextTablePicker, withoutTableDefaults } from './richTextTable.ts'
import type { richTextFormattingLabels } from './richTextFormattingLabels.ts'
import type { richTextVideoActions, uploadRichTextMedia } from './richTextUpload.ts'
import { imageExtension, richTextImage, richTextVideo, richTextImagePicker, type RichTextImageLabels } from './richTextImages.ts'

export interface RichTextOptions {
  id: string
  value?: string | null
  disabled: boolean
  required: boolean
  errorId?: string
  images?: RichTextImageOption[]
  videoChoicesUrl?: string
  mediaUpload?: RichTextUpload
  videoActions: typeof richTextVideoActions
  sendMedia: typeof uploadRichTextMedia
  translate: (key: string) => string
  preset?: Field['richTextPreset']
  labels: ReturnType<typeof richTextFormattingLabels> & { format: string, bold: string, italic: string, unavailable: string, images: RichTextImageLabels }
  change: (value: string) => void
}

const emptyDoc = { type: 'doc', content: [{ type: 'paragraph' }] }

export function mountRichText(root: HTMLElement, initial: RichTextOptions) {
  const toolbar = document.createElement('div')
  toolbar.className = 'flint-richtext-toolbar'
  toolbar.setAttribute('role', 'group')
  const bold = document.createElement('button')
  const italic = document.createElement('button')
  const link = document.createElement('button')
  link.type = 'button'
  link.setAttribute('aria-haspopup', 'dialog')
  richTextIcon(link, 'link')
  const linkDialog = document.createElement('dialog')
  linkDialog.className = 'flint-richtext-picker'
  const heading = document.createElement('button')
  const headingStyle = document.createElement('button')
  headingStyle.type = 'button'
  headingStyle.setAttribute('aria-haspopup', 'dialog')
  richTextIcon(headingStyle, 'heading')
  const headingDialog = document.createElement('dialog')
  headingDialog.className = 'flint-richtext-picker'
  const quote = document.createElement('button')
  const bullets = document.createElement('button')
  const numbered = document.createElement('button')
  const code = document.createElement('button')
  const table = richTextTablePicker(() => editor, () => options.labels.table)
  const previous = document.createElement('button')
  const following = document.createElement('button')
  const field = document.createElement('div')
  const count = document.createElement('p')
  count.className = 'flint-richtext-count'
  const issue = document.createElement('p')
  issue.className = 'flint-field-error'
  issue.setAttribute('role', 'status')
  issue.hidden = true
  let options = initial
  let value: string | null | undefined
  let loaded = false
  let invalid = false
  let countedDoc: ProseMirrorNode | undefined
  let totals = { words: 0, characters: 0 }
  const views = new Set<() => void>()
  let refreshedImages: RichTextImageOption[] | undefined
  const imageControls = () => ({
    items: refreshedImages ?? options.images, labels: options.labels.images, upload: options.mediaUpload, videoChoicesUrl: options.videoChoicesUrl,
    sendMedia: options.sendMedia, videoActions: options.videoActions, translate: options.translate, disabled: invalid || options.disabled || editor.isActive('codeBlock'),
  })
  const pick = (image: RichTextImageOption, refreshed?: RichTextImageOption[]) => {
    if (refreshed) {
      const items = new Map((refreshedImages ?? options.images ?? []).map(item => [item.id, item]))
      for (const item of refreshed) items.set(item.id, item)
      refreshedImages = Array.from(items.values())
    }
    if (!editor.isEditable) return
    const chain = editor.chain().focus()
    const content = { type: image.kind === 'video' ? richTextVideo : richTextImage, attrs: { id: image.id, ...(image.variant && { variant: image.variant }), alt: [...image.label].slice(0, 160).join('') } }
    const selection = editor.state.selection
    if (selection instanceof NodeSelection && [richTextImage, richTextVideo].includes(selection.node.type.name)) {
      chain.insertContentAt(selection.to, content)
    } else if (selection.$from.depth > 1) {
      // Images are top-level blocks; keep a list and its items intact.
      chain.insertContentAt(selection.$from.after(1), content)
    } else {
      chain.insertContent(content)
    }
    chain.command(({ tr, state }) => {
      // Keep a place to type or insert again after an image at the document end.
      const paragraph = state.schema.nodes.paragraph
      if (paragraph && [richTextImage, richTextVideo].includes(tr.doc.lastChild?.type.name ?? '')) {
        const end = tr.doc.content.size
        tr.insert(end, paragraph.create())
        tr.setSelection(TextSelection.create(tr.doc, end + 1))
      }
      return true
    }).run()
    for (const refresh of views) refresh()
  }
  const picker = richTextImagePicker(imageControls, pick)
  const videoPicker = richTextImagePicker(imageControls, pick, 'video')
  toolbar.append(richTextGroup(bold, italic, link), richTextGroup(picker.trigger, videoPicker.trigger))
  const updateOverflow = richTextOverflow(toolbar, heading, headingStyle, bullets, numbered, quote,
    table.trigger, code, previous, following)
  const surface = document.createElement('div')
  surface.className = 'flint-richtext-surface'
  surface.append(toolbar, field, count)
  root.replaceChildren(surface, issue, picker.dialog, videoPicker.dialog, table.dialog, headingDialog, linkDialog)

  const editor: Editor = new Editor({
    element: field,
    content: emptyDoc,
    editable: !options.disabled,
    enableInputRules: false,
    enablePasteRules: false,
    injectCSS: false,
    extensions: [
      Document, Paragraph, Text, Bold, Italic, LinkMark, HardBreak, Heading, Blockquote, BulletList, OrderedList, ListItem,
      CodeBlock, ...richTextTableNodes, EditHistory, imageExtension(imageControls, views), imageExtension(imageControls, views, 'video'),
    ],
    editorProps: {
      attributes: { id: options.id, role: 'textbox', 'aria-multiline': 'true', 'aria-labelledby': options.id + '-label' },
      // Parse clipboard text, never pasted HTML; the supported marks are supplied by the editor.
      handleDOMEvents: {
        paste(_view, event) {
          event.preventDefault()
          if (!editor.isEditable) return true
          const text = event.clipboardData?.getData('text/plain') ?? ''
          if (!text || text.length > 32 * 1024) return true
          if (editor.isActive('codeBlock')) {
            editor.view.dispatch(editor.state.tr.insertText(text.replace(/\r\n?/g, '\n')))
            return true
          }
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
      value = JSON.stringify(withoutTableDefaults(editor.getJSON()))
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
      link.setAttribute('aria-pressed', String(editor.isActive('link')))
      heading.setAttribute('aria-pressed', String(editor.isActive('heading', { level: 2 })))
      const activeHeading = headingLevels.find(level => editor.isActive('heading', { level }))
      headingStyle.setAttribute('aria-pressed', String(activeHeading !== undefined))
      quote.setAttribute('aria-pressed', String(editor.isActive('blockquote')))
      bullets.setAttribute('aria-pressed', String(editor.isActive('bulletList')))
      numbered.setAttribute('aria-pressed', String(editor.isActive('orderedList')))
      const inCode = editor.isActive('codeBlock')
      const inTable = isInTable(editor.state)
      const restricted = editor.isActive('listItem') || editor.isActive('blockquote') || inTable || inCode
      const { $from, $to } = editor.state.selection
      const sameTopLevelBlock = $from.depth === 1 && $to.depth === 1 && $from.sameParent($to)
      code.setAttribute('aria-pressed', String(inCode))
      code.disabled = !editor.isEditable || !sameTopLevelBlock || (restricted && !inCode) ||
        !editor.can().toggleNode('codeBlock', 'paragraph')
      bold.disabled = italic.disabled = link.disabled = !editor.isEditable || inCode
      table.update(options.preset !== 'article', !editor.isEditable)
      picker.update()
      videoPicker.update()
      heading.disabled = headingStyle.disabled = !editor.isEditable || restricted
      bullets.disabled = numbered.disabled = !editor.isEditable || editor.isActive('blockquote') || inTable || inCode
      quote.disabled = !editor.isEditable || inTable || inCode || !editor.can().toggleWrap('blockquote')
      previous.disabled = !editor.isEditable || undoDepth(editor.state) === 0
      following.disabled = !editor.isEditable || redoDepth(editor.state) === 0
      updateCount()
    })
  }
  function updateCount() {
    if (editor.state.doc !== countedDoc) {
      countedDoc = editor.state.doc
      const blocks: string[] = []
      countedDoc.descendants(node => {
        if (node.isTextblock) {
          blocks.push(node.textBetween(0, node.content.size, '', '\n'))
          return false
        }
        return true
      })
      totals = richTextCount(blocks)
    }
    const label = options.labels.counts(totals.words, totals.characters)
    if (count.textContent !== label) count.textContent = label
  }

  for (const [button, icon, toggle] of [
    [bold, 'bold', () => editor.chain().focus().toggleBold().run()],
    [italic, 'italic', () => editor.chain().focus().toggleItalic().run()],
    [heading, 'heading', () => editor.chain().focus().toggleNode('heading', 'paragraph', { level: 2 }).run()],
    [bullets, 'bullets', () => editor.chain().focus().toggleList('bulletList', 'listItem').run()],
    [numbered, 'numbered', () => editor.chain().focus().toggleList('orderedList', 'listItem').run()],
    [quote, 'quote', () => editor.chain().focus().toggleWrap('blockquote').run()],
    [code, 'code', () => editor.chain().focus().toggleNode('codeBlock', 'paragraph').run()],
    [previous, 'undo', () => { if (undo(editor.state, editor.view.dispatch)) editor.commands.focus() }],
    [following, 'redo', () => { if (redo(editor.state, editor.view.dispatch)) editor.commands.focus() }],
  ] as const) {
    button.type = 'button'
    richTextIcon(button, icon)
    button.addEventListener('pointerdown', event => event.preventDefault())
    button.addEventListener('click', () => { toggle() })
  }

  link.addEventListener('pointerdown', event => event.preventDefault())
  link.addEventListener('click', () => {
    if (!editor.isEditable || link.disabled || linkDialog.open) return
    const currentHref = String(editor.getAttributes('link').href ?? '')
    const hasLink = editor.isActive('link')
    const labels = options.labels.link
    const title = document.createElement('h2')
    title.textContent = hasLink ? labels.edit : labels.insert
    linkDialog.setAttribute('aria-label', title.textContent)
    const form = document.createElement('form')
    form.className = 'flint-richtext-link-form'
    const inputLabel = document.createElement('label')
    const inputId = options.id + '-link-url'
    inputLabel.htmlFor = inputId
    inputLabel.textContent = labels.url
    const input = document.createElement('input')
    input.id = inputId
    input.type = 'text'
    input.value = currentHref
    input.placeholder = 'https://example.com'
    input.autocomplete = 'off'
    input.autofocus = true
    const hint = document.createElement('p')
    hint.className = 'flint-field-hint'
    hint.textContent = labels.hint
    const error = document.createElement('p')
    error.className = 'flint-field-error'
    error.setAttribute('role', 'status')
    error.hidden = true
    const actions = document.createElement('div')
    actions.className = 'flint-richtext-table-actions'
    const apply = document.createElement('button')
    apply.type = 'submit'
    apply.className = 'flint-button'
    apply.textContent = labels.apply
    actions.append(apply)
    if (hasLink) {
      const remove = document.createElement('button')
      remove.type = 'button'
      remove.className = 'flint-button flint-button-danger'
      remove.textContent = labels.remove
      remove.addEventListener('click', () => {
        linkDialog.close()
        if (!editor.isEditable) return
        editor.chain().focus().extendMarkRange('link').unsetMark('link').run()
      })
      actions.append(remove)
    }
    const close = document.createElement('button')
    close.type = 'button'
    close.className = 'flint-button flint-button-secondary'
    close.textContent = labels.close
    close.addEventListener('click', () => { linkDialog.close(); link.focus() })
    actions.append(close)
    form.addEventListener('submit', event => {
      event.preventDefault()
      const href = validateRichTextLinkHref(input.value.trim())
      if (!href) {
        error.textContent = labels.invalid
        error.hidden = false
        input.setAttribute('aria-invalid', 'true')
        return
      }
      linkDialog.close()
      if (!editor.isEditable) return
      if (!hasLink && editor.state.selection.empty) {
        editor.chain().focus().insertContent({
          type: 'text',
          text: href,
          marks: [{ type: 'link', attrs: { href } }],
        }).run()
      } else {
        editor.chain().focus().extendMarkRange('link').setMark('link', { href }).run()
      }
    })
    form.append(inputLabel, input, hint, error, actions)
    linkDialog.replaceChildren(title, form)
    linkDialog.showModal()
  })

  headingStyle.addEventListener('pointerdown', event => event.preventDefault())
  headingStyle.addEventListener('click', () => {
    if (!editor.isEditable || headingStyle.disabled || headingDialog.open) return
    const title = document.createElement('h2')
    title.textContent = options.labels.heading
    headingDialog.setAttribute('aria-label', title.textContent)
    const actions = document.createElement('div')
    actions.className = 'flint-richtext-table-actions'
    const addChoice = (label: string, active: boolean, apply: () => void) => {
      const button = document.createElement('button')
      button.type = 'button'
      button.className = active ? 'flint-button' : 'flint-button flint-button-secondary'
      button.textContent = label
      button.setAttribute('aria-pressed', String(active))
      button.addEventListener('click', () => {
        headingDialog.close()
        if (!editor.isEditable) return
        apply()
        editor.view.focus()
      })
      actions.append(button)
      if (active) button.autofocus = true
    }
    addChoice(options.labels.paragraph, editor.isActive('paragraph'), () => editor.commands.setNode('paragraph'))
    for (const level of headingLevels) {
      addChoice(`H${level}`, editor.isActive('heading', { level }), () => editor.commands.setNode('heading', { level }))
    }
    const close = document.createElement('button')
    close.type = 'button'
    close.className = 'flint-button flint-button-secondary'
    close.textContent = options.labels.table.close
    close.addEventListener('click', () => { headingDialog.close(); headingStyle.focus() })
    actions.append(close)
    headingDialog.replaceChildren(title, actions)
    headingDialog.showModal()
  })

  function update(next: RichTextOptions) {
    if (options.images !== next.images) refreshedImages = undefined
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
    count.hidden = invalid
    if (described) control.setAttribute('aria-describedby', described)
    else control.removeAttribute('aria-describedby')
    bold.disabled = italic.disabled = link.disabled = bullets.disabled = numbered.disabled = blocked
    toolbar.setAttribute('aria-label', next.labels.format)
    updateOverflow(next.id, next.translate('More formatting tools'))
    heading.hidden = next.preset === 'article'
    headingStyle.hidden = quote.hidden = code.hidden = next.preset !== 'article'
    richTextLabel(bold, next.labels.bold)
    richTextLabel(italic, next.labels.italic)
    richTextLabel(link, editor.isActive('link') ? next.labels.link.edit : next.labels.link.insert)
    if (blocked && linkDialog.open) linkDialog.close()
    richTextLabel(heading, next.labels.heading)
    richTextLabel(headingStyle, next.labels.heading)
    if ((headingStyle.hidden || blocked) && headingDialog.open) headingDialog.close()
    richTextLabel(bullets, next.labels.bullets)
    richTextLabel(numbered, next.labels.numbered)
    richTextLabel(quote, next.labels.quote)
    richTextLabel(code, next.labels.code)
    richTextLabel(previous, next.labels.undo)
    richTextLabel(following, next.labels.redo)
    issue.textContent = next.labels.unavailable
    issue.hidden = !invalid
    picker.update()
    videoPicker.update()
    for (const refresh of views) refresh()
    updateButtons()
  }
  update(initial)

  return { update, destroy() { picker.destroy(); videoPicker.destroy(); editor.destroy(); root.replaceChildren() } }
}
