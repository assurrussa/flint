import type { FieldValue, FormProps, RecordData, Values } from './contracts.ts'
import type { Parameters } from './locale.ts'
import { requestJSON } from './request.ts'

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
  code?: string
  params?: Parameters
  errorCodes: Record<string, string>
  errorParams: Record<string, Parameters>
  busy: boolean
  conflict?: Conflict
}

interface Result {
  location?: string
  message?: string
  code?: string
  params?: Parameters
  errorCodes?: Record<string, string>
  errorParams?: Record<string, Parameters>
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
  return requestJSON<Result>(url, method, { values, revision })
}

export function createEditor(props: FormProps, navigate: (location: string) => void) {
  const initial: Values = { ...props.record?.values }
  const baseRevision = props.record?.revision
  const fields = formFields(props)
  if (props.mode === 'create') {
    for (const field of fields) {
      if (field.kind === 'boolean' && !field.nullable) initial[field.key] = false
    }
  }

  let edited: Values = {}
  let state: EditorState = { values: initial, changed: {}, errors: {}, errorCodes: {}, errorParams: {}, message: '', busy: false }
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
    const revision = compare ? state.conflict?.record.revision : baseRevision
    const method = deleting ? 'DELETE' : props.mode === 'create' ? 'POST' : 'PATCH'
    const values = props.mode === 'create' ? state.values : state.changed
    show({ busy: true, errors: {}, errorCodes: {}, errorParams: {}, message: '', code: undefined })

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
        show({ conflict: { operation, record: data.record }, message: data.message ?? '', code: data.code, params: data.params })
        return
      }
      const fallback = response.status === 419
        ? 'Your session expired. Sign in again before retrying.'
        : 'The operation could not be completed.'
      show({
        errors: data.errors ?? {},
        errorCodes: data.errorCodes ?? {},
        errorParams: data.errorParams ?? {},
        message: data.message ?? fallback,
        code: data.code ?? (data.message ? undefined : response.status === 419 ? 'session_expired' : 'operation_failed'),
        params: data.params,
      })
    } catch {
      show({ message: 'The result could not be confirmed. Check the record before retrying.', code: 'unconfirmed_mutation' })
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
