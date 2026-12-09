import { router } from '@inertiajs/react'
import { useEffect, useRef, useState, useSyncExternalStore } from 'react'
import type { ComponentType } from 'react'
import registeredFields from 'virtual:flint-fields'

import type { EditorValue, Field, FieldChoice, FormProps, ReactFieldProps, RichTextImageOption } from '../shared/contracts.ts'
import { createEditor, editorHasChanges, editorMessage, editorUploadsReady, focusInvalidEditorField, formFields } from '../shared/editor.ts'
import { choiceResults, scheduleChoiceSearch } from '../shared/choiceSearch.ts'
import type { EditorState, FileRemoval } from '../shared/editor.ts'
import type { UploadStatus } from '../shared/tusUpload.ts'
import { display, entryValue } from '../shared/list.ts'
import { localized, localizedError } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import { RichTextField } from './RichTextField.tsx'
import { Shell } from './Shell.tsx'

const customFields = registeredFields as Record<string, ComponentType<ReactFieldProps>>

function EditorField({ field, choices, searchUrl, images, value, error, disabled, onChange, onFile, upload, onRetry, removal, toggleRemoval }: {
  field: Field
  choices?: FieldChoice[]
  searchUrl?: string
  images?: RichTextImageOption[]
  value?: EditorValue
  error?: string
  disabled: boolean
  onChange: (value: EditorValue) => void
  onFile: (value?: File) => void
  upload?: UploadStatus
  onRetry: () => void
  removal?: FileRemoval
  toggleRemoval: () => void
}) {
  const { language, t } = useLocale()
  const [term, setTerm] = useState('')
  const [remote, setRemote] = useState<FieldChoice[]>()
  const [selected, setSelected] = useState<FieldChoice>()
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    if (!searchUrl || !term.trim()) return
    return scheduleChoiceSearch(searchUrl, term, setRemote, () => { setRemote([]); setFailed(true) })
  }, [searchUrl, term])
  const options = choiceResults(term.trim() ? remote ?? [] : choices, choices, selected, value)
  const fileInput = useRef<HTMLInputElement>(null)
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
  const customValue = Array.isArray(value) ? null : value ?? null
  return (
    <div className="flint-field" data-field-invalid={error ? '' : undefined}>
      <label htmlFor={id} id={`${id}-label`}>{localized(language, field.label, field.labels)}</label>
      {searchUrl && <>
        <input type="search" maxLength={100} value={term} disabled={disabled}
          aria-label={t('Search options')} placeholder={t('Search options')}
          onChange={event => { setRemote(undefined); setFailed(false); setTerm(event.currentTarget.value) }}
          onKeyDown={event => { if (event.key === 'Enter') event.preventDefault() }} />
        {failed && <p role="status">{t('Could not search options.')}</p>}
      </>}
      {field.upload ? <input {...attributes} ref={fileInput} type="file" accept={field.upload.mediaTypes.join(',')}
        onChange={event => onFile(event.currentTarget.files?.[0])} />
        : Custom ? <Custom id={id} field={field} value={customValue} disabled={disabled}
        invalid={!!error} errorId={errorID} onChange={onChange} />
        : field.kind === 'richtext'
          ? <RichTextField id={id} value={typeof value === 'string' ? value : null} disabled={disabled}
              required={field.required} errorId={errorID} images={images} change={onChange} />
        : options
          ? <select {...attributes} multiple={multi}
              value={multi ? (Array.isArray(value) ? value : []) : (value === null && !single ? 'none' : String(value ?? ''))}
              onChange={({ currentTarget: input }) => {
                if (searchUrl) setSelected(options.find(option => option.value === input.value))
                onChange(multi ? Array.from(input.selectedOptions, option => option.value)
                  : input.value === (single ? '' : 'none') ? null : input.value)
              }}>
              {!multi && <option value="" disabled={!single || !field.nullable || field.required}>
                {t(single && field.nullable && !field.required ? 'No selection' : 'Choose an option')}
              </option>}
              {!multi && !single && field.nullable && !field.required && <option value="none">{t('No selection')}</option>}
              {options.map(choice => <option key={choice.value} value={choice.value}>{choice.label}</option>)}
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
      {upload && <div role="status">
        {upload.step === 'uploading' && <progress max={100} value={upload.percent} aria-label={t('Uploading file')} />}
        {upload.step === 'finalizing' && <span>{t('Finalizing file')}</span>}
        {upload.step === 'ready' && <span>{t('File ready to save')}</span>}
        {upload.step === 'failed' && <button type="button" onClick={onRetry} disabled={disabled}>{t('Retry upload')}</button>}
        <button type="button" disabled={disabled} onClick={() => {
          if (fileInput.current) fileInput.current.value = ''
          onFile()
        }}>{t('Discard upload')}</button>
      </div>}
      {field.upload && typeof value === 'string' && value && (
        field.upload.preview === 'image' ? <img src={value} className="flint-file-preview" alt={localized(language, field.label, field.labels)} />
        : field.upload.preview === 'video' ? <video controls preload="metadata" className="flint-file-preview" src={value} />
        : field.upload.preview === 'audio' ? <audio controls preload="metadata" className="flint-file-preview" src={value} />
        : <a href={value}>{t('Download')}</a>
      )}
      {removal && <div>
        {removal === 'staged' && <span role="status">{t('File will be removed when you save.')}</span>}
        <button className="flint-clear" type="button" disabled={disabled} onClick={toggleRemoval}>
          {t(removal === 'staged' ? 'Undo removal' : 'Remove file')}
        </button>
      </div>}
      {!field.upload && !choices && field.nullable && !field.required && value != null && (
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
    || (!deleting && (Object.hasOwn(state.changed, field.key) || Object.hasOwn(state.files, field.key) || Object.hasOwn(state.tus, field.key))))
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
                  {!deleting && <td>{display(state.tus[field.key]?.name ?? state.files[field.key]?.name ?? state.changed[field.key], language)}</td>}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <button type="button" className={deleting ? "flint-button flint-button-danger" : "flint-button"} onClick={event => apply(event.currentTarget)}
        disabled={state.busy || (!deleting && (!editorHasChanges('edit', state) || !editorUploadsReady(state)))}>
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
        <header className="flint-heading">
          <h1>{title}</h1>
          {!!props.formLinks?.length && <div className="flint-actions">
            {props.formLinks.map(link => <a key={link.url} className="flint-button flint-button-secondary" href={link.url}
              target={link.newTab ? '_blank' : undefined} rel={link.newTab ? 'noopener' : undefined}
              onClick={link.newTab ? undefined : event => void editor.leave(event, link.url)}>{localized(language, link.title, link.titles)}</a>)}
          </div>}
        </header>
        <form ref={form} className="flint-panel flint-form" onSubmit={event => {
          event.preventDefault()
          if (props.submitUrl) void editor.submit('save')
        }}>
          {message && <p className="flint-alert" tabIndex={-1} data-validation-summary={state.code === 'check_fields' ? '' : undefined}>{message}</p>}
          {formFields(props).map(field => (
            <EditorField key={field.key} field={field} choices={props.choices?.[field.key]} images={props.richTextImages?.[field.key]} searchUrl={props.choiceSearchUrls?.[field.key]} value={state.values[field.key]}
              error={localizedError(language, state.errors[field.key], state.errorCodes[field.key], state.errorParams[field.key])} disabled={state.busy || !props.submitUrl || (field.upload?.mode === 'tus' && !props.tusUploads?.[field.key])}
              removal={editor.fileRemovalState(field)} toggleRemoval={() => editor.toggleFileRemoval(field)}
              upload={state.tus[field.key]} onRetry={() => editor.retryFile(field.key)} onChange={value => editor.set(field.key, value)} onFile={file => editor.setFile(field.key, file)} />
          ))}
          <ConflictNotice fields={resource.fields} state={state} apply={trigger => {
            if (state.conflict?.operation === 'delete') void editor.remove(true, trigger)
            else void editor.submit('save', true)
          }} />
          <div className="flint-actions">
            {props.submitUrl && <button className="flint-button" type="submit"
              disabled={state.busy || !!state.conflict || !editorHasChanges(mode, state) || !editorUploadsReady(state)}>{t('Save')}</button>}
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
