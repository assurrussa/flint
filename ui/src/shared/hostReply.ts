import type { WritePayload } from './writeState.ts'

// Laravel may repeat the first field error in "message". Only put it in
// the summary if the user cannot already read it beside a control.
export function hostReply(status: number, data: unknown, fields: readonly { key: string }[] = []): WritePayload {
  if (status !== 422 && status !== 409) return {}
  const body = data as { message?: unknown, errors?: unknown } | undefined
  const message = typeof body?.message === 'string' && body.message.trim() ? body.message : undefined
  if (status === 409) return { message: message ?? 'The record changed. Reload the list.' }
  const raw = body?.errors
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return { message }

  const visible = new Set(fields.map(field => field.key))
  const summary = new Set(message ? [message] : [])
  const inline: [string, string][] = []
  for (const [key, value] of Object.entries(raw)) {
    const messages = (Array.isArray(value) ? value : [value]).filter(item => typeof item === 'string' && item.trim())
    if (!messages.length) continue
    if (visible.has(key)) {
      const error = messages.join(' ')
      inline.push([key, error])
      summary.delete(error)
      for (const text of messages) summary.delete(text)
    } else {
      for (const text of messages) summary.add(text)
    }
  }
  return {
    errors: Object.fromEntries(inline),
    message: summary.size || inline.length ? [...summary].join(' ') : undefined,
  }
}
