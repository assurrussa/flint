import type { HttpResponseHeaders, Page, Router } from '@inertiajs/core'
import type { EditorValue, Field, FieldValue, FailureDetails, FormProps, ListProps, PivotMap, RecordData, Repeater, SectionResult, Values } from './contracts.ts'
import { createReactiveForm, moveErrors, type Draft, type FormChanges, type RowAction } from './reactiveForm.ts'
import { csrfOperation, laravelCSRFRejected } from './csrf.ts'
import { fieldEntry, writableValues } from './formRules.ts'
import { slugDefaults } from './slug.ts'
import { confirmDiscard, guardEditor } from './editorGuard.ts'
import { beginProgress, notifyServer, readNotification } from './feedback.ts'
import { confirmRecordRemoval } from './list.ts'
import { currentLocale, feedbackMessage, localizedError, translate, type Language, type Parameters } from './locale.ts'
import { rejectionNotice, requestJSON } from './request.ts'
import { panelRequest } from './panelRequest.ts'
import { visitStarted } from './visit.ts'
import {
  completeSections, reconcileSections, resolveSectionConflict, sectionChanges, sectionDraft,
  sectionErrors, sectionProblem, wholeFormBlocked, type SectionDraft,
} from './sectionEditor.ts'
import type { MediaProcessingStatus, UploadStatus } from './tusUpload.ts'

import { resourceWizard, wizardInitial, wizardValues } from './wizard.ts'

type Mutation = 'save' | 'delete'

interface Conflict {
  operation: Mutation
  record: RecordData
  reopen: boolean
}

export interface EditorState {
  wizard?: ReturnType<typeof wizardInitial>
  wizardChoices?: FormProps['choices']
  section?: SectionDraft
  draft?: Draft
  files: Record<string, File>
  tus: Record<string, UploadStatus>
  savedProcessing: Record<string, MediaProcessingStatus>
  values: Values
  changed: Values
  pivotValues: PivotMap
  changedPivot: PivotMap
  errors: Record<string, string>
  message: string
  code?: string
  params?: Parameters
  errorCodes: Record<string, string>
  errorParams: Record<string, Parameters>
  busy: boolean
  conflict?: Conflict
  validation: number
  validationSection?: string
}

interface Result extends FailureDetails {
  choices?: FormProps['choices']
  saved?: boolean
  notification?: unknown
  location?: string
  message?: string
  code?: string
  params?: Parameters
  errorCodes?: Record<string, string>
  errorParams?: Record<string, Parameters>
  errors?: Record<string, string>
  record?: RecordData
}

export function formFields({ mode, resource, fileProcessing }: FormProps, showSavedFiles = false) {
  return resource.fields.filter(field => mode === 'create' ? field.create
    : field.update || showSavedFiles && field.read && !!field.upload && !!fileProcessing?.[field.key])
}

export function formBreadcrumbs({ breadcrumbs, backUrl, resource }: FormProps, onSuccess: (page: Page) => void) {
  if (!backUrl) return breadcrumbs
  return breadcrumbs?.map(crumb => crumb.url === resource.url ? { ...crumb, url: backUrl, onSuccess } : crumb)
}

export function changedValues(initial: Values, edited: Values) {
  return Object.fromEntries(
    Object.entries(edited).filter(([key, value]) => !sameValue(initial[key], value)),
  )
}

function sameValue(before: EditorValue | undefined, after: EditorValue) {
  if (Array.isArray(before) && Array.isArray(after)) {
    if (before.length !== after.length) return false
    if (before.every(item => typeof item !== 'object' || item === null) &&
      after.every(item => typeof item !== 'object' || item === null)) {
      return before.every((key, index) => Object.is(key, after[index]))
    }
    return JSON.stringify(before) === JSON.stringify(after)
  }
  if (before && after && typeof before === 'object' && typeof after === 'object') {
    return JSON.stringify(before) === JSON.stringify(after)
  }
  return Object.is(before, after)
}

export function hasRecordChanges(mode: FormProps['mode'], changed: Values, files?: Record<string, File>) {
  return mode === 'create' || Object.keys(changed).length > 0 || !!files && Object.keys(files).length > 0
}

export function editorHasChanges(mode: FormProps['mode'], state: EditorState) {
  return !!state.draft?.dirty || hasRecordChanges(mode, state.changed, state.files) ||
    Object.keys(state.tus).length > 0 || Object.keys(state.changedPivot).length > 0
}

export function editorUploadsReady(state: EditorState) {
  return !state.draft?.pending && !state.draft?.failed && Object.values(state.tus).every(upload => upload.step === 'ready')
}

export type FileRemoval = 'available' | 'staged'

export function formPayload(values: Values, revision?: string, files?: Record<string, File>, uploads?: Record<string, string>, processFiles?: string[], draft?: FormChanges, pivotValues?: PivotMap) {
  const mutation = {
    values, revision, ...draft,
    ...(uploads && Object.keys(uploads).length > 0 ? { uploads } : {}),
    ...(pivotValues && Object.keys(pivotValues).length > 0 ? { pivotValues } : {}),
  }
  if (!files || Object.keys(files).length === 0) return mutation
  const form = new FormData()
  form.append('mutation', JSON.stringify(mutation))
  for (const [key, file] of Object.entries(files)) form.append('files[' + key + ']', file)
  const choices = processFiles?.filter(key => Object.hasOwn(files, key))
  if (choices?.length) form.append('processFiles', JSON.stringify(choices))
  return form
}

