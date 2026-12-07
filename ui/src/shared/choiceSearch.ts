import type { EditorValue, FieldChoice } from './contracts.ts'

export function includeSelectedChoice(items: FieldChoice[], previous: FieldChoice[], selected: EditorValue | undefined) {
  if (typeof selected !== 'string' || items.some(item => item.value === selected)) return items
  const current = previous.find(item => item.value === selected)
  return current ? [...items, current] : items
}

// Controls use distinct values even when an association's string key happens
// to be the same as a placeholder, or as the existing null sentinel.
export function choiceControlValues(items: FieldChoice[] | undefined, selected: EditorValue | undefined) {
  const used = new Set(items?.map(choice => choice.value))
  if (typeof selected === 'string') used.add(selected)
  const free = (value: string) => {
    while (used.has(value)) value += '-'
    used.add(value)
    return value
  }
  return { placeholder: free(''), none: free('none') }
}

export function scheduleChoiceSearch(
  url: string, term: string, receive: (choices: FieldChoice[]) => void, failed: () => void,
) {
  const controller = new AbortController()
  const timer = setTimeout(async () => {
    try {
      const target = new URL(url, location.href)
      if (target.origin !== location.origin) throw new Error('Invalid choice search location')
      target.searchParams.set('q', term)
      const response = await fetch(target, {
        credentials: 'same-origin', headers: { Accept: 'application/json' }, signal: controller.signal,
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
