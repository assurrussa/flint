import { type ComponentType, useEffect, useState } from 'react'
import registeredFields from 'virtual:flint-fields'

import { choiceValue, emptyRelationValue } from '../shared/choiceSearch.ts'
import { customFieldValue } from '../shared/customField.ts'
import type { EditorValue, Field, FieldChoice, GalleryState, PendingUpload, ReactFieldProps, RichTextImageOption, RichTextUpload } from '../shared/contracts.ts'
import type { FileRemoval } from '../shared/editor.ts'
import type { SlugControl } from '../shared/slug.ts'
import type { MediaProcessingStatus, UploadStatus } from '../shared/tusUpload.ts'
import { currencyInputHint, display, entryValue } from '../shared/list.ts'
import '../shared/fieldFeedback.css'
import { localized } from '../shared/locale.ts'
import { formatJSONDraft, parseJSONDraft, rfc3339ToLocalInput } from '../shared/temporal.ts'
import type { ChoiceSource } from '../shared/choiceSearch.ts'
import type { TreeSource } from '../shared/treePicker.ts'
import { useLocale } from './locale.ts'
import { ChoicePicker } from './ChoicePicker.tsx'
import { TreePicker } from './TreePicker.tsx'
import { GalleryEditor } from './GalleryEditor.tsx'
import { ResourceFileField } from './ResourceFileField.tsx'
import { HtmlEditor } from './HtmlEditor.tsx'
import { RichTextField } from './RichTextField.tsx'

const customFields = registeredFields as Record<string, ComponentType<ReactFieldProps>>

