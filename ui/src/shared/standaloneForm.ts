import type { Router } from '@inertiajs/core'

import type { FormField, FormProps, FormValue, FormValues } from '../form/contract.ts'
import type { Localized, NavigationLink, ShellProps } from './contracts.ts'
import { notify } from './feedback.ts'
import { hostReply } from './hostReply.ts'
import { translate, type Language } from './locale.ts'
import { panelRequest, type PanelRequestOptions } from './panelRequest.ts'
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
    fields: form.fields.map(field => ({ ...field, label: t(field.label) })),
    values: state.values, disabled: state.disabled,
    errors: Object.fromEntries(Object.entries(state.errors ?? {}).map(([key, error]) => [key, t(error)])),
  }
}

// Run after the editor's dirty guard has been removed. The return URL belongs
// to the authorized page hierarchy, never to the submitted draft or response.
export function leaveSavedForm(router: Pick<Router, 'visit'>, form: StandaloneForm, language: Language) {
  const success = form.success
  router.visit(form.back?.url || window.location.href, {
    replace: true,
    onSuccess: () => {
      if (success) notify({ type: 'success', message: translate(language, success) })
    },
  })
}

type Submit = (url: string, options: PanelRequestOptions) => Promise<{
  response: Pick<Response, 'status' | 'headers'>
  data?: unknown
}>

export function createStandaloneForm(form: StandaloneForm, request: Submit = panelRequest) {
  const write = createWriteState({ notifyOnOutcome: false })
  const listeners = new Set<() => void>()
  const initial = { ...form.values }
  // Send the complete flat request, including empty controls and host metadata.
  for (const field of form.fields) {
    if (!Object.hasOwn(initial, field.key)) initial[field.key] = field.kind === 'checkbox' ? false : ''
  }
  let values = initial
  let saved = false
  let snapshot = read()

  function read() {
    const { busy, errors, message, phase, stopped, validation } = write.getState()
    const dirty = !saved && form.fields.some(({ key }) => initial[key] !== values[key])
    const disabled = saved || busy || stopped || phase === 'conflict' || !form.url
    return { values, errors, message, validation, busy, dirty, saved, disabled }
  }

  function publish() {
    snapshot = read()
    for (const listener of listeners) listener()
  }

  function change(key: string, value: FormValue) {
    if (snapshot.disabled || !form.fields.some(field => field.key === key)) return
    values = { ...values, [key]: value }
    write.markDirty(key)
    publish()
  }

  async function submit() {
    if (snapshot.disabled) return
    const pending = write.runWrite(async signal => {
      const { response, data } = await request(form.url, { method: form.method, body: values, signal })
      return { status: response.status, headers: response.headers, data: hostReply(response.status, data, form.fields) }
    })
    publish()
    const outcome = await pending
    if (outcome?.kind === 'ok') saved = true
    publish()
  }

  return {
    getState: () => snapshot,
    change, submit,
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
