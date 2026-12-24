import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react'

import { prepareExport } from '../shared/list.ts'
import { exportColumnPreview, exportDraft, focusMovedColumn, moveExportColumn, tableExportFields, type ExportControlsProps } from '../shared/listExport.ts'
import { attachFloatingPosition } from '../shared/popoverPosition.ts'
import '../shared/listExport.css'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

export function ExportControls({ list, exporter, state, columns, layout, busy, revealTools }: ExportControlsProps) {
  const { t } = useLocale()
  const id = useId()
  const trigger = useRef<HTMLButtonElement>(null)
  const menu = useRef<HTMLFormElement>(null)
  const dialog = useRef<HTMLDialogElement>(null)
  const [draft, setDraft] = useState<ReturnType<typeof exportDraft>>([])
  const moved = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    const popup = menu.current
    if (!popup) return
    let detach: (() => void) | undefined
    const onToggle = (event: Event) => {
      detach?.()
      detach = (event as ToggleEvent).newState === 'open'
        ? attachFloatingPosition(trigger.current, popup, 'end')
        : undefined
    }
    popup.addEventListener('toggle', onToggle)
    return () => {
      popup.removeEventListener('toggle', onToggle)
      detach?.()
    }
  }, [Boolean(state.ids)])
  useLayoutEffect(() => {
    if (moved.current) focusMovedColumn(moved.current)
    moved.current = null
  }, [draft])
  function move(button: HTMLButtonElement, index: number, by: number) {
    moved.current = button
    setDraft(moveExportColumn(draft, index, by))
  }
  const { exportFields: keys = [], exportFormats: formats = [], exportMaxSelected: limit } = list
  const { fields, ids } = state
  const chosen = draft.filter(item => item.checked).map(item => item.key)
  const labels = new Map(columns.map(column => [column.key, column.label]))
  function configure() {
    revealTools()
    menu.current?.hidePopover()
    setDraft(exportDraft(keys, fields))
    dialog.current?.showModal()
  }
  function apply() {
    exporter.apply(chosen)
    dialog.current?.close()
    if (!ids) trigger.current?.click()
  }
  function switchMode() {
    revealTools()
    if (ids) exporter.exit()
    else exporter.start()
    requestAnimationFrame(() => trigger.current?.focus())
  }
  const queueButtons = list.exportQueueUrl && formats.map(format =>
    <button key={'queue-' + format} type="button" className={ids ? 'flint-button flint-button-secondary' : 'flint-list-action'}
      disabled={busy || ids?.size === 0} onClick={() => { menu.current?.hidePopover(); void exporter.queue(list, format) }}>
      <Icon name="queue" />{t('Queue {format}', { format: format.toUpperCase() })}
    </button>)
  return <>
    {ids ? <div className="flint-list-bulk flint-export-selection" role="group" aria-label={t('Export selected records')}>
      <strong aria-live="polite">{t('Selected {count} of {limit}', { count: ids.size, limit: limit! })}</strong>
      <button ref={trigger} type="button" className="flint-button flint-button-secondary" aria-haspopup="dialog"
        disabled={busy} onClick={configure}>{t('Columns ({count})', { count: (fields ?? keys).length })}</button>
      {formats.map(format => <button key={format} type="button" className="flint-button" disabled={busy || !ids.size}
        onClick={() => void exporter.download(list, format)}>{format.toUpperCase()}</button>)}
      {queueButtons}
      <button type="button" className="flint-button flint-button-secondary" disabled={busy || !ids.size}
        onClick={exporter.clear}>{t('Clear selection')}</button>
      <button type="button" className="flint-button flint-button-secondary" onClick={switchMode}>{t('Exit')}</button>
      {!ids.size && !state.message && <p>{t('Choose records in the table to enable downloads.')}</p>}
      {state.message && <p role={state.error ? 'alert' : 'status'} data-error={state.error || undefined}>{state.message}</p>}
    </div> : <>
      <button ref={trigger} type="button" className="flint-button flint-button-secondary" data-list-extra="" popoverTarget={id} disabled={busy}>
        <Icon name="download" />{t('Export')}<Icon name="down" />
      </button>
      <form ref={menu} id={id} popover="auto" className="flint-list-popover flint-list-export" aria-label={t('Export')}
        method="post" action={list.exportUrl} onSubmit={event => prepareExport(event.currentTarget)}>
        <input type="hidden" name="_token" />
        {fields && <input type="hidden" name="fields" value={JSON.stringify(fields)} />}
        <p>{t('All matching records')}{!!keys.length && ' · ' + t('Columns ({count})', { count: (fields ?? keys).length })}</p>
        {list.exportQueueUrl && <p className="flint-export-channel">{t('Download now')}</p>}
        {formats.map(format => <button key={format} type="submit" className="flint-list-action"
          name="format" value={format} disabled={busy}>{format.toUpperCase()}</button>)}
        {!!keys.length && <button type="button" className="flint-list-action" aria-haspopup="dialog"
          disabled={busy} onClick={configure}>{t('Configure columns')}</button>}
        {!!limit && list.exportContext && <button type="button" className="flint-list-action"
          disabled={busy} onClick={switchMode}>{t('Select records')}</button>}
        {list.exportQueueUrl && <p className="flint-export-channel">{t('Run in background')}</p>}
        {queueButtons}
        {state.error && <p role="alert">{state.message}</p>}
      </form>
    </>}
    <dialog ref={dialog} className="flint-grid-dialog flint-export-dialog" aria-label={t('Export columns')}>
      <header>
        <h2>{t('Export columns')}</h2>
        <button type="button" className="flint-list-action" aria-label={t('Close')}
          onClick={() => dialog.current?.close()}><Icon name="close" /></button>
      </header>
      <div className="flint-grid-settings datagrid-settings">
        <div className="flint-export-summary" aria-live="polite" aria-atomic="true">
          <strong>{t('Columns in file · {count} of {total}', { count: chosen.length, total: keys.length })}</strong>
          {chosen.length > 0 && <span>{exportColumnPreview(chosen, labels)}</span>}
        </div>
        <ol className="datagrid-column-list">
          {draft.map(({ key, checked }, index) => {
            const name = labels.get(key) ?? key
            return <li key={key}>
              <label><input type="checkbox" checked={checked}
                onChange={() => setDraft(draft.map(item => item.key === key ? { key, checked: !checked } : item))} />{name}</label>
              <div className="datagrid-position">
                <button type="button" disabled={!index} aria-label={t('Move {name} up', { name })}
                  onClick={event => move(event.currentTarget, index, -1)}>↑</button>
                <button type="button" disabled={index === draft.length - 1} aria-label={t('Move {name} down', { name })}
                  onClick={event => move(event.currentTarget, index, 1)}>↓</button>
              </div>
            </li>
          })}
        </ol>
      </div>
      {!chosen.length && <p role="alert" className="flint-grid-error">{t('Select at least one column.')}</p>}
      <footer>
        <button type="button" className="flint-button flint-button-secondary"
          onClick={() => setDraft(exportDraft(keys, tableExportFields(keys, columns, layout)))}>{t('As in table')}</button>
        <button type="button" className="flint-button flint-button-secondary" onClick={() => setDraft(exportDraft(keys))}>{t('Defaults')}</button>
        <button type="button" className="flint-button" disabled={busy || !chosen.length} onClick={apply}>{t('Apply')}</button>
      </footer>
    </dialog>
  </>
}
