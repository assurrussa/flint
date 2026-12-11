import { prepareRichTextPhoto } from './richTextPhotoCrop.ts'
import { Node as TiptapNode } from '@tiptap/core'
import type { Node as ProseMirrorNode } from '@tiptap/pm/model'
import type { Editor } from '@tiptap/core'
import { richTextIcon, richTextLabel } from './richTextToolbar.ts'
import type { RichTextImageOption, RichTextUpload } from './contracts.ts'
import { videoAttachmentPicker } from './richTextVideoPicker.ts'
import type { richTextVideoActions, uploadRichTextMedia } from './richTextUpload.ts'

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
  videoChoicesUrl?: string
  labels: RichTextImageLabels
  disabled: boolean
  upload?: RichTextUpload
  videoActions: typeof richTextVideoActions
  sendMedia: typeof uploadRichTextMedia
  translate: (key: string) => string
}

export const richTextImage = 'flintImage'
export const richTextVideo = 'flintVideo'

function sameOrigin(raw: string) {
  const url = new URL(raw, window.location.href)
  if (url.origin !== window.location.origin) throw new Error('Unexpected media URL')
  return url.href
}

function action(label: string, select: () => void) {
  const button = document.createElement('button')
  button.type = 'button'
  button.className = 'flint-button flint-button-secondary'
  button.textContent = label
  button.addEventListener('pointerdown', event => event.preventDefault())
  button.addEventListener('click', select)
  return button
}

function preview(option: RichTextImageOption, alt: string) {
  const src = new URL(sameOrigin(option.url))
  if (option.variant) src.searchParams.set('variant', option.variant)
  if (option.kind === 'video') {
    const player = document.createElement('video')
    player.src = src.href
    player.controls = true
    player.preload = 'metadata'
    player.playsInline = true
    player.setAttribute('aria-label', alt)
    return player
  }
  const image = document.createElement('img')
  image.src = src.href
  image.alt = alt
  image.loading = 'lazy'
  return image
}

