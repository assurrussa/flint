import { useEffect, useLayoutEffect, useMemo, useRef, useState, useSyncExternalStore, type KeyboardEvent } from 'react'

import type { BatchEditColumn, BatchEditDescriptor, FieldValue } from '../shared/contracts.ts'
import {
  batchEditRowLabel,
  batchEditTarget,
  batchFillScope,
  batchRowsUnavailable,
  type BatchEditorRequestFn,
  createBatchEditor,
  formatBatchValue,
  type BatchEditRefreshReason,
  type BatchEditRowMeta,
} from '../shared/batchEditor.ts'
import '../shared/batchEditor.css'
import { confirmAction } from '../shared/feedback.ts'
import { currencyInputHint, display } from '../shared/list.ts'
import { localized } from '../shared/locale.ts'
import { focusFirstInvalid } from '../shared/writeState.ts'
import { useDraftGuard } from './hooks.ts'
import { useLocale } from './locale.ts'
import { Alert, Badge, Button, Modal } from './primitives.tsx'

export interface BatchEditorProps {
  edit?: BatchEditDescriptor | null
  rows: ReadonlyArray<BatchEditRowMeta>
  selectedIds?: string[]
  request?: BatchEditorRequestFn
  onRefresh?: (reason: BatchEditRefreshReason) => void | Promise<BatchEditDescriptor | null | undefined | void>
  rowLabel?: (row: BatchEditRowMeta) => string
  onClose?: () => void
}

function defaultFillValue(col: BatchEditColumn | undefined): FieldValue {
  if (!col) return ''
  if (col.kind === 'boolean') return false
  if (col.kind === 'select') return col.choices?.[0]?.value ?? ''
  return ''
}

function parseCellInput(col: BatchEditColumn, raw: string): FieldValue {
  if (raw === '' && col.nullable && !col.required) return null
  return raw
}

