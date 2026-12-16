interface Session {
  id: string
  href: string
  values: { title: string; room: string; status: string }
}

interface Publication {
  preview: string
  publish: string
}

export interface TrainingData<Section> {
  gridKey: string
  rows: Session[]
  target?: Publication & { id: string; heading: Section; venue: Section }
}

export const columns = [
  { key: 'title', label: 'Title' },
  { key: 'room', label: 'Room' },
  { key: 'status', label: 'Status' },
]

export const sections = [
  { key: 'heading', fields: [{ key: 'title', label: 'Session title', required: true }], save: 'Save title' },
  { key: 'venue', fields: [{ key: 'room', label: 'Room' }], save: 'Save room' },
] as const

// Merge only confirmed values. Each editor owns its unsaved fields.
export function updateSession(rows: Session[], id: string, values: Record<string, unknown>) {
  return rows.map(row => row.id !== id ? row : {
    ...row, values: {
      title: String(values.title ?? row.values.title),
      room: String(values.room ?? row.values.room),
      status: String(values.status ?? row.values.status),
    },
  })
}

type Request = <T>(url: string, options: { method: 'POST'; body: unknown; signal: AbortSignal }) =>
  Promise<{ response: Response; data: T }>

export function publication(request: Request, target?: Publication) {
  async function send<T>(route: keyof Publication, signal: AbortSignal, body: unknown) {
    if (!target) throw new Error('Choose a session first.')
    const { response, data } = await request<T>(target[route], { method: 'POST', signal, body })
    return { status: response.status, data }
  }
  return {
    preview: ({ signal }: { signal: AbortSignal }) =>
      send<{ version: string; summary: string }>('preview', signal, {}),
    apply: ({ signal, version }: { signal: AbortSignal; version: string }) =>
      send<{ applied: boolean }>('publish', signal, { version }),
  }
}
