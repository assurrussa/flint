import { router } from '@inertiajs/react'
import { useEffect, useRef, useState, useSyncExternalStore } from 'react'
import type { ComponentType } from 'react'
import registeredFields from 'virtual:flint-fields'

import type { EditorValue, Field, FieldChoice, FormProps, ReactFieldProps } from '../shared/contracts.ts'
import { createEditor, editorMessage, focusInvalidEditorField, formFields, hasRecordChanges } from '../shared/editor.ts'
import type { EditorState } from '../shared/editor.ts'
import { display, entryValue } from '../shared/list.ts'
import { choiceControlValues, includeSelectedChoice, scheduleChoiceSearch } from '../shared/choiceSearch.ts'
import { localized, localizedError } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import { Shell } from './Shell.tsx'

const customFields = registeredFields as Record<string, ComponentType<ReactFieldProps>>

function EditorField({ field, choices, searchUrl, value, error, disabled, onChange }: {
  field: Field
  choices?: FieldChoice[]
  searchUrl?: string
  value?: EditorValue
  error?: string
  disabled: boolean
  onChange: (value: EditorValue) => void
}) {
  const { language, t } = useLocale()
  const [term, setTerm] = useState('')
  const [found, setFound] = useState<FieldChoice[]>()
  const [searchError, setSearchError] = useState(false)
  const selected = useRef(value)
  selected.current = value
  useEffect(() => {
    if (!searchUrl || disabled || !term.trim()) return
    return scheduleChoiceSearch(searchUrl, term, options => {
      setFound(previous => includeSelectedChoice(options, previous ?? choices ?? [], selected.current))
    }, () => setSearchError(true))
  }, [searchUrl, disabled, term, choices])
  const visibleChoices = found && term.trim() ? found
    : choices && includeSelectedChoice(choices, found ?? [], value)
  const id = `field-${field.key}`
  const errorID = error ? `${id}-error` : undefined
  const Custom = field.component ? customFields[field.component] : undefined
  const attributes = {
    id,
    'aria-invalid': !!error,
    'aria-required': field.required,
    'aria-describedby': errorID,
    disabled,
  }
  const multi = field.kind === 'multiselect'
  const single = field.kind === 'select'
  const { placeholder, none } = choiceControlValues(visibleChoices, value)
  const customValue = Array.isArray(value) ? null : value ?? null
  return (
    <div className="flint-field" data-field-invalid={error ? '' : undefined}>
      <label htmlFor={id}>{localized(language, field.label, field.labels)}</label>
      {searchUrl && <input type="search" aria-label={t('Search choices')} placeholder={t('Search choices')}
        value={term} maxLength={100} disabled={disabled} onChange={event => { setSearchError(false); setTerm(event.currentTarget.value) }} />}
      {searchError && <small role="status">{t('Could not search choices.')}</small>}
      {Custom ? <Custom id={id} field={field} value={customValue} disabled={disabled}
        invalid={!!error} errorId={errorID} onChange={onChange} />
        : choices
          ? <select {...attributes} multiple={multi}
              value={multi ? (Array.isArray(value) ? value : []) : (value === null && !single && field.nullable && !field.required ? none : String(value ?? placeholder))}
              onChange={({ currentTarget: input }) => onChange(multi
                ? Array.from(input.selectedOptions, option => option.value)
                : input.value === (single ? placeholder : none) ? null : input.value)}>
              {!multi && <option value={placeholder} disabled={!single || !field.nullable || field.required}>
                {t(single && field.nullable && !field.required ? 'No selection' : 'Choose an option')}
              </option>}
              {!multi && !single && field.nullable && !field.required && <option value={none}>{t('No selection')}</option>}
              {visibleChoices?.map(choice => <option key={choice.value} value={choice.value}>{choice.label}</option>)}
            </select>
          : field.kind === 'boolean'
          ? <input {...attributes} type="checkbox" checked={value === true}
              onChange={event => onChange(entryValue(field.kind, event.currentTarget))} />
          : field.kind === 'textarea'
            ? <textarea {...attributes} value={String(value ?? '')}
                onChange={event => onChange(entryValue(field.kind, event.currentTarget))} />
            : <input {...attributes} type="text" value={String(value ?? '')}
                inputMode={field.kind === 'integer' ? 'numeric' : undefined}
                onChange={event => onChange(entryValue(field.kind, event.currentTarget))} />}
      {!choices && field.nullable && !field.required && value != null && (
        <button className="flint-clear" type="button" disabled={disabled} onClick={() => onChange(null)}>
          {t('Clear value')}
        </button>
      )}
      {error && <p id={errorID} className="flint-field-error">{error}</p>}
    </div>
  )
}

