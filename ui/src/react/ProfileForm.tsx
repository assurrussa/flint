import { useEffect, useMemo, useState, type FormEvent, type ReactNode } from 'react'

import type {
  ProfileField,
  ProfileFormDescriptor,
  ProfileSection,
  ProfileValue,
  ProfileValues,
} from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import {
  effectiveProfileKind,
  formatProfileValue,
  groupProfileFields,
  normalizeProfileDraftValue,
} from '../shared/profileForm.ts'
import { csrfToken } from '../shared/request.ts'
import '../shared/profileForm.css'
import { useLocale } from './locale.ts'
import { FormField } from './primitives.tsx'

export interface ProfileFormProps {
  /** Native HTML POST profile descriptor (used by ProfilePage). */
  nativeForm?: ProfileFormDescriptor
  /** Controlled mode fields (used by StaffProfilesPage and custom SDK pages). */
  fields?: ProfileField[]
  sections?: ProfileSection[]
  values?: ProfileValues
  errors?: Record<string, string>
  readOnlyKeys?: string[]
  editableKeys?: string[]
  readOnlyValues?: ProfileValues
  disabled?: boolean
  idPrefix?: string
  formClassName?: string
  formDataAttr?: Record<string, string>
  onChange?: (key: string, value: ProfileValue) => void
  onSubmit?: () => void
  children?: ReactNode
}

function renderControl(
  field: ProfileField,
  id: string,
  value: ProfileValue,
  error: string | undefined,
  errorId: string,
  disabled: boolean,
  language: string,
  t: (key: string) => string,
  onChange: (next: ProfileValue) => void,
  nativeName?: string,
) {
  const kind = effectiveProfileKind(field)
  const invalid = error ? true : undefined
  const describedBy = error ? errorId : undefined
  const placeholder = field.placeholder ? localized(language, field.placeholder, field.placeholders) : undefined

  if (kind === 'textarea') {
    return (
      <textarea
        id={id}
        name={nativeName}
        rows={field.rows || 3}
        required={field.required}
        disabled={disabled}
        placeholder={placeholder}
        aria-invalid={invalid}
        aria-describedby={describedBy}
        value={typeof value === 'string' ? value : ''}
        onChange={event => onChange(event.currentTarget.value)}
      />
    )
  }

  if (kind === 'select') {
    return (
      <select
        id={id}
        name={nativeName}
        required={field.required}
        disabled={disabled}
        aria-invalid={invalid}
        aria-describedby={describedBy}
        value={typeof value === 'string' ? value : ''}
        onChange={event => onChange(event.currentTarget.value)}
      >
        {!field.required && <option value="">{t('Select an option')}</option>}
        {(field.options ?? []).map(opt => (
          <option key={opt.value} value={opt.value}>
            {localized(language, opt.label, opt.labels)}
          </option>
        ))}
      </select>
    )
  }

  if (kind === 'boolean') {
    const checked = value === true
    return (
      <span className="flint-profile-checkbox">
        {nativeName && <input type="hidden" name={nativeName} value="false" />}
        <input
          id={id}
          name={nativeName}
          type="checkbox"
          value="true"
          required={field.required}
          disabled={disabled}
          aria-invalid={invalid}
          aria-describedby={describedBy}
          checked={checked}
          onChange={event => onChange(event.currentTarget.checked)}
        />
      </span>
    )
  }

  if (kind === 'date') {
    return (
      <input
        id={id}
        name={nativeName}
        type="date"
        required={field.required}
        disabled={disabled}
        aria-invalid={invalid}
        aria-describedby={describedBy}
        value={typeof value === 'string' ? value : ''}
        onChange={event => onChange(event.currentTarget.value)}
      />
    )
  }

  return (
    <input
      id={id}
      name={nativeName}
      type="text"
      required={field.required}
      disabled={disabled}
      placeholder={placeholder}
      autoComplete={field.key === 'name' ? 'name' : undefined}
      aria-invalid={invalid}
      aria-describedby={describedBy}
      value={typeof value === 'string' ? value : ''}
      onChange={event => onChange(event.currentTarget.value)}
    />
  )
}

