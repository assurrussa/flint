import type { RichTextImageOption, RichTextUpload } from './contracts.ts'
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
