import type { EditorValue, FieldChoice } from './contracts.ts'

export function choiceResults(items: FieldChoice[] | undefined, initial: FieldChoice[] | undefined,
  selected: FieldChoice | undefined, value: EditorValue | undefined) {
  if (!items || typeof value !== 'string' || items.some(item => item.value === value)) return items
  const current = selected?.value === value ? selected : initial?.find(item => item.value === value)
  return current ? [...items, current] : items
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
