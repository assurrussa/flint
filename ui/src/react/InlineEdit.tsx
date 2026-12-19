import { router } from '@inertiajs/react'
import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { inlineDraft, inlineEnabled, inlineInput, sameInlineCell, saveInline, type InlineDraft, type InlineProps } from '../shared/inlineEdit.ts'
import { Icon } from './Icon.tsx'
import { useDraftGuard } from './hooks.ts'
import { useLocale } from './locale.ts'

export function InlineEdit(props: InlineProps & { children: ReactNode, trackEditor: () => () => void }) {
  const { t } = useLocale()
  const trigger = useRef<HTMLButtonElement>(null)
  const [draft, setDraft] = useState<InlineDraft>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const active = !!draft && inlineEnabled(props) && sameInlineCell(props, draft)
  useDraftGuard(active && !draft?.saved && (busy || draft?.value !== inlineInput(props).value))
  useLayoutEffect(() => active ? props.trackEditor() : undefined, [active, props.trackEditor])
  if (!inlineEnabled(props)) return <>{props.children}</>
  const { field, blocked } = props
  const { label, options, canClear } = inlineInput(props)
  const title = t('Edit {name} in table', { name: label })
  function close() {
    setDraft(undefined)
    requestAnimationFrame(() => trigger.current?.focus())
  }
  if (!draft || !sameInlineCell(props, draft)) {
    return <button ref={trigger} disabled={blocked || busy} className="flint-inline-trigger" type="button"
      title={title} aria-description={title} onClick={() => { setError(''); setDraft(inlineDraft(props)) }}>
      {props.children}<Icon name="pencil" />
    </button>
  }
  const input = { value: draft.value, autoFocus: true, disabled: busy || blocked || draft.saved, required: !!field.required,
    'aria-label': label, 'aria-invalid': !!error }
  return <form className="flint-inline-editor" data-grid-editing="" onKeyDown={e => {
    if (e.key === 'Escape' && !busy) { e.preventDefault(); close() }
  }} onSubmit={async event => {
    event.preventDefault()
    if (busy || blocked) return
    setBusy(true)
    const result = await saveInline(props, draft, router)
    setBusy(false)
    if (typeof result !== 'string') {
      setDraft({ ...draft, saved: true })
      setError(result.message)
    } else if (result) setError(result)
    else close()
  }}>
    {options ? <select {...input} onChange={e => setDraft({ ...draft, value: e.target.value })}>
      {canClear && <option value="">—</option>}
      {options.map(item => <option key={item.value} value={item.value}>{item.label}</option>)}
    </select> : <input {...input} inputMode={field.kind === 'integer' ? 'numeric' : undefined}
      onChange={e => setDraft({ ...draft, value: e.target.value })} />}
    <button className="flint-list-action" type="submit" disabled={busy || blocked} aria-label={t(draft.saved ? 'Refresh list' : 'Save')}>
      <Icon name={draft.saved ? 'refresh' : 'check'} />
    </button>
    <button className="flint-list-action" type="button" disabled={busy} aria-label={t('Cancel')} onClick={close}><Icon name="close" /></button>
    {error && <small className="flint-field-error" role="alert">{error}</small>}
  </form>
}