export function EditorField({ prefix, field, slug, previewAside, choices, allowEmptySelection, searchUrl, treeUrl, gallery, onGallerySaved, searchDisabled, images, videoChoicesUrl, mediaUpload, value, error, disabled, readOnlyFile, onChange, onFile, selectedFile, upload, pending, onAdopt, savedProcessing, onRetry, retryProcessing, removal, canProcess, processingRequired, toggleRemoval }: {
  prefix: string
  field: Field
  slug?: SlugControl
  previewAside: boolean
  choices?: FieldChoice[]
  allowEmptySelection?: boolean
  searchUrl?: ChoiceSource
  treeUrl?: TreeSource
  gallery?: GalleryState
  onGallerySaved?: (gallery: GalleryState) => void
  searchDisabled?: boolean
  images?: RichTextImageOption[]
  videoChoicesUrl?: string
  mediaUpload?: RichTextUpload
  value?: EditorValue
  error?: string
  disabled: boolean
  readOnlyFile: boolean
  onChange: (value: EditorValue) => void
  onFile: (value?: File, processing?: boolean) => void
  canProcess?: boolean
  processingRequired?: boolean
  selectedFile?: string
  upload?: UploadStatus
  pending?: PendingUpload
  onAdopt: () => void
  savedProcessing?: MediaProcessingStatus
  onRetry: () => void
  retryProcessing?: () => void
  removal?: FileRemoval
  toggleRemoval: () => void
}) {
  const { language, t } = useLocale()
  const options = choices
  const id = prefix + `field-${field.key}`
  const errorID = error ? `${id}-error` : undefined
  const Custom = field.component ? customFields[field.component] : undefined
  const hint = !Custom && !choices && field.kind === 'integer' && currencyInputHint(field.currency, language)
  const attributes = {
    id,
    'aria-invalid': !!error,
    'aria-required': field.required,
    'aria-describedby': [slug?.preview && `${id}-slug`, hint && `${id}-hint`, errorID].filter(Boolean).join(' ') || undefined,
    disabled,
  }
  const multi = field.kind === 'multiselect'
  const single = field.kind === 'select'
  const canClearSelection = single && !field.required && (field.nullable || allowEmptySelection)
  const emptyValue = options && !multi && !single ? emptyRelationValue(options) : ''
  const label = localized(language, field.label, field.labels)
  const [jsonText, setJsonText] = useState(() => field.kind === 'json' ? formatJSONDraft(value) : '')
  useEffect(() => {
    if (field.kind !== 'json') return
    if (typeof value === 'string') {
      setJsonText(value)
      return
    }
    setJsonText(current => {
      const parsed = parseJSONDraft(current)
      if (parsed.valid && JSON.stringify(parsed.value) === JSON.stringify(value ?? null)) return current
      return formatJSONDraft(value)
    })
  }, [field.kind, value])
  return (
    <div className="flint-field" data-field-invalid={error ? '' : undefined} data-required={field.required || field.minItems ? '' : undefined}
      role={readOnlyFile ? 'group' : undefined} aria-labelledby={readOnlyFile ? `${id}-label` : undefined}>
      {readOnlyFile ? <span className="flint-field-label" id={`${id}-label`}>{label}</span>
        : <label htmlFor={id} id={`${id}-label`}>{label}</label>}
      {field.upload ? <ResourceFileField id={id} label={label} previewAside={previewAside} config={field.upload}
        required={field.required} errorId={errorID} disabled={disabled} readOnly={readOnlyFile} current={typeof value === 'string' ? value : undefined}
        selected={selectedFile} upload={upload} pending={pending} adopt={onAdopt} savedProcessing={savedProcessing} removal={removal} canProcess={canProcess} processingRequired={processingRequired} select={onFile} retry={onRetry} retryProcessing={retryProcessing} toggleRemoval={toggleRemoval} />
        : Custom ? <Custom id={id} field={field} choices={choices} value={customFieldValue(field.kind, value)} disabled={disabled}
        invalid={!!error} errorId={errorID} onChange={onChange} />
        : field.kind === 'html'
          ? <HtmlEditor id={id} label={label} value={typeof value === 'string' ? value : null}
              disabled={disabled} required={field.required} errorId={errorID} change={onChange} />
        : field.kind === 'richtext'
          ? <RichTextField id={id} value={typeof value === 'string' ? value : null} disabled={disabled}
              required={field.required} errorId={errorID} images={images} videoChoicesUrl={videoChoicesUrl} mediaUpload={mediaUpload} preset={field.richTextPreset} change={onChange} />
        : field.gallery ? (gallery
            ? <GalleryEditor id={id} label={label} gallery={gallery} onSaved={onGallerySaved} />
            : <p className="flint-field-hint">{t('Save this record first to manage gallery items.')}</p>)
        : field.tree ? <TreePicker id={id} label={label} source={treeUrl} choices={choices} value={choiceValue(value)}
              multiple={field.relationMany} leafOnly={field.tree.leafOnly} minItems={field.minItems} maxItems={field.maxItems}
              required={field.required} nullable={field.nullable} disabled={disabled} errorId={errorID} onChange={onChange} />
        : searchUrl || field.relationMany ? <ChoicePicker id={id} label={label} source={searchUrl} choices={choices} value={choiceValue(value)}
              searchDisabled={searchDisabled}
              multiple={field.relationMany} minItems={field.minItems} maxItems={field.maxItems}
              required={field.required} nullable={field.nullable} disabled={disabled} errorId={errorID} onChange={onChange} />
        : options
          ? <select {...attributes} multiple={multi}
              value={multi ? (Array.isArray(value) ? (value as unknown[]).map(String) : []) : (value === null ? emptyValue : String(value ?? ''))}
              onChange={({ currentTarget: input }) => {
                onChange(multi ? Array.from(input.selectedOptions, option => option.value)
                  : input.value === emptyValue ? null : input.value)
              }}>
              {!multi && <option value="" disabled={!canClearSelection}>
                {t(canClearSelection ? 'No selection' : 'Choose an option')}
              </option>}
              {!multi && !single && field.nullable && !field.required && <option value={emptyValue}>{t('No selection')}</option>}
              {options.map(choice => <option key={choice.value} value={choice.value} disabled={choice.disabled}>{choice.label}</option>)}
            </select>
          : field.kind === 'boolean'
          ? <input {...attributes} type="checkbox" checked={value === true}
              onChange={event => onChange(entryValue(field.kind, event.currentTarget))} />
          : field.kind === 'date'
            ? <input {...attributes} type="date" value={typeof value === 'string' ? value : ''}
                onChange={event => onChange(entryValue(field.kind, event.currentTarget))} />
          : field.kind === 'datetime'
            ? <input {...attributes} type="datetime-local" value={rfc3339ToLocalInput(value)}
                onChange={event => onChange(entryValue(field.kind, event.currentTarget))} />
          : field.kind === 'json'
            ? <textarea {...attributes} className="flint-json-input" spellCheck={false} value={jsonText}
                onChange={event => {
                  const raw = event.currentTarget.value
                  setJsonText(raw)
                  onChange(parseJSONDraft(raw).value)
                }} />
          : field.kind === 'textarea'
            ? <textarea {...attributes} value={String(value ?? '')}
                onChange={event => onChange(entryValue(field.kind, event.currentTarget))} />
            : <input {...attributes} type="text" value={value == null ? '' : String(value)}
                inputMode={field.kind === 'integer' ? 'numeric' : field.kind === 'decimal' || field.kind === 'float' ? 'decimal' : undefined}
                onChange={event => onChange(entryValue(field.kind, event.currentTarget))} />}
      {slug?.preview && <p className="flint-field-hint" id={id + '-slug'}>{slug.preview}</p>}
      {slug && <div className="flint-slug-actions">
        {slug.choices.map(choice => <button key={choice.key} className="flint-button flint-button-secondary"
          type="button" disabled={disabled || !choice.value} title={choice.value || undefined}
          onClick={() => onChange(choice.value)}>{choice.label}</button>)}
      </div>}
      {hint && <p id={`${id}-hint`} className="flint-field-hint">
        <span>{hint}</span>
        {/^-?\d+$/.test(String(value)) && <span className="flint-money-preview">{display(value, language, field.currency)}</span>}
      </p>}
      {!field.upload && !field.gallery && !field.tree && !choices && field.nullable && !field.required && value != null && (
        <button className="flint-clear" type="button" disabled={disabled} onClick={() => onChange(null)}>
          {t('Clear value')}
        </button>
      )}
      {error && <p id={errorID} className="flint-field-error">{error}</p>}
    </div>
  )
}
