import { lazy, Suspense, type ComponentType, useEffect, useRef, useState } from 'react'
import registeredFields from 'virtual:flint-fields'

import { acceptText, textLimit } from '../form/length.ts'
import { Tooltip } from './Controls.tsx'
import { choiceValue, emptyRelationValue } from '../shared/choiceSearch.ts'
import { customFieldValue } from '../shared/customField.ts'
import type { EditorValue, Field, FieldChoice, FieldValue, GalleryState, PendingUpload, QuickCreateForm, ReactFieldProps, RichTextImageOption, RichTextUpload } from '../shared/contracts.ts'
import type { FileRemoval } from '../shared/editor.ts'
import type { SlugControl } from '../shared/slug.ts'
import type { MediaProcessingStatus, UploadStatus } from '../shared/tusUpload.ts'
import { currencyInputHint, display, entryValue } from '../shared/list.ts'
import '../shared/fieldFeedback.css'
import { localized } from '../shared/locale.ts'
import { formatJSONDraft, parseJSONDraft, rfc3339ToLocalInput } from '../shared/temporal.ts'
import type { ChoiceSource, TagCreation } from '../shared/choiceSearch.ts'
import type { TreeSource } from '../shared/treePicker.ts'
import { useLocale } from './locale.ts'
import { ChoicePicker } from './ChoicePicker.tsx'
import { TreePicker } from './TreePicker.tsx'
const GalleryEditor = lazy(async () => ({ default: (await import('./GalleryEditor.tsx')).GalleryEditor }))
import { ResourceFileField } from './ResourceFileField.tsx'
import { HtmlEditor } from './HtmlEditor.tsx'
import { RichTextField } from './RichTextField.tsx'
import { ColorField } from './ColorField.tsx'
import { KeyValueField } from './KeyValueField.tsx'
import { JSONRepeaterField } from './JSONRepeaterField.tsx'
import { TagsField } from './TagsField.tsx'
import { PivotFieldsEditor } from './PivotFieldsEditor.tsx'
import { QuickCreateModal } from './QuickCreateModal.tsx'
import { Skeleton } from './Skeleton.tsx'
const MarkdownEditor = lazy(() => import('./MarkdownEditor.tsx'))
const CodeEditor = lazy(() => import('./CodeEditor.tsx'))
const Rating = lazy(async () => ({ default: (await import('./Rating.tsx')).Rating }))

const customFields = registeredFields as Record<string, ComponentType<ReactFieldProps>>

const TranslationDraft = lazy(() => import('./TranslationDraft.tsx'))

