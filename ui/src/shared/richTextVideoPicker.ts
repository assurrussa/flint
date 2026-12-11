import type { RichTextImageOption, RichTextUpload } from './contracts.ts'
import type { richTextVideoActions, uploadRichTextMedia } from './richTextUpload.ts'

interface Controls {
  videoActions: typeof richTextVideoActions
  sendMedia: typeof uploadRichTextMedia
  disabled: boolean
  translate: (message: string) => string
}

// Closing the picker stops its status reads. The transfer belongs to the open editor.
export function videoAttachmentPicker(
  dialog: HTMLDialogElement, lifetime: AbortSignal, controls: () => Controls,
  choose: (option: RichTextImageOption, items: RichTextImageOption[]) => void,
) {
  let transferring = false
  let message = ''
  let paint: (() => void) | undefined
  return { open(header: HTMLElement, choicesUrl: string, config?: RichTextUpload) {
    const { videoActions, translate: t } = controls()
    const session = new AbortController()
    const signal = AbortSignal.any([session.signal, lifetime])
    const uploader = document.createElement('section')
    uploader.className = 'flint-richtext-picker-upload'
    const choices = document.createElement('div')
    choices.className = 'flint-richtext-choices'
    const status = document.createElement('p')
    status.setAttribute('role', 'status')
    const connection = document.createElement('p')
    connection.className = 'flint-file-hint'
    connection.setAttribute('aria-live', 'polite')
    const processingRequired = !!config?.video?.processingRequired
    const file = document.createElement('input')
    file.type = 'file'
    file.hidden = true
    file.accept = (config?.videoTypes ?? ['video/mp4']).join(',')
    const button = (name: string, click: () => void) => {
      const node = document.createElement('button')
      node.type = 'button'
      node.className = 'flint-button flint-button-secondary'
      node.textContent = name
      node.addEventListener('click', click)
      return node
    }
    const upload = button(t('Choose a video'), () => file.click())
    const compress = document.createElement('input')
    compress.type = 'checkbox'
    compress.addEventListener('change', () => {
      file.accept = compress.checked ? 'video/mp4' : (config?.videoTypes ?? []).join(',')
    })
    const label = document.createElement('label')
    label.className = 'flint-file-processing'
    label.append(compress, document.createTextNode(t('Create a compressed copy')))
    const automatic = document.createElement('p')
    automatic.textContent = t('New MP4 uploads automatically get a compressed copy.')
    const hint = document.createElement('p')
    hint.textContent = t('To resume an interrupted upload, select the same file again.')
    if (config) {
      uploader.append(upload, file)
      if (processingRequired) uploader.append(automatic)
      else if (config.video?.processingMetadata) uploader.append(label)
      uploader.append(hint)
    }
    uploader.append(status)
    if (config?.video?.live) uploader.append(connection)
    let active = false
    let signature: string | undefined
    let delay = 1_000
    let timer: number | undefined
    async function refresh() {
      if (active || signal.aborted) return
      active = true
      try {
        const state = await videoActions.choices(choicesUrl, signal)
        if (signal.aborted) return
        if (state.unavailable) {
          choices.replaceChildren()
          status.textContent = t(state.unavailable)
          upload.disabled = compress.disabled = true
          connection.remove()
          paint = undefined
          session.abort()
          return
        }
        const next = JSON.stringify(state)
        if (next === signature) return
        signature = next
        delay = 1_000
        choices.replaceChildren()
        for (const item of state.items.filter(option => option.kind === 'video')) {
          const select = (option: RichTextImageOption) => {
            if (controls().disabled || signal.aborted) return
            dialog.close()
            choose(option, state.items)
          }
          const row = document.createElement('div')
          row.append(button(item.label, () => select(item.managed ? { ...item, variant: 'primary' } : item)))
          if (item.processing === 'ready') {
            row.append(button(t('Insert compressed copy'), () => select({ ...item, variant: 'compressed' })))
          } else if (item.processing) {
            const detail = document.createElement('span')
            const descriptions = {
              pending: 'Preparing compressed copy…', failed: 'Compressed copy failed.', unavailable: 'Compression status unavailable.',
            }
            detail.textContent = t(descriptions[item.processing])
            row.append(detail)
            if (config && item.retryUrl) {
              const retry = button(t('Retry compressed copy'), async () => {
                retry.disabled = true
                try { await videoActions.retry(item.retryUrl!); signature = undefined; await refresh() }
                catch { if (!signal.aborted) { retry.disabled = false; status.textContent = t('Compressed copy failed.') } }
              })
              row.append(retry)
            }
          }
          choices.append(row)
        }
        if (config) for (const pending of state.pending ?? []) {
          const confirm = button(t('Confirm attachment') + ' · ' + pending.name, async () => {
            confirm.disabled = true
            try {
              await videoActions.confirm(config, pending.receipt)
              signature = undefined
              await refresh()
            } catch { if (!signal.aborted) { confirm.disabled = false; status.textContent = t('The attachment could not be uploaded.') } }
          })
          choices.append(confirm)
        }
        if (!choices.childElementCount) choices.textContent = t('No files to insert yet.')
      } catch {
        if (!signal.aborted) {
          signature = undefined
          choices.replaceChildren()
          choices.textContent = t('Attachments unavailable.')
        }
      } finally { active = false }
    }
    paint = () => {
      upload.disabled = compress.disabled = transferring
      status.textContent = message
    }
    file.addEventListener('change', async () => {
      const selected = file.files?.[0]
      file.value = ''
      if (!config || !selected || transferring || controls().disabled || signal.aborted) return
      const mp4 = selected.type === 'video/mp4' || ((!selected.type || selected.type === 'application/octet-stream') && /\.mp4$/i.test(selected.name))
      if (!mp4 && (compress.checked || processingRequired)) {
        message = t('Choose an MP4 file to create a compressed copy.')
        paint?.()
        return
      }
      transferring = true
      message = t('Uploading attachment…')
      paint?.()
      try {
        if (mp4) {
          const original = selected.type === 'video/mp4' ? selected
            : new File([selected], selected.name, { type: 'video/mp4', lastModified: selected.lastModified })
          await videoActions.upload(original, config, lifetime, progress => {
            message = t('Uploading attachment…') + ' ' + progress.percent + '%'
            paint?.()
          }, compress.checked)
        } else {
          const result = await controls().sendMedia(config, selected)
          if (!result.uploaded) throw new Error('Attachment upload failed.')
        }
        message = t('Upload finished. Select the attachment to insert it.')
        await refresh()
      } catch {
        message = t('The upload result is unknown. Check attachments before retrying.')
      } finally { transferring = false; paint?.() }
    })
    dialog.replaceChildren(header, uploader, choices)
    dialog.showModal()
    paint()
    async function poll() {
      await refresh()
      if (signal.aborted) return
      timer = window.setTimeout(() => void poll(), delay)
      delay = Math.min(delay * 2, 10_000)
    }
    const stop = config && videoActions.watch(config, signal, () => void refresh(), updates => {
      connection.dataset.uploadUpdates = updates
      connection.textContent = t(videoActions.updatesLabel[updates])
    })
    signal.addEventListener('abort', () => { window.clearTimeout(timer); stop?.() }, { once: true })
    dialog.addEventListener('close', () => { session.abort(); paint = undefined }, { once: true })
    void poll()
  } }
}
