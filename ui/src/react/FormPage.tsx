import { Link, router } from '@inertiajs/react'
import { useState, useSyncExternalStore } from 'react'
import type { ComponentType } from 'react'
import registeredFields from 'virtual:flint-fields'

import type { Field, FieldValue, FormProps, ReactFieldProps } from '../shared/contracts.ts'
import { createEditor, formFields } from '../shared/editor.ts'
import type { EditorState } from '../shared/editor.ts'
import { display, entryValue } from '../shared/list.ts'
import { Shell } from './Shell.tsx'

const customFields = registeredFields as Record<string, ComponentType<ReactFieldProps>>

function EditorField({ field, value, error, disabled, onChange }: {
  field: Field
  value?: FieldValue
  error?: string
  disabled: boolean
  onChange: (value: FieldValue) => void
}) {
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
  return (
    <div className="flint-field">
      <label htmlFor={id}>{field.label}</label>
      {Custom ? <Custom id={id} field={field} value={value ?? null} disabled={disabled}
        invalid={!!error} errorId={errorID} onChange={onChange} />
        : field.kind === 'boolean'
          ? <input {...attributes} type="checkbox" checked={value === true}
              onChange={event => onChange(entryValue(field.kind, event.currentTarget))} />
          : field.kind === 'textarea'
            ? <textarea {...attributes} value={String(value ?? '')}
                onChange={event => onChange(entryValue(field.kind, event.currentTarget))} />
            : <input {...attributes} type="text" value={String(value ?? '')}
                inputMode={field.kind === 'integer' ? 'numeric' : undefined}
                onChange={event => onChange(entryValue(field.kind, event.currentTarget))} />}
      {field.nullable && !field.required && value != null && (
        <button className="flint-clear" type="button" disabled={disabled} onClick={() => onChange(null)}>
          Clear value
        </button>
      )}
      {error && <p id={errorID} className="flint-field-error">{error}</p>}
    </div>
  )
}

function ConflictNotice({ fields, state, apply }: {
  fields: Field[]
  state: EditorState
  apply: () => void
}) {
  const conflict = state.conflict
  if (!conflict) return null
  const deleting = conflict.operation === 'delete'
  const compared = fields.filter(field => Object.hasOwn(conflict.record.values, field.key)
    || (!deleting && Object.hasOwn(state.changed, field.key)))
  return (
    <section className="flint-conflict" role="alert">
      <h2>Record changed</h2>
      <p>{deleting ? 'Review the current record before deleting it.' : 'Compare your changes with the current record.'}</p>
      {compared.length > 0 && (
        <div className="flint-table-wrap">
          <table className="flint-table">
            <thead>
              <tr>
                <th scope="col">Field</th>
                <th scope="col">Current value</th>
                {!deleting && <th scope="col">Your change</th>}
              </tr>
            </thead>
            <tbody>
              {compared.map(field => (
                <tr key={field.key}>
                  <th scope="row">{field.label}</th>
                  <td>{display(conflict.record.values[field.key])}</td>
                  {!deleting && <td>{display(state.changed[field.key])}</td>}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <button type="button" className={deleting ? "flint-button flint-button-danger" : "flint-button"} onClick={apply}
        disabled={state.busy || (!deleting && Object.keys(state.changed).length === 0)}>
        {deleting ? 'Delete current record' : 'Apply my changes'}
      </button>
    </section>
  )
}

function Editor(props: FormProps) {
  const [editor] = useState(() => createEditor(props, location => router.visit(location)))
  const state = useSyncExternalStore(editor.subscribe, editor.getState)
  const { resource, mode } = props
  const title = mode === 'create' ? 'New record' : 'Edit record'
  return (
    <Shell {...props} title={title} active={resource.url}>
      <div className="flint-edit">
        <Link className="flint-link-back" href={resource.url}>{resource.title}</Link>
        <header className="flint-heading"><h1>{title}</h1></header>
        <form className="flint-panel flint-form" onSubmit={event => {
          event.preventDefault()
          void editor.submit('save')
        }}>
          {state.message && <p className="flint-alert" role="alert">{state.message}</p>}
          {formFields(props).map(field => (
            <EditorField key={field.key} field={field} value={state.values[field.key]}
              error={state.errors[field.key]} disabled={state.busy}
              onChange={value => editor.set(field.key, value)} />
          ))}
          <ConflictNotice fields={resource.fields} state={state} apply={() => {
            if (state.conflict) void editor.submit(state.conflict.operation, true)
          }} />
          <div className="flint-actions">
            <button className="flint-button" type="submit" disabled={state.busy || !!state.conflict}>Save</button>
            <Link href={resource.url}>Cancel</Link>
            {props.deleteUrl && (
              <button className="flint-button flint-button-danger" type="button"
                disabled={state.busy || !!state.conflict}
                onClick={() => {
                  if (window.confirm('Delete this record?')) void editor.submit('delete')
                }}>Delete</button>
            )}
          </div>
        </form>
      </div>
    </Shell>
  )
}

export function FormPage(props: FormProps) {
  return <Editor key={props.submitUrl} {...props} />
}
