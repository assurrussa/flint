import type { RichTextImageOption, RichTextUpload } from './contracts.ts'
import type { UploadStatus } from './tusUpload.ts'
import { uploadUpdatesLabel, watchUploadHints, type UploadUpdates } from './tusRealtime.ts'
import { csrfOperation } from './csrf.ts'
import { panelURL } from './panelPath.ts'
import { requestJSON } from './request.ts'

// Keep this transport on the eager side of the editor boundary. The lazy
// bundle must never import app.js without the page's version query parameter.
function sameOrigin(raw: string) {
  const url = new URL(raw, window.location.href)
  if (url.origin !== window.location.origin) throw new Error('Unexpected media URL')
  return url.href
}

export async function uploadRichTextMedia(config: RichTextUpload, file: File) {
  const form = new FormData()
  form.set('mutation', JSON.stringify({ values: config.values }))
  form.set('files[' + config.fileField + ']', file)
  const { response, data } = await requestJSON<{recordId: string}>(sameOrigin(config.createUrl), 'POST', form)
  if (response.status >= 500) throw new Error('Unknown upload outcome')
  if (!response.ok) return { uploaded: false as const }
  if (!data.recordId) return { uploaded: true as const }
  try {
    const lookup = new URL(sameOrigin(config.choicesUrl))
    lookup.searchParams.set('id', config.idPrefix + data.recordId)
    const options = await fetch(lookup, {
      headers: { Accept: 'application/json' }, redirect: 'error', cache: 'no-store',
    })
    if (options.ok) {
      const { items } = await options.json() as { items: RichTextImageOption[] }
      if (Array.isArray(items)) {
        const option = items.find(item => item.id === config.idPrefix + data.recordId)
        if (option) return { uploaded: true as const, option, items }
      }
    }
  } catch {
    // Creating the attachment succeeded. Never retry an already successful POST.
  }
  return { uploaded: true as const }
}

export const richTextVideoActions = {
  updatesLabel: uploadUpdatesLabel,
  async upload(file: File, config: RichTextUpload, signal: AbortSignal, progress: (status: UploadStatus) => void, compressed: boolean) {
    const video = config.video!
    if (file.size <= 0 || file.size > video.maxBytes) throw new Error('File exceeds the upload limit.')
    const { uploadTus } = await import('./tusUpload.ts')
    return uploadTus(file, config.choicesUrl, video, signal, progress, compressed)
  },
  async choices(url: string, signal: AbortSignal): Promise<{
    items: RichTextImageOption[], pending?: Array<{receipt: string, name: string}>, unavailable?: string,
  }> {
    const response = await fetch(sameOrigin(url), {
      headers: { Accept: 'application/json' }, redirect: 'manual', cache: 'no-store', signal,
    })
    if (response.type === 'opaqueredirect' || response.status === 401 || response.status === 419)
      return { items: [], unavailable: 'Your session expired. Sign in again before retrying.' }
    if (response.status === 403) return { items: [], unavailable: 'Access denied.' }
    if (response.status === 404) return { items: [], unavailable: 'The record is no longer available.' }
    if (!response.ok) throw new Error('Attachments unavailable.')
    return await response.json()
  },
  async retry(url: string) {
    const result = await requestJSON(sameOrigin(url), 'POST', {})
    if (!result.response.ok) throw new Error('Retry failed.')
  },
  async confirm(config: RichTextUpload, receipt: string) {
    const result = await requestJSON<{id: string}>(sameOrigin(config.video!.confirmUrl), 'POST', { receipt })
    if (!result.response.ok || !result.data.id) throw new Error('Confirmation failed.')
  },
  watch(config: RichTextUpload, signal: AbortSignal, refresh: () => void, onUpdates?: (updates: UploadUpdates) => void) {
    const live = config.video?.live
    if (live) return watchUploadHints(new URL(window.location.href), live, panelURL('/broadcasting/auth'), signal, refresh, csrfOperation, onUpdates)
  },
}
