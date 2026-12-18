import type { Router } from '@inertiajs/core'

import type { FormField, FormValue, FormValues } from '../form/contract.ts'
import type { NavigationLink, ShellProps } from './contracts.ts'
import { notify } from './feedback.ts'
import { localized, translate, type Language } from './locale.ts'
import { panelRequest, type PanelRequestOptions } from './panelRequest.ts'
import { createWriteState, type WritePayload } from './writeState.ts'

export interface StandaloneForm {
  title: string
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

export function formBack(form: StandaloneForm, language: Language) {
  const back = form.back
  return back?.url ? { url: back.url, label: localized(language, back.title, back.titles) } : undefined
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

// Laravel JSON validation errors are arrays of messages keyed by input name.
// panelRequest accepts successful JSON or an empty 204/205.
function formReply(status: number, data: unknown, fields: FormField[]): WritePayload {
  if (status !== 422 && status !== 409) return {}
  const body = data as { message?: unknown, errors?: unknown } | undefined
  const message = typeof body?.message === 'string' && body.message.trim() ? body.message : undefined
  if (status === 409) return { message: message ?? 'The record changed. Reload the list.' }
  const raw = body?.errors
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return { message }
  const errors = Object.fromEntries(Object.entries(raw).flatMap(([key, value]) => {
    const messages = (Array.isArray(value) ? value : [value]).filter(text => typeof text === 'string' && text.trim())
    return messages.length ? [[key, messages.join(' ')]] : []
  }))
  // Laravel can also return the first field error as its top-level message.
  const inline = message && fields.some(field => errors[field.key] === message)
  return { errors, message: inline ? '' : message }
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
      return { status: response.status, headers: response.headers, data: formReply(response.status, data, form.fields) }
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
