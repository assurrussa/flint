import { useEffect, useId, useState, useSyncExternalStore } from 'react'
import { createHistory, eventActor, eventTime, eventTitle, versionLabel, type Change } from '../shared/history.ts'
import { useLocale } from './locale.ts'
import { display } from '../shared/list.ts'
import '../shared/history.css'

const secondary = 'flint-button flint-button-secondary'

function Delta({ change, id, proposed }: { change: Change, id?: string, proposed?: boolean }) {
  const { language, t } = useLocale()
  return <span className="flint-history-change">
    <strong>{change.label}</strong>
    <span id={id}>{t('Before')} <del>{display(change.before, language, change.currency)}</del> → {t(proposed ? 'Proposed value' : 'After')} <ins>{display(change.after, language, change.currency)}</ins></span>
  </span>
}

export function HistoryPanel({ url, refresh }: { url: string, refresh: () => void }) {
  const { language, t } = useLocale()
  const prefix = useId()
  const [history] = useState(() => createHistory(url, refresh))
  const { busy, writing, error, notice, page, from, to, comparison, preview } = useSyncExternalStore(history.subscribe, history.getState)
  useEffect(() => { void history.load() }, [history])
  const versions = page?.entries.filter(entry => entry.version) ?? []
  return <section className="flint-history" aria-label={t('History')} aria-busy={busy}>
    {notice && <p role="status">{t(notice)}</p>}
    {error && <div role="alert">
      <p>{t(error)}</p>
      <button type="button" className={secondary} onClick={() => void history.load()}>{t('Reload records')}</button>
    </div>}
    {page?.compareUrl && versions.length > 1 && <div className="flint-history-compare">
      {(['from', 'to'] as const).map(side => <div key={side} className="flint-field">
        <label htmlFor={'compare-' + side}>{t(side === 'from' ? 'Before' : 'After')}</label>
        <select id={'compare-' + side} value={side === 'from' ? from : to} disabled={busy}
          onChange={event => history.select(side, event.currentTarget.value)}>
          {versions.map(entry => <option key={entry.id} value={entry.id}>{versionLabel(entry, language)}</option>)}
        </select>
      </div>)}
      <button type="button" className={secondary} disabled={busy || from === to}
        onClick={() => void history.compare()}>{t('Compare')}</button>
    </div>}
    {comparison && <div className="flint-history-review" role="region" aria-label={t('Version comparison')}>
      <strong>{t('Version comparison')}</strong>
      {comparison.map((change, i) => <Delta key={i} change={change} />)}
      {!comparison.length && <p>{t('No differences.')}</p>}
      <button type="button" className={secondary} onClick={history.cancel}>{t('Close')}</button>
    </div>}
    {page && !page.entries.length && <p>{t('No events found.')}</p>}
    {page && <ol className="flint-history-feed">
      {page.entries.map(entry => <li key={entry.id}>
        <div className="flint-history-meta">
          <time dateTime={entry.createdAt}>{eventTime(entry, language)}</time>
          {entry.version && <span>{versionLabel(entry, language)}</span>}
        </div>
        <strong>{eventTitle(entry, language)}</strong>
        <span className="flint-history-actor">{eventActor(entry, language)}</span>
        {entry.changes?.map((change, i) => <Delta key={i} change={change} />)}
        {preview?.version === entry.id ? <div className="flint-history-review" role="group" aria-label={t('Restore preview')}>
          <strong>{t('Restore preview')}</strong>
          {!preview.changes.length ? <p>{t('No fields are available to restore.')}</p> :
            <p>{t('Select fields to save as a new version.')}</p>}
          {preview.changes.map((change, i) => <label key={i}>
            <input type="checkbox" checked={preview.fields.includes(change.key)} disabled={busy}
              aria-label={change.label} aria-describedby={prefix + i} onChange={() => history.toggle(change.key)} />
            <Delta proposed change={change} id={prefix + i} />
          </label>)}
          <div className="flint-actions">
            <button type="button" className={secondary} disabled={busy} onClick={event => {
              const row = event.currentTarget.closest('li')
              history.cancel()
              requestAnimationFrame(() => row?.querySelector<HTMLButtonElement>('[data-preview]')?.focus())
            }}>{t('Cancel')}</button>
            <button type="button" className="flint-button" disabled={busy || !preview.fields.length}
              onClick={() => void history.restore()}>{t('Restore selected fields')}</button>
          </div>
        </div> : entry.version && page.restoreUrl && (!entry.revision || entry.revision !== page.revision) &&
          <button type="button" className={secondary} disabled={busy}
            data-preview="" onClick={async event => {
              const row = event.currentTarget.closest('li')
              await history.preview(entry.id)
              requestAnimationFrame(() => row?.querySelector<HTMLElement>('[role="group"] :is(input, button):enabled')?.focus())
            }}>{t('Preview restoration')}</button>}
      </li>)}
    </ol>}
    {busy && <p role="status">{t(writing ? 'Restoring fields…' : 'Loading records…')}</p>}
    {page?.next && <button type="button" className={secondary} disabled={busy}
      onClick={() => void history.load(page.next)}>{t('Load more')}</button>}
  </section>
}
