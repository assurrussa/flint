import './richTextPhotoCrop.css'
import { photoCropBox } from './richTextPhotoGeometry.ts'

const formats = [
  { label: 'Square', width: 1024, height: 1024 },
  { label: 'Landscape', width: 1200, height: 900 },
  { label: 'Wide', width: 1280, height: 720 },
] as const

type Translate = (key: string) => string

function cropMime(original: string, allowed: readonly string[]) {
  // Canvas falls back to PNG for unsupported encoders. Check the returned
  // MIME before offering crop, using a one-pixel probe rather than the photo.
  const encoders = ['image/png', 'image/jpeg', 'image/webp']
  const candidates = [original, ...encoders].filter(type => encoders.includes(type) && allowed.includes(type))
  if (!candidates.length) return undefined
  try {
    const probe = document.createElement('canvas')
    probe.width = probe.height = 1
    return candidates.find(type => probe.toDataURL(type).startsWith('data:' + type + ';'))
  } catch { return undefined }
}

// Browser crop is optional: the original choice returns the exact selected File.
export function prepareRichTextPhoto(
  file: File, allowedTypes: readonly string[], t: Translate, signal?: AbortSignal,
): Promise<File | null> {
  if (signal?.aborted) return Promise.resolve(null)
  const mime = cropMime(file.type, allowedTypes)
  const originalOnly = () => t('Cropping is unavailable for the allowed image formats. You can upload the original.')
  return new Promise(resolve => {
    const dialog = document.createElement('dialog')
    dialog.className = 'flint-photo-crop'
    dialog.setAttribute('aria-label', t('Prepare image'))
    const heading = document.createElement('h2')
    heading.textContent = t('Prepare image')
    const preview = document.createElement('canvas')
    preview.setAttribute('role', 'img')
    preview.setAttribute('aria-label', t('Image preview'))
    preview.hidden = true
    const formatLabel = document.createElement('label')
    const select = document.createElement('select')
    formatLabel.append(t('Image size'), select)
    select.add(new Option(t('Original, no cropping'), 'original'))
    select.disabled = !mime
    for (const [index, format] of mime ? formats.entries() : []) {
      select.add(new Option(t(format.label) + ' (' + format.width + ' × ' + format.height + ')', String(index)))
    }
    const positionLabel = document.createElement('label')
    const position = document.createElement('input')
    position.type = 'range'
    position.value = '50'
    positionLabel.append(t('Crop position'), position)
    positionLabel.hidden = true
    const status = document.createElement('p')
    status.setAttribute('role', 'status')
    if (!mime) status.textContent = originalOnly()
    const footer = document.createElement('footer')
    const cancel = document.createElement('button')
    cancel.type = 'button'
    cancel.className = 'flint-button flint-button-secondary'
    cancel.textContent = t('Cancel')
    const apply = document.createElement('button')
    apply.type = 'button'
    apply.className = 'flint-button'
    apply.textContent = t('Upload and insert')
    footer.append(cancel, apply)
    dialog.append(heading, preview, formatLabel, positionLabel, status, footer)

    const inputURL = URL.createObjectURL(file)
    const source = new Image()
    let ready = false
    let busy = false
    let result: File | null = null
    const stop = () => { if (dialog.open) dialog.close() }
    const finish = () => {
      signal?.removeEventListener('abort', stop)
      source.onload = source.onerror = null
      URL.revokeObjectURL(inputURL)
      dialog.remove()
      resolve(result)
    }
    const chosen = () => !mime || select.value === 'original' ? undefined : formats[Number(select.value)]
    const rect = (format: typeof formats[number]) => photoCropBox(
      source.naturalWidth, source.naturalHeight, format.width, format.height, Number(position.value) / 100,
    )
    const paint = (canvas: HTMLCanvasElement, forPreview: boolean) => {
      const format = chosen()
      const w = source.naturalWidth
      const h = source.naturalHeight
      const box = format ? rect(format) : { x: 0, y: 0, cropWidth: w, cropHeight: h, width: w, height: h }
      const factor = forPreview ? Math.min(1, 560 / box.width, 320 / box.height) : 1
      canvas.width = Math.max(1, Math.round(box.width * factor))
      canvas.height = Math.max(1, Math.round(box.height * factor))
      const context = canvas.getContext('2d')
      if (!context) throw new Error('Canvas is unavailable')
      context.drawImage(source, box.x, box.y, box.cropWidth, box.cropHeight, 0, 0, canvas.width, canvas.height)
      return box
    }
    const refresh = () => {
      const format = chosen()
      positionLabel.hidden = !format || !ready
      apply.disabled = busy || (!!format && !ready)
      if (!ready) return
      try {
        const box = paint(preview, true)
        preview.hidden = false
        status.textContent = mime ? box.width + ' × ' + box.height : originalOnly()
        if (format) {
          const horizontal = source.naturalWidth > box.cropWidth
          const vertical = source.naturalHeight > box.cropHeight
          positionLabel.hidden = !horizontal && !vertical
        }
      } catch {
        ready = false
        select.value = 'original'
        select.disabled = true
        positionLabel.hidden = true
        apply.disabled = false
        status.textContent = t('Preview unavailable. You can upload the original.')
      }
    }
    cancel.addEventListener('click', stop)
    dialog.addEventListener('close', finish, { once: true })
    select.addEventListener('change', refresh)
    position.addEventListener('input', refresh)
    apply.addEventListener('click', () => {
      if (!chosen()) {
        result = file
        stop()
        return
      }
      if (!mime || !ready || busy) return
      busy = true
      select.disabled = position.disabled = true
      refresh()
      const fail = () => {
        busy = false
        select.disabled = position.disabled = false
        refresh()
        status.textContent = t('Could not crop image. Try again or choose the original.')
      }
      try {
        const canvas = document.createElement('canvas')
        paint(canvas, false)
        canvas.toBlob(blob => {
          if (!dialog.open) return
          if (!blob || blob.type !== mime) { fail(); return }
          const suffix = blob.type === 'image/jpeg' ? '.jpg' : blob.type === 'image/webp' ? '.webp' : '.png'
          result = new File([blob], file.name.replace(/\.[^.]+$/, '') + suffix, { type: blob.type })
          stop()
        }, mime, 0.9)
      } catch { fail() }
    })
    source.onload = () => { ready = true; refresh() }
    source.onerror = () => {
      select.disabled = true
      select.value = 'original'
      refresh()
      status.textContent = t('Preview unavailable. You can upload the original.')
    }
    document.body.append(dialog)
    try {
      dialog.showModal()
    } catch {
      finish()
      return
    }
    signal?.addEventListener('abort', stop, { once: true })
    source.src = inputURL
  })
}