function validationMessage(language: Language, count: number) {
  return translate(language, count === 0 ? 'Check the submitted fields.'
    : count === 1 ? 'Check the highlighted field.' : 'Check the highlighted fields ({count}).', { count })
}

export function editorMessage(language: Language, state: EditorState) {
  if (state.wizard?.stopped && state.message) return translate(language, state.message)
  if (state.section?.stopped) return translate(language, state.section.stopped)
  if (state.section?.stale) return translate(language, 'Other fields changed. Reopen the record before saving the whole form.')
  const formError = localizedError(language, state.errors._form, state.errorCodes._form, state.errorParams._form)
    || state.draft?.problems._form
  if (formError && (!state.code || state.code === 'check_fields')) return translate(language, formError)
  if (state.code === 'check_fields') {
    return validationMessage(language, Object.keys({ ...state.errors, ...state.draft?.problems }).length)
  }
  return translate(language, localizedError(language, state.message, state.code, state.params))
}

export function focusInvalidEditorField(form: HTMLFormElement, sectionKey?: string) {
  const group = sectionKey && form.querySelector<HTMLElement>('[data-section-key="' + CSS.escape(sectionKey) + '"]')
    ?.closest<HTMLElement>('.flint-field-group')
  const scope = group || form
  for (const field of Array.from(scope.querySelectorAll<HTMLElement>('[data-field-invalid]'))) {
    // Another tab, a hidden conditional field or a nested editor may have
    // an older error. Never focus it in response to the current submission.
    if (field.closest('form') !== form || field.closest('[hidden]') || field.style.display === 'none') continue
    field.closest('details')?.setAttribute('open', '')
    const control = field.querySelector<HTMLLabelElement>('label')?.control
      ?? field.querySelector<HTMLElement>('[role="textbox"][contenteditable="true"], [aria-invalid="true"]')
    if (control && !control.matches(':disabled')) {
      control.focus()
      if (form.ownerDocument.activeElement === control) return
    }
    const error = field.matches('.flint-field-error') ? field : field.querySelector<HTMLElement>('.flint-field-error')
    if (error) {
      error.tabIndex = -1
      error.focus()
      if (form.ownerDocument.activeElement === error) return
    }
  }
  scope.querySelector<HTMLElement>('[data-validation-summary]')?.focus()
}

export async function mutate(url: string, method: string, values: Values, revision?: string) {
  return requestJSON<Result>(url, method, { values, revision })
}

type FormRouter = Pick<Router, 'visit'>
type FormReply = { status: number, data: Result, page?: Page, ssoUnavailable?: boolean, vetoed?: boolean }
const ssoNotice = 'SSO verification is temporarily unavailable. Your changes were not saved. Try again.'

function ssoRejected(status: number, reason?: string | null) {
  return status === 503 && reason === 'sso-unavailable'
}
type FormFlash = Result & { formId?: string, success?: boolean }
type FormRequest = {
  url: string
  method: 'post' | 'patch' | 'delete'
  values: Values
  pivotValues?: PivotMap
  draft?: FormChanges
  revision?: string
  files?: Record<string, File>
  uploads?: Record<string, string>
  processFiles?: string[]
  ownsPage: () => boolean
  beforeUpdate: () => void
}
type FormAttempt = { reply?: FormReply, exception?: { status: number, headers: HttpResponseHeaders } }

async function visitForm(router: FormRouter, form: FormRequest) {
  const formId = Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('')
  const csrf = csrfOperation(form.url, form.method)
  const finish = beginProgress()
  try {
    const recover = (attempt: FormAttempt) => attempt.exception && csrf.recover(
      attempt.exception.status,
      name => attempt.exception?.headers[name.toLowerCase()],
      form.ownsPage,
    )
    let attempt = await visitFormOnce(router, form, formId, csrf.headers)
    const refreshed = recover(attempt)
    if (refreshed) {
      attempt = await visitFormOnce(router, form, formId, refreshed)
      recover(attempt)
    }
    return attempt.reply
  } finally {
    finish()
  }
}

function visitFormOnce(router: FormRouter, form: FormRequest, formId: string, headers: Record<string, string>) {
  return new Promise<FormAttempt>(resolve => {
    let reply: FormReply | undefined
    let exception: FormAttempt['exception']
    let flash: Page['flash'] | undefined
    function receive(result?: Page['flash']) {
      const form = result?.flintForm as FormFlash | undefined
      if (!form || form.formId !== formId) return
      const data: Result = { ...form, notification: result?.notification }
      if (form.success === true) reply = { status: 200, data }
      else if (form.code === 'check_fields') reply = { status: 422, data }
      else if (form.code === 'record_changed' && form.record) reply = { status: 409, data }
    }
    const started = visitStarted(onStart => router.visit(form.url, {
      onStart,
      method: form.method,
      data: formPayload(form.values, form.revision, form.files, form.uploads, form.processFiles, form.draft, form.pivotValues),
      headers: {
        'X-Flint-Form': '1', 'X-Flint-Form-Id': formId,
        'X-Flint-Locale': currentLocale.getState().language,
        ...headers,
      },
      preserveState: true,
      preserveScroll: page => (page.flash?.flintForm as FormFlash | undefined)?.success !== true,
      onBeforeUpdate: form.beforeUpdate,
      onFlash: result => { flash = result },
      onError: () => receive(flash),
      onSuccess: page => {
        receive(page.flash)
        if (reply?.status === 200) reply.page = page
      },
      onHttpException: response => {
        const page = response.data as { props?: { error?: FailureDetails }, flash?: Page['flash'] } | null
        if (response.status >= 400) {
          // A redirect's destination can fail after the mutation has committed.
          exception = { status: response.status, headers: response.headers }
          const hostCSRFRejected = laravelCSRFRejected(response.status, name => response.headers[name.toLowerCase()])
          const csrfRejected = hostCSRFRejected || (response.status === 419 && response.headers['x-flint-csrf-mismatch'] === '1') ||
            ([401, 419].includes(response.status) && response.headers['x-flint-csrf-recovery'] === 'session-changed')
          const rejected = csrfRejected || (response.status < 500 && response.headers['x-flint-form-rejected'] === '1')
          const ssoUnavailable = ssoRejected(response.status, response.headers['x-flint-auth-rejected'])
          reply = { status: rejected || ssoUnavailable ? response.status : 0, ssoUnavailable, data: {
            requestId: page?.props?.error?.requestId ?? response.headers['x-request-id'],
            diagnostic: page?.flash?.flintDiagnostic as FailureDetails['diagnostic'],
            notification: hostCSRFRejected ? rejectionNotice(response.status, new Headers(response.headers)) : page?.flash?.notification,
          } }
        }
        return false
      },
      onNetworkError: () => false,
      onFinish: () => resolve({ reply, exception }),
    }))
    if (!started) resolve({ reply: { status: 0, data: {}, vetoed: true } })
  })
}

