import { useEffect, useLayoutEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { DataGrid } from '../datagrid/react/DataGrid.tsx'
import { GridImage } from '../datagrid/react/GridImage.tsx'
import type { Field, FieldChoice, FieldValue, FormProps } from '../shared/contracts.ts'
import type { NestedEditor } from '../shared/editor.ts'
import { localized } from '../shared/locale.ts'
import { resourceSearch } from '../shared/list.ts'
import { openFormDialog } from '../shared/presentation.ts'
import { createRelations, createRelationTable, maxRelationSelection, relationLabel, relationRows, type RelationTab } from '../shared/relations.ts'
import { useLocale } from './locale.ts'
import '../shared/relations.css'

export function useRelations(url?: string) {
  const { language } = useLocale()
  const tabs = useMemo(() => createRelations(url), [url])
  const state = useSyncExternalStore(tabs.subscribe, tabs.getState)
  useEffect(() => { void tabs.load() }, [language, tabs])
  return { ...state, refresh: tabs.refresh }
}

export function RelationTabs({ relations, selected, select }: {
  relations: RelationTab[], selected: string, select: (key: string) => void
}) {
  return relations.map(tab => <button key={tab.key} type="button" role="tab" id={'related-tab-' + tab.key}
    aria-controls={'related-panel-' + tab.key} aria-selected={tab.key === selected}
    tabIndex={tab.key === selected ? 0 : -1} value={tab.key} onClick={() => select(tab.key)}>{relationLabel(tab)}</button>)
}

interface TableProps {
  tab: RelationTab
  active?: boolean
  refresh: () => void
  cancel?: () => void
  renderForm?: (form: FormProps, callbacks: NestedEditor) => ReactNode
}

function PivotInputs({
  prefix,
  fields,
  choices,
  values,
  errors,
  disabled,
  onChange,
}: {
  prefix: string
  fields: Field[]
  choices?: Record<string, FieldChoice[]>
  values: Record<string, FieldValue>
  errors?: Record<string, string>
  disabled?: boolean
  onChange: (key: string, value: FieldValue) => void
}) {
  const { language, t } = useLocale()
  return (
    <div className="flint-pivot-modal-fields">
      {fields.map(pf => {
        const inputId = `${prefix}-${pf.key}`
        const err = errors?.[pf.key]
        const errId = err ? `${inputId}-error` : undefined
        const val = values[pf.key]
        const opts = choices?.[pf.key]
        return (
          <div key={pf.key} className="flint-field" data-field-invalid={err ? '' : undefined} data-required={pf.required ? '' : undefined}>
            <label htmlFor={inputId}>{localized(language, pf.label, pf.labels)}</label>
            {pf.kind === 'boolean' ? (
              <input id={inputId} type="checkbox" checked={val === true} disabled={disabled}
                aria-invalid={!!err || undefined} aria-describedby={errId}
                onChange={e => onChange(pf.key, e.currentTarget.checked)} />
            ) : pf.kind === 'select' && opts ? (
              <select id={inputId} value={val == null ? '' : String(val)} disabled={disabled}
                required={pf.required} aria-invalid={!!err || undefined} aria-describedby={errId}
                onChange={e => onChange(pf.key, e.currentTarget.value === '' && pf.nullable ? null : e.currentTarget.value)}>
                <option value="">{t('Choose an option')}</option>
                {opts.map(c => <option key={c.value} value={c.value}>{c.label}</option>)}
              </select>
            ) : pf.kind === 'date' ? (
              <input id={inputId} type="date" value={typeof val === 'string' ? val : ''} disabled={disabled}
                required={pf.required} aria-invalid={!!err || undefined} aria-describedby={errId}
                onChange={e => onChange(pf.key, e.currentTarget.value === '' && pf.nullable ? null : e.currentTarget.value)} />
            ) : pf.kind === 'textarea' ? (
              <textarea id={inputId} rows={2} value={val == null ? '' : String(val)} disabled={disabled}
                required={pf.required} aria-invalid={!!err || undefined} aria-describedby={errId}
                onChange={e => onChange(pf.key, e.currentTarget.value === '' && pf.nullable ? null : e.currentTarget.value)} />
            ) : (
              <input id={inputId} type="text" inputMode={pf.kind === 'integer' ? 'numeric' : undefined}
                value={val == null ? '' : String(val)} disabled={disabled}
                required={pf.required} aria-invalid={!!err || undefined} aria-describedby={errId}
                onChange={e => onChange(pf.key, e.currentTarget.value === '' && pf.nullable ? null : e.currentTarget.value)} />
            )}
            {err && <p id={errId} className="flint-field-error">{err}</p>}
          </div>
        )
      })}
    </div>
  )
}

function Table({ tab, active, refresh, cancel, renderForm }: TableProps) {
  const { language, t } = useLocale()
  const picker = !!cancel
  const url = picker ? tab.candidatesUrl! : tab.url
  const [table] = useState(() => createRelationTable(url, refresh))
  const { page, busy, writing, error, selected, form, filters, editingPivot, pivotErrors } = useSyncExternalStore(table.subscribe, table.getState)
  useEffect(() => { void table.load() }, [table])
  useLayoutEffect(() => { if (active === false) table.deactivate() }, [active, table])
  const [choosing, setChoosing] = useState(false)
  const [filtering, setFiltering] = useState(false)
  const [attachPivot, setAttachPivot] = useState<Record<string, FieldValue>>({})
  const [editPivotValues, setEditPivotValues] = useState<Record<string, FieldValue>>({})
  useEffect(() => {
    if (editingPivot) setEditPivotValues({ ...(editingPivot.pivot ?? {}) })
  }, [editingPivot])
  const dialog = useRef<HTMLDialogElement>(null)
  const pivotDialog = useRef<HTMLDialogElement>(null)
  const attachButton = useRef<HTMLButtonElement>(null)
  const pivotTrigger = useRef<HTMLButtonElement | null>(null)
  const writingRef = useRef(false)
  writingRef.current = !!writing
  useLayoutEffect(() => {
    const element = dialog.current
    if (!element) return
    return openFormDialog(element, () => {
      element.querySelector<HTMLButtonElement>('[data-picker-cancel]')?.click()
    }, attachButton.current ?? undefined)
  }, [choosing])
  useLayoutEffect(() => {
    const element = pivotDialog.current
    if (!element) return
    return openFormDialog(element, () => {
      if (!writingRef.current) table.closePivot()
    }, pivotTrigger.current ?? undefined)
  }, [editingPivot, table])
  const fields = page && relationRows(page, language, !!renderForm, tab, picker)
  const search = page && resourceSearch(page.resource)
  const attach = !!renderForm && !!tab.candidatesUrl && !!tab.attachUrl
  const newURL = renderForm && tab.createUrl
  const saved = () => { setChoosing(false); table.refresh() }
  return <>
    {renderForm && (newURL || attach || fields?.rows.some(row => row.actions.length > 0)) &&
      <p className="flint-relation-note">{t('Changes here are saved immediately, even if you cancel the main form.')}</p>}
    <div className="flint-relation-toolbar">
      {search && <input className="flint-relation-search" type="search" aria-label={t('Search')} placeholder={t('Search')}
        value={filters[search.key] ?? ''} onChange={event => table.filter(search.key, event.target.value, true)}
        onKeyDown={event => { if (event.key === 'Enter') { event.preventDefault(); table.apply() } }} />}
      {!!fields?.filters.length && <button className="flint-button flint-button-secondary" type="button"
        aria-expanded={filtering} onClick={() => setFiltering(!filtering)}>{t('Filters')}</button>}
      {newURL && <button className="flint-button" type="button" disabled={busy}
        onClick={() => void table.open(newURL)}>{t('Add record')}</button>}
      {attach && <button className="flint-button" type="button" disabled={busy} ref={attachButton}
        onClick={() => setChoosing(true)}>{t('Attach')}</button>}
    </div>
    {filtering && <div className="flint-filter-fields flint-relation-filters">
      {fields?.filters.map(field => <label key={field.key} className="flint-field">
        {localized(language, field.label, field.labels)}
        {field.kind === 'toggle' ? <input type="checkbox" checked={filters[field.key] === 'true'}
          onChange={event => table.filter(field.key, event.target.checked ? 'true' : '')} />
          : field.choices ? <select value={filters[field.key] ?? ''}
            onChange={event => table.filter(field.key, event.target.value)}>
            <option value="">{t('Any')}</option>
            {field.choices.map(choice => <option key={choice.value} value={choice.value}>{choice.label}</option>)}
          </select> : <input value={filters[field.key] ?? ''} onChange={event => table.filter(field.key, event.target.value)}
            onKeyDown={event => { if (event.key === 'Enter') { event.preventDefault(); table.apply() } }} />}
      </label>)}
      <div className="flint-actions">
        <button type="button" className="flint-button" disabled={busy} onClick={() => table.apply()}>{t('Apply filters')}</button>
        <button type="button" className="flint-button flint-button-secondary" disabled={busy} onClick={table.reset}>{t('Reset')}</button>
      </div>
    </div>}
    {error && <div role="alert" className="flint-alert">{t(error)} <button type="button" className="flint-button flint-button-secondary"
      onClick={() => void table.load()}>{t('Reload records')}</button></div>}
    {!page && busy && <p role="status">{t('Loading records…')}</p>}
    {selected.length >= maxRelationSelection && <p className="flint-relation-note" role="status">
      {t('Select up to {count} records at a time.', { count: maxRelationSelection })}</p>}
    {fields && page && <DataGrid label={tab.title} busy={busy} columns={fields.columns} rows={fields.rows}
      sort={page.sort} onSort={table.apply} pagination={page} pager={page.gridPager} onNavigate={table.load}
      paginationLabel={t('Pagination')} previousLabel={t('Previous')} nextLabel={t('Next')} sizeLabel={t('Rows per page')}
      actionsLabel={t('Actions')} emptyLabel={t('No records found.')}
      renderActions={fields.rows.some(row => row.actions.length > 0) ? row => <div className="datagrid-action-list">
        {row.actions.map(action => <button key={action.key} type="button" className="flint-button flint-button-secondary"
          disabled={busy} onClick={event => {
            if (action.key === 'pivot') pivotTrigger.current = event.currentTarget
            void table.action(row, action.key)
          }}>{action.label}</button>)}
      </div> : undefined}
      renderCell={(row, column) => column.image
        ? <GridImage value={row.values[column.key]} display={column.image} alt={column.label} />
        : row.downloads[column.key] ? <a href={row.downloads[column.key]} download>{t('Download')}</a>
        : row.badges[column.key] ? <span className="flint-record-badge" data-tone={row.badges[column.key]?.tone}>{row.badges[column.key]?.label}</span>
        : (() => {
            const value = row.values[column.key]
            return value && typeof value === 'object' ? JSON.stringify(value) : value ?? '—'
          })()}
      renderLeadingCell={picker ? row => row.canAttach && <label className="flint-checkbox">
        <input type="checkbox" aria-label={t('Select record {id}', { id: row.id })}
          disabled={busy || (selected.length >= maxRelationSelection && !selected.includes(row.id))}
          checked={selected.includes(row.id)} onChange={() => table.select(row.id)} />
      </label> : undefined} />}
    {cancel && pivotErrors?._form && !error && <p role="alert" className="flint-alert">{t(pivotErrors._form)}</p>}
    {cancel && !!tab.pivotFields?.length && (
      <PivotInputs
        prefix={`attach-pivot-${tab.key}`}
        fields={tab.pivotFields}
        choices={tab.pivotChoices}
        values={attachPivot}
        errors={pivotErrors}
        disabled={busy}
        onChange={(k, v) => setAttachPivot(prev => ({ ...prev, [k]: v }))}
      />
    )}
    {cancel && <footer className="flint-editor-actions flint-actions">
      <button className="flint-button flint-button-secondary" type="button" data-picker-cancel="" disabled={writing} onClick={cancel}>{t('Cancel')}</button>
      <button className="flint-button" type="button" disabled={busy || !selected.length}
        onClick={() => void table.attach(tab.attachUrl!, tab.pivotFields?.length ? attachPivot : undefined)}>{t('Attach')}{selected.length ? ' (' + selected.length + ')' : ''}</button>
    </footer>}
    {editingPivot && editingPivot.pivotUrl && !!tab.pivotFields?.length && createPortal(
      <dialog ref={pivotDialog} className="flint-editor-dialog" data-surface="modal" aria-labelledby="flint-pivot-edit-title">
        <div className="flint-edit">
          <header className="flint-heading"><h1 id="flint-pivot-edit-title">{t('Edit pivot')} · #{editingPivot.id}</h1></header>
          <form className="flint-panel flint-form" onSubmit={e => {
            e.preventDefault()
            e.stopPropagation()
            void table.updatePivot(editingPivot.pivotUrl!, editPivotValues)
          }}>
            {(error || pivotErrors?._form) && <p role="alert" className="flint-alert">{t(error || pivotErrors?._form || '')}</p>}
            <PivotInputs
              prefix={`edit-pivot-${tab.key}-${editingPivot.id}`}
              fields={tab.pivotFields}
              choices={tab.pivotChoices}
              values={editPivotValues}
              errors={pivotErrors}
              disabled={busy}
              onChange={(k, v) => setEditPivotValues(prev => ({ ...prev, [k]: v }))}
            />
            <footer className="flint-actions flint-editor-actions">
              <button type="button" className="flint-button flint-button-secondary" disabled={writing} onClick={table.closePivot}>{t('Cancel')}</button>
              <button type="submit" className="flint-button" disabled={busy}>{t('Save')}</button>
            </footer>
          </form>
        </div>
      </dialog>,
      document.body,
    )}
    {choosing && createPortal(<dialog className="flint-editor-dialog flint-relation-picker" ref={dialog} data-wide="" data-surface="modal"
      aria-labelledby="flint-attach-title">
      <div className="flint-edit">
        <header className="flint-heading"><h1 id="flint-attach-title">{t('Attach records')} · {tab.title}</h1></header>
        <Table tab={tab} cancel={() => setChoosing(false)} refresh={saved} />
      </div>
    </dialog>, document.body)}
    {form && renderForm && createPortal(renderForm(form, { dismiss: table.closeForm, saved: table.refresh }), document.body)}
  </>
}

export function RelationPanel({ active, ...props }: TableProps & { active: boolean }) {
  const [visited, setVisited] = useState(active)
  useEffect(() => { if (active) setVisited(true) }, [active])
  return <div className="flint-relation" role="tabpanel" id={'related-panel-' + props.tab.key}
    aria-labelledby={'related-tab-' + props.tab.key} hidden={!active}>
    {(visited || active) && <Table {...props} active={active} />}
  </div>
}
