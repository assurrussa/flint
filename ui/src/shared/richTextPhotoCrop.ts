import './richTextPhotoCrop.css'
import {
  canEncodePhotoSelection, initialPhotoSelection, movePhotoSelection, outputPhotoSize, resizePhotoSelection,
  type PhotoCorner, type PhotoSelection,
} from './richTextPhotoGeometry.ts'

const ratios = ['1:1', '4:3', '16:9', '3:2', '4:5', '9:16', '2:1'] as const
const corners = [[-1, -1], [1, -1], [-1, 1], [1, 1]] as const
const extensions: Record<string, string> = { 'image/png': '.png', 'image/jpeg': '.jpg', 'image/webp': '.webp' }

type Translate = (key: string) => string

function cropMime(original: string, allowed: readonly string[]) {
  const encoders = Object.keys(extensions)
  const candidates = [original, ...encoders].filter(type => encoders.includes(type) && allowed.includes(type))
  if (!candidates.length) return undefined
  try {
    // Unsupported encoders silently fall back to PNG. Probe before offering
    // crop and validate the actual encoded blob again before uploading it.
    const probe = document.createElement('canvas')
    probe.width = probe.height = 1
    return candidates.find(type => probe.toDataURL(type).startsWith('data:' + type + ';'))
  } catch { return undefined }
}

function button(label: string, primary = false) {
  const control = document.createElement('button')
  control.type = 'button'
  control.className = primary ? 'flint-button' : 'flint-button flint-button-secondary'
  control.textContent = label
  return control
}

