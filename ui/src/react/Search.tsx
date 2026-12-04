import { Link, router } from '@inertiajs/react'
import { useEffect, useId, useRef, useState } from 'react'
import type { ShellProps } from '../shared/contracts.ts'
import { keyboardModifiesClick, manageDialog, searchShortcut } from '../shared/navigation.ts'
import { filterLinks, searchKey } from '../shared/search.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

export function Search({ searchItems = [] }: ShellProps) {
  const { language, t } = useLocale()
  const [query, setQuery] = useState('')
  const [selection, select] = useState(0)
  const dialog = useRef<HTMLDialogElement>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const input = useRef<HTMLInputElement>(null)
  const id = useId()
  const items = filterLinks(searchItems, language, query)
  const selected = Math.min(selection, Math.max(items.length - 1, 0))

  function open() {
    if (!dialog.current || dialog.current.open) return
    setQuery('')
    select(0)
    dialog.current.showModal()
    input.current?.focus()
  }

  useEffect(() => {
    const menu = dialog.current
    const button = trigger.current
    if (!menu || !button) return
    const restore = manageDialog(menu, button)
    function shortcut(event: KeyboardEvent) {
      if (!searchShortcut(event)) return
      event.preventDefault()
      open()
    }
    window.addEventListener('keydown', shortcut)
    return () => {
      restore()
      window.removeEventListener('keydown', shortcut)
    }
  }, [])

  useEffect(() => {
    if (dialog.current?.open) document.getElementById(id + '-' + selected)?.scrollIntoView({ block: 'nearest' })
  }, [id, selected])

  return (
    <>
      <button ref={trigger} type="button" className="flint-icon-button flint-search-trigger"
              aria-haspopup="dialog" aria-keyshortcuts="Control+K Meta+K"
              aria-label={t('Search administration')} title={t('Search administration')} onClick={open}>
        <Icon name="search" /><span>{t('Search administration')}</span><kbd>⌘/Ctrl K</kbd>
      </button>
      <dialog ref={dialog} className="flint-search" aria-label={t('Search administration')}
              onClick={event => { if (event.target === event.currentTarget) dialog.current?.close() }}>
        <section>
          <div className="flint-field flint-search-field">
            <Icon name="search" />
            <input ref={input} role="combobox" aria-label={t('Search pages')} placeholder={t('Search pages')}
                   aria-controls={id} aria-expanded="true" aria-autocomplete="list"
                   aria-activedescendant={items.length ? id + '-' + selected : undefined}
                   onKeyDown={event => searchKey(event.nativeEvent, items.length, selected, select, index => {
                dialog.current?.close()
                const item = items[index]
                if (item) router.visit(item.url)
              })}
                   value={query} onChange={event => { setQuery(event.target.value); select(0) }} />
            <button className="flint-icon-button" aria-label={t('Close search')} type="button" onClick={() => dialog.current?.close()}>
              <Icon name="close" />
            </button>
          </div>
          <ul id={id} className="flint-search-items" role="listbox" aria-label={t('Search pages')}>
            {items.map((item, index) => (
              <li key={item.id ?? item.url} role="presentation">
                <Link id={id + '-' + index} role="option" tabIndex={-1} aria-selected={index === selected} href={item.url}
                      onMouseEnter={() => select(index)}
                      onClick={event => { if (!keyboardModifiesClick(event.nativeEvent)) dialog.current?.close() }}>
                  <span>{item.title}</span><small>{item.url}</small>
                </Link>
              </li>
            ))}
          </ul>
          {!items.length && <p className="flint-empty" role="status">{t('No matching pages.')}</p>}
        </section>
      </dialog>
    </>
  )
}
