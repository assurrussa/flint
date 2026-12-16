import type { CommandEditorOptions } from './commandEditor.ts'
import { panelRequest } from './panelRequest.ts'

export type GalleryRoutes = { preview: string; apply: string }

export function galleryCommand(routes: GalleryRoutes): CommandEditorOptions {
  return {
    async preview({ values, signal }) {
      const { response, data } = await panelRequest<{ summary?: string; version?: string }>(routes.preview,
        { method: 'POST', body: values, signal })
      return { status: response.status, data }
    },
    async apply({ values, signal, requestId, version }) {
      const { response, data } = await panelRequest<{ applied?: boolean }>(routes.apply,
        { method: 'POST', body: { ...values, requestId, version }, signal })
      return { status: response.status, data }
    },
  }
}
