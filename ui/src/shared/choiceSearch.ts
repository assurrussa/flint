import type { EditorValue, FieldChoice } from './contracts.ts'
import { localized, translate, type Language } from './locale.ts'
import { panelRequest } from './panelRequest.ts'

// A relation can have any nonempty string ID. Keep the disabled placeholder
// ("") separate from an explicit null without reserving a real ID.
export function emptyRelationValue(choices: FieldChoice[]) {
  let key = 'none'
  while (choices.some(choice => choice.value === key)) key += '-'
  return key
}

export type ChoiceValue = string | string[] | null
export type ChoiceSource = string | ((term: string, signal: AbortSignal) => Promise<FieldChoice[]>)

export interface ChoicePickerProps {
  id: string
  placeholder?: string
  listOnly?: boolean
  tagCreate?: TagCreation
  label?: string
  /** Available choices, including the labels of preselected IDs when known. */
  choices?: FieldChoice[]
  /** A same-origin URL returning {choices}, or a callback scoped to the current draft. */
  source?: ChoiceSource
  /** Resolve selected IDs not included in choices in one request. */
  resolve?: (ids: string[], signal: AbortSignal) => Promise<FieldChoice[]>
  multiple?: boolean
  minItems?: number
  maxItems?: number
  required?: boolean
  nullable?: boolean
  disabled?: boolean
  /** Block new choices while allowing the user to remove existing selections. */
  searchDisabled?: boolean
  errorId?: string
}

export interface TagCreation {
  field: string
  mode: 'save' | 'enter' | 'temporary'
  url?: string
  draft?: string
}

const pendingTagPrefix = '~flint:new:'

export function pendingTag(name: string): FieldChoice {
  return { value: pendingTagPrefix + name, label: name }
}

export function pendingTagLabel(id: string) {
  return id.startsWith(pendingTagPrefix) ? id.slice(pendingTagPrefix.length) : ''
}

export async function createTag(config: TagCreation, name: string): Promise<FieldChoice> {
  if (config.mode === 'save') return pendingTag(name)
  const { response, data } = await panelRequest<FieldChoice>(config.url ?? '', {
    method: 'POST', body: { field: config.field, draft: config.draft, name },
  })
  if (!response.ok || !data?.value || !remoteChoices([data])[0].label) throw new Error('Invalid new option')
  return data
}

function discardTag(config: TagCreation, value: string) {
  const prefix = '~flint:temp:' + config.draft + ':'
  if (config.mode !== 'temporary' || !config.url || !value.startsWith(prefix)) return
  // Expiration in the host handles abrupt tab closures or a connection loss.
  void panelRequest(config.url, { method: 'POST',
    body: { field: config.field, draft: config.draft, discard: value.slice(prefix.length) },
  }).catch(() => {})
}

export function choiceValue(value?: EditorValue): ChoiceValue {
  if (value == null || typeof value === 'boolean') return null
  if (Array.isArray(value)) return (value as unknown[]).filter((item): item is string => typeof item === 'string')
  if (typeof value === 'object') return null
  return String(value)
}

function selectedIDs(value?: ChoiceValue) {
  return Array.isArray(value) ? value : value ? [value] : []
}

// A malformed external response must not put objects in JSX or numeric IDs
// in a field whose values must round-trip as strings.
export function remoteChoices(data: unknown): FieldChoice[] {
  if (!Array.isArray(data) || !data.every(item => item && typeof item.value === 'string' &&
    typeof item.label === 'string' && (item.disabled == null || typeof item.disabled === 'boolean') &&
    (item.labels == null || (typeof item.labels === 'object' && Object.values(item.labels).every(label => typeof label === 'string'))))) {
    throw new Error('Invalid choice response')
  }
  return data
}

