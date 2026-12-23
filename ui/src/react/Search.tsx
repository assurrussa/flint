import { Link, router, usePage } from '@inertiajs/react'
import { useEffect, useId, useRef, useState, useSyncExternalStore } from 'react'
import type { ShellProps } from '../shared/contracts.ts'
import { keyboardModifiesClick, manageDialog, searchShortcut } from '../shared/navigation.ts'
import { paletteLifecycle, rememberRecord, searchMessage, searchOptions, selectedResultIndex, shortcutHelp, workspaceShortcut, type RecordSearch } from '../shared/recordNavigation.ts'
import { searchKey } from '../shared/search.ts'
import { searchCommandsVersion, subscribeSearchCommands } from '../shared/searchCommands.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

export function Search(props: ShellProps) {
  const page = usePage()
  const { resource, record, mode } = page.props as { resource?: { key: string }, record?: { id: string }, mode?: string }
  const [search, setSearch] = useState<RecordSearch>({ records: [], status: 'idle' })
  const help = useRef<HTMLDetailsElement>(null)
  useEffect(() => {
    if (mode === 'edit' && resource && record) void rememberRecord(props, resource.key, record.id)
  }, [props.workspace, resource?.key, record?.id, mode])
  const { language, t } = useLocale()
  const [query, setQuery] = useState('')
  const [selection, setSelection] = useState<string>()
  const dialog = useRef<HTMLDialogElement>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const input = useRef<HTMLInputElement>(null)
  const id = useId()
  useSyncExternalStore(subscribeSearchCommands, searchCommandsVersion)
  const items = searchOptions(props, language, query, search.records)
  const label = t(props.recordNavigation ? 'Search pages and records' : 'Search pages')
  const message = searchMessage(search.status, items.length)
  const selected = selectedResultIndex(items, selection)
  function select(index: number) { setSelection(items[index]?.url) }

  function open(showHelp = false) {
    if (!dialog.current || dialog.current.open) return
    if (help.current) help.current.open = showHelp
    if (input.current) input.current.value = ''
    setQuery('')
    setSelection(undefined)
    dialog.current.showModal()
    dialog.current.dispatchEvent(new Event('flint:open'))
    input.current?.focus()
  }

  useEffect(() => {
    const menu = dialog.current
    const button = trigger.current
    if (!menu || !button || !input.current) return
    const cleanup = paletteLifecycle(props, menu, input.current, setSearch)
    const restore = manageDialog(menu, button)
    function shortcut(event: KeyboardEvent) {
      if (props.recordNavigation) workspaceShortcut(event, () => open(true))
      if (!searchShortcut(event)) return
      event.preventDefault()
      open()
    }
    window.addEventListener('keydown', shortcut)
    return () => {
      cleanup()
      restore()
      window.removeEventListener('keydown', shortcut)
    }
  }, [props.recordNavigation, props.workspace, !!props.navigationBadges])

  useEffect(() => {
    if (dialog.current?.open) document.getElementById(id + '-' + selected)?.scrollIntoView({ block: 'nearest' })
  }, [id, selected])

  return (
    <>
      <button ref={trigger} type="button" className="flint-icon-button flint-search-trigger"
              aria-haspopup="dialog" aria-keyshortcuts="Control+K Meta+K"
              title={t('Search administration')} onClick={() => open()}>
        <Icon name="search" /><span>{t('Search administration')} </span><kbd>⌘/Ctrl K</kbd>
      </button>
      <dialog ref={dialog} className="flint-search" aria-label={t('Search administration')}
              onClick={event => { if (event.target === event.currentTarget) dialog.current?.close() }}>
        <section>
          <div className="flint-field flint-search-field">
            <Icon name="search" />
            <input ref={input} role="combobox" aria-label={label} placeholder={label}
                   aria-controls={id} aria-expanded="true" aria-autocomplete="list"
                   aria-activedescendant={items.length ? id + '-' + selected : undefined}
                   onKeyDown={event => searchKey(event.nativeEvent, items.length, selected, select, index => {
                const item = items[index]
                if (!item) return
                if (item.onSelect) {
                  dialog.current?.close('command')
                  item.onSelect()
                } else {
                  dialog.current?.close()
                  router.visit(item.url)
                }
              })}
                   onInput={event => { setQuery(event.currentTarget.value); setSelection(undefined) }} />
            <button className="flint-icon-button" aria-label={t('Close search')} type="button" onClick={() => dialog.current?.close()}>
              <Icon name="close" />
            </button>
          </div>
          <ul id={id} className="flint-search-items" role="listbox" aria-label={label} aria-busy={search.status === 'loading'}>
            {items.map((item, index) => (
              <li key={item.id ?? item.url} role="presentation">
                {item.heading && <span className="flint-search-heading">{item.heading}</span>}
                {item.onSelect ? (
                  <button type="button" id={id + '-' + index} role="option" tabIndex={-1} aria-selected={index === selected}
                    onMouseMove={() => select(index)}
                    onClick={() => { dialog.current?.close('command'); item.onSelect?.() }}>
                    <span>{item.icon && <Icon name={item.icon} />}{item.title}</span>
                    <small className={item.grouped ? 'flint-sr-only' : undefined}>{item.detail}</small>
                  </button>
                ) : (
                  <Link id={id + '-' + index} role="option" tabIndex={-1} aria-selected={index === selected} href={item.url}
                        onMouseMove={() => select(index)}
                        onClick={event => { if (!keyboardModifiesClick(event.nativeEvent)) dialog.current?.close() }}>
                    <span>{item.title}</span><small className={item.grouped ? 'flint-sr-only' : undefined}>{item.detail}</small>
                  </Link>
                )}
              </li>
            ))}
          </ul>
          <p className={message ? 'flint-empty' : 'flint-sr-only'} role="status" aria-atomic="true">{message && t(message)}</p>
          {props.recordNavigation && <details className="flint-search-help" ref={help}>
            <summary>{t('Keyboard shortcuts')}</summary>
            {shortcutHelp(t).map(([key, label]) => <div key={key}><span>{label}</span><kbd>{key}</kbd></div>)}
          </details>}
        </section>
      </dialog>
    </>
  )
}