function ConflictNotice({ fields, state, apply }: {
  fields: Field[]
  state: EditorState
  apply: (trigger: HTMLElement) => void
}) {
  const { language, t } = useLocale()
  const conflict = state.conflict
  if (!conflict) return null
  const deleting = conflict.operation === 'delete'
  const compared = fields.filter(field => Object.hasOwn(conflict.record.values, field.key)
    || (!deleting && Object.hasOwn(state.changed, field.key)))
  return (
    <section className="flint-conflict" role="alert">
      <h2>{t('Record changed')}</h2>
      <p>{t(deleting ? 'Review the current record before deleting it.' : 'Compare your changes with the current record.')}</p>
      {compared.length > 0 && (
        <div className="flint-table-wrap">
          <table className="flint-table">
            <thead>
              <tr>
                <th scope="col">{t('Field')}</th>
                <th scope="col">{t('Current value')}</th>
                {!deleting && <th scope="col">{t('Your change')}</th>}
              </tr>
            </thead>
            <tbody>
              {compared.map(field => (
                <tr key={field.key}>
                  <th scope="row">{localized(language, field.label, field.labels)}</th>
                  <td>{display(conflict.record.values[field.key], language)}</td>
                  {!deleting && <td>{display(state.changed[field.key], language)}</td>}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <button type="button" className={deleting ? "flint-button flint-button-danger" : "flint-button"} onClick={event => apply(event.currentTarget)}
        disabled={state.busy || (!deleting && Object.keys(state.changed).length === 0)}>
        {t(deleting ? 'Delete current record' : 'Apply my changes')}
      </button>
    </section>
  )
}

function Editor(props: FormProps) {
  const [editor] = useState(() => createEditor(props, location => router.visit(location), router))
  const state = useSyncExternalStore(editor.subscribe, editor.getState)
  const { resource, mode } = props
  const { language, t } = useLocale()
  const title = t(mode === 'create' ? 'New record' : 'Edit record')
  const message = editorMessage(language, state)
  const form = useRef<HTMLFormElement>(null)
  const focusedValidation = useRef(0)
  useEffect(() => {
    if (!state.busy && state.validation > focusedValidation.current && form.current) {
      focusedValidation.current = state.validation
      focusInvalidEditorField(form.current)
    }
  }, [state.busy, state.validation])
  return (
    <Shell {...props} title={title} active={resource.url}>
      <div className="flint-edit">
        <a className="flint-link-back" href={resource.url} onClick={editor.leave}>{localized(language, resource.title, resource.titles)}</a>
        <header className="flint-heading"><h1>{title}</h1></header>
        <form ref={form} className="flint-panel flint-form" onSubmit={event => {
          event.preventDefault()
          if (props.submitUrl) void editor.submit('save')
        }}>
          {message && <p className="flint-alert" tabIndex={-1} data-validation-summary={state.code === 'check_fields' ? '' : undefined}>{message}</p>}
          {formFields(props).map(field => (
            <EditorField key={field.key} field={field} choices={props.choices?.[field.key]} searchUrl={props.choiceSearchUrls?.[field.key]} value={state.values[field.key]}
              error={localizedError(language, state.errors[field.key], state.errorCodes[field.key], state.errorParams[field.key])} disabled={state.busy || !props.submitUrl}
              onChange={value => editor.set(field.key, value)} />
          ))}
          <ConflictNotice fields={resource.fields} state={state} apply={trigger => {
            if (state.conflict?.operation === 'delete') void editor.remove(true, trigger)
            else void editor.submit('save', true)
          }} />
          <div className="flint-actions">
            {props.submitUrl && <button className="flint-button" type="submit"
              disabled={state.busy || !!state.conflict || !hasRecordChanges(mode, state.changed)}>{t('Save')}</button>}
            <a href={resource.url} onClick={editor.leave}>{t('Cancel')}</a>
            {props.deleteUrl && (
              <button className="flint-button flint-button-danger" type="button"
                disabled={state.busy || !!state.conflict}
                onClick={event => void editor.remove(false, event.currentTarget)}>{t(resource.softDelete ? 'Move to trash' : 'Delete')}</button>
            )}
          </div>
        </form>
      </div>
    </Shell>
  )
}

export function FormPage(props: FormProps) {
  return <Editor key={props.submitUrl ?? JSON.stringify([props.resource.url, props.record?.id, props.mode])} {...props} />
}
