import { remoteChoices, type ChoiceSource } from './choiceSearch.ts'
import type {
  EditorValue, Field, FieldChoice, FormPreview, FormProps, ReactiveForm, ReactiveValues, RecordData, Repeater, RepeaterRow, Values,
} from './contracts.ts'
import { applyRules, fieldEntry, writableValues } from './formRules.ts'
import { currentLocale } from './locale.ts'
import { requestJSON } from './request.ts'

export interface DraftRow extends RepeaterRow {
  // Stable across reorders, separate from persisted identifiers and the request body.
  uid: string
}

type DraftRows = Record<string, DraftRow[]>
type SubmissionRow = {
  id?: string
  revision?: string
  values: Values
  expected?: Values
}

export interface FormChanges {
  snapshot?: string
  repeaters?: Record<string, SubmissionRow[]>
  removed?: Record<string, { id: string, revision?: string }[]>
  expected?: Values
}

export interface Draft extends ReactiveValues {
  slugSuggestions?: FormPreview['slugSuggestions']
  groups: Repeater[]
  rows: DraftRows
  dirty: boolean
  pending: boolean
  failed: boolean
  generation: number
  problems: Record<string, string>
}

export function rowControl(group: Repeater, row: DraftRow, field: Field) {
  return applyRules(group.fields, field, row.values, row.id ? 'edit' : 'create', group.rules?.[field.key])
}

function inputRow(group: Repeater, row: DraftRow, save: boolean): SubmissionRow {
  const values: Values = {}
  for (const field of group.fields) {
    if (!(row.id ? field.update : field.create) || !Object.hasOwn(row.values, field.key)) continue
    if (group.reactive?.some(item => item.computed && item.key === field.key)) continue
    if (!rowControl(group, row, field).inactive) values[field.key] = row.values[field.key]
  }
  return { id: row.id, revision: row.revision, values, ...(save && row.computed && { expected: row.computed }) }
}

// Errors use public position paths on the wire. Reindex them with the same
// stable local identity as the corresponding input, even before another save.
export function moveErrors<T>(errors: Record<string, T>, key: string, before: DraftRow[], after: DraftRow[]) {
  const result: Record<string, T> = {}
  const positions = new Map(after.map((row, i) => [row.uid, i]))
  for (const [name, value] of Object.entries(errors)) {
    const [group, index, ...rest] = name.split('.')
    if (group !== key || !index || !/^\d+$/.test(index)) {
      result[name] = value
    } else {
      const next = positions.get(before[Number(index)]?.uid)
      if (next !== undefined) result[[key, next, ...rest].join('.')] = value
    }
  }
  return result
}

function problems(preview: ReactiveValues, rows: DraftRows) {
  const result = { ...preview.invalid }
  for (const [group, items] of Object.entries(rows)) {
    items.forEach((row, i) => {
      for (const [key, message] of Object.entries(row.invalid ?? {})) result[group + '.' + i + '.' + key] = message
    })
  }
  return result
}

interface Search {
  field: string
  group?: string
  index?: number
  term: string
}

// A choice may be valid for the previous driver only. Keep its label for
// comparison without offering it as a selectable option in the new list.
function choicesFor(previous: ReactiveValues, incoming: ReactiveValues, values: Values) {
  const choices = { ...incoming.choices }
  for (const key of new Set([...Object.keys(incoming.invalid ?? {}), ...(incoming.disabled ?? [])])) {
    const value = values[key]
    if (!Array.isArray(value) && !Object.hasOwn(incoming.invalid ?? {}, key)) continue
    const ids = Array.isArray(value) ? value : [value]
    for (const id of ids) {
      const options = fieldEntry(choices, key) ?? []
      if (typeof id !== 'string' || !id || options.some(item => item.value === id)) continue
      const chosen = fieldEntry(previous.choices, key)?.find(item => item.value === id)
      if (chosen) choices[key] = [{ ...chosen, disabled: true }, ...options]
    }
  }
  return choices
}

type PreviewResponse = FormPreview & { errors?: Record<string, string>, record?: RecordData }

