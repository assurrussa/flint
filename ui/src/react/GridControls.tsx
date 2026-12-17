import { useId, useRef, useState } from 'react'
import type { GridColumn } from '../datagrid/contract.ts'
import { GridLayoutEditor } from '../datagrid/react/GridLayoutEditor.tsx'
import type { GridViews, GridViewSnapshot } from '../shared/gridControls.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

export function GridControls({ grid, state, columns, busy }: {
  grid: GridViews, state: GridViewSnapshot, columns: GridColumn[], busy: boolean
}) {
  const { t } = useLocale()
  const id = useId()
  const dialog = useRef<HTMLDialogElement>(null)
  const [name, setName] = useState('')
  const [deleting, setDeleting] = useState('')
  const active = state.views.find(view => view.id === state.active)
  const blank = !name.trim()
  const option = (key: string, label: string) => label + (state.defaultID === key ? ' ★' : '')
  return <>
    {state.views.length > 0 && <select className="flint-grid-views" aria-label={t('Saved views')}
      value={state.modified ? '~' : state.active} disabled={busy || state.busy} onChange={event => grid.select(event.target.value)}>
      {state.modified && <option value="~" disabled>{active?.name} · {t('Modified view')}</option>}
      <option value="">{option('', t('Original view'))}</option>
      {state.views.map(view => <option key={view.id} value={view.id}>{option(view.id, view.name)}</option>)}
    </select>}
    <button type="button" className="flint-button flint-button-secondary flint-list-tool" aria-haspopup="dialog"
      aria-label={t('Customize view')} title={t('Customize view')}
      disabled={busy} onClick={() => { setName(active?.name ?? ''); setDeleting(''); dialog.current?.showModal() }}>
      <Icon name="grid" /><span>{t('Customize view')}</span>
    </button>
    {state.error && <span role="alert" className="flint-grid-error">{t(state.error)}</span>}
    <dialog ref={dialog} className="flint-grid-dialog" aria-labelledby={id}>
      <header>
        <h2 id={id}>{t('Customize view')}</h2>
        <button type="button" className="flint-list-action" aria-label={t('Close')}
          onClick={() => dialog.current?.close()}><Icon name="close" /></button>
      </header>
      <div className="flint-grid-settings">
        <GridLayoutEditor columns={columns} layout={state.layout} onLayoutChange={grid.update} translate={t} />
        {state.canSave && <section className="flint-grid-saved">
          <h3>{active?.name ?? t('Saved views')}</h3>
          <p>{t('Save columns, filters, search and sort together.')}</p>
          <label className="flint-field">{t('View name')}
            <input maxLength={80} value={name} onChange={event => setName(event.target.value)} />
          </label>
          <div className="flint-grid-options">
            <button type="button" className="flint-button flint-button-secondary" disabled={state.busy || blank}
              onClick={() => grid.save(name.trim())}>{t('Save as new')}</button>
            {state.active !== state.defaultID && <button type="button" className="flint-button flint-button-secondary"
              disabled={state.busy} onClick={() => grid.setDefault(state.active)}>{t('Make default')}</button>}
            {active?.personal && <>
              <button type="button" className="flint-button flint-button-secondary"
                disabled={state.busy || blank || name.trim() === active.name} onClick={() => grid.rename(active.id, name.trim())}>{t('Rename')}</button>
              <button type="button" className="flint-button flint-button-secondary" disabled={state.busy}
                onClick={() => grid.overwrite(active.id)}>{t('Update view')}</button>
              {deleting === active.id ? <>
                <button type="button" className="flint-button flint-button-danger" disabled={state.busy}
                  onClick={() => { setDeleting(''); grid.remove(active.id) }}>{t('Confirm deletion')}</button>
                <button type="button" className="flint-button flint-button-secondary"
                  onClick={() => setDeleting('')}>{t('Cancel')}</button>
              </> : <button type="button" className="flint-button flint-button-danger"
                disabled={state.busy} onClick={() => setDeleting(active.id)}>{t('Delete view')}</button>}
            </>}
          </div>
        </section>}
      </div>
      {state.error && <p role="alert" className="flint-grid-error">{t(state.error)}</p>}
      <footer>
        <button type="button" className="flint-button flint-button-secondary" onClick={grid.reset}>{t('Reset layout')}</button>
        <button type="button" className="flint-button" onClick={() => dialog.current?.close()}>{t('Done')}</button>
      </footer>
    </dialog>
  </>
}
