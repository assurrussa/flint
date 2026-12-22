import type { ChoiceSource } from './choiceSearch.ts'
import type { EditorValue, Field, FieldChoice, FormProps, Repeater, RepeaterRow } from './contracts.ts'
import type { createEditor, EditorState } from './editor.ts'
import { fieldEntry, type FormField } from './formRules.ts'
import { display } from './list.ts'
import { localized, localizedError, translate, type Language } from './locale.ts'
import { rowControl } from './reactiveForm.ts'
import { slugControl } from './slug.ts'
import { requestJSON } from './request.ts'

export type FormEditor = ReturnType<typeof createEditor>

export interface RepeatCell {
  field: FormField
  value?: EditorValue
  text?: string
  choices?: FieldChoice[]
  searchUrl?: ChoiceSource
  disabled: boolean
  error?: string
}

export interface RepeatTable {
  group: Repeater
  label: string
  headers: string[]
  actions?: FormEditor['changeRows']
  busy?: boolean
  error?: string
  rows: { uid: string, error?: string, cells: RepeatCell[] }[]
}

// A column can contain read-only or conditional cells. Only advertise a
// column-wide requirement when it applies to every visible row.
export function requiredColumn(view: RepeatTable, index: number) {
  return !!view.actions && view.rows.length > 0 && view.rows.every(row => {
    const cell = row.cells[index]
    return cell && cell.text === undefined && !cell.field.concealed && !cell.field.inactive
      && !!(cell.field.required || cell.field.minItems)
  })
}

function errorFor(state: EditorState, path: string, language: Language) {
  const problem = state.draft?.problems[path]
  const message = localizedError(language, state.errors[path], state.errorCodes[path], state.errorParams[path])
  return translate(language, problem || message)
}

function translationTarget(props: FormProps, state: EditorState, field: FormField) {
  const input = field.translationInput
  const config = props.assistant
  if (!config || !input || input.source === field.key || !props.record?.id || !field.update || field.concealed) return
  const index = config.tools.findIndex(tool => tool.task === 'translate' && tool.field === input.source &&
    tool.resource === props.resource.key && tool.locales?.includes(input.locale))
  if (index < 0) return
  const { locale, sourceLocale } = input
  const record = props.record.id
  // Replacing the component aborts a pending request and drops any draft
  // when the editor changes either input, reloads or changes records.
  const key = JSON.stringify([config, record, index, locale, props.record.revision, state.values[field.key], state.values[input.source]])
  return { config, index, record, locale, sourceLocale, key }
}

export function controlProps(props: FormProps, state: EditorState, editor: FormEditor, field: FormField, language: Language) {
  const reactive = props.reactive?.fields?.find(item => item.key === field.key)
  const live = state.draft
  const section = field.rating && Object.values(state.section?.base.sections ?? {}).find(group => Object.hasOwn(group.values, field.key))
  const locks = section ? state.section?.conflicts.get(section.key)?.lockedRatings ?? section.lockedRatings : props.record?.lockedRatings
  const locked = !!fieldEntry(locks, field.key)
  const blocked = !!live?.disabled?.includes(field.key)
  let searchUrl: ChoiceSource | undefined = fieldEntry(props.choiceSearchUrls, field.key)
  if (reactive) searchUrl = reactive.searchable ? editor.search?.(field.key) : undefined
  const treeUrl = fieldEntry(props.treeChoiceUrls, field.key)
  return {
    choices: reactive ? fieldEntry(live?.choices, field.key) ?? []
      : fieldEntry(state.wizardChoices, field.key) ?? fieldEntry(props.choices, field.key),
    searchUrl,
    tagCreate: fieldEntry(props.tagCreation, field.key),
    translation: translationTarget(props, state, field),
    treeUrl,
    slug: slugControl(field, props.resource.fields, state.values, language, live?.slugSuggestions),
    error: field.inactive ? undefined : field.slug && state.errorCodes[field.key] === 'duplicate_value'
      ? translate(language, 'This address is already in use.') : errorFor(state, field.key, language),
    // A missing parent disables additions. Existing links may still need
    // explicit removal before a user can save the now-empty parent field.
    searchDisabled: !!field.relationMany && (blocked || !!live?.failed),
    disabled: locked || !!field.inactive || state.busy || !props.submitUrl || (blocked && !field.relationMany) || !!(reactive && live?.pending)
      || ((props.mode === 'create' || field.update) && field.upload?.mode === 'tus' && !props.tusUploads?.[field.key]),
  }
}

function computedText(state: EditorState, field: Field, value: EditorValue | undefined, language: Language) {
  if (state.draft?.pending) return '…'
  return display(state.draft?.failed ? undefined : value, language, field.currency)
}

export function computedField(field: Field, state: EditorState, language: Language) {
  return {
    label: localized(language, field.label, field.labels),
    error: errorFor(state, field.key, language),
    text: computedText(state, field, state.draft?.computed?.[field.key], language),
  }
}

function heading(group: Repeater, language: Language, fields: Field[]) {
  return {
    group,
    label: localized(language, group.label, group.labels),
    headers: fields.map(field => localized(language, field.label, field.labels)),
  }
}

export function editableRows(group: Repeater, language: Language, state: EditorState, editor: FormEditor): RepeatTable {
  const live = state.draft!
  const fields = group.fields.filter(field => field.create || field.update || field.read)
  return {
    ...heading(group, language, fields),
    actions: editor.changeRows,
    busy: state.busy,
    error: errorFor(state, group.key, language),
    rows: live.rows[group.key].map((row, index) => {
      const path = group.key + '.' + index
      return {
        uid: row.uid,
        error: errorFor(state, path, language),
        cells: fields.map(item => {
          const field = rowControl(group, row, item)
          const key = field.key
          const reactive = group.reactive?.find(entry => entry.key === key)
          const editable = row.id ? field.update : field.create
          const value = row.values[key]
          let text: string | undefined
          if (reactive?.computed) text = computedText(state, field, row.computed?.[key], language)
          else if (!editable) text = display(value, language, field.currency)
          return {
            field, value, text,
            choices: row.choices?.[key] ?? (reactive || field.kind === 'select' ? [] : undefined),
            searchUrl: reactive?.searchable ? editor.search?.(key, group.key, row.uid) : undefined,
            disabled: state.busy || !!field.inactive || !!row.disabled?.includes(key) || !!(reactive && live.pending),
            error: field.inactive ? undefined : errorFor(state, path + '.' + key, language),
          }
        }),
      }
    }),
  }
}

export function readonlyRows(group: Repeater, language: Language, rows: RepeaterRow[] = []): RepeatTable {
  const fields = group.fields.filter(field => field.read && !field.hideOnDetail)
  return {
    ...heading(group, language, fields),
    rows: rows.map((row, index) => ({
      uid: row.id ?? String(index),
      cells: fields.map(field => {
        const key = field.key
        const value = Object.hasOwn(row.computed ?? {}, key) ? row.computed?.[key] : row.values[key]
        const label = row.choices?.[key]?.find(item => item.value === value)?.label
        return { field, text: label ?? display(value, language, field.currency), disabled: true }
      }),
    })),
  }
}

export interface RepeaterDetails {
  repeaters: Repeater[]
  rows: Record<string, RepeaterRow[]>
}

export async function loadRepeaters(url: string, signal: AbortSignal): Promise<RepeaterDetails> {
  const { response, data } = await requestJSON<RepeaterDetails>(url, 'GET', undefined, undefined, signal)
  if (!response.ok || !Array.isArray(data.repeaters) || !data.rows) throw new Error('Could not load items')
  return { repeaters: data.repeaters, rows: data.rows }
}