export interface NestedEditor {
  saved(): void
  dismiss(): void
}

function clonePivotMap(source?: PivotMap): PivotMap {
  if (!source) return {}
  const out: PivotMap = {}
  for (const [fieldKey, rows] of Object.entries(source)) {
    const clonedRows: Record<string, Record<string, FieldValue>> = {}
    for (const [id, vals] of Object.entries(rows)) {
      clonedRows[id] = { ...vals }
    }
    out[fieldKey] = clonedRows
  }
  return out
}

export function createEditor(props: FormProps, navigate: (location: string) => void, router?: Pick<Router, 'visit' | 'on'>, nested?: NestedEditor) {
  const initial: Values = { ...(props.mode === 'create' ? props.initialValues : undefined), ...props.record?.values }
  let baseRevision = props.record?.revision
  let baseSnapshot = props.record?.snapshot
  const fields = formFields(props)
  // A fresh token cannot safely authorize replacement of a stale collection.
  const reopen = baseSnapshot !== undefined || fields.some(field => field.relationMany) || !!props.reactive?.repeaters?.length
  if (props.mode === 'create') {
    for (const field of fields) {
      if (field.kind === 'boolean' && !field.nullable && !Object.hasOwn(initial, field.key)) initial[field.key] = false
    }
  }

  let edited: Values = {}
  const initialPivot: PivotMap = clonePivotMap(props.record?.pivotValues)
  let editedPivot: PivotMap = {}
  let state: EditorState = {
    files: {}, tus: {}, savedProcessing: {}, values: { ...initial }, changed: {},
    pivotValues: clonePivotMap(initialPivot), changedPivot: {},
    errors: {}, errorCodes: {}, errorParams: {}, message: '', busy: false, validation: 0,
  }
  const wizard = props.wizard && resourceWizard(props, props.wizard, {
    read: () => state, show,
    clear: ({ key, kind, nullable }) => {
      if (state.values[key] != null) set(key, kind === 'boolean' && !nullable ? false : null)
    },
    baseline: (values, saved) => {
      // Keep omitted local answers as edits, even if they came from an earlier draft.
      for (const key of saved ?? []) {
        if (!Object.hasOwn(values, key) && Object.hasOwn(initial, key)) {
          if (!Object.hasOwn(edited, key)) edited[key] = initial[key]!
          delete initial[key]
        }
      }
      Object.assign(initial, values)
      show(draftValues())
    },
    finish: () => submit('save'),
  })
  if (props.wizard) state.wizard = wizardInitial(props.wizard)
  if (!nested && props.mode === 'edit' && props.submitUrl && props.sectionState) {
    state.section = sectionDraft(props.sectionState)
  }
  let sending: { controller: AbortController, touched: Set<string> } | undefined
  const form = props.reactive && createReactiveForm(props, props.reactive, () => state.values, draft => {
    const resolved = !draft.pending && !draft.failed && !Object.keys(draft.problems).length
      && !Object.keys(state.errors).length && state.code === 'check_fields'
    show({ draft, ...(resolved && { code: undefined, message: '' }) })
  }, record => show({ conflict: { operation: 'save', record, reopen } }))
  // A manual edit (including clearing the field) always owns the draft.
  // Existing records and host-provided initial addresses never follow a rename.
  const automatic = props.mode === 'create' ? fields.filter(field => field.slug && !initial[field.key]) : []
  function applySlugDefaults() {
    if (automatic.length) state.values = slugDefaults(automatic, state.values, edited, state.draft?.slugSuggestions)
  }
  if (form) {
    state.draft = form.getState()
    applySlugDefaults()
  }
  let confirming = false
  let committed = false
  let releaseGuard: (() => void) | undefined
  const subscribers = new Set<() => void>()
  let savedWatch: AbortController | undefined
  const uploads = new Map<string, { file: File, controller: AbortController, processing: boolean }>()
  const multipartProcessing = new Set<string>()

  function shouldGuardExit() {
    // Empty create forms may be submitted, but have no draft to discard.
    if (committed) return false
    if (editorHasChanges('edit', state)) return true
    // A hidden section field retains its draft even when excluded from the save payload.
    return !!state.section && !!(state.section.pending || state.section.conflicts.size || Object.keys(changedValues(initial, edited)).length)
  }

  function syncGuard() {
    if (router?.on && subscribers.size && shouldGuardExit()) {
      releaseGuard ??= guardEditor(router)
    } else {
      releaseGuard?.()
      releaseGuard = undefined
    }
  }

  function show(patch: Partial<EditorState>, keepEdits?: Set<string>) {
    if (wizard && patch.wizardChoices) {
      for (const [key, choices] of Object.entries(patch.wizardChoices)) {
        // Refresh revoked labels even when the reply predates a local edit.
        if (keepEdits?.has(key)) continue
        const value = fieldEntry(state.values, key)
        if (value != null && !choices.some(item => !item.disabled && item.value === String(value))) {
          edited = { ...edited, [key]: null }
        }
      }
      patch = { ...patch, ...draftValues(), wizardChoices: { ...state.wizardChoices, ...patch.wizardChoices } }
    }
    state = { ...state, ...patch }
    if (patch.values || patch.draft) applySlugDefaults()
    syncGuard()
    for (const subscriber of subscribers) subscriber()
  }

  function clearError(key: string) {
    if (!Object.hasOwn(state.errors, key)) return
    const isPivotError = key.includes('.') && fields.some(f => !!f.pivotFields?.length && key.startsWith(f.key + '.'))
    if (!wizard && !form && !state.section && !isPivotError && !fields.some(f => f.key === key && f.precognitive)) return
    const errors = { ...state.errors }
    const errorCodes = { ...state.errorCodes }
    const errorParams = { ...state.errorParams }
    delete errors[key]
    delete errorCodes[key]
    delete errorParams[key]
    const resolved = !Object.keys(errors).length && state.code === 'check_fields'
    show({ errors, errorCodes, errorParams, ...(resolved && { code: undefined, message: '' }) })
  }

  function draftValues() {
    const values = { ...initial, ...edited }
    return { values, changed: writableValues(props, values, changedValues(initial, edited)) }
  }

  const checks = new Map<string, AbortController>()

  function cancelValidation(key?: string) {
    for (const [name, controller] of checks) {
      if (key !== undefined && key !== name) continue
      controller.abort()
      checks.delete(name)
    }
  }

  function fieldSection(key: string) {
    const sections = state.section?.base.sections
    return sections && Object.values(sections).find(group => Object.hasOwn(group.values, key))
  }

  async function validateField(key: string) {
    const field = fields.find(item => item.key === key)
    if (!field?.precognitive || !props.submitUrl || nested || state.busy || state.conflict ||
        !(props.mode === 'create' ? field.create : field.update) || !Object.hasOwn(edited, key)) return
    const owner = fieldSection(key)
    const draft = state.section
    if (draft?.stopped || (owner && (draft?.pending === owner.key || draft?.conflicts.has(owner.key)))) return
    cancelValidation(key)
    const controller = new AbortController()
    checks.set(key, controller)
    try {
      const url = new URL(props.submitUrl, window.location.href)
      url.searchParams.set('field', key)
      const { response, data } = await panelRequest<{ errors?: { value?: string[] } }>(url.href, {
        method: props.mode === 'create' ? 'POST' : 'PATCH',
        body: { value: state.values[key] }, signal: controller.signal, precognition: ['value'],
      })
      if (controller.signal.aborted || state.busy || state.conflict || state.section?.stopped ||
          (owner && state.section?.conflicts.has(owner.key))) return
      const error = data?.errors?.value?.[0]
      if (response.status === 422 && typeof error === 'string') {
        show({ errors: { ...state.errors, [key]: error } })
      } else if (response.status === 204 && response.headers.get('Precognition-Success') === 'true') {
        clearError(key)
      }
    } catch {
      // An unavailable hint must not block the authoritative save.
    } finally {
      if (checks.get(key) === controller) checks.delete(key)
    }
  }

  function set(key: string, value: EditorValue) {
    if (state.wizard && (state.busy || state.wizard.pending === 'load' || state.wizard.pending === 'check')) return
    if (state.wizard?.notice) show({ wizard: { ...state.wizard, notice: undefined } })
    cancelValidation(key)
    const owner = fieldSection(key)
    if (owner?.relations && state.values[key] !== value) {
      for (const [dependent, drivers] of Object.entries(owner.relations)) {
        if (drivers.includes(key)) {
          edited[dependent] = null
          sending?.touched.add(dependent)
          clearError(dependent)
        }
      }
    }
    // A new HTML control displays an absent value as null. Undo must
    // restore omission, including for a non-nullable string column.
    if (value === null && !Object.hasOwn(initial, key) && fields.some(field => field.key === key && field.kind === 'html')) {
      delete edited[key]
    } else {
      edited = { ...edited, [key]: value }
    }
    sending?.touched.add(key)
    let section = state.section
    if (section?.notices.size) {
      if (owner) {
        const notices = new Map(section.notices)
        notices.delete(owner.key)
        section = { ...section, notices }
      }
    }
    clearError(key)
    for (const field of automatic) {
      if (field.slug?.sources.includes(key) && !Object.hasOwn(edited, field.key)) clearError(field.key)
    }
    let pivotPatch: { pivotValues: PivotMap, changedPivot: PivotMap } | undefined
    if (Array.isArray(value) && fields.some(f => f.key === key && f.relationMany && f.pivotFields?.length)) {
      const selectedIds = new Set(value.map(String))
      if (editedPivot[key]) {
        const nextFieldPivot = Object.fromEntries(Object.entries(editedPivot[key]).filter(([id]) => selectedIds.has(id)))
        editedPivot = { ...editedPivot, [key]: nextFieldPivot }
      }
      pivotPatch = pivotState(selectedIds, key)
    }
    show({ ...draftValues(), ...pivotPatch, section })
    form?.changed(key)
  }

  function pivotState(limitIds?: Set<string>, limitField?: string) {
    const merged: PivotMap = {}
    const changed: PivotMap = {}
    const fieldKeys = new Set([...Object.keys(initialPivot), ...Object.keys(editedPivot)])
    for (const fk of fieldKeys) {
      const currentVal = fk === limitField ? undefined : state.values[fk]
      const activeIds = fk === limitField && limitIds ? limitIds
        : Array.isArray(currentVal) ? new Set(currentVal.map(String)) : undefined
      const baseRows = initialPivot[fk] ?? {}
      const editRows = editedPivot[fk] ?? {}
      const ids = new Set([...Object.keys(baseRows), ...Object.keys(editRows)])
      for (const id of ids) {
        if (activeIds && !activeIds.has(id)) continue
        const base = baseRows[id] ?? {}
        const edit = editRows[id] ?? {}
        const row: Record<string, FieldValue> = { ...base, ...edit }
        if (Object.keys(row).length > 0) {
          merged[fk] ??= {}
          merged[fk][id] = row
        }
        const diff: Record<string, FieldValue> = {}
        for (const [pk, pv] of Object.entries(edit)) {
          if (!Object.is(base[pk], pv)) diff[pk] = pv
        }
        if (Object.keys(diff).length > 0) {
          changed[fk] ??= {}
          changed[fk][id] = diff
        }
      }
    }
    return { pivotValues: merged, changedPivot: changed }
  }

  function setPivot(fieldKey: string, itemId: string, pivotKey: string, value: FieldValue) {
    if (state.busy) return
    const nextField = { ...(editedPivot[fieldKey] ?? {}) }
    nextField[itemId] = { ...(nextField[itemId] ?? {}), [pivotKey]: value }
    editedPivot = { ...editedPivot, [fieldKey]: nextField }
    clearError(fieldKey + '.' + itemId + '.' + pivotKey)
    show(pivotState())
  }

  function changeRows(group: Repeater, index: number, action: RowAction, targetIndex?: number) {
    const before = state.draft?.rows[group.key]
    if (!form || !before || state.busy) return
    form.changeRows(group, index, action, targetIndex)
    clearError(group.key)
    const after = form.getState().rows[group.key]
    show({
      errors: moveErrors(state.errors, group.key, before, after),
      errorCodes: moveErrors(state.errorCodes, group.key, before, after),
      errorParams: moveErrors(state.errorParams, group.key, before, after),
    })
  }

  function setRow(group: Repeater, uid: string, key: string, value: EditorValue) {
    if (!form || state.busy) return
    const index = form.getState().rows[group.key].findIndex(row => row.uid === uid)
    if (index < 0) return
    clearError(group.key + '.' + index + '.' + key)
    form.set(group, uid, key, value)
  }

  function fileRemovalState(field: Field): FileRemoval | undefined {
    const original = initial[field.key]
    if (!field.upload || !field.update || field.required || props.mode !== 'edit' || !baseRevision ||
        typeof original !== 'string' || !original || state.files[field.key] || state.tus[field.key]) return
    return state.changed[field.key] === null ? 'staged' : 'available'
  }

  function toggleFileRemoval(field: Field) {
    const removal = fileRemovalState(field)
    if (removal) set(field.key, removal === 'staged' ? initial[field.key] ?? null : null)
  }

  function setFile(key: string, value?: File, processing = false) {
    const field = fields.find(field => field.key === key)?.upload
    if (field?.mode === 'tus') {
      uploads.get(key)?.controller.abort()
      uploads.delete(key)
      const tus = { ...state.tus }
      if (!value) {
        delete tus[key]
        show({ tus })
        return
      }
      const config = props.tusUploads?.[key]
      if (!config || !props.submitUrl) return
      if (state.changed[key] === null) set(key, initial[key] ?? null)
      const controller = new AbortController()
      uploads.set(key, { file: value, controller, processing })
      const update = (status: UploadStatus) => {
        if (!controller.signal.aborted) show({ tus: { ...state.tus, [key]: status } })
      }
      update({ name: value.name, step: 'uploading', percent: 0 })
      if (value.size <= 0 || value.size > field.maxBytes) {
        update({ name: value.name, step: 'failed', percent: 0 })
        return
      }
      void import('./tusUpload.ts').then(({ uploadTus, watchMediaProcessing }) => {
        if (controller.signal.aborted) return
        return uploadTus(value, props.submitUrl + '#' + key, config, controller.signal, update, processing).then(
          receipt => {
            const ready: UploadStatus = { name: value.name, step: 'ready', percent: 100, receipt }
            update(ready)
            if ((processing || config.processingRequired) && config.processingMetadata) void watchMediaProcessing(config, controller.signal,
              status => update({ ...ready, processing: status }), receipt)
          },
        )
      }).catch(() => {
        if (!controller.signal.aborted) update({ name: value.name, step: 'failed', percent: state.tus[key]?.percent ?? 0 })
      })
      return
    }
    const files = { ...state.files }
    if (value) {
      if (state.changed[key] === null) set(key, initial[key] ?? null)
      files[key] = value
    } else delete files[key]
    if (value && processing && field?.processingMode === 'manual') multipartProcessing.add(key)
    else multipartProcessing.delete(key)
    show({ files })
  }

  function retryFile(key: string) {
    const previous = uploads.get(key)
    if (previous) setFile(key, previous.file, previous.processing)
  }

  function setSavedProcessing(key: string, status: MediaProcessingStatus) {
    show({ savedProcessing: { ...state.savedProcessing, [key]: status } })
  }

  async function retrySavedProcessing(key: string) {
    const config = props.fileProcessing?.[key]
    const previous = state.savedProcessing[key]
    const signal = savedWatch?.signal
    if (!config?.retryUrl || previous?.state !== 'failed' || !previous.retryable || !signal || signal.aborted ||
        state.busy || state.files[key] || state.tus[key] || state.changed[key] === null) return
    setSavedProcessing(key, { state: 'pending' })
    const result = await requestJSON(config.retryUrl, 'POST', {}).catch(() => undefined)
    if (signal.aborted) return
    const status = result?.response.status
    if (status !== 202) {
      setSavedProcessing(key, previous)
      if (status !== 409) {
        notifyServer(rejectionNotice(status ?? 0, result?.response.headers))
        return
      }
    }
    void import('./tusUpload.ts').then(({ watchMediaProcessing }) => {
      if (!signal.aborted) return watchMediaProcessing({ ...config, live: props.tusUploads?.[key]?.live }, signal,
        status => setSavedProcessing(key, status))
    })
  }

  function pendingUpload(key: string) {
    const pending = props.tusUploads?.[key]?.pending
    if (props.mode !== 'edit' || !props.submitUrl || state.tus[key] || !pending?.receipt || !pending.name) return
    if (Date.parse(pending.expiresAt) > Date.now()) return pending
  }

  function adoptPendingUpload(key: string) {
    if (state.busy) return
    const pending = pendingUpload(key)
    if (!pending) {
      show({}) // The expiry may have passed since the form was opened.
      return
    }
    if (state.changed[key] === null) set(key, initial[key] ?? null)
    show({ tus: { ...state.tus, [key]: { name: pending.name, receipt: pending.receipt, step: 'ready', percent: 100 } } })
  }

  function correctEmptyPage(page: Page) {
    if (!props.backUrl || page.component !== 'Flint/Resources/Index') return
    const { resource, gridPager } = page.props as Partial<ListProps>
    if (resource?.url !== props.resource.url || !gridPager?.refresh) return
    // The previous page can vanish after a deletion or an edit that no longer matches the filter.
    router?.visit(gridPager.refresh, { replace: true })
  }

  function visitDestination(destination: string) {
    if (router && destination === props.backUrl) router.visit(destination, { onSuccess: correctEmptyPage })
    else navigate(destination)
  }

  function dismiss(destination = props.backUrl ?? props.resource.url) {
    // A completed write keeps Save latched, but must still allow leaving.
    if (confirming || state.section?.pending || (state.busy && !committed && state.code !== 'unconfirmed_mutation')) return
    if (!nested) return visitDestination(destination)
    if (!editorHasChanges('edit', state)) return nested.dismiss()
    confirming = true
    void confirmDiscard().then(discard => {
      confirming = false
      if (discard && subscribers.size) nested.dismiss()
    })
  }

  function leave(event: Pick<MouseEvent, 'button' | 'ctrlKey' | 'metaKey' | 'altKey' | 'shiftKey' | 'preventDefault'>, destination = props.backUrl ?? props.resource.url) {
    if (event.button !== 0 || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return
    event.preventDefault()
    dismiss(destination)
  }

  async function remove(compare = false, trigger?: HTMLElement) {
    if (!props.deleteUrl || confirming || wholeFormBlocked(state)) return
    const conflict = state.conflict
    if (compare ? conflict?.operation !== 'delete' : conflict) return
    const source = window.location.href
    confirming = true
    try {
      const record = state.section && props.record ? { ...props.record, values: initial } : props.record
      if (await confirmRecordRemoval(props.resource, conflict?.record ?? record, trigger) &&
          subscribers.size > 0 && window.location.href === source && state.conflict === conflict) {
        await submit('delete', compare)
      }
    } finally {
      confirming = false
    }
  }

  function resolveSection(key: string, keep: boolean) {
    const draft = state.section
    const conflict = draft?.conflicts.get(key)
    if (!draft || !conflict || draft.pending || draft.stopped || state.busy) return
    for (const field of Object.keys(conflict.values)) cancelValidation(field)
    const section = resolveSectionConflict(draft, conflict, keep, initial, edited)
    const next = draftValues()
    // A section rebase previews the local draft until the user resolves it.
    // Invalidate both visible and in-flight suggestions for discarded sources.
    if (props.reactive?.dependencies?.some(field => Object.hasOwn(conflict.values, field)
      && !Object.is(next.values[field], state.values[field]))) form?.refresh()
    show({ ...next, ...sectionErrors(state, conflict), section })
  }

  function cancelSection(key: string) {
    const draft = state.section
    const group = fieldEntry(draft?.base.sections, key)
    if (!draft || !group || draft.pending === key || draft.stopped || state.busy) return
    if (draft.conflicts.has(key)) return resolveSection(key, false)
    const notices = new Map(draft.notices)
    notices.delete(key)
    for (const field of Object.keys(group.values)) {
      cancelValidation(field)
      delete edited[field]
    }
    show({ ...draftValues(), ...sectionErrors(state, group), section: { ...draft, notices } })
    if (props.reactive?.dependencies?.some(field => Object.hasOwn(group.values, field))) form?.refresh()
  }

  async function saveSection(key: string) {
    const draft = state.section
    const group = fieldEntry(draft?.base.sections, key)
    if (!draft || !group || draft.stopped || draft.pending || draft.conflicts.has(key) || state.busy || confirming) return
    const values = sectionChanges(group, state.changed)
    if (!Object.keys(values).length) return
    // Only the submitted section supersedes its live checks. Sibling drafts can still validate.
    for (const field of Object.keys(group.values)) cancelValidation(field)
    const controller = new AbortController()
    const touched = new Set<string>()
    sending = { controller, touched }
    const notices = new Map(draft.notices)
    notices.delete(key)
    show({ section: { ...draft, pending: key, notices } })
    const reply = await panelRequest<SectionResult>(group.saveUrl, {
      method: 'PATCH', signal: controller.signal, body: { snapshot: group.snapshot, values },
    }).catch(() => undefined)
    sending = undefined
    if (controller.signal.aborted) return
    const { pending: _, ...latest } = state.section!
    const data = reply?.data ?? {}
    const status = reply?.response.status ?? 0
    if (ssoRejected(status, reply?.response.headers.get('X-Flint-Auth-Rejected'))) {
      const errors = new Map(latest.notices)
      errors.set(key, { message: ssoNotice, code: 'sso_unavailable', error: true })
      show({ section: { ...latest, notices: errors } })
      return
    }
    const saved = status === 200 && data.key === key && typeof data.changed === 'boolean'
    const conflict = status === 409 && data.code === 'section_changed'
    if ((saved || conflict) && data.sectionState && completeSections(draft.base, data.sectionState)) {
      const section = reconcileSections(latest, data.sectionState, key, saved ? values : undefined, initial, edited, touched)
      if (!section.stale) {
        baseRevision = section.base.revision
        baseSnapshot = section.base.snapshot
        form?.rebase(baseRevision, baseSnapshot, !!state.conflict)
      }
      const clearConflict = state.conflict ? { conflict: undefined, message: '', code: undefined } : {}
      show({ section, ...draftValues(), ...sectionErrors(state, group), ...clearConflict })
      return
    }
    if (data.errorCodes?._form === 'invalid_snapshot' || [401, 403, 404, 419].includes(status)) {
      const stopped = status === 422 ? 'Reopen the record before saving.'
        : rejectionNotice(status, reply?.response.headers)?.message ?? 'Reopen the record to edit the latest version.'
      show({ section: { ...latest, stopped } })
      return
    }
    if (status >= 400 && status < 500 && status !== 409) {
      const errors = new Map(latest.notices)
      const outdated = Object.keys(group.values).some(field => touched.has(field))
      if (status === 422 && !outdated) errors.set(key, sectionProblem(group, data))
      if (status !== 422) {
        const notice = rejectionNotice(status, reply?.response.headers)
        errors.set(key, { message: notice?.message ?? 'The operation could not be completed.', error: true })
      }
      show({ section: { ...latest, notices: errors }, ...(status === 422 && !outdated && {
        ...sectionErrors(state, group, data), validation: state.validation + 1, validationSection: key,
      }) })
      return
    }
    const stopped = saved && !data.sectionState ? 'Section saved. You can no longer edit this record.'
      : status === 409 ? 'Reopen the record to edit the latest version.'
        : 'The result could not be confirmed. Check the record before retrying.'
    show({ section: { ...latest, stopped } })
  }

  async function submit(operation: Mutation, compare = false, continueEditing = false) {
    if (wholeFormBlocked(state) || (state.conflict && !compare)) return
    const deleting = operation === 'delete'
    if (compare && state.conflict?.reopen) return
    if (!deleting && (!editorHasChanges(props.mode, state) || !editorUploadsReady(state))) return
    if (!deleting && state.draft && Object.keys(state.draft.problems).length) {
      show({ code: 'check_fields', validation: state.validation + 1, validationSection: undefined })
      return
    }
    if (compare && state.conflict?.operation !== operation) return
    const target = deleting ? props.deleteUrl : props.submitUrl
    if (!target) return
    // Keep the editor identity and resumable upload target independent of list navigation.
    const query = props.backUrl?.startsWith(props.resource.url + '?') ? props.backUrl.slice(props.resource.url.length) : ''
    const url = target + query + (continueEditing ? (query ? '&' : '?') + 'continue=edit' : '')
    const revision = compare ? state.conflict?.record.revision : baseRevision
    const method = deleting ? 'delete' : props.mode === 'create' ? 'post' : 'patch'
    const values = wizard ? wizardValues(props, state.values)
      : props.mode === 'create' ? writableValues(props, state.values, state.values) : state.changed
    const source = typeof window === 'undefined' ? undefined : window.location.href
    const ownsPage = () => source === undefined || (source === window.location.href && subscribers.size > 0)
    cancelValidation()
    show({ busy: true, errors: {}, errorCodes: {}, errorParams: {}, message: '', code: undefined })

    let resultKnown = false
    try {
      const native = !wizard && !nested && !continueEditing && props.nativeForms && router
      const submitted = deleting ? {} : values
      const submittedPivot = deleting ? undefined : (props.mode === 'create' ? state.pivotValues : state.changedPivot)
      const draft = baseSnapshot === undefined ? (deleting ? undefined : form?.payload())
        : { ...(!deleting && form?.payload()), snapshot: baseSnapshot }
      const payload = state.wizard?.revision ? { ...draft, wizardRevision: state.wizard.revision } : draft
      const files = deleting ? undefined : state.files
      const processFiles = deleting ? undefined : [...multipartProcessing]
      const uploads = deleting ? undefined : Object.fromEntries(
        Object.entries(state.tus).flatMap(([key, value]) => value.receipt ? [[key, value.receipt]] : []),
      )
      let acceptedVisit = false
      const outcome: FormReply | undefined = await (native
        ? visitForm(native, { url, method, values: submitted, pivotValues: submittedPivot, revision, files, uploads, processFiles, draft, ownsPage,
          beforeUpdate: () => { acceptedVisit = ownsPage() } })
        : requestJSON<Result>(url, method.toUpperCase(), formPayload(submitted, revision, files, uploads, processFiles, payload, submittedPivot))
          .then(({ response, data }) => ({ status: response.status, data,
            ssoUnavailable: !response.redirected && ssoRejected(response.status, response.headers.get('X-Flint-Auth-Rejected')) }))
      ).catch(() => undefined)
      const status = outcome?.status ?? 0
      const data = outcome?.data ?? {}
      // An accepted validation/conflict redirect can canonicalize the query
      // while keeping the same mounted editor and draft.
      const active = ownsPage() || (acceptedVisit && subscribers.size > 0)
      const details = { diagnostic: active ? data.diagnostic : undefined, requestId: data.requestId }
      const ok = status >= 200 && status < 300
      if (ok && (nested ? data.saved : native || data.location)) {
        committed = true
        syncGuard()
        notifyServer(data.notification)
        if (native && outcome?.page) correctEmptyPage(outcome.page)
        if (nested && active) nested.saved()
        else if (!native && data.location && ownsPage()) visitDestination(data.location)
        return
      }
      // A host veto before dispatch leaves the draft editable. Interruption
      // after dispatch still requires an authoritative read before retrying.
      if (outcome?.vetoed) {
        resultKnown = true
        return
      }
      if (outcome?.ssoUnavailable) {
        resultKnown = true
        show({ message: ssoNotice, code: 'sso_unavailable' })
        return
      }
      if (!status || ok || status >= 500) {
        if (wizard) {
          await wizard.unknownResult()
          return
        }
        const fallback = 'The result could not be confirmed. Check the record before retrying.'
        const notice = feedbackMessage(fallback)
        show({ message: notice?.message ?? fallback, code: 'unconfirmed_mutation' })
        if (ownsPage() || acceptedVisit) notifyServer(notice, details)
        return
      }
      resultKnown = true
      if (state.wizard && (status === 409 || status === 403)) {
        show({ message: data.message ?? 'Access denied.', wizard: { ...state.wizard, stopped: true, notice: undefined } })
        return
      }
      if (status === 409 && data.record) {
        show({ conflict: { operation, record: data.record, reopen: deleting ? baseSnapshot !== undefined : reopen },
          message: data.message ?? '', code: data.code, params: data.params })
        if (active) notifyServer(data.notification)
        return
      }
      const notice = readNotification(data.notification) ?? rejectionNotice(status)
      if (status === 422 && Object.values(data.errorCodes ?? {}).includes('price_changed')) form?.refresh()
      show({
        ...(wizard && data.choices && { wizardChoices: data.choices }),
        errors: data.errors ?? {},
        errorCodes: data.errorCodes ?? {},
        errorParams: data.errorParams ?? {},
        message: data.message ?? notice?.message ?? 'The operation could not be completed.',
        code: status === 422 ? 'check_fields' : data.code,
        params: data.params,
        validation: state.validation + Number(status === 422),
        validationSection: undefined,
      })
      if (active) notifyServer(notice, details)
    } finally {
      // Confirmed and ambiguous writes stay latched while the editor is open.
      if (resultKnown) show({ busy: false })
    }
  }

  return {
    wizard,
    validateField,
    cancelSection,
    saveSection,
    resolveSection,
    set,
    setPivot,
    changeRows,
    setRow,
    search: form?.source,
    retryPreview: form?.refresh,
    setFile,
    fileRemovalState,
    toggleFileRemoval,
    retryFile,
    retrySavedProcessing,
    pendingUpload,
    adoptPendingUpload,
    submit,
    remove,
    leave,
    dismiss,
    shouldGuardExit,
    correctEmptyPage,
    getState: () => state,
    subscribe(subscriber: () => void) {
      subscribers.add(subscriber)
      form?.start()
      void wizard?.load()
      syncGuard()
      if (!savedWatch && typeof window !== 'undefined') {
        const controller = new AbortController()
        savedWatch = controller
        const fileProcessingEntries = Object.entries(props.fileProcessing ?? {})
        const tusProcessingEntries = Object.entries(props.tusUploads ?? {})
          .filter(([key, config]) => !props.fileProcessing?.[key] && initial[key] && config.processingStatus)
        if (fileProcessingEntries.length || tusProcessingEntries.length) {
          void import('./tusUpload.ts').then(({ watchMediaProcessing }) => {
            if (controller.signal.aborted) return
            for (const [key, config] of fileProcessingEntries) {
              void watchMediaProcessing({ ...config, live: props.tusUploads?.[key]?.live }, controller.signal,
                status => setSavedProcessing(key, status))
            }
            for (const [key, config] of tusProcessingEntries) {
              void watchMediaProcessing(config, controller.signal,
                status => setSavedProcessing(key, status))
            }
          })
        }
      }
      return () => {
        subscribers.delete(subscriber)
        syncGuard()
        // React can immediately re-subscribe; only abort for a genuine unmount.
        queueMicrotask(() => {
          if (subscribers.size) return
          cancelValidation()
          sending?.controller.abort()
          form?.cancel()
          wizard?.cancel()
          uploads.forEach(upload => upload.controller.abort())
          savedWatch?.abort()
          savedWatch = undefined
        })
      }
    },
  }
}
