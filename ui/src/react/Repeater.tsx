import { useEffect, useRef, useState, type ReactNode } from 'react'
import { loadRepeaters, readonlyRows, requiredColumn, type RepeatCell, type RepeaterDetails, type RepeatTable } from '../shared/repeater.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'
import '../shared/repeater.css'

const interactiveDragTarget = 'input, textarea, select, button, a, [contenteditable="true"], [contenteditable=""]'

export function Repeater({ view, prefix, children }: {
  view: RepeatTable
  prefix: string
  children?: (cell: RepeatCell, uid: string) => ReactNode
}) {
  const { t } = useLocale()
  const { group, rows, actions, busy, label, headers } = view
  const id = prefix + 'group-' + group.key
  const sectionRef = useRef<HTMLElement>(null)
  const [dragIndex, setDragIndex] = useState<number | null>(null)
  const [dropIndex, setDropIndex] = useState<number | null>(null)
  const [announcement, setAnnouncement] = useState({ text: '', seq: 0 })
  const canDrag = !!actions && group.reorderable && !busy

  function announce(position: number) {
    setAnnouncement(prev => ({
      text: t('Moved item to position {position} of {total}', { position, total: rows.length }),
      seq: prev.seq + 1,
    }))
  }

  function reorder(from: number, to: number) {
    if (!actions || from === to || to < 0 || to >= rows.length) return
    actions(group, from, 'move', to)
    announce(to + 1)
  }

  function stepMove(index: number, dir: 'up' | 'down') {
    if (!actions) return
    const target = index + (dir === 'up' ? -1 : 1)
    actions(group, index, dir)
    if (target >= 0 && target < rows.length) {
      announce(target + 1)
      requestAnimationFrame(() => {
        const rowsEl = sectionRef.current?.querySelectorAll('tbody tr.flint-repeat-row')
        const rowEl = rowsEl?.[target]
        const preferred = rowEl?.querySelector<HTMLButtonElement>(`button[data-move="${dir}"]:not(:disabled)`)
          ?? rowEl?.querySelector<HTMLButtonElement>('button[data-move]:not(:disabled)')
        preferred?.focus({ preventScroll: true })
      })
    }
  }

  return <section ref={sectionRef} className="flint-repeater" aria-labelledby={id}>
    <h3 id={id}><span data-required={actions && group.min > 0 ? '' : undefined}>{label}</span> <small aria-hidden="true">{rows.length}</small></h3>
    <p key={announcement.seq} role="status" className="flint-sr-only">{announcement.text}</p>
    {view.error && <p data-field-invalid="" className="flint-field-error">{view.error}</p>}
    {!!rows.length && <table aria-labelledby={id}>
      <thead><tr>
        {headers.map((text, index) => <th key={index} scope="col" data-required={requiredColumn(view, index) ? '' : undefined}>{text}</th>)}
        {actions && <th className="flint-repeat-actions" scope="col">{t('Actions')}</th>}
      </tr></thead>
      <tbody>{rows.map((row, index) => <tr className="flint-repeat-row" key={row.uid}
        draggable={canDrag}
        data-dragging={dragIndex === index ? 'true' : undefined}
        data-drop-target={dropIndex === index && dragIndex !== index ? 'true' : undefined}
        onDragStart={event => {
          if (!canDrag || (event.target instanceof Element && event.target.closest(interactiveDragTarget))) {
            event.preventDefault()
            return
          }
          setDragIndex(index)
          event.dataTransfer.effectAllowed = 'move'
          event.dataTransfer.setData('text/plain', String(index))
        }}
        onDragOver={event => {
          if (!canDrag || dragIndex === null) return
          event.preventDefault()
          event.dataTransfer.dropEffect = 'move'
          if (dropIndex !== index) setDropIndex(index)
        }}
        onDrop={event => {
          if (!canDrag || dragIndex === null) return
          event.preventDefault()
          reorder(dragIndex, index)
          setDragIndex(null)
          setDropIndex(null)
        }}
        onDragEnd={() => { setDragIndex(null); setDropIndex(null) }}>
        {row.cells.map((cell, i) => <td key={cell.field.key}>
          {cell.field.concealed ? null : cell.text === undefined ? children?.(cell, row.uid)
            : <Result label={headers[i]} text={cell.text} error={cell.error} id={id + '-' + row.uid + '-' + cell.field.key} />}
        </td>)}
        {actions && <td>
          {row.error && <p className="flint-field-error" data-field-invalid="">{row.error}</p>}
          <div className="flint-repeat-actions">
            {group.reorderable && <>
              <span className="flint-drag-handle" data-disabled={!canDrag ? 'true' : undefined} aria-hidden="true" title={t('Drag to reorder')}>⠿</span>
              <button type="button" data-move="up" className="flint-icon-button" aria-label={t('Move up')} title={t('Move up')}
                disabled={busy || !index} onClick={() => stepMove(index, 'up')}><Icon name="chevron" /></button>
              <button type="button" data-move="down" className="flint-icon-button" aria-label={t('Move down')} title={t('Move down')}
                disabled={busy || index === rows.length - 1} onClick={() => stepMove(index, 'down')}><Icon name="chevron" /></button>
            </>}
            <button type="button" className="flint-icon-button" aria-label={t('Remove item')} title={t('Remove item')}
              disabled={busy} onClick={() => actions(group, index, 'remove')}><Icon name="trash" /></button>
          </div>
        </td>}
      </tr>)}</tbody>
    </table>}
    {actions ? <button type="button" className="flint-button flint-button-secondary" disabled={busy || rows.length >= group.max}
      onClick={() => actions(group, 0, 'add')}><Icon name="plus" />{t('Add item')}</button>
      : !rows.length && <p>{t('No records found.')}</p>}
  </section>
}

export function Result({ label, id, text, error }: { label: string, id: string, text: string, error?: string }) {
  return <div className="flint-field flint-computed" data-field-invalid={error ? '' : undefined}>
    <label htmlFor={id}>{label}</label>
    <output id={id} aria-describedby={error ? id + '-error' : undefined}>{text}</output>
    {error && <p id={id + '-error'} className="flint-field-error">{error}</p>}
  </div>
}

export function RepeaterPreview({ url }: { url: string }) {
  const { language, t } = useLocale()
  const [data, setData] = useState<RepeaterDetails | null>()
  const [retry, refresh] = useState(0)
  useEffect(() => {
    const request = new AbortController()
    setData(undefined)
    loadRepeaters(url, request.signal).then(
      data => { if (!request.signal.aborted) setData(data) },
      () => { if (!request.signal.aborted) setData(null) },
    )
    return () => request.abort()
  }, [url, retry, language])
  if (data === null) return <button className="flint-button flint-button-secondary" type="button"
    onClick={() => refresh(retry + 1)}>{t('Reload records')}</button>
  if (!data) return <p role="status">{t('Loading records…')}</p>
  return <>{data.repeaters.map(group =>
    <Repeater key={group.key} prefix="preview-" view={readonlyRows(group, language, data.rows[group.key])} />)}</>
}
