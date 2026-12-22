import { useEffect, useReducer, useState } from 'react'
import { createAssistant, type Assistant as Config } from '../shared/assistant.ts'
import { assistantPath } from '../shared/icons.ts'
import { Modal } from './primitives.tsx'
import { useLocale } from './locale.ts'

export function Assistant({ config }: { config: Config }) {
  const { t } = useLocale()
  const [open, setOpen] = useState(false)
  const [, refresh] = useReducer(n => n + 1, 0)
  const [editor] = useState(() => createAssistant(config, refresh))
  useEffect(() => () => editor.reset(), [editor])
  const { current, tool, locale, id, busy, result, message } = editor.state()
  return <>
    <button type="button" className="flint-icon-button" aria-label={t('Assistant')} data-flint-tooltip={t('Assistant')}
      onClick={() => setOpen(true)}>
      <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor"
           strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" focusable="false">
        <path d={assistantPath} />
      </svg>
    </button>
    <Modal open={open} title={t('Assistant')} onClose={() => { editor.select(0, ''); setOpen(false) }}>
      <div className="flint-assistant">
        <label>{t('Task')}
          <select className="flint-select" value={tool} disabled={busy} onChange={e => editor.select(Number(e.currentTarget.value), '')}>
            {config.tools.map((item, i) => <option key={i} value={i}>{t(item.task)} · {item.resource} / {item.field}</option>)}
          </select>
        </label>
        <label>{t('Record ID')}
          <input className="flint-input" type="text" value={id} disabled={busy} onChange={e => editor.select(tool, e.currentTarget.value, locale)} />
        </label>
        {current?.canBatch && <small>{t('Separate record IDs with commas (up to 10).')}</small>}
        {current?.locales?.length && <label>{t('Language')}
          <select className="flint-select" value={locale} disabled={busy} onChange={e => editor.select(tool, id, e.currentTarget.value)}>
            {current.locales.map(key => <option key={key}>{key}</option>)}
          </select>
        </label>}
        <button className="flint-button" type="button" disabled={busy || !id.trim()} onClick={() => void editor.submit(false)}>{t('Generate draft')}</button>
        {result && <div className="flint-ai-preview">
          {result.records ? result.changes?.map((change, index) => <div key={index}>
            <strong>{change.label}</strong>
            <p><del>{String(change.before)}</del></p>
            <p>{String(change.after)}</p>
          </div>) : <>
            {result.changes?.map((change, index) => <del key={index}>{String(change.before)}</del>)}
            <p>{result.text}</p>
          </>}
          {result.records && !result.changes?.length && <p>{t('No changes to save.')}</p>}
          {current?.canApply && !!result.changes?.length && <button type="button" className="flint-button" disabled={busy}
            onClick={() => void editor.submit(true)}>{t('Confirm changes')}</button>}
        </div>}
        <div role="status">{busy ? t('Loading…') : message && t(message)}</div>
      </div>
    </Modal>
  </>
}
