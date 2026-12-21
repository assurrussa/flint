import type { WizardAction, WizardProps } from '../form/wizard.ts'
import type { Field, FormProps, Values } from './contracts.ts'
import type { EditorState } from './editor.ts'
import { controlState, fieldEntry, omitWizardValue, writableValues } from './formRules.ts'
import { display } from './gridValue.ts'
import { localized, translate, type Language } from './locale.ts'
import type { FormSection } from './presentation.ts'
import { requestJSON } from './request.ts'

const review = '__review'
const changed = 'This draft has changed. Reopen the form.'
const unavailable = 'This choice is no longer available.'
const uncertain = 'The result could not be confirmed. Check the record before retrying.'
type Config = NonNullable<FormProps['wizard']>
type Pending = 'load' | 'check' | 'save'
type WizardState = {
  step: string
  revision?: string
  pending?: Pending
  notice?: string
  stopped?: boolean
}

interface Reply {
  step?: string
  revision?: string
  values?: Values
  unavailable?: string[]
  valid?: boolean
  choices?: FormProps['choices']
  message?: string
  errors?: Record<string, string>
  errorCodes?: Record<string, string>
}

export function wizardInitial(config: Config): WizardState {
  return { step: '', pending: config.draftUrl ? 'load' : undefined }
}

type Move = (action: WizardAction, key: string, sections: FormSection[]) => Promise<void>

function visibleSteps(sections: FormSection[], props: FormProps, afterSkip?: Values) {
  return sections.filter(section => section.fields.some(field =>
    !(afterSkip ? controlState(props, field, afterSkip) : field).concealed))
}

export function wizardView(props: FormProps, state: EditorState, sections: FormSection[], language: Language, move: Move) {
  const config = props.wizard
  const w = state.wizard
  if (!config || !w) return
  const t = (text: string) => translate(language, text)
  const shown = visibleSteps(sections, props)
  const steps = shown.map(section => ({
    key: section.key, title: section.label, optional: config.optional?.includes(section.key),
  }))
  steps.push({ key: review, title: t('Review'), optional: false })
  const step = steps.some(item => item.key === w.step) ? w.step : steps[0]!.key
  const controls: WizardProps = {
    steps, step, saveDraft: !!config.draftUrl, busy: state.busy || !!w.pending || w.stopped,
    onAction: action => move(action, step, sections),
    labels: { progress: t('Progress'), back: t('Back'), next: t('Next'), skip: t('Skip'), finish: t('Confirm'), saveDraft: t('Save draft') },
  }
  const summary = step !== review ? undefined : shown.flatMap(section => section.fields
    .filter(field => !field.inactive && field.read && !field.component)
    .map(field => {
      const value = fieldEntry(state.values, field.key)
      const choices = fieldEntry(state.wizardChoices, field.key) ?? fieldEntry(props.choices, field.key)
      const choice = choices?.find(item => item.value === String(value))
      const text = choice ? localized(language, choice.label, choice.labels) :
        choices || value == null || value === '' ? '—' : display(value, language, field.currency, undefined, field.kind)
      return { key: field.key, label: localized(language, field.label, field.labels), text }
    }))
  return {
    controls, step, summary,
    notice: w.pending === 'load' ? t('Loading draft…') : w.pending === 'save' ? t('Saving draft…') : w.notice && t(w.notice),
    advance: () => controls.onAction(step === review ? 'finish' : 'next'),
  }
}

export function wizardValues(props: FormProps, values: Values) {
  const filtered = { ...writableValues(props, values, values) }
  for (const field of props.resource.fields) {
    if (omitWizardValue(field, filtered[field.key])) delete filtered[field.key]
  }
  return filtered
}

interface WizardEditor {
  read: () => EditorState
  show: (patch: Partial<EditorState>, keepEdits?: Set<string>) => void
  clear: (field: Field) => void
  baseline: (values: Values, saved?: string[]) => void
  finish: () => Promise<void>
}

