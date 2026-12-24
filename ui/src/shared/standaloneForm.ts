import type { Router } from '@inertiajs/core'

import type { SelectionField as FormField, SelectionFormProps as FormProps, FormValue, SelectionValues as FormValues } from '../form/contract.ts'
import type { formControls } from '../form/contract.ts'
import type { Localized, NavigationLink, ShellProps } from './contracts.ts'
import type { Assistant, TranslationTarget } from './assistant.ts'
import { pendingTag, pendingTagLabel } from './choiceSearch.ts'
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
  assistantDrafts?: { tool: Assistant['tools'][number], record: string, target: string }[]
}

// Only the create-on-save selector can accept a draft without a server write.
// Keep the user's existing selection and use host IDs for known options.
export function suggestedTags(text: string, field: FormField, current: string[]) {
  if (field.tagCreate?.mode !== 'save') return
  const clean = (v: string) => v.trim().replace(/\s+/gu, ' ').toLowerCase()
  const catalog = new Map(field.choices?.map(c => [clean(c.label), c.value]))
  const labels = new Set(current.map(id => clean(pendingTagLabel(id))))
  const ids = new Set(current)
  for (const part of text.split(',')) {
    const name = part.trim()
    if (!name || /\p{Cc}/u.test(name) || Array.from(name).length > 100) return
    const key = clean(name)
    if (!labels.has(key)) ids.add(catalog.get(key) ?? pendingTag(name).value)
    if (field.maxItems && ids.size > field.maxItems) return
    labels.add(key)
  }
  return ids.size > current.length ? [...ids] : undefined
}

export function standaloneDrafts({ assistant: config, assistantDrafts, form }: StandaloneFormProps,
  state: { disabled: boolean, values: FormValues }, change: (key: string, value: string | string[]) => void) {
  if (!config || !assistantDrafts || state.disabled) return []
  return assistantDrafts.flatMap(({ record, tool, target }) => {
    const index = config.tools.findIndex(t => t.resource === tool.resource && t.field === tool.field &&
      t.task === tool.task && !t.canApply && !t.locales?.length)
    const field = form.fields.find(f => f.key === target && !f.readOnly)
    const current = state.values[target]
    if (index < 0 || !field || !record) return []
    const tags = tool.task === 'suggest-tags'
    if (tags ? field.tagCreate?.mode !== 'save' || !Array.isArray(current) || field.kind !== 'multiselect'
      : field.kind !== 'text' && field.kind !== 'textarea') return []
    const merge = (value: string) => suggestedTags(value, field, Array.isArray(current) ? current : [])
    const editor: TranslationTarget = {
      config, index, record, locale: '', sourceLocale: '',
      key: JSON.stringify([config, tool, record, target, current, state.values[tool.field], form.values.revision]),
      action: tags ? 'Suggest tags' : tool.task === 'summarize' ? 'Suggest summary' : tool.task,
      draftLabel: tags ? 'Suggested tags (comma-separated)' : tool.task === 'summarize' ? 'Summary draft' : field.label,
      validTags: tags ? text => !!merge(text) : undefined,
    }
    return [{ target: editor, maxLength: field.maxLength, accept(text: string) {
      const next = tags ? merge(text) : text
      if (next !== undefined) change(target, next)
    } }]
  })
}

// The embedded adapter translates presentation text. Application values,
// field names and select choices stay exactly as supplied by the host.
export function formProps(form: StandaloneForm, state: Omit<FormProps, 'fields'>, t: (text: string) => string): FormProps {
  return {
    fields: form.fields.map(field => ({ ...field, label: t(field.label), placeholder: field.placeholder && t(field.placeholder), tooltip: field.tooltip && t(field.tooltip), hint: field.hint && t(field.hint) })),
    values: state.values, disabled: state.disabled, translateLimit: t,
    errors: Object.fromEntries(Object.entries(state.errors ?? {}).map(([key, error]) => [key, t(error)])),
  }
}

type Submit = (url: string, options: PanelRequestOptions) => Promise<{
  response: Pick<Response, 'status' | 'headers'>
  data?: unknown
}>

export function standaloneChoices(field: ReturnType<typeof formControls>[number]) {
  return {
    id: field.id, label: field.label, multiple: true, choices: Array.from(field.options), maxItems: field.maxItems,
    listOnly: !field.choiceMode || field.choiceMode === 'list', source: field.searchUrl,
    placeholder: field.placeholder, tagCreate: field.tagCreate, disabled: field.attrs.disabled,
    errorId: field.error ? field.id + '-error' : undefined,
  }
}

export function createStandaloneForm(form: StandaloneForm, request: Submit = panelRequest) {
  const write = createWriteState({ notifyOnOutcome: false })
  const listeners = new Set<() => void>()
  const editable = form.fields.filter(field => !field.readOnly)
  const initial = { ...form.values }
  // Preserve every scalar control and host metadata. An untouched, empty
  // multiselect leaves an existing endpoint's request unchanged. Clearing
  // a previously populated selection always sends an explicit empty array.
  for (const field of form.fields) {
    if (!Object.hasOwn(initial, field.key)) {
      initial[field.key] = field.kind === 'checkbox'
        ? false
        : field.kind === 'multiselect' || field.kind === 'tags'
          ? []
          : field.kind === 'keyvalue'
            ? {}
            : ''
    }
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

  function change(key: string, value: FormValue | string[] | Record<string, string>) {
    const field = editable.find(item => item.key === key)
    if (snapshot.disabled || !field) return
    const valid = field.kind === 'multiselect' || field.kind === 'tags'
      ? Array.isArray(value)
      : field.kind === 'keyvalue'
        ? typeof value === 'object' && value !== null && !Array.isArray(value)
        : typeof value === 'string' || typeof value === 'boolean'
    if (!valid) return
    values = { ...values, [key]: value }
    write.markDirty(key)
    publish()
  }

  async function submit() {
    if (snapshot.disabled) return
    const pending = write.runWrite(async signal => {
      const body = { ...values }
      for (const field of form.fields) {
        const current = body[field.key]
        if (field.kind === 'multiselect' && Array.isArray(current) && !current.length && current === initial[field.key]) delete body[field.key]
      }
      const { response, data } = await request(form.url, { method: form.method, body, signal })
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
