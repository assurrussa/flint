import { useId, useLayoutEffect, useRef } from 'react'

import type { SectionDescriptor, SectionForm, SectionResult } from '../shared/contracts.ts'
import { notify } from '../shared/feedback.ts'
import type { StandaloneSectionOptions } from '../shared/sectionEditor.ts'
import { sectionView, type SectionFieldSpec } from '../shared/sectionFields.ts'
import { focusFirstInvalid } from '../shared/writeState.ts'
import { EditorField } from './EditorField.tsx'
import { InlineSection } from './InlineSection.tsx'
import { SectionConflict } from './SectionConflict.tsx'
import { useDraftGuard, useSectionEditor } from './hooks.ts'
import { useLocale } from './locale.ts'
import { Alert, Button, FormField } from './primitives.tsx'

export interface SectionEditorProps {
  section: SectionDescriptor | SectionForm
  /** Required for a plain SectionDescriptor. Overrides SectionForm controls. */
  fields?: readonly SectionFieldSpec[]
  /** Use the host's write callback in place of the default HTTP request. */
  save?: StandaloneSectionOptions['save']
  saveLabel?: string
  savedMessage?: string
  useCurrentLabel?: string
  keepDraftLabel?: string
  stoppedMessage?: string
  onSaved?: (section: SectionDescriptor, result: SectionResult) => void
  onRebased?: (section: SectionDescriptor) => void
}

export function SectionEditor({
  section,
  fields,
  save: saveSection,
  saveLabel,
  savedMessage = 'Section saved.',
  useCurrentLabel,
  keepDraftLabel,
  stoppedMessage,
  onSaved,
  onRebased,
}: SectionEditorProps) {
  const { language, t } = useLocale()
  const { state, setValue, save, resolveConflict, sync } = useSectionEditor(section, {
    save: saveSection,
    stoppedMessage,
    onRebased,
    onSaved: (latest, result) => {
      if (savedMessage) notify({ type: 'success', message: t(savedMessage) })
      onSaved?.(latest, result)
    },
  })
  useDraftGuard(state.dirty || state.saving)
  const baseId = useId()
  const form = useRef<HTMLFormElement>(null)
  useLayoutEffect(() => {
    if (state.validation) focusFirstInvalid(form.current)
  }, [state.validation])
  const { automatic, manual, generalError, conflict, inline } = sectionView(state, language, fields)

  const controls = <>
      {automatic?.map(({ field, value, error, choices, searchUrl, disabled }) =>
        <EditorField key={field.key} prefix={baseId + '-'} field={field} choices={choices} value={value}
          previewAside={false} disabled={disabled} searchUrl={searchUrl} error={error} readOnlyFile={false}
          onChange={value => setValue(field.key, value)} onFile={() => {}} onAdopt={() => {}} onRetry={() => {}} toggleRemoval={() => {}} />
      )}
      {manual?.map(({ field, label, value, error }) => {
        const id = `${baseId}-${field.key}`
        return (
          <FormField key={field.key} id={id} label={label} error={error} required={field.required}>
            <input
              id={id}
              type={field.type ?? 'text'}
              value={String(value ?? '')}
              placeholder={field.placeholder}
              readOnly={state.stopped}
              aria-invalid={!!error || undefined}
              aria-describedby={error ? id + '-error' : undefined}
              onChange={event => setValue(field.key, event.target.value)}
            />
          </FormField>
        )
      })}
      {generalError && <Alert tone="error">{t(generalError)}</Alert>}
      {conflict && <div className="flint-section-actions">
        <SectionConflict rows={conflict} useCurrentLabel={useCurrentLabel} keepDraftLabel={keepDraftLabel}
          onResolve={resolveConflict} />
      </div>}
      <footer className="flint-actions">
        <Button type="submit" disabled={!state.canSave} loading={state.saving}>
          {saveLabel ?? t('Save')}
        </Button>
      </footer>
    </>
  return (
    <form ref={form} className="flint-panel flint-form" onSubmit={event => { event.preventDefault(); void save() }}>
      {inline ? <InlineSection {...inline} save={() => void save()} change={setValue}
        cancel={() => sync(state.conflict ?? state.section)}>{controls}</InlineSection> : controls}
    </form>
  )
}
