import { Link } from '@inertiajs/react'
import { useLayoutEffect, useMemo, useSyncExternalStore } from 'react'

import type { ShellProps } from '../shared/contracts.ts'
import { changeView, createMCPReview, proposalView, type MCPProposalsScreen } from '../shared/mcpProposals.ts'
import '../shared/mcpProposals.css'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'
import { Shell } from './Shell.tsx'

const secondary = 'flint-button flint-button-secondary'

export function MCPProposalsPage({ mcpProposals: screen, ...shell }: ShellProps & { mcpProposals: MCPProposalsScreen }) {
  const { language, t } = useLocale()
  const controller = useMemo(() => createMCPReview(screen.reviewUrl), [screen, language])
  const { review, busy, error, remaining, canApply, canReject } = useSyncExternalStore(controller.subscribe, controller.getState)
  useLayoutEffect(controller.start, [controller])
  const title = t(screen.reviewUrl ? 'Review proposal' : 'MCP proposals')
  const details = review && proposalView(review, language)
  return <Shell {...shell} title={title}>
    <header className="flint-heading flint-proposal-heading">
      <h1>{title}</h1>
      <Link href={screen.back} className={secondary}>
        <Icon name="back" />{t(screen.backLabel || (screen.reviewUrl ? 'MCP proposals' : 'MCP keys'))}
      </Link>
    </header>
    {!screen.reviewUrl && <>
      {screen.items.length ? <ul className="flint-panel flint-operations">
        {screen.items.map(item => {
          const view = proposalView(item, language)
          return <li key={item.proposalId} data-proposal-id={item.proposalId}>
            <div>
              <h2>{view.operation} · {view.record}</h2>
              <small>{view.source}</small>
              <small><time dateTime={item.createdAt}>{view.created}</time></small>
            </div>
            <div>
              <span className="flint-record-badge" data-tone={view.tone}>{view.status}</span>
              {item.status === 'pending' && <small><time dateTime={item.expiresAt}>{view.expires}</time></small>}
            </div>
            <div className="flint-actions"><Link className={secondary} href={item.reviewPath}>{t('View')}</Link></div>
          </li>
        })}
      </ul> : <p className="flint-panel flint-section">{t('No proposals yet.')}</p>}
      {(screen.previousUrl || screen.nextUrl) && <nav className="flint-pagination" aria-label={t('Pagination')}>
        {screen.previousUrl && <Link className={secondary} href={screen.previousUrl}>{t('Previous')}</Link>}
        {screen.nextUrl && <Link className={secondary} href={screen.nextUrl}>{t('Next')}</Link>}
      </nav>}
    </>}
    {error && <div className="flint-actions">
      <p role="alert" className="flint-field-error">{t(error)}</p>
      <button type="button" className={secondary} disabled={busy} onClick={controller.refresh}>{t('Refresh')}</button>
    </div>}
    {busy && !review && <p role="status">{t('Loading proposal…')}</p>}
    {review && details && <article className="flint-panel flint-section flint-proposal" aria-busy={busy}>
      <header>
        <div><h2>{review.title || details.record}</h2><p>{details.operation} · {details.record}</p></div>
        <span role="status" className="flint-record-badge" data-tone={details.tone}>{details.status}</span>
      </header>
      <p>{details.source} · <time dateTime={review.createdAt}>{details.created}</time></p>
      {review.status === 'pending' && <p><time dateTime={review.expiresAt}>{details.expires}</time>
        {remaining && <strong>{t('Time left · {time}', { time: remaining })}</strong>}
      </p>}
      {!!review.changes.length && <table>
        <caption>{t('Proposal fields ({count})', { count: review.changes.length })}</caption>
        <thead><tr>
          <th scope="col">{t('Field')}</th>
          {review.operation === 'update' && <th scope="col">{t('Before')}</th>}
          <th scope="col">{t(review.status === 'applied' ? 'After' : 'Proposed value')}</th>
        </tr></thead>
        <tbody>{review.changes.map(change => {
          const row = changeView(change, language)
          return <tr key={row.field}>
            <th scope="row">{row.label}</th>
            {review.operation === 'update' && <td><span aria-hidden="true">{t('Before')}</span><bdi>{row.before}</bdi></td>}
            <td><span aria-hidden="true">{t(review.status === 'applied' ? 'After' : 'Proposed value')}</span><bdi>{row.after}</bdi></td>
          </tr>
        })}</tbody>
      </table>}
      {(review.status === 'stale' || review.status === 'expired') && <p>{t('Ask your assistant for a new proposal.')}</p>}
      {canApply && <p>{t('Applying saves all proposed changes together.')}</p>}
      {(canApply || canReject) && <div className="flint-actions">
        {canApply && <button type="button" className="flint-button" disabled={busy} onClick={() => controller.decide('apply')}>{t('Apply')}</button>}
        {canReject && <button type="button" className={secondary} disabled={busy} onClick={() => controller.decide('reject')}>{t('Reject')}</button>}
      </div>}
    </article>}
  </Shell>
}