export function scheduleChoiceSearch(url: ChoiceSource, term: string, receive: (items: FieldChoice[]) => void, failed: () => void) {
  const controller = new AbortController()
  const timer = setTimeout(async () => {
    try {
      if (typeof url === 'function') {
        const choices = await url(term, controller.signal)
        if (!controller.signal.aborted) receive(remoteChoices(choices))
        return
      }
      const target = new URL(url, location.href)
      if (target.origin !== location.origin) throw new Error('Invalid choice search URL')
      target.searchParams.set('q', term)
      const response = await fetch(target, {
        headers: { Accept: 'application/json' }, signal: controller.signal, redirect: 'error',
      })
      if (!response.ok) throw new Error('Choice search failed')
      const body = await response.json() as { choices?: FieldChoice[] }
      if (!controller.signal.aborted) receive(remoteChoices(body.choices))
    } catch {
      if (!controller.signal.aborted) failed()
    }
  }, 200)
  return () => { clearTimeout(timer); controller.abort() }
}

export interface ChoicePickerState {
  query?: string
  results?: FieldChoice[]
  selected: FieldChoice[]
  index: number
  status: 'idle' | 'loading' | 'error'
  lookupFailed: boolean
  creating?: boolean
  createFailed?: boolean
}

export function initialChoicePicker(): ChoicePickerState {
  return { selected: [], index: -1, status: 'idle', lookupFailed: false }
}

export function createChoicePicker(publish: (state: ChoicePickerState) => void) {
  let state = initialChoicePicker()
  let cancel = () => {}
  let sourceContext: ChoiceSource | undefined
  let resolving: AbortController | undefined
  let generation = 0
  const staged = new Map<string, TagCreation>()
  let afterSearch: ((results: ChoicePickerState) => void) | undefined
  const patch = (next: Partial<ChoicePickerState>) => { state = { ...state, ...next }; publish(state) }
  const close = () => {
    cancel()
    afterSearch = undefined
    if (state.query === undefined) return
    patch({ query: undefined, results: undefined, index: -1, status: 'idle' })
  }
  return {
    open() { if (state.query === undefined) patch({ query: '' }) },
    search(source: ChoiceSource | undefined, query: string) {
      const term = query.trim()
      cancel()
      afterSearch = undefined
      patch({ query, results: undefined, index: -1, createFailed: false, status: term && source ? 'loading' : 'idle' })
      if (term && source) cancel = scheduleChoiceSearch(source, term,
        results => {
          patch({ results, status: 'idle' })
          afterSearch?.(state)
          afterSearch = undefined
        },
        () => patch({ results: [], status: 'error' }))
    },
    close,
    cancel() { cancel() },
    dispose() {
      generation++
      cancel()
      resolving?.abort()
      for (const [value, config] of staged) discardTag(config, value)
      staged.clear()
    },
    enter(fn: (current: ChoicePickerState) => void) {
      if (state.creating) return
      if (state.status === 'loading') afterSearch = fn
      else fn(state)
    },
    async create(config: TagCreation, name: string, receive: (choice: FieldChoice) => void) {
      if (state.creating || !name || !state.query) return
      const current = generation
      patch({ creating: true, createFailed: false })
      try {
        const item = await createTag(config, name)
        if (current !== generation) { discardTag(config, item.value); return }
        if (config.mode === 'temporary') staged.set(item.value, config)
        patch({ creating: false })
        receive(item)
      } catch {
        if (current === generation) patch({ creating: false, createFailed: true })
      }
    },
    // Keep labels only for current values. The search results are not an
    // authority for preselected IDs, which may lie outside the first page.
    sync(value: ChoiceValue | undefined, choices: FieldChoice[] = [], resolve?: ChoicePickerProps['resolve'], source?: ChoiceSource) {
      resolving?.abort()
      for (const [id,config] of staged) {
        if (selectedIDs(value).includes(id)) continue
        discardTag(config, id)
        staged.delete(id)
      }
      // The same ID can name different records in two sources. Keep the
      // controlled IDs and explicit choices, never a previous source's cache.
      const changed = sourceContext !== source
      sourceContext = source
      if (changed) {
        generation++
        if (state.creating) patch({ creating: false })
        close()
      }
      const missing = selectedIDs(value).filter(id => !choices.some(choice => choice.value === id))
      const selected = changed ? [] : state.selected.filter(choice => missing.includes(choice.value))
      if (state.lookupFailed || selected.length !== state.selected.length) patch({ selected, lookupFailed: false })
      if (!missing.length || !resolve) return
      const controller = resolving = new AbortController()
      async function load(lookup: NonNullable<ChoicePickerProps['resolve']>) {
        try {
          const result = await lookup(missing, controller.signal)
          if (!controller.signal.aborted) patch({ selected: remoteChoices(result).filter(choice => missing.includes(choice.value)) })
        } catch {
          if (!controller.signal.aborted) patch({ selected: [], lookupFailed: true })
        }
      }
      void load(resolve)
      return () => controller.abort()
    },
    select(choice: FieldChoice) {
      patch({ selected: [...state.selected.filter(item => item.value !== choice.value), choice] })
      close()
    },
    move(direction: 1 | -1, count: number) {
      if (!count) return
      patch({ index: state.index === -1 ? (direction === 1 ? 0 : count - 1) : (state.index + direction + count) % count })
    },
  }
}

