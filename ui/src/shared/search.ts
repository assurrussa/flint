import type { NavigationLink } from './contracts.ts'
import { localized, type Language } from './locale.ts'

export function filterLinks(links: NavigationLink[], language: Language, input: string) {
  const terms = input.toLocaleLowerCase(language).trim().split(/\s+/).filter(Boolean)
  return links.map(link => ({ ...link, title: localized(language, link.title, link.titles) }))
    .filter(link => {
      const content = (link.title + ' ' + link.url).toLocaleLowerCase(language)
      return terms.every(term => content.includes(term))
    })
}

export function searchKey(event: KeyboardEvent, length: number, selected: number,
                          select: (index: number) => void, visit: (index: number) => void) {
  if (!length || event.isComposing || event.altKey || event.metaKey || event.ctrlKey) return
  switch (event.key) {
    case 'ArrowDown':
      event.preventDefault()
      select((selected + 1) % length)
      break
    case 'ArrowUp':
      event.preventDefault()
      select((selected + length - 1) % length)
      break
    case 'Enter':
      event.preventDefault()
      visit(selected)
  }
}
