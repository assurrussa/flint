import type { BatchEditColumn, BatchEditConflict, BatchEditRow, FieldValue } from '../shared/contracts.ts'
import { formatBatchValue, type BatchEditRowMeta } from '../shared/batchEditor.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import { Alert, Button } from './primitives.tsx'

export interface BatchConflictTableProps {
  conflicts: readonly BatchEditConflict[]
  columns: readonly BatchEditColumn[]
  colMap: ReadonlyMap<string, BatchEditColumn>
  rowMap: ReadonlyMap<string, BatchEditRowMeta>
  drafts: Record<string, Record<string, FieldValue>>
  baselines: Record<string, BatchEditRow>
  labelFor: (row: BatchEditRowMeta) => string
  onResolve: (id: string, strategy: 'keep' | 'accept') => void
}

export function BatchConflictTable({
  conflicts, columns, colMap, rowMap, drafts, baselines, labelFor, onResolve,
}: BatchConflictTableProps) {
  const { language, t } = useLocale()
  if (conflicts.length === 0) return null
  return (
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
            {conflicts.map(conflict => {
              const meta = rowMap.get(conflict.id) ?? { id: conflict.id }
              const draftForRow = drafts[conflict.id] ?? {}
              const origRow = baselines[conflict.id]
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
                          <Button variant="primary" onClick={() => onResolve(conflict.id, 'keep')} data-conflict-keep={conflict.id}>
                            {t('Keep my value')}
                          </Button>
                          <Button variant="secondary" onClick={() => onResolve(conflict.id, 'accept')} data-conflict-accept={conflict.id}>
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
  )
}
