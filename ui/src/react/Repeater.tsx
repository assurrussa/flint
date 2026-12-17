import { useEffect, useState, type ReactNode } from 'react'
import { loadRepeaters, readonlyRows, requiredColumn, type RepeatCell, type RepeaterDetails, type RepeatTable } from '../shared/repeater.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'
import '../shared/repeater.css'

export function Repeater({ view, prefix, children }: {
  view: RepeatTable
  prefix: string
  children?: (cell: RepeatCell, uid: string) => ReactNode
}) {
  const { t } = useLocale()
  const { group, rows, actions, busy, label, headers } = view
  const id = prefix + 'group-' + group.key
  return <section className="flint-repeater" aria-labelledby={id}>
    <h3 id={id}><span data-required={actions && group.min > 0 ? '' : undefined}>{label}</span> <small aria-hidden="true">{rows.length}</small></h3>
    {view.error && <p data-field-invalid="" className="flint-field-error">{view.error}</p>}
    {!!rows.length && <table aria-labelledby={id}>
      <thead><tr>
        {headers.map((text, index) => <th key={index} scope="col" data-required={requiredColumn(view, index) ? '' : undefined}>{text}</th>)}
        {actions && <th className="flint-repeat-actions" scope="col">{t('Actions')}</th>}
      </tr></thead>
      <tbody>{rows.map((row, index) => <tr className="flint-repeat-row" key={row.uid}>
        {row.cells.map((cell, i) => <td key={cell.field.key}>
          {cell.field.concealed ? null : cell.text === undefined ? children?.(cell, row.uid)
            : <Result label={headers[i]} text={cell.text} error={cell.error} id={id + '-' + row.uid + '-' + cell.field.key} />}
        </td>)}
        {actions && <td>
          {row.error && <p className="flint-field-error" data-field-invalid="">{row.error}</p>}
          <div className="flint-repeat-actions">
            {group.reorderable && <>
              <button type="button" className="flint-icon-button" aria-label={t('Move up')} title={t('Move up')}
                disabled={busy || !index} onClick={() => actions(group, index, 'up')}><Icon name="chevron" /></button>
              <button type="button" className="flint-icon-button" aria-label={t('Move down')} title={t('Move down')}
                disabled={busy || index === rows.length - 1} onClick={() => actions(group, index, 'down')}><Icon name="chevron" /></button>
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