export function BatchEditor({ edit, rows, selectedIds, request, onRefresh, rowLabel, onClose }: BatchEditorProps) {
  const { language, t } = useLocale()
  const containerRef = useRef<HTMLElement>(null)
  const refreshRef = useRef(onRefresh)
  refreshRef.current = onRefresh

  const lastTarget = useRef(batchEditTarget(edit))
  const target = batchEditTarget(edit) ?? lastTarget.current
  const controller = useMemo(
    () => createBatchEditor(edit, {
      collectionUrl: edit?.applyUrl,
      request,
      onRefresh: reason => refreshRef.current?.(reason),
    }),
    // Recreate controller only when switching resources/endpoints.
    [target],
  )
  const state = useSyncExternalStore(controller.subscribe, controller.getState)

  useLayoutEffect(() => {
    lastTarget.current = target
    controller.sync(edit)
  }, [controller, edit, target])

  useEffect(() => () => controller.dispose(), [controller])

  useEffect(() => {
    if (state.write.validation > 0) {
      focusFirstInvalid(containerRef.current)
    }
  }, [state.write.validation])

  useDraftGuard(state.hasDraft || state.write.busy)

  const descriptor = state.descriptor
  const columns = descriptor?.columns ?? []
  const [group, setGroup] = useState('')
  const [fillKey, setFillKey] = useState<string>(() => columns[0]?.key ?? '')
  const activeFillCol = columns.find(col => col.key === fillKey) ?? columns[0]
  const [fillValue, setFillValue] = useState<FieldValue>(() => defaultFillValue(activeFillCol))

  useEffect(() => {
    if (!columns.length) return
    if (!columns.some(col => col.key === fillKey)) {
      const next = columns[0]
      setFillKey(next.key)
      setFillValue(defaultFillValue(next))
    }
  }, [columns, fillKey])

  const editableRowIds = rows.filter(row => !!descriptor?.rows?.[row.id]).map(row => row.id)
  const unavailable = batchRowsUnavailable(state, editableRowIds)
  useLayoutEffect(() => {
    if (unavailable) controller.closePreview()
  }, [controller, unavailable])
  if (!descriptor || unavailable) {
    if (!state.hasDraft && !onClose) return null
    return <section className="flint-batch-editor" data-batch-editor="" data-batch-unavailable="" aria-label={t('Batch edit')}>
      <Alert tone="warning" actions={<>
        {state.write.phase !== 'unknown' && onRefresh &&
          <Button variant="secondary" loading={state.checking} disabled={state.write.busy} onClick={() => void controller.checkAgain()}>
            {t('Check again')}
          </Button>}
        {state.write.phase === 'unknown' && onRefresh &&
          <Button variant="secondary" onClick={() => void controller.reloadAfterUnknown()} data-batch-reload-unknown="">
            {t('Reload current rows')}
          </Button>}
        {onClose ? <Button variant="secondary" disabled={state.write.busy} onClick={handleClose} data-batch-close="">
          {t('Close batch edit')}
        </Button> : <Button variant="secondary" disabled={state.write.busy || state.write.phase === 'unknown'} onClick={handleDiscard} data-batch-discard="">
          {t('Discard changes')}
        </Button>}
      </>}>
        {state.hasDraft ? t('Some edited rows are no longer available. Your draft has been kept.') : t('No records found.')}
        {state.write.phase === 'unknown' && <p>{t('The save result could not be confirmed. Reload current rows before retrying.')}</p>}
      </Alert>
    </section>
  }

  const { groups, targets, skipped } = batchFillScope(rows, editableRowIds, selectedIds, group)
  const labelFor = (row: BatchEditRowMeta) => (rowLabel ? rowLabel(row) : batchEditRowLabel(row))
  const rowMap = new Map(rows.map(r => [r.id, r]))
  const colMap = new Map(columns.map(c => [c.key, c]))

  function onFillColumnChange(nextKey: string) {
    setFillKey(nextKey)
    const nextCol = columns.find(c => c.key === nextKey)
    setFillValue(defaultFillValue(nextCol))
  }

  function applyFill() {
    if (!activeFillCol) return
    if (!targets.length) return
    const value = activeFillCol.kind === 'boolean'
      ? Boolean(fillValue)
      : parseCellInput(activeFillCol, fillValue == null ? '' : String(fillValue))
    controller.fillColumn(activeFillCol.key, value, targets)
  }

  function handleKeyDown(event: KeyboardEvent<HTMLElement>, rowId: string, colKey: string) {
    if (event.key === 'Escape') {
      event.preventDefault()
      controller.revertCell(rowId, colKey)
    } else if (event.key === 'Enter') {
      event.preventDefault()
      ;(event.currentTarget as HTMLElement).blur()
    }
  }

  function handleDiscard() {
    if (!state.hasDraft) return
    void confirmAction({
      title: t('Discard unsaved changes?'),
      message: t('Edited rows: {count}', { count: state.dirtyRowCount }),
      confirmLabel: t('Discard changes'),
      cancelLabel: t('Cancel'),
      danger: true,
    }).then(confirmed => {
      if (confirmed) controller.discardAll()
    })
  }

  function handleClose() {
    if (!onClose) return
    if (!state.hasDraft) {
      onClose()
      return
    }
    void confirmAction({
      title: t('Discard unsaved changes?'),
      message: t('Edited rows: {count}', { count: state.dirtyRowCount }),
      confirmLabel: t('Discard changes'),
      cancelLabel: t('Cancel'),
      danger: true,
    }).then(confirmed => {
      if (confirmed) {
        controller.discardAll()
        onClose()
      }
    })
  }

  const previewRows = state.preview?.rows ?? []
  const previewModalTitle = t('Preview changes')

  return (
    <section
      ref={containerRef}
      className="flint-batch-editor"
      data-batch-editor=""
      data-batch-frozen={state.frozen ? 'true' : undefined}
      aria-label={t('Batch edit')}
    >
      <div className="flint-batch-toolbar">
        <div className="flint-batch-fill" role="group" aria-label={t('Fill column')}>
          <div className="flint-field">
            <label htmlFor="flint-batch-fill-col">{t('Column')}</label>
            <select
              id="flint-batch-fill-col"
              disabled={state.frozen}
              value={activeFillCol?.key ?? ''}
              onChange={event => onFillColumnChange(event.currentTarget.value)}
            >
              {columns.map(col => (
                <option key={col.key} value={col.key}>
                  {localized(language, col.label, col.labels)}
                </option>
              ))}
            </select>
          </div>
          {activeFillCol && (
            <div className="flint-field">
              <label htmlFor="flint-batch-fill-val">{t('Value')}</label>
              {activeFillCol.kind === 'boolean' ? (
                <label className="flint-filter-toggle">
                  <input
                    id="flint-batch-fill-val"
                    type="checkbox"
                    disabled={state.frozen}
                    checked={Boolean(fillValue)}
                    onChange={event => setFillValue(event.currentTarget.checked)}
                  />
                  {localized(language, activeFillCol.label, activeFillCol.labels)}
                </label>
              ) : activeFillCol.kind === 'select' ? (
                <select
                  id="flint-batch-fill-val"
                  disabled={state.frozen}
                  value={fillValue == null ? '' : String(fillValue)}
                  onChange={event => setFillValue(event.currentTarget.value)}
                >
                  {(!activeFillCol.required || activeFillCol.nullable) && <option value="">—</option>}
                  {(activeFillCol.choices ?? []).map(choice => (
                    <option key={choice.value} value={choice.value}>
                      {localized(language, choice.label, choice.labels)}
                    </option>
                  ))}
                </select>
              ) : (
                <input
                  id="flint-batch-fill-val"
                  type={activeFillCol.kind === 'date' ? 'date' : 'text'}
                  inputMode={activeFillCol.kind === 'integer' ? 'numeric' : activeFillCol.kind === 'decimal' ? 'decimal' : undefined}
                  disabled={state.frozen}
                  placeholder={currencyInputHint(activeFillCol.currency, language)}
                  value={fillValue == null ? '' : String(fillValue)}
                  onChange={event => setFillValue(event.currentTarget.value)}
                />
              )}
            </div>
          )}
          {(groups.length > 0 || group) && <div className="flint-field">
            <label htmlFor="flint-batch-group">{t('Fill group')}</label>
            <select id="flint-batch-group" disabled={state.frozen} value={group} onChange={e => setGroup(e.target.value)}>
              <option value="">{t('All groups')}</option>
              {groups.map(name => <option key={name}>{name}</option>)}
            </select>
          </div>}
          <Button variant="secondary" disabled={state.frozen || !targets.length} onClick={applyFill} data-batch-fill-apply="">
            {group || selectedIds?.length
              ? t('Apply to selected ({count})', { count: targets.length })
              : t('Apply to all editable ({count})', { count: targets.length })}
          </Button>
        </div>

        <div className="flint-batch-summary">
          <Badge tone="info">{t('Eligible for fill: {count}', { count: targets.length })}</Badge>
          {skipped > 0 && <Badge tone="neutral">{t('Skipped {count}', { count: skipped })}</Badge>}
          {state.hasDraft && (
            <>
              <Badge tone="info">{t('Edited rows: {count}', { count: state.dirtyRowCount })}</Badge>
              <Badge tone="neutral">{t('Edited cells: {count}', { count: state.dirtyCellCount })}</Badge>
            </>
          )}
          <Button
            variant="primary"
            loading={state.write.phase === 'previewing'}
            disabled={!state.hasDraft || state.frozen || state.conflicts.length > 0}
            onClick={() => void controller.requestPreview()}
            data-batch-preview=""
          >
            {state.write.phase === 'previewing' ? t('Checking changes…') : t('Review changes')}
          </Button>
          <Button
            variant="secondary"
            disabled={!state.hasDraft || state.frozen}
            onClick={handleDiscard}
            data-batch-discard=""
          >
            {t('Discard changes')}
          </Button>
          {onClose && (
            <Button variant="secondary" disabled={state.write.busy} onClick={handleClose} data-batch-close="">
              {t('Close batch edit')}
            </Button>
          )}
        </div>
      </div>

      {state.write.phase === 'unknown' && (
        <Alert
          tone="danger"
          actions={onRefresh && (
            <Button variant="secondary" onClick={() => void controller.reloadAfterUnknown()} data-batch-reload-unknown="">
              {t('Reload current rows')}
            </Button>
          )}
        >
          {t('The save result could not be confirmed. Reload current rows before retrying.')}
        </Alert>
      )}

      {state.write.phase === 'error' && state.write.message && (
        <Alert tone="error">{t(state.write.message)}</Alert>
      )}

      {state.conflicts.length > 0 && (
        <Alert tone="warning" title={t('One or more records changed since they were opened.')}>
          <p>{t('Resolve conflicts before reviewing changes again.')}</p>
          <div className="flint-batch-table-wrap">
            <table className="flint-batch-conflict-table" data-batch-conflicts="">
              <thead>
                <tr>
                  <th scope="col">{t('Row')}</th>
                  <th scope="col">{t('Field')}</th>
                  <th scope="col">{t('Original')}</th>
                  <th scope="col">{t('Your change')}</th>
                  <th scope="col">{t('Current')}</th>
                  <th scope="col">{t('Actions')}</th>
                </tr>
              </thead>
              <tbody>
                {state.conflicts.map(conflict => {
                  const meta = rowMap.get(conflict.id) ?? { id: conflict.id }
                  const draftForRow = state.drafts[conflict.id] ?? {}
                  const origRow = state.baselines[conflict.id]
                  const changedKeys = Object.keys(draftForRow)
                  const keys = changedKeys.length > 0 ? changedKeys : columns.map(c => c.key)
                  return keys.map((key, idx) => {
                    const col = colMap.get(key)
                    if (!col) return null
                    return (
                      <tr key={`${conflict.id}:${key}`} data-conflict-row={conflict.id}>
                        {idx === 0 && <th scope="row" rowSpan={keys.length}>{labelFor(meta)}</th>}
                        <td>{localized(language, col.label, col.labels)}</td>
                        <td>{formatBatchValue(col, origRow?.values?.[key], language)}</td>
                        <td>{formatBatchValue(col, Object.hasOwn(draftForRow, key) ? draftForRow[key] : origRow?.values?.[key], language)}</td>
                        <td>{formatBatchValue(col, conflict.values[key], language)}</td>
                        {idx === 0 && (
                          <td rowSpan={keys.length}>
                            <div className="flint-batch-conflict-actions">
                              <Button
                                variant="primary"
                                onClick={() => controller.resolveConflictRow(conflict.id, 'keep')}
                                data-conflict-keep={conflict.id}
                              >
                                {t('Keep my value')}
                              </Button>
                              <Button
                                variant="secondary"
                                onClick={() => controller.resolveConflictRow(conflict.id, 'accept')}
                                data-conflict-accept={conflict.id}
                              >
                                {t('Use current value')}
                              </Button>
                            </div>
                          </td>
                        )}
                      </tr>
                    )
                  })
                })}
              </tbody>
            </table>
          </div>
        </Alert>
      )}

      <div className="flint-batch-table-wrap">
        <table className="flint-batch-table">
          <thead>
            <tr>
              <th scope="col">{t('Row')}</th>
              {columns.map(col => (
                <th key={col.key} scope="col">
                  {localized(language, col.label, col.labels)}
                  {col.currency && <small className="flint-batch-cell-hint"> ({col.currency})</small>}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map(row => {
              const editable = !!descriptor.rows[row.id]
              const rowDirty = !!state.drafts[row.id]
              const rowFormError = state.cellErrors[row.id]?._form
              return (
                <tr
                  key={row.id}
                  data-batch-row={row.id}
                  data-dirty={rowDirty ? 'true' : undefined}
                  data-readonly={!editable ? 'true' : undefined}
                >
                  <th scope="row">
                    <div>{labelFor(row)}</div>
                    {row.group && <small>{row.group}</small>}
                    {!editable && <Badge tone="neutral">{t('Read-only')}</Badge>}
                    {rowFormError && <p className="flint-batch-cell-error" role="alert">{rowFormError}</p>}
                  </th>
                  {columns.map(col => {
                    if (!editable) {
                      const raw = (row.values?.[col.key] ?? null) as FieldValue
                      return <td key={col.key}>{formatBatchValue(col, raw, language)}</td>
                    }
                    const value = controller.cellValue(row.id, col.key)
                    const dirty = controller.isCellDirty(row.id, col.key)
                    const error = state.cellErrors[row.id]?.[col.key]
                    const cellId = `batch-${row.id}-${col.key}`
                    const colLabel = localized(language, col.label, col.labels)
                    const ariaLabel = `${labelFor(row)} — ${colLabel}`
                    return (
                      <td key={col.key}>
                        <div
                          className="flint-batch-cell"
                          data-batch-cell={`${row.id}:${col.key}`}
                          data-dirty={dirty ? 'true' : undefined}
                          data-field-invalid={error ? '' : undefined}
                        >
                          <div className="flint-batch-cell-control">
                            {col.kind === 'boolean' ? (
                              <input
                                id={cellId}
                                type="checkbox"
                                aria-label={ariaLabel}
                                aria-invalid={error ? 'true' : undefined}
                                disabled={state.frozen}
                                checked={Boolean(value)}
                                onChange={event => controller.setCell(row.id, col.key, event.currentTarget.checked)}
                                onKeyDown={event => handleKeyDown(event, row.id, col.key)}
                              />
                            ) : col.kind === 'select' ? (
                              <select
                                id={cellId}
                                aria-label={ariaLabel}
                                aria-invalid={error ? 'true' : undefined}
                                disabled={state.frozen}
                                value={value == null ? '' : String(value)}
                                onChange={event => controller.setCell(row.id, col.key, parseCellInput(col, event.currentTarget.value))}
                                onKeyDown={event => handleKeyDown(event, row.id, col.key)}
                              >
                                {(!col.required || col.nullable) && <option value="">—</option>}
                                {(col.choices ?? []).map(choice => (
                                  <option key={choice.value} value={choice.value}>
                                    {localized(language, choice.label, choice.labels)}
                                  </option>
                                ))}
                              </select>
                            ) : (
                              <input
                                id={cellId}
                                type={col.kind === 'date' ? 'date' : 'text'}
                                inputMode={col.kind === 'integer' ? 'numeric' : col.kind === 'decimal' ? 'decimal' : undefined}
                                aria-label={ariaLabel}
                                aria-invalid={error ? 'true' : undefined}
                                disabled={state.frozen}
                                value={value == null ? '' : String(value)}
                                onChange={event => controller.setCell(row.id, col.key, parseCellInput(col, event.currentTarget.value))}
                                onKeyDown={event => handleKeyDown(event, row.id, col.key)}
                              />
                            )}
                            {col.nullable && !col.required && value != null && col.kind !== 'boolean' && (
                              <button
                                type="button"
                                className="flint-button flint-button-secondary flint-batch-clear"
                                disabled={state.frozen}
                                onClick={() => controller.setCell(row.id, col.key, null)}
                              >
                                {t('Clear')}
                              </button>
                            )}
                          </div>
                          {col.currency && typeof value === 'string' && /^-?\d+$/.test(value) && (
                            <p className="flint-batch-cell-hint">{display(value, language, col.currency)}</p>
                          )}
                          {error && <p className="flint-batch-cell-error" role="alert">{error}</p>}
                        </div>
                      </td>
                    )
                  })}
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>

      <Modal
        open={state.preview !== null}
        title={previewModalTitle}
        size="lg"
        onClose={() => controller.closePreview()}
        actions={(
          <>
            <Button
              variant="secondary"
              disabled={state.write.phase === 'saving'}
              onClick={() => controller.closePreview()}
              data-batch-preview-back=""
            >
              {t('Back to editing')}
            </Button>
            <Button
              variant="primary"
              loading={state.write.phase === 'saving'}
              disabled={!state.preview?.confirmation || previewRows.length === 0 || state.write.busy}
              onClick={() => void controller.applyPreview()}
              data-batch-apply=""
            >
              {state.write.phase === 'saving' ? t('Saving changes…') : t('Save changes')}
            </Button>
          </>
        )}
      >
        {state.preview && (
          <div data-batch-preview-body="">
            {(state.preview.unchangedCount ?? 0) > 0 && (
              <p className="flint-batch-preview-meta">
                {t('Unchanged rows skipped: {count}.', { count: state.preview.unchangedCount ?? 0 })}
              </p>
            )}
            {previewRows.length === 0 ? (
              <p>{t('No changes to save.')}</p>
            ) : (
              <div className="flint-batch-table-wrap">
                <table className="flint-batch-table">
                  <thead>
                    <tr>
                      <th scope="col">{t('Row')}</th>
                      <th scope="col">{t('Field')}</th>
                      <th scope="col">{t('Was')}</th>
                      <th scope="col">{t('Will be')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {previewRows.flatMap(item => {
                      const meta = rowMap.get(item.id) ?? { id: item.id }
                      return Object.entries(item.changes).map(([key, change]) => {
                        const col = colMap.get(key)
                        if (!col) return null
                        return (
                          <tr key={`${item.id}:${key}`} data-preview-change={`${item.id}:${key}`}>
                            <th scope="row">{labelFor(meta)}</th>
                            <td>{localized(language, col.label, col.labels)}</td>
                            <td>{formatBatchValue(col, change.from, language)}</td>
                            <td>{formatBatchValue(col, change.to, language)}</td>
                          </tr>
                        )
                      })
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        )}
      </Modal>
    </section>
  )
}
