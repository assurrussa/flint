import slots from 'virtual:flint-slots'
import { InfiniteScroll, router } from '@inertiajs/react'
import { Fragment, type ComponentType, type FormEvent, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react'

import type { ListProps, ListRecord } from '../shared/contracts.ts'
import { feedbackWithin } from '../shared/feedback.ts'
import { createViewReporter } from '../shared/history.ts'
import { actionCatalog, fieldBadge, recordActionControls } from '../shared/recordActions.ts'
import { ActionDialog } from './ActionDialog.tsx'
import { exportChecks, exportScope, keepListExport, resumeListExport } from '../shared/listExport.ts'
import { ExportControls } from './ExportControls.tsx'
import { ImportDialog } from './ImportDialog.tsx'
import { appliedSearchFilters, createListActions, display, formQuerySuffix, listFilterURL, listSearchFilters, pageURL, preventRepeatedEnter, recordChanges, type ListFilter, listResult, rowActionGroups, rowActionTrigger, selectableRows, toggleChecked, watchListNavigation, withoutListFilter } from '../shared/list.ts'
import { isDialogBackdrop, viewedRecord, loadDetail, resolvedDetail, type DetailResult, recordDetailProps, recordDetailSlot, recordFieldHref, recordMediaSource, recordAttachmentsURL, loadRecordAttachments, loadRecordFileSizes, recordFilePreviewURL, recordFileSize, type RecordAttachments, type RecordDetailProps } from '../shared/recordDetail.ts'
import { localized, recordCount } from '../shared/locale.ts'
import { isRangeFilterKind, parseRange } from '../shared/temporal.ts'
import { afterListReset, openResourceForm, recordTitle, restoreListFocus } from '../shared/presentation.ts'
import { rememberRecord } from '../shared/recordNavigation.ts'
import { createGridViews, gridQueryHint, gridScope, resourceListPager } from '../shared/gridViews.ts'
import { columnMinimum, confirmBatch } from '../shared/gridControls.ts'
import { GridControls } from './GridControls.tsx'
import { RepeaterPreview } from './Repeater.tsx'
import { DetailLayout } from './DetailLayout.tsx'
import { InlineEdit } from './InlineEdit.tsx'
import { BatchEditor } from './BatchEditor.tsx'
import { batchEditRowLabel } from '../shared/batchEditor.ts'
import '../shared/list.css'
import '../shared/activeFilters.css'
import '../shared/presentation.css'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'
import { ImagePreview, type PreviewImage } from './ImagePreview.tsx'
import { RowActions } from './RowActions.tsx'
import { Shell } from './Shell.tsx'
import { SlotOutlet } from './SlotOutlet.tsx'
import { DataGrid } from '../datagrid/react/DataGrid.tsx'
import { Pager } from '../datagrid/react/Pager.tsx'
import { GridImage } from '../datagrid/react/GridImage.tsx'

function FilterControl({ filter, value }: { filter: ListFilter, value: string }) {
  const { language, t } = useLocale()
  const id = 'filter-' + filter.key
  const name = 'filter.' + filter.key
  const label = localized(language, filter.label, filter.labels)
  if (filter.kind === 'toggle') {
    return <label className="flint-filter-toggle">
      <input id={id} name={name} type="checkbox" value="true" defaultChecked={toggleChecked(value, filter.defaultChecked)} />
      {label}
    </label>
  }
  if (isRangeFilterKind(filter.kind)) {
    const { from, to } = parseRange(value)
    const inputType = filter.kind === 'date_range' ? 'date' : 'text'
    const inputMode = filter.kind === 'int_range' ? 'numeric'
      : filter.kind === 'decimal_range' || filter.kind === 'number_range' ? 'decimal' : undefined
    return (
      <div className="flint-field">
        <label htmlFor={id + '-from'}>{label}</label>
        <div className="flint-range-filter">
          <input id={id + '-from'} name={name + '.from'} type={inputType} inputMode={inputMode}
            placeholder={t('From')} aria-label={`${label} — ${t('From')}`} defaultValue={from} />
          <span aria-hidden="true">–</span>
          <input id={id + '-to'} name={name + '.to'} type={inputType} inputMode={inputMode}
            placeholder={t('To')} aria-label={`${label} — ${t('To')}`} defaultValue={to} />
        </div>
      </div>
    )
  }
  return (
    <div className="flint-field">
      <label htmlFor={id}>{label}</label>
      {filter.choices ? (
          <select id={id} name={name} defaultValue={value}>
            <option value="">{t('Any')}</option>
            {filter.choices.map(choice => <option key={choice.value} value={choice.value}>{choice.label}</option>)}
          </select>
        ) : <input id={id} name={name} type={filter.kind === 'date' ? 'date' : 'text'} defaultValue={value}
          inputMode={filter.kind === 'integer' ? 'numeric' : filter.kind === 'decimal' || filter.kind === 'float' ? 'decimal' : undefined} />}
    </div>
  )
}

export function IndexPage(props: ListProps) {
  const { resource, filters = {}, pageSize, total } = props
  const formSuffix = formQuerySuffix(props)
  const exportKey = exportScope(props)
  const exporter = useMemo(() => resumeListExport(router, exportKey), [exportKey])
  const exportState = useSyncExternalStore(exporter.subscribe, exporter.getState)
  const currentExporter = useRef(exporter)
  useLayoutEffect(() => {
    currentExporter.current = exporter
    keepListExport(router, exportKey, exporter)
    return exporter.cancel
  }, [exportKey, exporter])
  useEffect(() => restoreListFocus(resource), [resource])
  const columns = resource.fields.filter(field => field.read && !field.hideOnIndex)
  const detailFields = resource.fields.filter(field => field.read && !field.hideOnDetail)
  const { language, t } = useLocale()
  const title = localized(language, resource.title, resource.titles)
  const gridColumns = columns.map(field => ({ key: field.key, label: localized(language, field.label, field.labels),
    minWidth: columnMinimum(field), sortable: field.sortable, image: field.display }))
  const scope = gridScope(props)
  const grid = useMemo(() => createGridViews(props, url => router.get(url)), [scope])
  const layoutState = useSyncExternalStore(grid.subscribe, grid.getSnapshot)
  const pager = resourceListPager(props, layoutState)
  useEffect(() => { grid.sync(props) }, [grid, props])
  useLayoutEffect(() => () => grid.dispose(), [grid])
  const [actions] = useState(() => createListActions(router))
  const { busy, error, message, needsRefresh, conflict, actionForm } = useSyncExternalStore(actions.subscribe, actions.getState)
  const [editingCells, setEditingCells] = useState(0)
  const trackEditor = useCallback(() => {
    setEditingCells(count => count + 1)
    return () => setEditingCells(count => count - 1)
  }, [])
  const [navigating, setNavigating] = useState(false)
  const { searchField, searchValue, filterFields, activeFilters, filterCount, rows, empty } =
    listResult(props, language, busy || navigating, error)
  const [filtersOpen, setFiltersOpen] = useState(false)
  const [moreTools, setMoreTools] = useState(false)
  const [importTrigger, setImportTrigger] = useState<HTMLButtonElement>()
  // Refreshes replace the visible rows. Keep the original selection so a
  // subsequent column fill can never silently expand to every loaded record.
  const [batchSelection, setBatchSelection] = useState<string[]>()
  useLayoutEffect(() => watchListNavigation(router, pending => {
    if (pending) {
      setImportTrigger(undefined)
      setBatchSelection(undefined)
      currentExporter.current.cancel()
    }
    setNavigating(pending)
  }), [])
  const exportBusy = busy || layoutState.busy || navigating || exportState.busy || !!batchSelection
  const changes = recordChanges(resource, conflict)
  const catalog = useMemo(() => actionCatalog(props), [props.recordActions, props.gridScroll?.data])
  const [viewedID, setViewedID] = useState<string>()
  const [reportView] = useState(createViewReporter)
  const detailSource = viewedRecord(props, viewedID)
  const [detailResult, setDetailResult] = useState<DetailResult>()
  const [detailAttempt, setDetailAttempt] = useState(0)
  const viewed = resolvedDetail(detailSource, detailResult)
  useLayoutEffect(() => {
    setDetailResult(undefined)
    if (!detailSource?.detailUrl) return
    const request = new AbortController()
    void loadDetail(detailSource, request.signal).then(data => {
      if (!request.signal.aborted) setDetailResult(data)
    })
    return () => request.abort()
  }, [detailSource, detailAttempt])
  const dialog = useRef<HTMLDialogElement>(null)
  const backdrop = useRef(false)
  const Detail = slots[recordDetailSlot(resource.key)] as ComponentType<RecordDetailProps> | undefined
  const [fileSizes, setFileSizes] = useState<{ row: ListRecord, sizes: Record<string, number> }>()
  useEffect(() => {
    if (Detail || !viewed?.fileInfo) return
    const request = new AbortController()
    void loadRecordFileSizes(viewed, request.signal, resource.fields).then(sizes => {
      if (!request.signal.aborted) setFileSizes({ row: viewed, sizes })
    })
    return () => request.abort()
  }, [Detail, viewed, resource.fields])
  const [attachments, setAttachments] = useState<{ row: ListRecord; data: RecordAttachments } | null>(null)
  const attachmentsLink = viewed && !Detail && props.detailAttachments ? recordAttachmentsURL(resource.url, viewed.id) : ''
  useEffect(() => {
    setAttachments(null)
    if (!attachmentsLink || !viewed) return
    const request = new AbortController()
    void loadRecordAttachments(attachmentsLink, request.signal).then(result => {
      if (!request.signal.aborted) setAttachments({ row: viewed, data: result })
    })
    return () => request.abort()
  }, [attachmentsLink, viewed])
  const gallery = attachments?.row === viewed && attachments.data.link === attachmentsLink ? attachments.data : null
  const imageDialog = useRef<HTMLDialogElement>(null)
  const [image, setImage] = useState<PreviewImage | null>(null)
  function openImage(src: string, alt: string) {
    setImage({ src, alt })
    imageDialog.current?.showModal()
  }
  function previewImage(label: string, fullSize?: string) {
    return { label: t('Open image: {name}', { name: label }), open: (src: string, alt: string) => openImage(fullSize || src, alt) }
  }

  function filter(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!busy) router.get(listFilterURL(props, new FormData(event.currentTarget), gridQueryHint(layoutState)))
  }

  function search(term: string) {
    if (busy || !searchField) return
    const next = listSearchFilters(filters, searchField.key, term)
    router.get(pageURL({ ...props, filters: next }, gridQueryHint(layoutState)), {}, {
      onBeforeUpdate: term.trim() ? undefined : afterListReset(resource, 'search'),
    })
  }

  function submitSearch(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    search(String(new FormData(event.currentTarget).get('search') ?? ''))
  }

  function resetFilters() {
    if (busy || navigating || layoutState.busy) return
    const next = appliedSearchFilters(props)
    router.get(pageURL({ ...props, filters: next }, gridQueryHint(layoutState)), {}, {
      onBeforeUpdate: afterListReset(resource, 'filters'),
    })
  }

  function removeFilter(key: string, index: number) {
    if (busy || navigating || layoutState.busy) return
    router.get(withoutListFilter(props, key, gridQueryHint(layoutState)), {}, {
      onBeforeUpdate: afterListReset(resource, 'filters', index),
    })
  }

  useEffect(() => { if (props.openRecord) view(props.openRecord) }, [props.openRecord?.id])
  useLayoutEffect(() => {
    if (viewed || !detailSource) reportView(viewed)
  }, [detailSource?.id, viewed?.id])
  useLayoutEffect(() => {
    if (detailSource && dialog.current) return feedbackWithin(dialog.current)
    dialog.current?.close()
  }, [detailSource?.id])
  function view(row: ListRecord) {
    void rememberRecord(props, props.resource.key, row.id)
    setDetailResult(undefined)
    if (row.detailUrl) setDetailAttempt(attempt => attempt + 1)
    setViewedID(row.id)
    dialog.current?.showModal()
  }

  const eligible = selectableRows(props)
  const [selection, setSelection] = useState({ pageRows: props.rows, ids: new Set<string>() })
  const selected = eligible.filter(row => selection.pageRows === props.rows && selection.ids.has(row.id))
  const selectedForTrash = selected.filter(row => row.deleteUrl)
  const selectedForRestore = selected.filter(row => row.restoreUrl)
  const selectedForUpdate = selected.filter(row => row.editUrl)
  const checks = exportChecks(props, exportState.ids, eligible, selected)
  const blocked = busy || needsRefresh
  function select(ids: string[]) { setSelection({ pageRows: props.rows, ids: new Set(ids) }) }

  function changeCheck(control: HTMLInputElement, id?: string) {
    if (exportState.ids) {
      if (!exporter.toggle(id ? [id] : checks.page, control.checked, props.exportMaxSelected!)) {
        control.checked = id ? checks.checked.has(id) : checks.all
        control.indeterminate = !id && checks.some
      }
    } else if (!id) select(control.checked ? [...checks.page] : [])
    else select(control.checked ? [...checks.checked, id] : [...checks.checked].filter(key => key !== id))
  }

  function actionButtons(target: ListRecord | ListRecord[], menu = false) {
    return recordActionControls(catalog, target, language).map(control => {
      const style = menu ? 'flint-list-action' + (control.action.danger ? ' flint-list-action-danger' : '')
        : 'flint-button ' + (control.action.danger ? 'flint-button-danger' : 'flint-button-secondary')
      return <button key={control.action.key} type="button" className={'flint-record-action ' + style}
        disabled={blocked || !!control.disabled} title={control.disabled} aria-label={control.label}
        aria-description={control.disabled} aria-haspopup={control.confirm || control.action.form ? 'dialog' : undefined}
        onClick={event => void actions.beginAction(props, control, rowActionTrigger(event.currentTarget))}>
        {control.icon && <Icon name={control.icon} />}
        <span>{control.label}{control.disabled && <small>{control.disabled}</small>}</span>
      </button>
    })
  }

  const table = (
        <DataGrid columns={gridColumns} layout={layoutState.layout} onLayoutChange={grid.update}
          summaryFields={props.resource.presentation?.grid?.summaryFields} translate={t}
          narrowMode={layoutState.narrowMode} onNarrowModeChange={grid.setNarrowMode}
          resizeLabel={column => t('Resize {name}', { name: column.label })}
          sort={props.sort} onSort={sort => router.get(pageURL({ ...props, sort }, gridQueryHint(layoutState)), {}, { preserveState: true, preserveScroll: true })}
          rows={rows} busy={busy || navigating} emptyLabel={empty.label} actionsLabel={t('Actions')}
          renderCell={(row, column) => {
            const value = row.values[column.key]
            if (column.image) return <GridImage value={typeof value === 'string' ? value : null} display={column.image} alt={column.label} preview={previewImage(column.label)} />
            const file = row.fileInfo?.[column.key]
            const source = file ? recordMediaSource(value) : ''
            const primary = recordFilePreviewURL(source, 'primary')
            if (file && source) return <div className="flint-list-file-preview">
              {file.preview === 'image' && <GridImage value={recordFilePreviewURL(source)} display="image" alt={column.label} preview={previewImage(column.label, primary)} />}
              <div>
                <div className="flint-list-file-links">
                  {file.preview && <a href={primary} target="_blank" rel="noopener">{t('Open file')}</a>}
                  <a href={source} download>{t('Download')}</a>
                </div>
                {(file.mime || file.size !== undefined) && <small className="flint-file-meta">
                  {[file.mime, file.size === undefined ? '' : recordFileSize(file.size, language)].filter(Boolean).join(' · ')}
                </small>}
              </div>
            </div>
            const field = columns.find(field => field.key === column.key)!
            const badge = fieldBadge(field, value, language)
            if (typeof value === 'string' && value && field.upload) return <a href={value} download>{t('Download')}</a>
            const link = recordFieldHref(row.fieldLinks?.[column.key], field.externalLink)
            if (link) return <a href={link} referrerPolicy={field.externalLink ? 'no-referrer' : undefined}>{display(value, language, field.currency, undefined, field.kind)}</a>
            return <InlineEdit trackEditor={trackEditor} row={row} field={field} blocked={blocked} choices={props.inlineChoices?.[column.key]}>
              {badge ? <span className="flint-record-badge" data-tone={badge.tone}>{badge.label}</span>
                : typeof value === 'boolean'
                ? <span className="flint-list-boolean" data-value={String(value)}><Icon name={value ? 'check' : 'close'} />{display(value, language)}</span>
                : display(value, language, field.currency, undefined, field.kind)}
            </InlineEdit>
          }}
          renderLeadingHeader={() => <label className="flint-list-pick"><input className="flint-list-select" type="checkbox"
            aria-label={t(props.gridScroll ? 'Select all loaded records' : 'Select all on this page')}
            disabled={exportState.ids ? exportBusy : blocked} checked={checks.all}
            ref={node => { if (node) node.indeterminate = checks.some }} onChange={event => changeCheck(event.currentTarget)} /></label>}
          renderLeadingCell={checks.page.size ? row => checks.page.has(row.id) && <label className="flint-list-pick"><input className="flint-list-select" type="checkbox"
            aria-label={t('Select record {id}', { id: row.id })} disabled={exportState.ids ? exportBusy : blocked}
            checked={checks.checked.has(row.id)} onChange={event => changeCheck(event.currentTarget, row.id)} /></label> : undefined}
          renderActions={row => {
            return <div className="flint-list-actions" data-viewing={detailSource?.id === row.id || undefined}>
              {rowActionGroups(resource, row, detailFields.length > 0 || !!props.detailAttachments).map(({ overflow, actions: kinds }) => {
                const buttons = kinds.map(kind => {
                  const label = t(kind === 'view' ? 'View' : kind === 'edit' ? 'Edit' : kind === 'restore' ? 'Restore'
                    : resource.softDelete ? 'Move to trash' : 'Delete')
                  const icon = kind === 'view' ? 'eye' : kind === 'edit' ? 'pencil' : kind === 'restore' ? 'refresh' : 'trash'
                  const content = <><Icon name={icon} />{overflow && label}</>
                  if (kind === 'edit' && row.editUrl) return <a key={kind} className="flint-list-action" href={row.editUrl + formSuffix}
                    data-flint-form-trigger={row.id} onClick={event => openResourceForm(event.nativeEvent, router, props, language, row)}
                    aria-label={label} title={label}>{content}</a>
                  return <button key={kind} className={'flint-list-action' + (kind === 'delete' ? ' flint-list-action-danger' : '')}
                    type="button" aria-label={label} title={label} disabled={kind !== 'view' && blocked}
                    onClick={event => {
                      if (kind === 'view') view(row)
                      else if (kind === 'restore') void actions.restore(props, row)
                      else void actions.confirmRemove(props, row, rowActionTrigger(event.currentTarget))
                    }}>{content}</button>
                })
                return overflow ? <RowActions key="overflow" label={t('Row actions')}>
                  {actionButtons(row, true)}
                  {row.rowActions?.map(action => <button key={action.url} type="button" className="flint-list-action"
                    disabled={blocked} onClick={() => void actions.runAction(props, row, action)}>
                    {localized(language, action.label, action.labels)}
                  </button>)}
                  {buttons}
                </RowActions>
                  : <Fragment key="inline">{buttons}</Fragment>
              })}
              {row.duplicateUrl && <a className="flint-list-action" href={row.duplicateUrl}
                aria-label={t('Create from record')} title={t('Create from record')}><Icon name="plus" /></a>}
            </div>
          }}
        />
  )

  const headerActionSlots = props.slots?.['resource.header.actions']
  const headingPrimaryAction = props.titleAction?.url ? (
    <a className="flint-button" href={props.titleAction.url}><Icon name="plus" />{localized(language, props.titleAction.label, props.titleAction.labels)}</a>
  ) : props.titleAction ? (
    <p className="flint-list-title-hint">{localized(language, props.titleAction.label, props.titleAction.labels)}</p>
  ) : resource.canCreate ? (
    <a className="flint-button" href={resource.url + '/create' + formSuffix} data-flint-form-trigger="" data-flint-create=""
      onClick={event => openResourceForm(event.nativeEvent, router, props, language)}><Icon name="plus" />{t('New record')}</a>
  ) : null

  return (
    <Shell {...props} title={title} active={resource.url}>
      <header className="flint-heading">
        <div className="flint-list-title">
          <h1 tabIndex={-1} data-flint-list-heading="">{title}</h1>
          {total >= 0 && <span className="flint-list-total" title={recordCount(language, total)}>{total.toLocaleString(language)}</span>}
        </div>
        {headerActionSlots?.length ? (
          <div className="flint-heading-actions">
            <SlotOutlet entries={headerActionSlots} props={{ ...props, resource }} />
            {headingPrimaryAction}
          </div>
        ) : headingPrimaryAction}
      </header>
      <SlotOutlet entries={props.slots?.['resource.index.before']} props={{ ...props, resource }} />
      <section key={scope} className="flint-panel flint-list" data-compact-actions={resource.compactActions || undefined} aria-label={title}>
        <div className="flint-list-toolbar" data-tools-open={moreTools || undefined}>
          {searchField && (
            <form className="flint-list-search" role="search" onKeyDown={preventRepeatedEnter} onSubmit={submitSearch} key={searchField.key + ':' + searchValue}>
              <input autoComplete="off" type="search" name="search" defaultValue={searchValue}
                     aria-label={localized(language, searchField.label, searchField.labels)}
                     placeholder={localized(language, searchField.label, searchField.labels)} />
              <Icon name="search" />
              <button className="flint-button flint-button-secondary" type="submit" disabled={busy}>{t('Search')}</button>
              <button className="flint-list-clear" type="button" disabled={busy} data-applied={!!searchValue || undefined}
                aria-label={t('Clear search')} title={t('Clear search')} onClick={() => search('')}><Icon name="close" /></button>
            </form>
          )}
          {filterFields.length > 0 && (
            <button className="flint-button flint-button-secondary" type="button" aria-expanded={filtersOpen}
                    aria-label={t('Filters')} title={t('Filters')} aria-controls="flint-list-filters" onKeyDown={preventRepeatedEnter} aria-description={t('Active filters: {count}', { count: filterCount })}
                    onClick={() => setFiltersOpen(open => !open)}>
              <Icon name="filters" /><span className="flint-tool-text">{t('Filters')}</span>
              {filterCount > 0 && <span className="flint-filter-count" aria-hidden="true">{filterCount}</span>}
            </button>
          )}
          {columns.length > 0 && <GridControls grid={grid} state={layoutState} columns={gridColumns} busy={busy || editingCells > 0} />}
          <button className="flint-button flint-button-secondary flint-list-tool" type="button" disabled={busy}
                  aria-label={t('Refresh')} title={t('Refresh')} onClick={() => void actions.refresh(props, !batchSelection)}>
            <Icon name="refresh" /><span>{t('Refresh')}</span>
          </button>
          <button type="button" className="flint-button flint-button-secondary flint-list-more" aria-expanded={moreTools}
            title={t('More tools')} aria-label={t('More tools')} onClick={() => setMoreTools(open => !open)}>
            <Icon name="more" />
          </button>
          {props.batchEdit && !batchSelection && !exportState.ids && (
            <button
              className="flint-button flint-button-secondary"
              type="button"
              disabled={blocked || navigating || editingCells > 0}
              data-batch-toggle="" aria-label={t('Batch edit')} title={t('Batch edit')}
              onClick={() => setBatchSelection(selected.map(row => row.id))}
            >
              <Icon name="pencil" /><span className="flint-tool-text">{t('Batch edit')}</span>
            </button>
          )}
          {props.importPreviewUrl && !!props.importFormats?.length &&
            <button type="button" className="flint-button flint-button-secondary" aria-haspopup="dialog"
              data-list-extra="" disabled={exportBusy} onClick={event => { setMoreTools(true); setImportTrigger(event.currentTarget) }}>
              <Icon name="upload" />{t('Import')}
            </button>}
          {exportKey && <ExportControls key={exportKey} list={props} exporter={exporter} revealTools={() => setMoreTools(true)}
            state={exportState} busy={exportBusy} columns={gridColumns} layout={layoutState.layout} />}
        </div>
        {filterCount > 0 && <div className="flint-filter-strip">
          <div className="flint-active-filters" role="group" aria-label={t('Active filters')}>
            {activeFilters.map((filter, index) => (
              <button key={filter.key} type="button" aria-label={t('Remove filter {name}', { name: filter.label })}
                aria-description={filter.value || undefined} aria-disabled={busy || navigating || layoutState.busy}
                onKeyDown={preventRepeatedEnter} onClick={() => removeFilter(filter.key, index)}>
                <span>{filter.label}{filter.value && <> · <strong>{filter.value}</strong></>}</span>
                <Icon name="close" />
              </button>
            ))}
          </div>
          {!filtersOpen && <button className="flint-filter-reset" type="button"
            onKeyDown={preventRepeatedEnter} aria-disabled={busy || navigating || layoutState.busy}
            onClick={resetFilters}>{t('Reset filters')}</button>}
        </div>}
        {!batchSelection && !exportState.ids && selected.length > 0 && <div className="flint-list-bulk" role="group" aria-label={t('Selected records')}>
          <strong aria-live="polite">{t('Selected: {count}', { count: selected.length })}</strong>
          <div className="flint-bulk-actions">
            {props.bulkTrashUrl && selectedForTrash.length > 0 && <button className="flint-button flint-button-secondary" type="button" disabled={blocked}
              onClick={event => void actions.confirmTrashSelected(props, selected, event.currentTarget)}>
              {t('Move selected to trash ({count})', { count: selectedForTrash.length })}
            </button>}
            {props.bulkRestoreUrl && selectedForRestore.length > 0 && <button className="flint-button flint-button-secondary" type="button" disabled={blocked}
              onClick={event => void confirmBatch(event.currentTarget, t('Restore'), selectedForRestore.length, selected.length,
                () => void actions.restoreSelected(props, selectedForRestore))}>{t('Restore selected ({count})', { count: selectedForRestore.length })}</button>}
            {selectedForUpdate.length > 0 && props.bulkUpdates?.map(action => <button key={action.url} className="flint-button flint-button-secondary"
              type="button" disabled={blocked} onClick={event => void confirmBatch(event.currentTarget,
                localized(language, action.label, action.labels), selectedForUpdate.length, selected.length,
                () => void actions.updateSelected(props, action, selectedForUpdate))}>
              {localized(language, action.label, action.labels)} ({selectedForUpdate.length})
            </button>)}
            {actionButtons(selected)}
            {props.batchEdit && (
              <button className="flint-button flint-button-secondary" type="button" disabled={blocked || editingCells > 0}
                onClick={() => setBatchSelection(selected.map(row => row.id))} data-batch-open-selected="">
                <Icon name="pencil" />{t('Batch edit')} ({selected.length})
              </button>
            )}
          </div>
          <button className="flint-button flint-button-secondary" type="button" disabled={busy}
            onClick={() => select([])}>{t('Clear selection')}</button>
        </div>}
        {filterFields.length > 0 && (
          <form id="flint-list-filters" onKeyDown={preventRepeatedEnter} className="flint-filters" onSubmit={filter} hidden={!filtersOpen} key={JSON.stringify(filters)}>
            {searchField && <input type="hidden" name={'filter.' + searchField.key} value={searchValue} />}
            <div className="flint-filter-fields">
              {filterFields.map(field => <FilterControl key={field.key} filter={field} value={filters[field.key] ?? ''} />)}
            </div>
            <div className="flint-filter-actions">
              <button className="flint-button flint-button-secondary" type="submit" disabled={busy}>{t('Apply filters')}</button>
              {filterCount > 0 && <button className="flint-button flint-button-secondary" type="button" disabled={busy}
                onClick={resetFilters}>{t('Reset filters')}</button>}
            </div>
          </form>
        )}
        {message && <p className="flint-list-message" data-error={error || undefined}>{t(message)}</p>}
        {conflict && changes.length > 0 && (
          <section className="flint-conflict flint-list-conflict" aria-labelledby="flint-list-conflict-title">
            <h2 id="flint-list-conflict-title">{t('Record changed')}</h2>
            <div className="flint-table-wrap">
              <table className="flint-table">
                <thead>
                  <tr>
                    <th scope="col">{t('Field')}</th>
                    <th scope="col">{t('Previous value')}</th>
                    <th scope="col">{t('Current value')}</th>
                  </tr>
                </thead>
                <tbody>
                  {changes.map(field => (
                    <tr key={field.key}>
                      <th scope="row">{localized(language, field.label, field.labels)}</th>
                      <td>{display(conflict.before.values[field.key], language, field.currency)}</td>
                      <td>{display(conflict.current.values[field.key], language, field.currency)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
        )}
        {batchSelection ? (
          <BatchEditor
            edit={props.batchEdit}
            rows={rows}
            selectedIds={batchSelection}
            rowLabel={row => recordTitle(resource, row as ListRecord) || batchEditRowLabel(row)}
            onRefresh={() => actions.refresh(props, false)}
            onClose={() => setBatchSelection(undefined)}
          />
        ) : (
          <>
            {empty.icon && <div className="flint-list-empty-icon"><Icon name={empty.icon} /></div>}
            {props.gridScroll ? <InfiniteScroll data="gridScroll" manual={!props.gridAutoLoad} onlyNext preserveUrl
              next={({ fetch, hasMore, loading }) => hasMore && <div className="flint-pagination">
                <button type="button" className="flint-button flint-button-secondary" disabled={busy || loading}
                  onClick={() => fetch()}>{t('Load more')}</button>
              </div>}>{table}</InfiniteScroll> : table}
            {empty.hint && <p className="flint-list-empty-hint">{empty.hint}</p>}
          </>
        )}
        <div className="flint-list-footer">
          {total >= 0 && <span className="flint-count">{recordCount(language, total)}</span>}
          {pager && <Pager pager={pager} pageSize={pageSize}
            label={t('Pagination')} previousLabel={t(props.gridPager?.refresh && total >= 0 ? 'Back to results' : 'Previous')} nextLabel={t('Next')}
            sizeLabel={t('Rows per page')} restartLabel={t('First page')} busy={busy}
            onNavigate={url => router.get(url, {}, { preserveScroll: true })} />}
        </div>
      </section>
      <SlotOutlet entries={props.slots?.['resource.index.after']} props={{ ...props, resource }} />
      <dialog ref={dialog} data-surface={resource.presentation?.view} data-size={resource.presentation?.viewLayout?.size} className="flint-list-dialog flint-record-detail" aria-labelledby="flint-list-record-title"
        onPointerDown={event => { backdrop.current = event.button === 0 && isDialogBackdrop(event) }}
        onClick={event => {
          const dismiss = backdrop.current && isDialogBackdrop(event)
          backdrop.current = false
          if (dismiss) event.currentTarget.close()
        }} onClose={event => {
          // A close event can arrive after the same dialog has reopened.
          if (event.currentTarget.open) return
          backdrop.current = false
          setViewedID(undefined)
        }}>
        <header>
          <div>
            <p className="flint-record-detail-context">{title}{viewed && <span> #{viewed.id}</span>}</p>
            <h2 id="flint-list-record-title">{recordTitle(resource, viewed) ?? t('View record')}</h2>
          </div>
          <button className="flint-list-action" type="button" aria-label={t('Close')} title={t('Close')}
                  onClick={() => dialog.current?.close()}><Icon name="close" /></button>
        </header>
        {detailSource && !viewed && (detailResult?.source !== detailSource
          ? <p role="status">{t('Loading…')}</p>
          : <div role="alert">
              <p>{t(detailResult.refresh ? 'Refresh the list before continuing.' : 'Could not load the record.')}</p>
              <button className="flint-button" type="button" onClick={() => {
                if (detailResult.refresh) {
                  dialog.current?.close()
                  void actions.refresh(props, false)
                } else setDetailAttempt(attempt => attempt + 1)
              }}>{t(detailResult.refresh ? 'Refresh list' : 'Retry')}</button>
            </div>)}
        {viewed && (Detail ? <Detail key={viewed.id} {...recordDetailProps(viewed, detailFields)} /> :
          <DetailLayout key={viewed.id} relationsUrl={viewed.relationsUrl} layout={resource.presentation?.viewLayout} fields={detailFields}
            historyUrl={viewed.historyUrl} refreshRecord={() => void actions.refresh(props, false)}>
            {group => <dl data-columns={group.columns}>
              {group.fields.map(field => {
                const label = localized(language, field.label, field.labels)
                const value = viewed.values[field.key]
                const badge = fieldBadge(field, value, language)
                const source = field.upload ? recordMediaSource(value) : ''
                const media = viewed.fileInfo?.[field.key]
                const preview = media?.preview ?? field.upload?.preview
                const previewSource = media?.preview ? recordFilePreviewURL(source) : source
                const size = media?.size ?? (fileSizes?.row === viewed ? fileSizes.sizes[field.key] : undefined)
                const link = recordFieldHref(viewed.fieldLinks?.[field.key], field.externalLink)
                return <div key={field.key} data-field-key={field.key} data-featured={resource.presentation?.previewField === field.key && !!source || undefined}>
                  <dt>{label}</dt>
                  <dd>{field.display ? <GridImage value={typeof value === 'string' ? value : null} display={field.display}
                    alt={label} detail preview={previewImage(label)} />
                    : source ? <div className="flint-record-media">
                      {preview === 'video' && <video src={previewSource} controls playsInline preload="metadata" aria-label={label} />}
                      {preview === 'audio' && <audio src={source} controls preload="metadata" aria-label={label} />}
                      {media?.preview === 'image' ? <GridImage value={previewSource} display="image"
                        alt={label} detail preview={previewImage(label, recordFilePreviewURL(source, 'primary'))} />
                        : preview === 'image' && <img src={source} alt={label} loading="lazy" />}
                      {media?.preview && <a href={recordFilePreviewURL(source, 'primary')} target="_blank" rel="noopener">{t('Open file')}</a>}
                      <a href={source} download>{t('Download')}</a>
                    </div> : link ? <a href={link} referrerPolicy={field.externalLink ? 'no-referrer' : undefined}>{display(value, language, field.currency, undefined, field.kind)}</a> : badge ? <span className="flint-record-badge" data-tone={badge.tone}>{badge.label}</span>
                      : display(value, language, field.currency, undefined, field.kind)}
                    {media?.mime && <small className="flint-file-meta">{media.mime}</small>}
                    {size !== undefined && <small className="flint-file-meta">{recordFileSize(size, language)}</small>}
                  </dd>
                </div>
              })}
            </dl>}
          </DetailLayout>
        )}
        {!Detail && viewed?.repeaterUrl && <RepeaterPreview
          key={`repeaters-${viewed.id}:${viewed.revision}`} url={viewed.repeaterUrl} />}
        {attachmentsLink && <section className="flint-record-attachments" aria-label={t('Attachments')}>
          <h3>{t('Attachments')}</h3>
          {!gallery ? <p role="status">{t('Loading attachments…')}</p>
            : gallery.failed ? <p role="status">{t('Could not load attachments.')}</p>
            : gallery.items.length === 0 ? <p>{t('No media attachments.')}</p>
            : <ul>{gallery.items.map(item => <li key={item.id}>
                {item.kind === 'video' ? <video src={item.url} controls playsInline preload="none" aria-label={item.label} />
                  : item.kind === 'file' ? <a href={item.url} download>{item.label}</a>
                  : item.openInNewTab === true ? <a href={item.url} target="_blank" rel="noopener"
                    aria-label={t('Open image: {name}', { name: item.label })}>
                    <img src={item.url} alt={item.label} loading="lazy" />
                  </a> : <button type="button" aria-haspopup="dialog" aria-label={t('Open image: {name}', { name: item.label })}
                    onClick={() => openImage(item.url, item.label)}>
                    <img src={item.url} alt={item.label} loading="lazy" />
                  </button>}
                {item.kind !== 'file' && <span>{item.label}</span>}
              </li>)}</ul>}
        </section>}
        {viewed && <SlotOutlet entries={props.slots?.['resource.detail']} props={{ ...props, resource, record: viewed }} />}
        {viewed && (viewed.editUrl || !!viewed.recordActions?.length) && <footer className="flint-detail-actions">
          {actionButtons(viewed)}
          {viewed.editUrl && <a className="flint-button" href={viewed.editUrl + formSuffix}
            onClick={event => openResourceForm(event.nativeEvent, router, props, language, viewed)}>
            <Icon name="pencil" />{t('Edit')}
          </a>}
        </footer>}
      </dialog>
      {importTrigger && props.importPreviewUrl && !!props.importFormats?.length &&
        <ImportDialog key={props.importPreviewUrl} trigger={importTrigger} applyUrl={props.importApplyUrl}
          close={refresh => { setImportTrigger(undefined); if (refresh) void actions.refresh(props, false) }}
          url={props.importPreviewUrl} queueUrl={props.importQueueUrl} formats={props.importFormats} maxBytes={props.importMaxBytes} />}
      {actionForm && <ActionDialog draft={actionForm} busy={busy} cancel={actions.cancelAction}
        change={actions.changeActionField} submit={() => void actions.submitAction(props)} />}
      <ImagePreview dialog={imageDialog} image={image} onClose={() => setImage(null)} />
    </Shell>
  )
}
