import type { FieldValue, FormProps, RecordData, Values } from './contracts.ts'

type Mutation = 'save' | 'delete'

interface Conflict {
  operation: Mutation
  record: RecordData
}

export interface EditorState {
  values: Values
  changed: Values
  errors: Record<string, string>
  message: string
  busy: boolean
  conflict?: Conflict
}

interface Result {
  location?: string
  message?: string
  errors?: Record<string, string>
  record?: RecordData
}

export function formFields({ mode, resource }: FormProps) {
  return resource.fields.filter(field => mode === 'create' ? field.create : field.update)
}

export function changedValues(initial: Values, edited: Values) {
  return Object.fromEntries(
    Object.entries(edited).filter(([key, value]) => !Object.is(initial[key], value)),
  )
}

export async function mutate(url: string, method: string, values: Values, revision?: string) {
  const token = document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')?.content ?? ''
  const response = await fetch(url, {
    method,
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
      'X-CSRF-TOKEN': token,
    },
    body: JSON.stringify({ values, revision }),
  })
  const expectsJSON = response.headers.get('content-type')?.includes('application/json')
  const data: Result = expectsJSON ? await response.json() : {}
  return { response, data }
}

export function createEditor(props: FormProps, navigate: (location: string) => void) {
  const initial: Values = { ...props.record?.values }
  const fields = formFields(props)
  if (props.mode === 'create') {
    for (const field of fields) {
      if (field.kind === 'boolean' && !field.nullable) initial[field.key] = false
    }
  }

  let edited: Values = {}
  let state: EditorState = { values: initial, changed: {}, errors: {}, message: '', busy: false }
  const subscribers = new Set<() => void>()

  function show(patch: Partial<EditorState>) {
    state = { ...state, ...patch }
    for (const subscriber of subscribers) subscriber()
  }

  function set(key: string, value: FieldValue) {
    edited = { ...edited, [key]: value }
    show({ values: { ...initial, ...edited }, changed: changedValues(initial, edited) })
  }

  async function submit(operation: Mutation, compare = false) {
    if (state.busy || (state.conflict && !compare)) return
    const deleting = operation === 'delete'
    if (compare && state.conflict?.operation !== operation) return
    const url = deleting ? props.deleteUrl : props.submitUrl
    if (!url) return
    const revision = compare ? state.conflict?.record.revision : props.record?.revision
    const method = deleting ? 'DELETE' : props.mode === 'create' ? 'POST' : 'PATCH'
    const values = props.mode === 'create' ? state.values : state.changed
    show({ busy: true, errors: {}, message: '' })

    let resultKnown = false
    try {
      const { response, data } = await mutate(url, method, deleting ? {} : values, revision)
      if (response.ok && data.location) {
        navigate(data.location)
        return
      }
      if (response.ok || response.status >= 500) throw new Error('Write result is unknown')
      resultKnown = true
      if (response.status === 409 && data.record) {
        show({ conflict: { operation, record: data.record }, message: data.message ?? '' })
        return
      }
      const fallback = response.status === 419
        ? 'Your session expired. Sign in again before retrying.'
        : 'The operation could not be completed.'
      show({ errors: data.errors ?? {}, message: data.message ?? fallback })
    } catch {
      show({ message: 'The result could not be confirmed. Check the record before retrying.' })
    } finally {
      // Confirmed and ambiguous writes stay latched while the editor is open.
      if (resultKnown) show({ busy: false })
    }
  }

  return {
    set,
    submit,
    getState: () => state,
    subscribe(subscriber: () => void) {
      subscribers.add(subscriber)
      return () => { subscribers.delete(subscriber) }
    },
  }
}
