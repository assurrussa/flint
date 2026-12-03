import type { FieldValue, FormProps, RecordData, Values } from './contracts.ts'
import { confirmAction, notify } from './feedback.ts'
import { confirmRecordRemoval } from './list.ts'
import { currentLocale, localizedError, translate, type Language, type Parameters } from './locale.ts'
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
  validation: number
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

function validationMessage(language: Language, count: number) {
  return translate(language, count === 0 ? 'Check the submitted fields.'
    : count === 1 ? 'Check the highlighted field.' : 'Check the highlighted fields ({count}).', { count })
}

export function editorMessage(language: Language, state: EditorState) {
  if (state.code === 'check_fields') {
    return validationMessage(language, Object.keys(state.errors).length)
  }
  return translate(language, localizedError(language, state.message, state.code, state.params))
}

export function focusInvalidEditorField(form: HTMLFormElement) {
  const field = form.querySelector<HTMLElement>('[data-field-invalid]')
  const control = field?.querySelector<HTMLLabelElement>('label')?.control
  if (control && !control.matches(':disabled')) {
    control.focus()
    if (form.ownerDocument.activeElement === control) return
  }
  form.querySelector<HTMLElement>('[data-validation-summary]')?.focus()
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
  let state: EditorState = { values: initial, changed: {}, errors: {}, errorCodes: {}, errorParams: {}, message: '', busy: false, validation: 0 }
  let confirming = false
  const subscribers = new Set<() => void>()

  function show(patch: Partial<EditorState>) {
    state = { ...state, ...patch }
    for (const subscriber of subscribers) subscriber()
  }

  function set(key: string, value: FieldValue) {
    edited = { ...edited, [key]: value }
    show({ values: { ...initial, ...edited }, changed: changedValues(initial, edited) })
  }

  async function leave(event: Pick<MouseEvent, 'button' | 'ctrlKey' | 'metaKey' | 'altKey' | 'shiftKey' | 'preventDefault' | 'currentTarget'>) {
    if (event.button !== 0 || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return
    event.preventDefault()
    if (confirming) return
    if (Object.keys(state.changed).length === 0) {
      navigate(props.resource.url)
      return
    }

    const source = window.location.href
    const { language } = currentLocale.getState()
    confirming = true
    try {
      const discard = await confirmAction({
        title: translate(language, 'Discard unsaved changes?'),
        confirmLabel: translate(language, 'Discard changes'),
        cancelLabel: translate(language, 'Cancel'),
        danger: true,
        trigger: event.currentTarget instanceof HTMLElement ? event.currentTarget : undefined,
      })
      if (discard && subscribers.size > 0 && window.location.href === source) navigate(props.resource.url)
    } finally {
      confirming = false
    }
  }

  async function remove(compare = false, trigger?: HTMLElement) {
    if (!props.deleteUrl || confirming || state.busy) return
    const conflict = state.conflict
    if (compare ? conflict?.operation !== 'delete' : conflict) return
    const source = window.location.href
    confirming = true
    try {
      if (await confirmRecordRemoval(props.resource, conflict?.record ?? props.record, trigger) &&
          subscribers.size > 0 && window.location.href === source && state.conflict === conflict) {
        await submit('delete', compare)
      }
    } finally {
      confirming = false
    }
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
    const source = typeof window === 'undefined' ? undefined : window.location.href
    const ownsPage = () => source === undefined || (source === window.location.href && subscribers.size > 0)
    show({ busy: true, errors: {}, errorCodes: {}, errorParams: {}, message: '', code: undefined })

    let resultKnown = false
    try {
      const outcome = await mutate(url, method, deleting ? {} : values, revision).catch(() => undefined)
      const language = currentLocale.getState().language
      if (!outcome) {
        show({ message: 'The result could not be confirmed. Check the record before retrying.', code: 'unconfirmed_mutation' })
        notify({ type: 'error', message: editorMessage(language, state) })
        return
      }
      const { response, data } = outcome
      const details = { diagnostic: ownsPage() ? data.diagnostic : undefined, requestId: data.requestId }
      if (response.ok && data.location) {
        const message = deleting ? 'Record deleted.' : props.mode === 'create' ? 'Record created.' : 'Record updated.'
        notify({ type: 'success', message: translate(language, message) })
        if (ownsPage()) navigate(data.location)
        return
      }
      if (response.ok || response.status >= 500) {
        show({ message: 'The result could not be confirmed. Check the record before retrying.', code: 'unconfirmed_mutation' })
        notify({ type: 'error', message: editorMessage(language, state), ...details })
        return
      }
      resultKnown = true
      if (response.status === 409 && data.record) {
        show({ conflict: { operation, record: data.record }, message: data.message ?? '', code: data.code, params: data.params })
        notify({ type: 'warning', message: editorMessage(language, state) || translate(language, 'Record changed') })
        return
      }
      const fallback = response.status === 419
        ? 'Your session expired. Sign in again before retrying.'
        : response.status === 401 ? 'Sign in to continue.'
          : response.status === 403 ? 'Access denied.'
            : response.status === 404 ? 'The record is no longer available.' : 'The operation could not be completed.'
      show({
        errors: data.errors ?? {},
        errorCodes: data.errorCodes ?? {},
        errorParams: data.errorParams ?? {},
        message: data.message ?? fallback,
        code: response.status === 422 ? 'check_fields' : data.code,
        params: data.params,
        validation: state.validation + Number(response.status === 422),
      })
      notify({ type: response.status === 422 ? 'warning' : 'error', message: editorMessage(language, state), ...details })
    } finally {
      // Confirmed and ambiguous writes stay latched while the editor is open.
      if (resultKnown) show({ busy: false })
    }
  }

  return {
    set,
    submit,
    remove,
    leave,
    getState: () => state,
    subscribe(subscriber: () => void) {
      subscribers.add(subscriber)
      return () => { subscribers.delete(subscriber) }
    },
  }
}
