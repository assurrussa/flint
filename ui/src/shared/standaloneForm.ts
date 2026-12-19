import type { Router } from '@inertiajs/core'

import type { FormField, FormProps, FormValue, FormValues } from '../form/contract.ts'
import type { Localized, NavigationLink, ShellProps } from './contracts.ts'
import { notify } from './feedback.ts'
import { hostReply } from './hostReply.ts'
import { translate, type Language } from './locale.ts'
import { panelRequest, type PanelRequestOptions } from './panelRequest.ts'
import { readAfterWrite } from './visit.ts'
import { createWriteState } from './writeState.ts'

export interface StandaloneForm {
  title: string
  titles?: Localized
  back?: NavigationLink
  submit: string
  method: 'POST' | 'PATCH' | 'PUT'
  url: string
  fields: FormField[]
  values: FormValues
  success?: string
}

export interface StandaloneFormProps extends ShellProps {
  form: StandaloneForm
}

// The embedded adapter translates presentation text. Application values,
// field names and select choices stay exactly as supplied by the host.
export function formProps(form: StandaloneForm, state: Omit<FormProps, 'fields'>, t: (text: string) => string): FormProps {
  return {
    fields: form.fields.map(field => ({ ...field, label: t(field.label), hint: field.hint && t(field.hint) })),
    values: state.values, disabled: state.disabled,
    errors: Object.fromEntries(Object.entries(state.errors ?? {}).map(([key, error]) => [key, t(error)])),
  }
}

type Submit = (url: string, options: PanelRequestOptions) => Promise<{
  response: Pick<Response, 'status' | 'headers'>
  data?: unknown
}>

export function createStandaloneForm(form: StandaloneForm, request: Submit = panelRequest) {
  const write = createWriteState({ notifyOnOutcome: false })
  const listeners = new Set<() => void>()
  const editable = form.fields.filter(field => !field.readOnly)
  const initial = { ...form.values }
  // Send the complete flat request, including empty controls and host metadata.
  for (const field of form.fields) {
    if (!Object.hasOwn(initial, field.key)) initial[field.key] = field.kind === 'checkbox' ? false : ''
  }
  let values = initial
  let saved = false
  let leaving = false
  let retryReturn = false
  let snapshot = read()

  function read() {
    const { busy, errors, message, phase, stopped, validation } = write.getState()
    const dirty = !saved && form.fields.some(({ key }) => initial[key] !== values[key])
    const disabled = saved || busy || stopped || phase === 'conflict' || !form.url
    return { values, errors, message, validation, busy, dirty, saved, disabled, retryReturn, leaving }
  }

  function publish() {
    snapshot = read()
    for (const listener of listeners) listener()
  }

  function change(key: string, value: FormValue) {
    if (snapshot.disabled || !editable.some(field => field.key === key)) return
    values = { ...values, [key]: value }
    write.markDirty(key)
    publish()
  }

  async function submit() {
    if (snapshot.disabled) return
    const pending = write.runWrite(async signal => {
      const { response, data } = await request(form.url, { method: form.method, body: values, signal })
      // A server error for an immutable value belongs in the summary.
      // Disabled selects and checkboxes cannot receive keyboard focus.
      return { status: response.status, headers: response.headers, data: hostReply(response.status, data, editable) }
    })
    publish()
    const outcome = await pending
    if (outcome?.kind === 'ok') saved = true
    publish()
  }

  // Run once the dirty guard is gone. Only the authorized page hierarchy
  // supplies the destination, even if the result contains a redirect field.
  async function leave(router: Pick<Router, 'visit'>, language: Language) {
    if (!saved || leaving) return
    leaving = true
    publish()
    const fresh = await readAfterWrite(options => router.visit(form.back?.url || window.location.href, {
      ...options, replace: true,
    }))
    leaving = false
    retryReturn = !fresh
    publish()
    if (fresh && form.success) notify({ type: 'success', message: translate(language, form.success) })
  }

  return {
    getState: () => snapshot,
    change, submit, leave,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
        if (!listeners.size) {
          write.abort()
          snapshot = read()
        }
      }
    },
  }
}
