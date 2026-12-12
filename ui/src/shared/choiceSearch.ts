import type { EditorValue, FieldChoice } from './contracts.ts'

// A relation can have any nonempty string ID. Keep the disabled placeholder
// ("") separate from an explicit null without reserving a real ID.
export function emptyRelationValue(choices: FieldChoice[]) {
  let key = 'none'
  while (choices.some(choice => choice.value === key)) key += '-'
  return key
}

export function scheduleChoiceSearch(url: string, term: string, receive: (items: FieldChoice[]) => void, failed: () => void) {
  const controller = new AbortController()
  const timer = setTimeout(async () => {
    try {
      const target = new URL(url, location.href)
      if (target.origin !== location.origin) throw new Error('Invalid choice search URL')
      target.searchParams.set('q', term)
      const response = await fetch(target, {
        headers: { Accept: 'application/json' }, signal: controller.signal,
      })
      if (!response.ok) throw new Error('Choice search failed')
      const body = await response.json() as { choices?: FieldChoice[] }
      if (!Array.isArray(body.choices)) throw new Error('Invalid choice response')
      if (!controller.signal.aborted) receive(body.choices)
    } catch {
      if (!controller.signal.aborted) failed()
    }
  }, 200)
  return () => { clearTimeout(timer); controller.abort() }
}

export interface ChoicePickerState {
  query: string | undefined
  results: FieldChoice[] | undefined
  selected: FieldChoice | undefined
  index: number
  status: 'idle' | 'loading' | 'error'
}

export function initialChoicePicker(): ChoicePickerState {
  return { query: undefined, results: undefined, selected: undefined, index: -1, status: 'idle' }
}

export function createChoicePicker(publish: (state: ChoicePickerState) => void) {
  let state = initialChoicePicker()
  let cancel = () => {}
  const patch = (next: Partial<ChoicePickerState>) => { state = { ...state, ...next }; publish(state) }
  const close = () => {
    cancel()
    patch({ query: undefined, results: undefined, index: -1, status: 'idle' })
  }
  return {
    open() { if (state.query === undefined) patch({ query: '' }) },
    search(url: string, query: string) {
      const term = query.trim()
      cancel()
      patch({ query, results: undefined, index: -1, status: term ? 'loading' : 'idle' })
      if (term) cancel = scheduleChoiceSearch(url, term,
        results => patch({ results, status: 'idle' }),
        () => patch({ results: [], status: 'error' }))
    },
    close,
    cancel() { cancel() },
    select(choice: FieldChoice) {
      state = { ...state, selected: choice }
      close()
    },
    move(direction: 1 | -1, count: number) {
      if (!count) return
      patch({ index: state.index === -1 ? (direction === 1 ? 0 : count - 1) : (state.index + direction + count) % count })
    },
  }
}

export function pickerOptions(state: ChoicePickerState, choices: FieldChoice[], clearLabel?: string) {
  if (state.query?.trim()) return state.results ?? []
  return clearLabel ? [{ value: '', label: clearLabel }, ...choices] : choices
}

export function pickerLabel(state: ChoicePickerState, choices: FieldChoice[], value?: EditorValue) {
  if (typeof value !== 'string') return ''
  if (state.selected?.value === value) return state.selected.label
  return choices.find(choice => choice.value === value)?.label ?? ''
}

export function revealChoice(listID: string, index: number) {
  if (index >= 0) document.getElementById(listID + '-' + index)?.scrollIntoView({ block: 'nearest' })
}