export function resourceWizard(props: FormProps, config: Config, editor: WizardEditor) {
  const { read, show } = editor
  const lifetime = new AbortController()
  let started = false
  const current = () => read().wizard!
  const patch = (values: Partial<WizardState>) => ({ ...current(), ...values })
  const fail = (message: string, stopped = false) => show({
    message, code: undefined, wizard: patch({ pending: undefined, notice: undefined, stopped }),
  })

  function reject(status: number, data: Reply, stop = false, before?: Values) {
    if (status === 422) {
      const errors = { ...data.errors }
      const errorCodes = { ...data.errorCodes }
      const newer = newerChoices(Object.keys(data.choices ?? {}), before, data.choices)
      for (const key of newer) {
        delete errors[key]
        delete errorCodes[key]
      }
      if (newer.size && !Object.keys(errors).length) {
        show({ wizardChoices: data.choices }, newer)
        return fail('The earlier selection could not be saved. Save your changes again.')
      }
      show({
        message: '', code: 'check_fields', errors, errorCodes,
        ...(data.choices && { wizardChoices: data.choices }),
        errorParams: {}, validation: read().validation + 1, wizard: patch({ pending: undefined, notice: undefined }),
      }, newer)
      return
    }
    fail(status === 409 ? changed : data.message ?? 'The operation could not be completed.', stop || status === 409 || status === 403)
  }

  async function load() {
    if (!config.draftUrl || started) return
    started = true
    const result = await requestJSON<Reply>(config.draftUrl, 'GET', undefined, {}, lifetime.signal).catch(() => undefined)
    if (lifetime.signal.aborted) return
    if (!result) return fail('Could not load the draft. Reopen the form.', true)
    const { response, data } = result
    if (!response.ok || !data.revision) return reject(response.status, data, true)
    acceptDraft(data)
  }

  // Re-read after a save, including when a delayed response looks successful.
  // A closed or newer draft never replaces the values in the open editor.
  async function inspect() {
    if (!config.draftUrl) return
    const result = await requestJSON<Reply>(config.draftUrl, 'GET', undefined, {}, lifetime.signal).catch(() => undefined)
    if (result?.response.ok && result.data.revision) return result.data
  }

  function newerChoices(keys: string[], before: Values | undefined, choices: Reply['choices']) {
    return new Set(keys.filter(key => {
      const value = fieldEntry(read().values, key)
      if (!before || value === fieldEntry(before, key)) return false
      if (value == null) return true
      const option = fieldEntry(choices, key)?.find(choice => choice.value === String(value))
      if (option) return !option.disabled
      // Remote lists are incomplete. The next request must validate the new ID.
      return !!(fieldEntry(props.choiceSearchUrls, key) || fieldEntry(props.treeChoiceUrls, key))
    }))
  }

  function acceptDraft(data: Reply, before?: Values) {
    const untouched = !before || read().values === before
    const missing = data.unavailable ?? []
    const newer = newerChoices(missing, before, data.choices)
    const rejected = missing.filter(key => !newer.has(key))
    // Only the authorized read can confirm which answers survived the save.
    editor.baseline(data.values ?? {}, before && config.draftFields)
    const wizard = { step: data.step ?? '', revision: data.revision }
    // A confirmed choice can be outside the initial result page. A newer
    // search selection need not be present in that earlier bounded list.
    const confirmed = Object.entries(data.choices ?? {}).filter(([key]) =>
      !missing.includes(key) && (!before || fieldEntry(before, key) === fieldEntry(read().values, key)))
    if (confirmed.length) show({ wizardChoices: Object.fromEntries(confirmed) })
    if (missing.length) {
      show({
        wizardChoices: Object.fromEntries(missing.map(key => [key, fieldEntry(data.choices, key) ?? []])),
        errors: Object.fromEntries(rejected.map(key => [key, unavailable])),
        code: rejected.length ? 'check_fields' : undefined,
        validation: read().validation + Number(rejected.length > 0),
        wizard,
      }, newer)
      if (rejected.length) return
    }
    const saved = untouched && !Object.keys(read().changed).length
    const notice = before ? (saved ? 'Draft saved.' : 'Earlier edits saved. You have unsaved changes.') : 'Draft restored.'
    show({ wizard: { ...wizard, notice: data.step ? notice : undefined } })
  }

  async function confirmSave(revision: string, before: Values) {
    const latest = await inspect()
    if (lifetime.signal.aborted) return
    if (!latest) return fail('Could not confirm the saved draft. Reopen the form.', true)
    if (!latest.step || latest.revision !== revision) return fail(changed, true)
    acceptDraft(latest, before)
  }

  async function unknownResult() {
    const latest = await inspect()
    if (lifetime.signal.aborted) return
    const closed = latest && !latest.step && latest.revision !== current().revision
    show({ message: closed ? 'This draft is closed. Check the list before creating another record.' : uncertain,
      code: 'unconfirmed_mutation', wizard: patch({ pending: undefined, notice: undefined, stopped: true }) })
  }

  function reveal(step: string) {
    if (step !== current().step) show({ wizard: patch({ step }) })
  }

  const move: Move = async (action, step, sections) => {
    if (read().busy || current().stopped || current().pending || lifetime.signal.aborted) return
    if (action === 'finish') {
      if (step === review) await editor.finish()
      return
    }
    if (action === 'skip') {
      const currentStep = sections.find(section => section.key === step)
      if (!config.optional?.includes(step) || !currentStep) return
      for (const field of currentStep.fields) editor.clear(field)
    }
    const before = read().values
    const shown = visibleSteps(sections, props, action === 'skip' ? before : undefined)
    const keys = [...shown.map(section => section.key), review]
    const pos = keys.indexOf(step)
    if (pos < 0) return
    const reset = { message: '', code: undefined, errors: {}, errorCodes: {}, errorParams: {} }
    if (action === 'back') {
      if (pos > 0) show({ ...reset, wizard: patch({ step: keys[pos - 1]!, notice: undefined }) })
      return
    }
    const saving = action === 'saveDraft'
    const url = saving ? config.draftUrl : config.checkUrl
    if (!url || (!saving && step === review)) return
    const input = wizardValues(props, before)
    const keysToSend = new Set(saving ? config.draftFields : shown.slice(0, pos + 1).flatMap(s => s.fields.map(f => f.key)))
    const values = Object.fromEntries(Object.entries(input).filter(([key]) => keysToSend.has(key)))
    show({ ...reset, wizard: patch({ pending: saving ? 'save' : 'check', notice: undefined }) })
    const body = { step, values, revision: saving ? current().revision : undefined }
    const result = await requestJSON<Reply>(url, 'POST', body, {}, lifetime.signal).catch(() => undefined)
    if (lifetime.signal.aborted) return
    if (saving && (!result || result.response.status >= 500 || result.response.ok && !result.data.revision)) {
      const latest = await inspect()
      if (lifetime.signal.aborted) return
      return fail('Could not confirm the saved draft. Reopen the form.', latest?.revision !== current().revision)
    }
    if (!result) return fail('Could not check the step. Try again.')
    const { response, data } = result
    if (!response.ok) return reject(response.status, data, false, saving ? before : undefined)
    if (saving) return confirmSave(data.revision!, before)
    if (!data.valid) return fail('Could not check the step. Try again.')
    show({ wizard: patch({ step: keys[pos + 1]!, pending: undefined }),
      ...(data.choices && { wizardChoices: data.choices }) })
  }
  return { load, move, reveal, unknownResult, cancel: () => lifetime.abort() }
}