export function EditorField({ prefix, field, record, slug, translation, previewAside, choices, allowEmptySelection, searchUrl, tagCreate, treeUrl, gallery, onGallerySaved, searchDisabled, images, videoChoicesUrl, mediaUpload, value, error, disabled, readOnlyFile, onChange, onFile, selectedFile, upload, pending, onAdopt, savedProcessing, onRetry, retryProcessing, removal, canProcess, processingRequired, toggleRemoval, pivotValues, pivotChoices, pivotErrors, onPivotChange, quickCreate, onQuickCreated }: {
  prefix: string
  field: Field
  record?: import('../shared/contracts.ts').Values
  slug?: SlugControl
  translation?: import('../shared/assistant.ts').TranslationTarget
  previewAside: boolean
  choices?: FieldChoice[]
  allowEmptySelection?: boolean
  searchUrl?: ChoiceSource
  tagCreate?: TagCreation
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
  pivotValues?: Record<string, Record<string, FieldValue>>
  pivotChoices?: Record<string, FieldChoice[]>
  pivotErrors?: Record<string, string>
  onPivotChange?: (itemId: string, pivotKey: string, value: FieldValue) => void
  quickCreate?: QuickCreateForm
  onQuickCreated?: (created: { id: string; label: string }) => void
}) {
  const { language, t } = useLocale()
  const options = choices
  const id = prefix + `field-${field.key}`
  const errorID = error ? `${id}-error` : undefined
  const Custom = field.component ? customFields[field.component] : undefined
  const hint = !Custom && !choices && field.kind === 'integer' && currencyInputHint(field.currency, language)
  const [rejected, setRejected] = useState(false)
  const [quickCreateOpen, setQuickCreateOpen] = useState(false)
  const [quickCreateBtn, setQuickCreateBtn] = useState<HTMLButtonElement | null>(null)
  const [morphTypeDraft, setMorphTypeDraft] = useState('')
  const [actionFileError, setActionFileError] = useState('')
  const actionFileInput = useRef<HTMLInputElement>(null)
  const actionFileSeq = useRef(0)
  useEffect(() => setRejected(false), [value, field.key])
  useEffect(() => { setMorphTypeDraft(''); setActionFileError('') }, [field.key])
  const morphValue = field.kind === 'morph_to' && typeof value === 'string' ? value : ''
  const morphColon = morphValue.indexOf(':')
  const morphDerivedType = morphColon > 0 ? morphValue.slice(0, morphColon) : ''
  useEffect(() => {
    if (morphDerivedType) setMorphTypeDraft(morphDerivedType)
  }, [morphDerivedType])
  const morphType = morphDerivedType || morphTypeDraft
  const morphTargets = field.morphTargets ?? []
  const morphOptions = field.kind === 'morph_to' && options && morphType
    ? options.filter(choice => choice.value.startsWith(morphType + ':'))
    : []
  function readActionFile(file?: File) {
    actionFileSeq.current += 1
    const seq = actionFileSeq.current
    setActionFileError('')
    if (!file) {
      onChange(null)
      return
    }
    const maxBytes = field.actionFile?.maxBytes
    if (maxBytes && file.size > maxBytes) {
      setActionFileError(t('File exceeds the maximum allowed size.'))
      if (actionFileInput.current) actionFileInput.current.value = ''
      onChange(null)
      return
    }
    const reader = new FileReader()
    reader.onload = () => {
      if (seq !== actionFileSeq.current) return
      const result = typeof reader.result === 'string' ? reader.result : ''
      const comma = result.indexOf(',')
      const dataBase64 = comma >= 0 ? result.slice(comma + 1) : result
      onChange({ name: file.name, contentType: file.type || 'application/octet-stream', dataBase64 })
    }
    reader.onerror = () => {
      if (seq !== actionFileSeq.current) return
      setActionFileError(t('Could not read the selected file.'))
      if (actionFileInput.current) actionFileInput.current.value = ''
      onChange(null)
    }
    reader.readAsDataURL(file)
  }
  function clearActionFile() {
    actionFileSeq.current += 1
    setActionFileError('')
    if (actionFileInput.current) actionFileInput.current.value = ''
    onChange(null)
  }
  const limit = textLimit(field, value, rejected, t)
  function editText(input: HTMLTextAreaElement | HTMLInputElement) {
    const accepted = acceptText(field, value, input)
    setRejected(!accepted)
    if (accepted) onChange(entryValue(field.kind, input))
  }
  const attributes = {
    placeholder: field.translationHint !== undefined
      ? (field.translationHint ? t('Original ({lang}): {value}', { lang: field.translationInput?.fallbackLocale?.toUpperCase() ?? '', value: field.translationHint }) : t('Translation missing'))
      : field.placeholder && t(field.placeholder),
    id,
    'aria-invalid': !!error || !!limit?.over,
    'aria-required': field.required,
    'aria-describedby': [limit?.visible && id + '-limit', slug?.preview && `${id}-slug`, hint && `${id}-hint`, errorID].filter(Boolean).join(' ') || undefined,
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
      {field.tooltip && <Tooltip text={t(field.tooltip)}>{tipID =>
        <span tabIndex={0} className="flint-field-tip" aria-label={label} aria-describedby={tipID}>ⓘ</span>}
      </Tooltip>}
      {limit?.visible && <small className="flint-length" data-over={limit.over || rejected || undefined} id={id + '-limit'} aria-live="polite">
        {limit.label}
      </small>}
      {field.upload ? <ResourceFileField id={id} label={label} previewAside={previewAside} config={field.upload}
        required={field.required} errorId={errorID} disabled={disabled} readOnly={readOnlyFile} current={typeof value === 'string' ? value : undefined}
        selected={selectedFile} upload={upload} pending={pending} adopt={onAdopt} savedProcessing={savedProcessing} removal={removal} canProcess={canProcess} processingRequired={processingRequired} select={onFile} retry={onRetry} retryProcessing={retryProcessing} toggleRemoval={toggleRemoval} />
        : Custom ? <Custom id={id} field={field} choices={choices} record={record} mode="form" value={customFieldValue(field.kind, value)} disabled={disabled}
        invalid={!!error} errorId={errorID} onChange={onChange} />
        : field.rating ? <Suspense fallback={<Skeleton variant="rect" height="2.25rem" />}><Rating {...field.rating} id={id} label={label} value={String(value ?? '')}
            errorId={errorID} disabled={disabled} onChange={onChange} /></Suspense>
        : field.kind === 'html'
          ? <HtmlEditor id={id} label={label} value={typeof value === 'string' ? value : null}
              disabled={disabled} required={field.required} errorId={errorID} change={onChange} />
        : field.kind === 'richtext'
          ? <RichTextField id={id} value={typeof value === 'string' ? value : null} disabled={disabled}
              required={field.required} errorId={errorID} images={images} videoChoicesUrl={videoChoicesUrl} mediaUpload={mediaUpload} preset={field.richTextPreset} change={onChange} />
        : field.gallery ? (gallery
            ? <Suspense fallback={<Skeleton variant="rect" height="8rem" />}><GalleryEditor id={id} label={label} gallery={gallery} onSaved={onGallerySaved} /></Suspense>
            : <p className="flint-field-hint">{t('Save this record first to manage gallery items.')}</p>)
        : field.kind === 'morph_to'
          ? <div className="flint-morph-field">
              <select id={id + '-type'} aria-label={`${label} — ${t('Select type')}`}
                aria-invalid={!!error || undefined} aria-describedby={errorID} disabled={disabled}
                value={morphType} onChange={event => {
                  const nextType = event.currentTarget.value
                  setMorphTypeDraft(nextType)
                  onChange(null)
                }}>
                <option value="">{t('Select type')}</option>
                {morphTargets.map(target => <option key={target.type} value={target.type}>{localized(language, target.label, target.labels)}</option>)}
              </select>
              <ChoicePicker id={id} label={label} choices={morphOptions} value={morphValue || null}
                placeholder={t('Choose an option')} listOnly={false} multiple={false}
                required={field.required} nullable={!field.required} disabled={disabled || !morphType}
                errorId={errorID} onChange={next => onChange(typeof next === 'string' && next ? next : null)} />
            </div>
        : field.kind === 'action_file'
          ? <div className="flint-action-file">
              <input {...attributes} ref={actionFileInput} type="file" accept={field.actionFile?.mediaTypes?.join(',')}
                onChange={event => readActionFile(event.currentTarget.files?.[0])} />
              {actionFileError && <p className="flint-field-error">{actionFileError}</p>}
              {value && typeof value === 'object' && !Array.isArray(value) && typeof value.name === 'string' && (
                <div className="flint-action-file-meta">
                  <span>{value.name}</span>
                  <button type="button" className="flint-clear" disabled={disabled} onClick={clearActionFile}>{t('Clear value')}</button>
                </div>
              )}
            </div>
        : field.tree ? <TreePicker id={id} label={label} source={treeUrl} choices={choices} value={choiceValue(value)}
              multiple={field.relationMany} leafOnly={field.tree.leafOnly} minItems={field.minItems} maxItems={field.maxItems}
              required={field.required} nullable={field.nullable} disabled={disabled} errorId={errorID} onChange={onChange} />
        : searchUrl || multi ? <ChoicePicker id={id} label={label} source={searchUrl} choices={choices} value={choiceValue(value)}
              searchDisabled={searchDisabled} placeholder={attributes.placeholder} tagCreate={tagCreate}
              listOnly={field.choiceMode === 'list' || (multi && !field.relationMany && !field.choiceMode && !searchUrl)}
              multiple={multi} minItems={field.minItems} maxItems={field.maxItems}
              required={field.required} nullable={field.nullable} disabled={disabled} errorId={errorID} onChange={onChange} />
        : options
          ? <select {...attributes} value={value === null ? emptyValue : String(value ?? '')}
              onChange={({ currentTarget: input }) => onChange(input.value === emptyValue ? null : input.value)}>
              <option value="" disabled={!canClearSelection}>
                {field.placeholder ? t(field.placeholder) : t(canClearSelection ? 'No selection' : 'Choose an option')}
              </option>
              {!single && field.nullable && !field.required && <option value={emptyValue}>{t('No selection')}</option>}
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
          : field.kind === 'keyvalue'
            ? <KeyValueField id={id} field={field} value={value} disabled={disabled} errorId={errorID} onChange={onChange} />
          : field.kind === 'color'
            ? <ColorField id={id} value={value} disabled={disabled} required={field.required} errorId={errorID}
                placeholder={attributes.placeholder} onChange={onChange} />
          : field.kind === 'markdown'
            ? <Suspense fallback={<Skeleton variant="rect" height="11rem" />}>
                <MarkdownEditor id={id} value={typeof value === 'string' ? value : ''} disabled={disabled}
                  required={field.required} errorId={errorID} placeholder={attributes.placeholder} onChange={onChange} />
              </Suspense>
          : field.kind === 'code'
            ? <Suspense fallback={<Skeleton variant="rect" height="11rem" />}>
                <CodeEditor id={id} value={typeof value === 'string' ? value : ''} language={field.code?.language}
                  lineNumbers={field.code?.lineNumbers ?? true} rows={field.code?.rows ?? 8}
                  disabled={disabled} required={field.required} errorId={errorID} placeholder={attributes.placeholder} onChange={onChange} />
              </Suspense>
          : field.kind === 'json_repeater'
            ? <JSONRepeaterField id={id} field={field} value={value} disabled={disabled} errorId={errorID} onChange={onChange} />
          : field.kind === 'tags'
            ? <TagsField id={id} field={field} value={value} disabled={disabled} errorId={errorID}
                placeholder={attributes.placeholder} onChange={onChange} />
          : field.kind === 'textarea'
            ? <textarea {...attributes} value={String(value ?? '')}
                onChange={event => {
                  editText(event.currentTarget)
                }} />
            : <input {...attributes} type="text" value={value == null ? '' : String(value)}
                inputMode={field.kind === 'integer' ? 'numeric' : field.kind === 'decimal' || field.kind === 'float' ? 'decimal' : undefined}
                onChange={event => {
                  editText(event.currentTarget)
                }} />}
      {translation && !disabled && <Suspense fallback={<Skeleton variant="text" lines={1} />}>
        <TranslationDraft key={translation.key} target={translation} maxLength={field.maxLength} accept={onChange} />
      </Suspense>}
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
      {!field.rating && !field.upload && !field.gallery && !field.tree && field.kind !== 'action_file' && field.kind !== 'morph_to' && !choices && field.nullable && !field.required && value != null && (
        <button className="flint-clear" type="button" disabled={disabled} onClick={() => onChange(null)}>
          {t('Clear value')}
        </button>
      )}
      {quickCreate && !disabled && (
        <div className="flint-quick-create-row">
          <button
            ref={setQuickCreateBtn}
            type="button"
            className="flint-button flint-button-secondary flint-quick-create-btn"
            data-quick-create-trigger={field.key}
            onClick={() => setQuickCreateOpen(true)}
          >
            + {t('Create')}
          </button>
          {quickCreateOpen && (
            <QuickCreateModal
              form={quickCreate}
              trigger={quickCreateBtn}
              onClose={() => setQuickCreateOpen(false)}
              onCreated={created => {
                setQuickCreateOpen(false)
                onQuickCreated?.(created)
                onChange(created.id)
              }}
            />
          )}
        </div>
      )}
      {field.relationMany && field.pivotFields && field.pivotFields.length > 0 && Array.isArray(value) && value.length > 0 && onPivotChange && (
        <PivotFieldsEditor
          id={id}
          fieldKey={field.key}
          pivotFields={field.pivotFields}
          selectedIds={value.map(String)}
          choices={choices}
          pivotChoices={pivotChoices}
          values={pivotValues}
          errors={pivotErrors}
          disabled={disabled}
          onChange={onPivotChange}
        />
      )}
      {error && <p id={errorID} className="flint-field-error">{error}</p>}
    </div>
  )
}
