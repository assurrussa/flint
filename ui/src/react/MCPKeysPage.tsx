import { Link, router } from '@inertiajs/react'
import { useLayoutEffect, useMemo, useSyncExternalStore } from 'react'

import type { ShellProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { createMCPKeys, mcpKeyView, type MCPKeysScreen } from '../shared/mcpKeys.ts'
import { useLocale } from './locale.ts'
import { MCPDuration } from './MCPDuration.tsx'
import { MCPResources } from './MCPResources.tsx'
import { SettingsFrame } from './SettingsFrame.tsx'

export function MCPKeysPage({ mcpKeys: screen, ...shell }: ShellProps & { mcpKeys: MCPKeysScreen }) {
  const { t, language } = useLocale()
  const controller = useMemo(() => createMCPKeys(screen, router), [screen])
  const state = useSyncExternalStore(controller.subscribe, controller.getState)
  useLayoutEffect(controller.start, [controller])
  const idle = !state.creating && !state.token && !state.busy
  return <SettingsFrame {...shell} title="MCP keys" activeSettingsUrl={screen.issueUrl}
    back={screen.back} backLabel={screen.backLabel}>
    <div className="flint-settings-stack flint-mcp-keys">
      <div className="flint-actions">
        <p className="flint-field-hint">{t(!screen.canIssue ? 'New keys are unavailable for your account.'
          : screen.previousUrl ? 'Create new keys on the first page.'
          : screen.proposalsUrl ? 'Choose what this key allows and when it expires.'
          : 'Give an AI assistant read-only access to selected resources.')}</p>
        {screen.proposalsUrl && idle && <Link className="flint-button flint-button-secondary" href={screen.proposalsUrl}>{t('MCP proposals')}</Link>}
        {screen.canIssue && idle && (screen.previousUrl
          ? <Link className="flint-button flint-button-secondary" href={screen.issueUrl}>{t('First page')}</Link>
          : <button type="button" className="flint-button" onClick={controller.open}>{t('Create key')}</button>)}
      </div>
      {state.creating && <form className="flint-panel flint-form" method="post" action={screen.issueUrl} autoComplete="off"
        aria-label={t('Create key')} onSubmit={event => {
          event.preventDefault()
          void controller.submit(event.currentTarget, (event.nativeEvent as SubmitEvent).submitter)
        }}>
        <div className="flint-field">
          <label htmlFor="mcp-name">{t('Key name')}</label>
          <input id="mcp-name" name="name" maxLength={80} required autoFocus />
        </div>
        {screen.lifetime && <MCPDuration policy={screen.lifetime} />}
        <MCPResources options={screen.resources} state={state} select={controller.select} />
        <div className="flint-field">
          <label htmlFor="mcp-current">{t('Current password')}</label>
          <input id="mcp-current" name="current" type="password" required autoComplete="current-password" />
        </div>
        {screen.codeLabel && <div className="flint-field">
          <label htmlFor="mcp-code">{localized(language, screen.codeLabel, screen.codeLabels)}</label>
          <input id="mcp-code" name="code" required maxLength={32} autoComplete="one-time-code" />
        </div>}
        <div className="flint-actions">
          <button type="submit" className="flint-button" disabled={state.busy}>{t('Create key')}</button>
          {screen.sendCodeUrl && <button type="submit" className="flint-button flint-button-secondary" name="sendCode"
            formNoValidate disabled={state.busy}>{t('Send verification code')}</button>}
          <button type="button" className="flint-button flint-button-secondary" disabled={state.busy} onClick={controller.close}>{t('Cancel')}</button>
        </div>
      </form>}
      {state.token && <section className="flint-panel flint-form" aria-labelledby="mcp-issued">
        <h3 id="mcp-issued">{t('Save your key now')}</h3>
        <p>{t('You can only see this key once. Store it in your MCP client’s secret manager.')}</p>
        <code className="flint-mcp-token" dir="ltr">{state.token}</code>
        <p className="flint-field-hint">{t('Set {variable} for the process that runs {command}.',
          { variable: 'FLINT_MCP_TOKEN', command: 'flint:mcp' })}</p>
        <div className="flint-actions">
          <button className="flint-button" type="button" autoFocus onClick={controller.copy}>{t('Copy key')}</button>
          <button className="flint-button flint-button-secondary" type="button" onClick={controller.close}>{t('Close')}</button>
        </div>
      </section>}
      {state.error ? <p className="flint-field-error" role="alert">{t(state.error)}</p>
        : state.notice && <p role="status">{t(state.notice)}</p>}
      {state.keys.length ? <ul className="flint-panel flint-mcp-list">
        {state.keys.map(key => {
          const view = mcpKeyView(key, language)
          return <li key={key.id}>
            <div>
              <h3>{key.name}</h3><p>{key.resources.join(', ')}</p>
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
              <time dateTime={key.createdAt}>{view.issued}</time>
              <time dateTime={key.expiresAt}>{view.expires}</time>
            </div>
            {key.revokeUrl && <button type="button" className="flint-button flint-button-danger"
              disabled={!idle} onClick={() => controller.revoke(key)}>{t('Revoke')}</button>}
          </li>
        })}
      </ul> : !state.creating && <p className="flint-panel flint-section">{t('No MCP keys yet.')}</p>}
      {idle && (screen.previousUrl || state.nextUrl) && <nav className="flint-pagination" aria-label={t('Pagination')}>
        {screen.previousUrl && <Link href={screen.previousUrl} className="flint-button flint-button-secondary">{t('Previous')}</Link>}
        {state.nextUrl && <Link href={state.nextUrl} className="flint-button flint-button-secondary">{t('Next')}</Link>}
      </nav>}
    </div>
  </SettingsFrame>
}
