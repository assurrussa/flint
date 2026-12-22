import { Link, router } from '@inertiajs/react'
import { useLayoutEffect, useMemo, useSyncExternalStore } from 'react'

import type { ShellProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { createMCPClients, grantView, type MCPClientsScreen } from '../shared/mcpClients.ts'
import { useLocale } from './locale.ts'
import { MCPDuration } from './MCPDuration.tsx'
import { MCPResources } from './MCPResources.tsx'
import { SettingsFrame } from './SettingsFrame.tsx'

export function MCPClientsPage({ mcpClients: screen, ...shell }: ShellProps & { mcpClients: MCPClientsScreen }) {
  const { t, language } = useLocale()
  const controller = useMemo(() => createMCPClients(screen, router), [screen])
  const state = useSyncExternalStore(controller.subscribe, controller.getState)
  useLayoutEffect(controller.start, [controller])
  const idle = !state.client && !state.busy
  return <SettingsFrame {...shell} title="MCP clients" activeSettingsUrl={screen.issueUrl}
    back={screen.back} backLabel={screen.backLabel}>
    <div className="flint-settings-stack flint-mcp-keys">
      <div className="flint-actions">
        <p className="flint-field-hint">{t(!screen.canIssue ? 'Your account cannot grant new access.'
          : screen.previousUrl ? 'Grant access on the first page.'
          : screen.proposalsUrl ? 'Choose what this client can do and when access expires.'
          : 'Give an AI assistant read-only access to selected resources.')}</p>
        {screen.proposalsUrl && idle && <Link className="flint-button flint-button-secondary" href={screen.proposalsUrl}>{t('MCP proposals')}</Link>}
        {screen.canIssue && idle && (screen.previousUrl
          ? <Link className="flint-button flint-button-secondary" href={screen.issueUrl}>{t('First page')}</Link>
          : <button type="button" className="flint-button" onClick={controller.open}>{t('Grant access')}</button>)}
      </div>
      <p className="flint-field-hint">{t('MCP server URL')} · <code dir="ltr">{screen.resourceUrl}</code></p>
      {state.client && <form className="flint-panel flint-form" method="post" action={screen.issueUrl} autoComplete="off"
        aria-label={t('Grant access')} onSubmit={event => {
          event.preventDefault()
          void controller.submit(event.currentTarget, (event.nativeEvent as SubmitEvent).submitter)
        }}>
        <div className="flint-field">
          <label htmlFor="mcp-client">{t('MCP client')}</label>
          <select id="mcp-client" name="clientId" value={state.client.id} disabled={state.busy} autoFocus
            onChange={event => controller.choose(event.currentTarget.value)}>
            {screen.clients.map(client => <option key={client.id} value={client.id}>{client.name} · {client.id}</option>)}
          </select>
          <p className="flint-field-hint">{t('This replaces any previous access for this client on all devices.')}</p>
        </div>
        {screen.lifetime && <MCPDuration policy={screen.lifetime} />}
        <MCPResources options={state.client.resources} state={state} select={controller.select} />
        <div className="flint-field">
          <label htmlFor="mcp-current">{t('Current password')}</label>
          <input key={state.client.id} id="mcp-current" name="current" type="password" required autoComplete="current-password" />
        </div>
        {screen.codeLabel && <div className="flint-field">
          <label htmlFor="mcp-code">{localized(language, screen.codeLabel, screen.codeLabels)}</label>
          <input key={state.client.id} id="mcp-code" name="code" required maxLength={32} autoComplete="one-time-code" />
        </div>}
        <div className="flint-actions">
          <button type="submit" className="flint-button" disabled={state.busy}>{t('Grant access')}</button>
          {screen.sendCodeUrl && <button type="submit" className="flint-button flint-button-secondary" name="sendCode"
            formNoValidate disabled={state.busy}>{t('Send verification code')}</button>}
          <button type="button" className="flint-button flint-button-secondary" disabled={state.busy} onClick={controller.close}>{t('Cancel')}</button>
        </div>
      </form>}
      {state.error ? <p className="flint-field-error" role="alert">{t(state.error)}</p>
        : state.notice && <p role="status">{t(state.notice)}</p>}
      {state.grants.length ? <ul className="flint-panel flint-mcp-list">
        {state.grants.map(grant => {
          const view = grantView(grant, language)
          return <li key={grant.id}>
            <div>
              <h3>{grant.name}</h3><p>{grant.clientId}</p>
              <p>{grant.resources.join(', ')}</p>
              {view.create && <p>{t('Creation proposals')} · {view.create}</p>}
              {view.summary && <p>{t('Order summaries')} · {view.summary}</p>}
              {view.directCreate && <p>{t('Direct creation')} · {view.directCreate}</p>}
              {view.direct && <p>{t('Direct updates')} · {view.direct}</p>}
              {view.bulk && <p>{t('Bulk updates')} · {view.bulk}</p>}
              {view.queue && <p>{t('Background updates')} · {view.queue}</p>}
              {view.update && <p>{t('Update proposals')} · {view.update}</p>}
            </div>
            <div>
              <span className="flint-record-badge" data-tone={view.tone}>{view.status}</span>
              <time dateTime={grant.createdAt}>{view.issued}</time>
              <time dateTime={grant.expiresAt}>{view.expires}</time>
              {grant.lastUsedAt ? <time dateTime={grant.lastUsedAt}>{view.lastUsed}</time> : <p>{view.lastUsed}</p>}
            </div>
            {grant.revokeUrl && <button type="button" className="flint-button flint-button-danger"
              disabled={!idle} onClick={() => controller.revoke(grant)}>{t('Revoke')}</button>}
          </li>
        })}
      </ul> : !state.client && <p className="flint-panel flint-section">{t('No MCP clients have been granted access yet.')}</p>}
      {idle && (screen.previousUrl || state.nextUrl) && <nav className="flint-pagination" aria-label={t('Pagination')}>
        {screen.previousUrl && <Link href={screen.previousUrl} className="flint-button flint-button-secondary">{t('Previous')}</Link>}
        {state.nextUrl && <Link href={state.nextUrl} className="flint-button flint-button-secondary">{t('Next')}</Link>}
      </nav>}
    </div>
  </SettingsFrame>
}