export function createReactiveForm(
  props: FormProps,
  definition: ReactiveForm,
  getValues: () => Values,
  publish: (draft: Draft) => void,
  conflict?: (record: RecordData) => void,
) {
  const groups = definition.repeaters ?? []
  // Validation redirects can update page props while the old draft is still open.
  let { revision, snapshot } = props.record ?? {}
  const initial = definition.initial ?? {}
  let next = 0
  const initialRows: DraftRows = Object.fromEntries(groups.map(group => [
    group.key, (initial.rows?.[group.key] ?? []).map(row => ({ ...row, uid: String(next++) })),
  ]))
  let draft: Draft = {
    ...initial, rows: initialRows, groups, dirty: false, pending: false, failed: false,
    problems: problems(initial, initialRows), generation: 0,
  }
  const searchers = new Map<string, ChoiceSource>()
  const searchResults = new Map<string, FieldChoice[]>()
  let current: AbortController | undefined
  let timer: ReturnType<typeof setTimeout> | undefined

  function changed(group: Repeater, rows: DraftRow[]) {
    const before = initialRows[group.key]
    return before.length !== rows.length || rows.some((row, i) =>
      row.uid !== before[i].uid || JSON.stringify(inputRow(group, row, false).values) !==
        JSON.stringify(inputRow(group, before[i], false).values))
  }

  function payload(save: boolean): FormChanges {
    const repeaters: FormChanges['repeaters'] = {}
    const removed: FormChanges['removed'] = {}
    // A parent edit can recalculate a row even if all its inputs are unchanged.
    // Send the complete versioned snapshot and the outputs the user reviewed.
    for (const group of groups) {
      const rows = draft.rows[group.key]
      repeaters[group.key] = rows.map(row => inputRow(group, row, save))
      const retained = new Set(rows.map(row => row.uid))
      const deleted = initialRows[group.key].flatMap(row =>
        row.id && !retained.has(row.uid) ? [{ id: row.id, revision: row.revision }] : [])
      if (deleted.length) removed[group.key] = deleted
    }
    return {
      ...(Object.keys(repeaters).length && { repeaters }),
      ...(Object.keys(removed).length && { removed }),
      ...(save && draft.computed && { expected: draft.computed }),
    }
  }

  async function request(signal: AbortSignal, search?: Search) {
    const generation = draft.generation
    const all = getValues()
    const inputs = writableValues(props, all, all)
    const values = Object.fromEntries((definition.dependencies ?? [])
      .filter(key => Object.hasOwn(inputs, key)).map(key => [key, inputs[key]]))
    const { response, data } = await requestJSON<PreviewResponse>(definition.url, 'POST', {
      values, revision, snapshot, ...payload(false), search,
    }, undefined, signal)
    if (signal.aborted || generation !== draft.generation) throw new Error('Preview canceled')
    if (response.status === 409 && data.record && conflict) {
      if (!signal.aborted) conflict(data.record)
      return { record: data.record }
    }
    if (response.redirected || !response.headers.get('content-type')?.includes('application/json')
        || (!response.ok && !(response.status === 422 && data.errors))) throw new Error('Preview unavailable')
    return data
  }

  function cancel() {
    clearTimeout(timer)
    current?.abort()
  }

  function update(change: Partial<Draft>) {
    draft = { ...draft, ...change }
    publish(draft)
  }

  async function preview() {
    const controller = current = new AbortController()
    try {
      const data = await request(controller.signal)
      if (controller.signal.aborted) return
      if (data.record) {
        update({ pending: false })
        return
      }
      if (data.errors) {
        const rows = Object.fromEntries(Object.entries(draft.rows).map(([key, items]) =>
          [key, items.map(row => ({ ...row, computed: undefined }))]))
        update({ pending: false, problems: data.errors, rows, computed: undefined })
        return
      }
      const rows: DraftRows = {}
      for (const group of groups) {
        const items = data.rows?.[group.key] ?? []
        if (items.length !== draft.rows[group.key].length) throw new Error('Incomplete preview')
        rows[group.key] = draft.rows[group.key].map((row, index) => {
          const { computed, disabled, invalid } = items[index]
          const choices = choicesFor(row, items[index], row.values)
          return { ...row, computed, choices, disabled, invalid }
        })
      }
      update({
        slugSuggestions: data.slugSuggestions,
        computed: data.computed, choices: choicesFor(draft, data, getValues()), disabled: data.disabled, rows,
        pending: false, problems: problems(data, rows),
      })
    } catch {
      if (!controller.signal.aborted) update({ pending: false, failed: true })
    }
  }

  function schedule(rows: DraftRows = draft.rows, immediate = false) {
    cancel()
    searchers.clear()
    searchResults.clear()
    update({
      rows, dirty: groups.some(group => changed(group, rows[group.key])), pending: true, failed: false,
      problems: {}, slugSuggestions: undefined, generation: draft.generation + 1,
    })
    timer = setTimeout(preview, immediate ? 0 : 200)
  }

  function source(field: string, group?: string, uid?: string) {
    const key = JSON.stringify([group, uid, field])
    if (!searchers.has(key)) {
      searchers.set(key, async (term, signal) => {
        const index = group ? draft.rows[group].findIndex(row => row.uid === uid) : undefined
        const data = await request(signal, { field, term, group, index })
        if (data.errors?._form) update({ problems: { ...draft.problems, _form: data.errors._form } })
        if (data.errors || data.record) throw new Error('Cannot search the current draft')
        const values = group && index !== undefined ? data.rows?.[group]?.[index] : data
        const choices = fieldEntry(values?.choices, field) ?? []
        if (!group && props.resource.fields.some(item => item.key === field && item.relationMany)) {
          searchResults.set(field, remoteChoices(choices))
        }
        return choices
      })
    }
    return searchers.get(key)!
  }

  function add(group: Repeater) {
    const values = { ...group.initialValues }
    for (const field of group.fields) {
      if (field.create && field.kind === 'boolean' && !field.nullable && !Object.hasOwn(values, field.key)) values[field.key] = false
    }
    return { values, uid: String(next++) }
  }

  let unsubscribe: (() => void) | undefined
  return {
    getState: () => draft,
    cancel() {
      cancel()
      unsubscribe?.()
      unsubscribe = undefined
    },
    start() {
      if (unsubscribe) return
      let language = currentLocale.getState().language
      unsubscribe = currentLocale.subscribe(() => {
        const next = currentLocale.getState().language
        if (language !== next) {
          language = next
          schedule()
        }
      })
    },
    refresh: () => schedule(draft.rows, true),
    rebase(nextRevision?: string, nextSnapshot?: string, refresh = false) {
      revision = nextRevision
      snapshot = nextSnapshot
      // Late lookups and previews still carry the prior record version.
      // Preserve row identities and never reinitialize from the page props.
      if (draft.pending || refresh || draft.slugSuggestions) schedule(draft.rows, true)
      else update({ generation: draft.generation + 1 })
    },
    changed(key: string) {
      if (!definition.dependencies?.includes(key)) return
      // A second edit can cancel the first preview. Before switching the
      // search context, retain only labels the user actually selected.
      const ids = getValues()[key]
      const results = searchResults.get(key)
      if (Array.isArray(ids) && results?.length) {
        const choices = fieldEntry(draft.choices, key) ?? []
        const added = results.filter(item => ids.includes(item.value) && !choices.some(option => option.value === item.value))
        if (added.length) draft = { ...draft, choices: { ...draft.choices, [key]: [...choices, ...added] } }
      }
      schedule()
    },
    set(group: Repeater, uid: string, key: string, value: EditorValue) {
      const items = draft.rows[group.key].map(row => row.uid !== uid ? row
        : { ...row, values: { ...row.values, [key]: value } })
      schedule({ ...draft.rows, [group.key]: items })
    },
    changeRows(group: Repeater, index: number, action: RowAction, targetIndex?: number) {
      const rows = [...draft.rows[group.key]]
      if (action === 'add') {
        if (rows.length >= group.max) return
        rows.push(add(group))
      } else if (!rows[index]) return
      else if (action === 'remove') rows.splice(index, 1)
      else if (action === 'move') {
        if (!group.reorderable || targetIndex === undefined || targetIndex < 0 || targetIndex >= rows.length || targetIndex === index) return
        const [moved] = rows.splice(index, 1)
        rows.splice(targetIndex, 0, moved!)
      } else {
        const other = index + (action === 'up' ? -1 : 1)
        if (!group.reorderable || !rows[other]) return
        ;[rows[index], rows[other]] = [rows[other], rows[index]]
      }
      schedule({ ...draft.rows, [group.key]: rows }, true)
    },
    source,
    payload: () => payload(true),
  }
}

export type RowAction = 'add' | 'remove' | 'up' | 'down' | 'move'