// The same chooser is used by both shells. URL resolution remains server-side;
// only the selected stable ID enters the editor.
export function richTextImagePicker(
  controls: () => ImageControls,
  choose: (option: RichTextImageOption, refreshed?: RichTextImageOption[]) => void,
  kind: 'image' | 'video' = 'image',
) {
  const dialog = document.createElement('dialog')
  dialog.className = 'flint-richtext-picker'
  let busy = false
  let destroyed = false
  const lifetime = new AbortController()
  const videoPicker = videoAttachmentPicker(dialog, lifetime.signal, controls, choose)
  const itemsOf = (items?: RichTextImageOption[]) => items?.filter(item => (item.kind ?? 'image') === kind)
  const typesOf = (upload?: RichTextUpload) => kind === 'image' ? upload?.imageTypes : upload?.videoTypes
  const supported = (items?: RichTextImageOption[], upload?: RichTextUpload) => !!items &&
    (kind === 'image' || !!itemsOf(items)?.length || !!typesOf(upload)?.length || !!controls().videoChoicesUrl)
  const title = (labels: RichTextImageLabels, t: ImageControls['translate']) =>
    kind === 'video' ? t('Insert video') : labels.insert
  dialog.addEventListener('cancel', event => { if (busy) event.preventDefault() })
  const trigger = action('', () => {
    const { items, labels, disabled, upload, videoChoicesUrl, translate: t } = controls()
    if (disabled || !supported(items, upload) || dialog.open) return
    const dialogTitle = title(labels, t)
    dialog.setAttribute('aria-label', dialogTitle)
    const header = document.createElement('header')
    const heading = document.createElement('h2')
    heading.textContent = dialogTitle
    const close = action(labels.close, () => dialog.close())
    richTextIcon(close, 'close')
    richTextLabel(close, labels.close)
    header.append(heading, close)
    const choicesUrl = videoChoicesUrl ?? (upload?.video && upload.choicesUrl)
    if (kind === 'video' && choicesUrl) {
      videoPicker.open(header, choicesUrl, upload?.video ? upload : undefined)
      return
    }
    const choices = document.createElement('div')
    choices.className = 'flint-richtext-choices'
    const media = itemsOf(items) ?? []
    const types = typesOf(upload)
    const pickerActions: HTMLButtonElement[] = []
    if (!media.length) {
      const empty = document.createElement('p')
      empty.className = 'flint-richtext-hint'
      empty.textContent = (types?.length || kind === 'video') ? t('No files to insert yet.') : labels.empty
      choices.append(empty)
    }
    for (const option of media) {
      const pick = action(option.label, () => { dialog.close(); choose(option) })
      if (kind === 'image') pick.prepend(preview(option, ''))
      pickerActions.push(pick)
      choices.append(pick)
    }
    if (upload && types?.length) {
      const input = document.createElement('input')
      input.type = 'file'
      input.hidden = true
      input.accept = types.join(',')
      const uploadButton = action(t(kind === 'image' ? 'Choose an image' : 'Choose a video'), () => input.click())
      const hint = document.createElement('p')
      hint.className = 'flint-richtext-hint'
      hint.textContent = t('The file is attached now. Save the post to keep it in the text.')
      const status = document.createElement('p')
      status.setAttribute('role', 'status')
      input.addEventListener('change', async () => {
        const file = input.files?.[0]
        input.value = ''
        if (!file || busy || destroyed || controls().disabled) return
        busy = true
        close.disabled = uploadButton.disabled = true
        for (const pick of pickerActions) pick.disabled = true
        try {
          const prepared = kind === 'image' ? await prepareRichTextPhoto(file, types, t, lifetime.signal) : file
          if (!prepared || destroyed || !dialog.open || controls().disabled) return
          status.textContent = t('Uploading attachment…')
          const result = await controls().sendMedia(upload, prepared)
          if (destroyed) return
          if (result.option && dialog.open && !controls().disabled) {
            dialog.close()
            choose(result.option, result.items)
          } else {
            status.textContent = t(result.uploaded ? 'File attached. Reload the post to insert it.' : 'The attachment could not be uploaded.')
          }
        } catch {
          if (!destroyed) status.textContent = t('The upload result is unknown. Check attachments before retrying.')
        } finally {
          busy = false
          close.disabled = uploadButton.disabled = false
          for (const pick of pickerActions) pick.disabled = false
        }
      })
      const uploader = document.createElement('section')
      uploader.className = 'flint-richtext-picker-upload'
      uploader.append(uploadButton, input, hint, status)
      dialog.replaceChildren(header, uploader, choices)
    } else {
      dialog.replaceChildren(header, choices)
    }
    dialog.showModal()
  })
  richTextIcon(trigger, kind)
  return { trigger, dialog, destroy() { destroyed = true; lifetime.abort(); if (dialog.open) dialog.close() }, update() {
    const { items, labels, disabled, upload, translate: t } = controls()
    richTextLabel(trigger, title(labels, t))
    trigger.hidden = !supported(items, upload)
    trigger.disabled = disabled || trigger.hidden
    if (dialog.open && trigger.disabled && !busy) dialog.close()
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

export function imageExtension(controls: () => ImageControls, refresh: Set<() => void>, kind: 'image' | 'video' = 'image') {
  return TiptapNode.create({
    name: kind === 'video' ? richTextVideo : richTextImage,
    group: 'block',
    atom: true,
    addAttributes: () => ({ id: { default: null }, alt: { default: '' }, ...(kind === 'video' && { variant: { default: 'original' } }) }),
    // Serialization outside the live NodeView must not carry a preview URL.
    renderHTML: ({ node }) => ['span', {}, String(node.attrs.alt || '')],
    addNodeView() {
      return ({ node, editor, getPos }) => {
        let current = node
        const dom = document.createElement('figure')
        dom.className = 'flint-richtext-image'
        dom.contentEditable = 'false'
        const imageArea = document.createElement('div')
        let shownVariant: string | undefined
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
          const { items, labels, disabled, translate: t } = controls()
          const option = items?.find(item => item.id === current.attrs.id && (item.kind ?? 'image') === kind)
          const unavailable = kind === 'video' ? t('Video unavailable.') : labels.unavailable
          const alt = String(current.attrs.alt || option?.label || unavailable)
          if (shownVariant !== current.attrs.variant || shownID !== current.attrs.id || shownURL !== option?.url || shownAlt !== alt) {
            const fallback = () => document.createTextNode(unavailable)
            if (option) {
              const variant = current.attrs.variant === 'compressed' || current.attrs.variant === 'primary' ? current.attrs.variant : undefined
              const image = preview({ ...option, variant }, alt)
              image.addEventListener('error', () => image.replaceWith(fallback()), { once: true })
              imageArea.replaceChildren(image)
            } else {
              imageArea.replaceChildren(fallback())
            }
            shownVariant = current.attrs.variant
            shownID = current.attrs.id
            shownURL = option?.url
            shownAlt = alt
          }
          previous.textContent = kind === 'video' ? t('Move video up') : labels.previous
          next.textContent = kind === 'video' ? t('Move video down') : labels.next
          remove.textContent = kind === 'video' ? t('Remove video from text') : labels.remove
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
          stopEvent: event => event.target instanceof Node && (buttons.contains(event.target) || (kind === 'video' && imageArea.contains(event.target))),
          ignoreMutation: () => true,
          destroy: () => { refresh.delete(updateDisplay) },
        }
      }
    },
  })
}
