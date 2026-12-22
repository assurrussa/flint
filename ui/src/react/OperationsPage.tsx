import { useLayoutEffect, useMemo, useState, useSyncExternalStore } from 'react'

import type { ShellProps } from '../shared/contracts.ts'
import { createOperations, operationView, type Operation, type OperationPage } from '../shared/operations.ts'
import { Icon } from './Icon.tsx'
import { ImportDialog } from './ImportDialog.tsx'
import { useLocale } from './locale.ts'
import { Shell } from './Shell.tsx'

export function OperationsPage({ operations, ...shell }: ShellProps & { operations: OperationPage }) {
  const { language, t } = useLocale()
  const controller = useMemo(() => createOperations(shell.operationCenter ?? operations, operations), [operations])
  const { page, error, previous } = useSyncExternalStore(controller.subscribe, controller.getState)
  const [dialog, setDialog] = useState<{ operation: Operation, trigger: HTMLButtonElement }>()
  useLayoutEffect(controller.start, [controller])
  return <Shell {...shell} operationsSummary={page} title={t('My operations')}>
    <header className="flint-heading">
      <h1>{t('My operations')}</h1>
      <button type="button" className="flint-button flint-button-secondary" onClick={controller.refresh}>
        <Icon name="refresh" />{t('Refresh')}
      </button>
    </header>
    {error && <p role="alert" className="flint-field-error">{t(error)}</p>}
    {page.items.length ? <ul className="flint-panel flint-operations">
      {page.items.map(op => {
        const view = operationView(op, language)
        return <li key={op.id} id={op.id} data-operation-id={op.id} data-status={op.status} data-unread={op.unread}>
          <div>
            <h2>{view.title}</h2>
            <small><time dateTime={op.createdAt}>{view.started}</time></small>
            {view.expires && <small>{view.expires}</small>}
          </div>
          <div>
            <span className="flint-record-badge" role="status" aria-label={view.title} data-tone={view.tone}>{view.status}</span>
            {view.progress && <p>{view.progress}</p>}
            {view.showProgressBar && <progress max={op.total} value={op.processed} aria-label={view.title} />}
            {view.reason && <small>{view.reason}</small>}
          </div>
          <div className="flint-actions">
            {op.downloadUrl && <a className="flint-button" href={op.downloadUrl}>
              <Icon name="download" />{view.download}
            </a>}
            {view.canOpen && <button type="button" className="flint-button" aria-haspopup="dialog"
              onClick={event => setDialog({ operation: op, trigger: event.currentTarget })}>
              {t(op.previewUrl ? 'Review preview' : 'View report')}
            </button>}
            {op.unread && op.readUrl && <button type="button" className="flint-button flint-button-secondary"
              onClick={() => void controller.markRead(op)}>{t('Mark as read')}</button>}
            {op.stopUrl && <button type="button" className="flint-button flint-button-secondary"
              onClick={() => void controller.stop(op)}>{t('Stop batches')}</button>}
            {op.dismissUrl && <button type="button" className="flint-button flint-button-secondary"
              onClick={() => void controller.dismiss(op)}>{t('Remove from history')}</button>}
          </div>
        </li>
      })}
    </ul> : <p>{t('No operations yet.')}</p>}
    {(previous || page.next) && <div className="flint-actions">
      <button type="button" className="flint-button flint-button-secondary" disabled={!previous} onClick={controller.previous}>{t('Previous')}</button>
      <button type="button" className="flint-button flint-button-secondary" disabled={!page.next} onClick={controller.next}>{t('Next')}</button>
    </div>}
    {dialog && <ImportDialog {...dialog} formats={[]} url={(dialog.operation.previewUrl ?? dialog.operation.reportUrl)!}
      applyUrl={dialog.operation.applyUrl} close={refresh => {
        setDialog(undefined)
        if (refresh) controller.refresh()
      }} />}
  </Shell>
}
