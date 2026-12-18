import { useEffect, useRef, useState } from 'react'
import { gallerySection } from '../shared/gallerySections.ts'
import { useSectionEditor, useDraftGuard } from './hooks.ts'
import { useLocale } from './locale.ts'
import { Button } from './primitives.tsx'

export function GallerySection({ name, label, initial }: { name: string; label: string; initial: string }) {
  const { t } = useLocale()
  const [demo] = useState(() => gallerySection(name, initial, t('This field is required.')))
  const { state, setValue, save, load, resolveConflict } = useSectionEditor(demo.initial, demo.options)
  const input = useRef<HTMLInputElement>(null)
  useDraftGuard(state.dirty || state.saving)
  useEffect(() => {
    if (state.conflict || state.errors.value) input.current?.focus()
  }, [state.conflict, state.errors.value])
  function resolve(keep: boolean) {
    resolveConflict(keep)
    input.current?.focus()
  }
  return <form className="flint-panel flint-section" aria-label={label} onSubmit={event => { event.preventDefault(); void save() }}>
    <h2>{label}</h2>
    <div className="flint-field">
      <label htmlFor={name}>{t('Draft')}</label>
      <input id={name} ref={input} value={String(state.values.value)} readOnly={state.stopped} onChange={event => setValue('value', event.target.value)}
        aria-invalid={!!state.errors.value} aria-describedby={state.errors.value ? name + '-error' : state.conflict ? name + '-conflict' : undefined} />
      {state.errors.value && <p className="flint-field-error" role="alert" id={name + '-error'}>{state.errors.value}</p>}
    </div>
    <p className="flint-gallery-saved" role="status">{`${t('Saved value')} · ${String(state.section.values.value)}`}</p>
    {state.message && !state.errors.value && <p role="alert">{t(state.message)}</p>}
    <div className="flint-gallery-buttons">
      <Button type="submit" loading={state.saving} disabled={!state.canSave}>{t('Save')}</Button>
      <Button variant="secondary" loading={state.loading} disabled={state.stopped || state.saving || state.dirty} onClick={() => void load()}>{t('Reload')}</Button>
      <Button variant="secondary" disabled={!state.canSave}
        onClick={() => { demo.simulateChange(); void save() }}>{t('Simulate conflict')}</Button>
    </div>
    {state.conflict && <div className="flint-alert" data-tone="warning" role="alert">
      <div id={name + '-conflict'}><strong>{t('Section changed')}</strong> · {t('Current value')} · {String(state.conflict.values.value)}</div>
      <div className="flint-gallery-buttons">
        <Button onClick={() => resolve(true)}>{t('Keep my draft')}</Button>
        <Button variant="secondary" onClick={() => resolve(false)}>{t('Use current value')}</Button>
      </div>
    </div>}
  </form>
}
