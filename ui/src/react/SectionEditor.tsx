import { useId, useLayoutEffect, useRef } from 'react'

import type { Field, SectionDescriptor, SectionForm, SectionResult } from '../shared/contracts.ts'
import { notify } from '../shared/feedback.ts'
import { localized } from '../shared/locale.ts'
import type { StandaloneSectionOptions } from '../shared/sectionEditor.ts'
import { sectionView, type SectionFieldSpec } from '../shared/sectionFields.ts'
import { focusFirstInvalid } from '../shared/writeState.ts'
import { ColorField } from './ColorField.tsx'
import { EditorField } from './EditorField.tsx'
import { InlineSection } from './InlineSection.tsx'
import { KeyValueField } from './KeyValueField.tsx'
import { SectionConflict } from './SectionConflict.tsx'
import { TagsField } from './TagsField.tsx'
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
        const errorId = error ? id + '-error' : undefined
        const kind = field.kind ?? (field.type === 'checkbox' ? 'checkbox' : field.type === 'date' ? 'date' : field.type === 'color' ? 'color' : 'text')
        const stubField: Field = {
          key: field.key, label: field.label, labels: field.labels, kind,
          read: true, create: true, update: true, nullable: !field.required, required: !!field.required, filter: false,
        }
        return (
          <FormField key={field.key} id={id} label={label} error={error} required={field.required}>
            {kind === 'textarea' ? (
              <textarea
                id={id}
                rows={field.rows ?? 4}
                value={String(value ?? '')}
                placeholder={field.placeholder}
                readOnly={state.stopped}
                aria-invalid={!!error || undefined}
                aria-describedby={errorId}
                onChange={event => setValue(field.key, event.target.value)}
              />
            ) : kind === 'select' ? (
              <select
                id={id}
                value={String(value ?? '')}
                disabled={state.stopped}
                aria-invalid={!!error || undefined}
                aria-describedby={errorId}
                onChange={event => setValue(field.key, event.target.value)}
              >
                {(!field.required || !value) && (
                  <option value="" disabled={!!field.required}>{field.placeholder ?? t('Choose an option')}</option>
                )}
                {(field.options ?? []).map(opt => (
                  <option key={opt.value} value={opt.value} disabled={opt.disabled}>
                    {localized(language, opt.label, opt.labels)}
                  </option>
                ))}
              </select>
            ) : kind === 'checkbox' || kind === 'boolean' ? (
              <input
                id={id}
                type="checkbox"
                checked={value === true}
                disabled={state.stopped}
                aria-invalid={!!error || undefined}
                aria-describedby={errorId}
                onChange={event => setValue(field.key, event.target.checked)}
              />
            ) : kind === 'color' ? (
              <ColorField id={id} value={value} disabled={state.stopped} required={field.required}
                errorId={errorId} placeholder={field.placeholder} onChange={next => setValue(field.key, next)} />
            ) : kind === 'tags' ? (
              <TagsField id={id} field={stubField} value={value} disabled={state.stopped}
                errorId={errorId} placeholder={field.placeholder} onChange={next => setValue(field.key, next)} />
            ) : kind === 'keyvalue' ? (
              <KeyValueField id={id} field={stubField} value={value} disabled={state.stopped}
                errorId={errorId} onChange={next => setValue(field.key, next)} />
            ) : (
              <input
                id={id}
                type={kind === 'date' ? 'date' : field.type ?? 'text'}
                value={String(value ?? '')}
                placeholder={field.placeholder}
                readOnly={state.stopped}
                aria-invalid={!!error || undefined}
                aria-describedby={errorId}
                onChange={event => setValue(field.key, event.target.value)}
              />
            )}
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
