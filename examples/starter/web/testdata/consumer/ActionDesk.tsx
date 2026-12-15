import { useEffect, useRef, useState } from 'react'
import { RecordActionButton, panelRequest, type ActionDescriptor } from '@assurrussa/flint-react'
import { deskLabels, deskLink, remainingSelection, type DeskData } from './pages/actionDesk'
import './pages/actionDesk.css'

type Desk = DeskData<ActionDescriptor>

export default function ActionDesk({ title, data, locale, tickets }: {
  title: string, data: Desk, locale?: string, tickets: boolean
}) {
  const [desk, setDesk] = useState(data)
  const [selected, setSelected] = useState<string[]>([])
  const all = useRef<HTMLInputElement>(null)
  const active = useRef<AbortController | undefined>(undefined)
  useEffect(() => () => active.current?.abort(), [])
  const labels = deskLabels(tickets, locale)

  async function refreshPage(reason: string) {
    active.current?.abort()
    const request = new AbortController()
    active.current = request
    const result = await panelRequest<Desk>(desk.refreshUrl, { signal: request.signal })
    if (!result.response.ok || !Array.isArray(result.data?.rows) || request.signal.aborted) throw new Error()
    setDesk(result.data)
    setSelected(ids => remainingSelection(reason, ids, result.data.rows))
    return result.data.action
  }

  const actions = { action: desk.action, onRefresh: refreshPage, focusFallback: () => all.current }
  return <div className="action-desk">
    <header className="flint-heading"><h1>{title}</h1></header>
    <section className="flint-panel">
      <div className="desk-toolbar">
        <form action={desk.url}>
          <label>{labels.filter}
            <select name="filter" defaultValue={desk.filter}>
              <option value="">{labels.all}</option>
              {labels.items.map(item => <option key={item.key} value={item.key}>{item.text}</option>)}
            </select>
          </label>
          <label>{labels.sort}
            <select name="sort" defaultValue={desk.descending ? 'desc' : 'asc'}>
              <option value="asc">{labels.oldest}</option><option value="desc">{labels.newest}</option>
            </select>
          </label>
          <button type="submit" className="flint-button flint-button-secondary">{labels.apply}</button>
        </form>
        <RecordActionButton {...actions} selectedIds={selected} />
      </div>
      <table aria-label={title}>
        <thead><tr>
          <th><input ref={all} type="checkbox" aria-label={labels.selectAll}
            checked={!!desk.rows.length && selected.length === desk.rows.length}
            onChange={event => setSelected(event.target.checked ? desk.rows.map(row => row.id) : [])} /></th>
          <th>{labels.item}</th><th>{labels.filter}</th><th>{labels.action}</th>
        </tr></thead>
        <tbody>
          {!desk.rows.length && <tr><td colSpan={4}>{labels.empty}</td></tr>}
          {desk.rows.map(row => <tr key={row.id} data-selected={selected.includes(row.id)}>
            <td><input type="checkbox" aria-label={labels.select + ' #' + row.id} checked={selected.includes(row.id)}
              onChange={event => setSelected(event.target.checked ? [...selected, row.id] : selected.filter(id => id !== row.id))} /></td>
            <th scope="row"><span>#{row.id}</span> {labels.description(row)}</th>
            <td>{labels.state(row)}</td>
            <td><RecordActionButton {...actions} recordId={row.id} /></td>
          </tr>)}
        </tbody>
      </table>
      <footer>
        {desk.page > 1 && <a href={deskLink(desk, desk.page - 1)}>{labels.previous}</a>}
        <span>{labels.page} {desk.page}</span>
        {desk.hasNext && <a href={deskLink(desk, desk.page + 1)}>{labels.next}</a>}
      </footer>
    </section>
  </div>
}