// One dialog for both clients. Changing the frame never touches the file;
// only the explicit Crop & insert action produces new bytes.
export function prepareRichTextPhoto(
  file: File, allowedTypes: readonly string[], t: Translate, signal?: AbortSignal,
): Promise<File | null> {
  if (signal?.aborted) return Promise.resolve(null)
  const mime = cropMime(file.type, allowedTypes)
  return new Promise(resolve => {
    const dialog = document.createElement('dialog')
    dialog.className = 'flint-photo-crop'
    dialog.setAttribute('aria-label', t('Prepare image'))
    const heading = document.createElement('h2')
    heading.textContent = t('Prepare image')
    const stage = document.createElement('div')
    stage.className = 'flint-photo-stage'
    stage.hidden = true
    const preview = document.createElement('canvas')
    preview.setAttribute('role', 'img')
    preview.setAttribute('aria-label', t('Image preview'))
    const selection = document.createElement('div')
    selection.className = 'flint-photo-frame'
    selection.hidden = true
    const move = button('')
    move.className = 'flint-photo-frame-move'
    move.setAttribute('aria-label', t('Move crop frame'))
    selection.append(move)
    stage.append(preview, selection)

    const controls = document.createElement('div')
    controls.className = 'flint-photo-controls'
    const formatLabel = document.createElement('label')
    const select = document.createElement('select')
    formatLabel.append(t('Aspect ratio'), select)
    select.add(new Option(t('Free'), 'free'))
    for (const ratio of ratios) select.add(new Option(ratio, ratio))
    const status = document.createElement('p')
    status.setAttribute('role', 'status')
    controls.append(formatLabel, status)
    const help = document.createElement('p')
    help.className = 'flint-photo-help'
    help.textContent = t('Drag the photo or the frame to move it. Drag the corners to resize it. You can also use the arrow keys.')
    const footer = document.createElement('footer')
    const cancel = button(t('Cancel'))
    const original = button(t('Insert original'))
    const apply = button(t('Crop and insert'), true)
    footer.append(cancel, original, apply)
    dialog.append(heading, stage, controls, help, footer)

    const inputURL = URL.createObjectURL(file)
    const source = new Image()
    let frame: PhotoSelection | undefined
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
    const bounds = () => ({ width: source.naturalWidth, height: source.naturalHeight })
    const ratio = () => {
      const [w, h] = select.value.split(':').map(Number)
      return w / h || 0
    }
    const renderFrame = () => {
      select.disabled = busy || !frame
      apply.disabled = busy || !frame || !canEncodePhotoSelection(frame)
      original.disabled = busy
      selection.hidden = help.hidden = !frame
      if (!frame) return
      const { width, height } = bounds()
      Object.assign(selection.style, {
        left: 100 * frame.x / width + '%', top: 100 * frame.y / height + '%',
        width: 100 * frame.width / width + '%', height: 100 * frame.height / height + '%',
      })
      const size = outputPhotoSize(frame)
      status.textContent = canEncodePhotoSelection(frame) ? size.width + ' × ' + size.height
        : t('This crop is too large for browser processing. Use a smaller frame or insert the original.')
    }
    const adjust = (from: PhotoSelection, dx: number, dy: number, corner?: PhotoCorner) => {
      frame = corner ? resizePhotoSelection(from, bounds(), ratio(), corner, dx, dy)
        : movePhotoSelection(from, bounds(), dx, dy)
      renderFrame()
    }
    const attachHandle = (control: HTMLElement, corner?: PhotoCorner) => {
      control.addEventListener('pointerdown', event => {
        if (!frame || busy || event.button !== 0 || (control === stage && event.target !== preview)) return
        const target = control === stage ? move : control
        target.focus({ preventScroll: true })
        control.setPointerCapture(event.pointerId)
        const start = frame
        const viewport = stage.getBoundingClientRect()
        const moveFrame = (next: PointerEvent) => {
          if (next.pointerId === event.pointerId && !busy) {
            adjust(start, (next.clientX - event.clientX) * bounds().width / viewport.width,
              (next.clientY - event.clientY) * bounds().height / viewport.height, corner)
          }
        }
        control.addEventListener('pointermove', moveFrame)
        control.addEventListener('lostpointercapture', () => control.removeEventListener('pointermove', moveFrame), { once: true })
      })
      control.addEventListener('keydown', event => {
        if (!frame || busy) return
        const step = Math.max(1, Math.round(Math.min(bounds().width, bounds().height) / (event.shiftKey ? 12 : 100)))
        const dx = event.key === 'ArrowLeft' ? -step : event.key === 'ArrowRight' ? step : 0
        const dy = event.key === 'ArrowUp' ? -step : event.key === 'ArrowDown' ? step : 0
        if (!dx && !dy) return
        event.preventDefault()
        adjust(frame, dx, dy, corner)
      })
    }
    attachHandle(move)
    attachHandle(stage)
    for (const [index, corner] of corners.entries()) {
      const handle = button('')
      handle.className = 'flint-photo-frame-corner'
      handle.dataset.corner = String(index)
      handle.setAttribute('aria-label', t(['Resize top left', 'Resize top right', 'Resize bottom left', 'Resize bottom right'][index]))
      selection.append(handle)
      attachHandle(handle, corner)
    }

    select.addEventListener('change', () => {
      if (!frame || busy) return
      frame = initialPhotoSelection(bounds(), ratio())
      renderFrame()
    })
    cancel.addEventListener('click', stop)
    dialog.addEventListener('close', finish, { once: true })
    original.addEventListener('click', () => { if (!busy) { result = file; stop() } })
    apply.addEventListener('click', () => {
      if (!frame || !mime || busy || !canEncodePhotoSelection(frame)) return
      busy = true
      renderFrame()
      const fail = () => {
        busy = false
        renderFrame()
        status.textContent = t('Could not crop image. Try again or choose the original.')
      }
      try {
        const canvas = document.createElement('canvas')
        Object.assign(canvas, outputPhotoSize(frame))
        const ctx = canvas.getContext('2d')
        if (!ctx) { fail(); return }
        ctx.drawImage(source, frame.x, frame.y, frame.width, frame.height, 0, 0, canvas.width, canvas.height)
        canvas.toBlob(blob => {
          if (!dialog.open) return
          if (!blob || blob.type !== mime) { fail(); return }
          result = new File([blob], file.name.replace(/\.[^.]+$/, '') + extensions[mime], { type: blob.type })
          stop()
        }, mime, .9)
      } catch { fail() }
    })
    const previewUnavailable = () => {
      status.textContent = t('Preview unavailable. You can upload the original.')
    }
    source.onerror = previewUnavailable
    source.onload = () => {
      const { width, height } = bounds()
      const scale = Math.min(1, 720 / width, 432 / height)
      preview.width = Math.max(1, Math.round(width * scale))
      preview.height = Math.max(1, Math.round(height * scale))
      stage.style.inlineSize = preview.width + 'px'
      const context = preview.getContext('2d')
      if (!context) { previewUnavailable(); return }
      try { context.drawImage(source, 0, 0, preview.width, preview.height) } catch { previewUnavailable(); return }
      stage.hidden = false
      frame = mime ? initialPhotoSelection(bounds(), ratio()) : undefined
      renderFrame()
      if (!mime) status.textContent = t('Cropping is unavailable for the allowed image formats. You can upload the original.')
    }
    renderFrame()
    document.body.append(dialog)
    try { dialog.showModal() } catch { finish(); return }
    signal?.addEventListener('abort', stop, { once: true })
    source.src = inputURL
  })
}