export function ProfileForm(props: ProfileFormProps) {
  const { language, t } = useLocale()
  const isNative = !!props.nativeForm

  const [nativeDraft, setNativeDraft] = useState<ProfileValues>(() => {
    if (!props.nativeForm) return {}
    return Object.fromEntries(props.nativeForm.fields.map(f => [f.key, normalizeProfileDraftValue(f, f.value)]))
  })

  // Sync draft only when the server returns a new nativeForm descriptor (not on locale switch).
  useEffect(() => {
    if (!props.nativeForm) return
    setNativeDraft(Object.fromEntries(props.nativeForm.fields.map(f => [f.key, normalizeProfileDraftValue(f, f.value)])))
  }, [props.nativeForm])

  const fields = props.nativeForm?.fields ?? props.fields ?? []
  const sections = props.nativeForm?.sections ?? props.sections
  const fieldMap = useMemo(() => new Map(fields.map(f => [f.key, f])), [fields])

  const activeValues: ProfileValues = isNative ? nativeDraft : (props.values ?? {})
  const activeErrors: Record<string, string> = useMemo(() => {
    if (props.nativeForm) {
      const map: Record<string, string> = {}
      for (const f of props.nativeForm.fields) {
        if (f.error) map[f.key] = f.error
      }
      return map
    }
    return props.errors ?? {}
  }, [props.nativeForm, props.errors])

  const editableSet = useMemo(() => {
    if (isNative) return new Set(fields.map(f => f.key))
    if (props.editableKeys) return new Set(props.editableKeys)
    return new Set(fields.map(f => f.key))
  }, [isNative, fields, props.editableKeys])

  const grouped = useMemo(
    () => groupProfileFields(fields, sections, editableSet),
    [fields, sections, editableSet],
  )

  const idPrefix = props.idPrefix ?? (isNative ? 'profile-field-' : 'profile-')
  const readOnlyKeys = props.readOnlyKeys ?? []
  const readOnlyValues = props.readOnlyValues ?? activeValues

  function handleChange(key: string, next: ProfileValue) {
    if (isNative) {
      setNativeDraft(prev => ({ ...prev, [key]: next }))
      return
    }
    props.onChange?.(key, next)
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    if (isNative) return
    event.preventDefault()
    props.onSubmit?.()
  }

  const content = (
    <>
      {readOnlyKeys.length > 0 && (
        <dl className="flint-staff-readonly-list">
          {readOnlyKeys.map(key => {
            const field = fieldMap.get(key)
            if (!field) return null
            return (
              <div key={key}>
                <dt>{localized(language, field.label, field.labels)}</dt>
                <dd>{formatProfileValue(field, readOnlyValues[key], language)}</dd>
              </div>
            )
          })}
        </dl>
      )}
      <div className="flint-profile-sections">
        {grouped.map((section, idx) => {
          const inner = section.fields.map(field => {
            const id = `${idPrefix}${field.key}`
            const errorId = `${id}-error`
            const error = activeErrors[field.key]
            const help = field.help ? localized(language, field.help, field.helps) : undefined
            return (
              <FormField
                key={field.key}
                id={id}
                label={localized(language, field.label, field.labels)}
                required={field.required}
                hint={help}
                error={error}
              >
                {renderControl(
                  field,
                  id,
                  normalizeProfileDraftValue(field, activeValues[field.key]),
                  error,
                  errorId,
                  !!props.disabled,
                  language,
                  t,
                  next => handleChange(field.key, next),
                  isNative ? field.key : undefined,
                )}
              </FormField>
            )
          })
          if (!section.key) {
            return <div key={`sec-${idx}`} className="flint-profile-sections">{inner}</div>
          }
          return (
            <fieldset key={section.key} className="flint-profile-section" data-profile-section={section.key}>
              <legend>{localized(language, section.title, section.titles)}</legend>
              {section.description && (
                <p className="flint-profile-section-desc">
                  {localized(language, section.description, section.descriptions)}
                </p>
              )}
              {inner}
            </fieldset>
          )
        })}
      </div>
      {props.children}
    </>
  )

  if (isNative && props.nativeForm) {
    return (
      <form
        className={props.formClassName ?? 'flint-account-form flint-profile-edit'}
        action={props.nativeForm.url}
        method="post"
        {...props.formDataAttr}
      >
        <input name="_token" type="hidden" value={csrfToken()} />
        {content}
        <button type="submit" className="flint-button">{t('Save profile')}</button>
      </form>
    )
  }

  return (
    <form
      className={props.formClassName ?? 'flint-staff-form'}
      onSubmit={handleSubmit}
      {...props.formDataAttr}
    >
      {content}
    </form>
  )
}