export function pickerOptions(state: ChoicePickerState, choices: FieldChoice[], clearLabel?: string, language: Language = 'en') {
  const term = state.query?.trim().toLocaleLowerCase()
  const items = term ? state.results ?? (state.status === 'idle'
    ? choices.filter(item => localized(language, item.label, item.labels).toLocaleLowerCase().includes(term)) : []) : choices
  const available = items.filter(choice => choice.value && !choice.disabled)
  return !term && clearLabel ? [{ value: '', label: clearLabel }, ...available] : available
}

export function pickerLabel(state: ChoicePickerState, choices: FieldChoice[], value?: EditorValue, language: Language = 'en') {
  if (typeof value !== 'string') return ''
  const known = choices.find(choice => choice.value === value) ?? state.selected.find(choice => choice.value === value)
  return known ? localized(language, known.label, known.labels) : ''
}

export function pickerView(state: ChoicePickerState, props: ChoicePickerProps, value: ChoiceValue | undefined, language: Language) {
  const { choices = [], multiple, nullable, required, minItems, maxItems } = props
  const ids = selectedIDs(value)
  const limit = multiple && maxItems != null && ids.length >= maxItems
  const clearLabel = !multiple && nullable && !required && value != null ? translate(language, 'No selection') : undefined
  const inputDisabled = props.disabled || props.searchDisabled
  const options = limit || inputDisabled ? [] : pickerOptions(state, choices, clearLabel, language)
    .filter(item => !multiple || !ids.includes(item.value))
    .map(item => ({ ...item, label: localized(language, item.label, item.labels) }))
  const query = state.query?.trim() || ''
  const matches = (name: string) => name.trim().normalize().toLocaleLowerCase() === query.normalize().toLocaleLowerCase()
  const exact = options.findIndex(item => matches(item.label))
  if (query && props.tagCreate && multiple && !inputDisabled && !limit && state.status === 'idle' &&
      ![...choices, ...state.selected, ...(state.results ?? [])].some(item => matches(localized(language, item.label, item.labels)))) {
    options.push({ value: '', label: translate(language, 'Create “{name}”', { name: query }) })
  }
  const active = state.index >= 0 ? state.index : !query ? -1 : exact >= 0 ? exact
    : props.tagCreate && options.at(-1)?.value === '' ? options.length - 1 : 0
  const notice = state.creating ? translate(language, 'Creating option…')
    : limit ? translate(language, 'Selection limit reached ({count}).', { count: maxItems })
    : state.status === 'loading' ? translate(language, 'Searching options…')
    : state.status === 'error' ? translate(language, 'Could not search options.')
    : !options.length ? translate(language, 'No matching options.') : ''
  const hint = multiple && minItems && ids.length < minItems
    ? translate(language, 'Select at least {count}.', { count: minItems }) : ''
  const selection = multiple ? ids.map(id => ({
    value: id, label: pickerLabel(state, choices, id, language) ||
      (props.tagCreate?.mode === 'save' && pendingTagLabel(id)) || translate(language, 'Unavailable'),
  })) : []
  return {
    inputDisabled, open: state.query !== undefined && !inputDisabled, label: multiple ? '' : pickerLabel(state, choices, value, language),
    selection, options, notice, hint, active,
    add: (choice: FieldChoice) => multiple ? Array.from(new Set([...ids, choice.value])) : choice.value || null,
    remove: (id: string) => ids.filter(key => key !== id),
  }
}

export function revealChoice(listID: string, index: number) {
  if (index >= 0) document.getElementById(listID + '-' + index)?.scrollIntoView({ block: 'nearest' })
}
