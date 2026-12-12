import { router } from '@inertiajs/react'
import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react'
import type { ComponentType } from 'react'
import registeredFields from 'virtual:flint-fields'

import { emptyRelationValue } from '../shared/choiceSearch.ts'
import type { EditorValue, Field, FieldChoice, FormProps, PendingUpload, ReactFieldProps, RichTextImageOption, RichTextUpload } from '../shared/contracts.ts'
import { createEditor, editorHasChanges, editorMessage, editorUploadsReady, focusInvalidEditorField, formBreadcrumbs } from '../shared/editor.ts'
import type { EditorState, FileRemoval, NestedEditor } from '../shared/editor.ts'
import type { MediaProcessingStatus, UploadStatus } from '../shared/tusUpload.ts'
import { display, entryValue } from '../shared/list.ts'
import { localized } from '../shared/locale.ts'
import { computedField, controlProps, editableRows, readonlyRows } from '../shared/repeater.ts'
import type { ChoiceSource } from '../shared/choiceSearch.ts'
import { Repeater, Result } from './Repeater.tsx'
import { useLocale } from './locale.ts'
import { ChoicePicker } from './ChoicePicker.tsx'
import { ResourceFileField } from './ResourceFileField.tsx'
import { HtmlEditor } from './HtmlEditor.tsx'
import { RichTextField } from './RichTextField.tsx'
import { Shell } from './Shell.tsx'
import { Icon } from './Icon.tsx'
import { ImagePreview, type PreviewImage } from './ImagePreview.tsx'
import { DataGrid } from '../datagrid/react/DataGrid.tsx'
import { RelationPanel, RelationTabs, useRelations } from './RelationTable.tsx'
import { FieldGroup } from './FieldGroup.tsx'
import { formBackground, formLayout, formSections, invalidSection, shownSection, manageFormDialog, moveTab, previewField, recordTitle, revealInvalidTab, watchPreview } from '../shared/presentation.ts'
import '../shared/list.css'
import '../shared/presentation.css'

const customFields = registeredFields as Record<string, ComponentType<ReactFieldProps>>

function EditorField({ prefix, field, previewAside, choices, searchUrl, images, videoChoicesUrl, mediaUpload, value, error, disabled, readOnlyFile, onChange, onFile, selectedFile, upload, pending, onAdopt, savedProcessing, onRetry, retryProcessing, removal, canProcess, processingRequired, toggleRemoval }: {
  prefix: string
  field: Field
  previewAside: boolean
  choices?: FieldChoice[]
  searchUrl?: ChoiceSource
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
  const attributes = {
    id,
    'aria-invalid': !!error,
    'aria-required': field.required,
    'aria-describedby': errorID,
    disabled,
  }
  const multi = field.kind === 'multiselect'
  const single = field.kind === 'select'
  const emptyValue = options && !multi && !single ? emptyRelationValue(options) : ''
  const customValue = Array.isArray(value) ? null : value ?? null
  const label = localized(language, field.label, field.labels)
  return (
    <div className="flint-field" data-field-invalid={error ? '' : undefined} role={readOnlyFile ? 'group' : undefined} aria-labelledby={readOnlyFile ? `${id}-label` : undefined}>
      {readOnlyFile ? <span className="flint-field-label" id={`${id}-label`}>{label}</span>
        : <label htmlFor={id} id={`${id}-label`}>{label}</label>}
      {field.upload ? <ResourceFileField id={id} label={label} previewAside={previewAside} config={field.upload}
        required={field.required} errorId={errorID} disabled={disabled} readOnly={readOnlyFile} current={typeof value === 'string' ? value : undefined}
        selected={selectedFile} upload={upload} pending={pending} adopt={onAdopt} savedProcessing={savedProcessing} removal={removal} canProcess={canProcess} processingRequired={processingRequired} select={onFile} retry={onRetry} retryProcessing={retryProcessing} toggleRemoval={toggleRemoval} />
        : Custom ? <Custom id={id} field={field} value={customValue} disabled={disabled}
        invalid={!!error} errorId={errorID} onChange={onChange} />
        : field.kind === 'html'
          ? <HtmlEditor id={id} label={label} value={typeof value === 'string' ? value : null}
              disabled={disabled} required={field.required} errorId={errorID} change={onChange} />
        : field.kind === 'richtext'
          ? <RichTextField id={id} value={typeof value === 'string' ? value : null} disabled={disabled}
              required={field.required} errorId={errorID} images={images} videoChoicesUrl={videoChoicesUrl} mediaUpload={mediaUpload} preset={field.richTextPreset} change={onChange} />
        : searchUrl ? <ChoicePicker id={id} url={searchUrl} choices={choices ?? []} value={value}
              required={!!field.required} nullable={!!field.nullable} disabled={disabled} errorID={errorID} change={onChange} />
        : options
          ? <select {...attributes} multiple={multi}
              value={multi ? (Array.isArray(value) ? value : []) : (value === null ? emptyValue : String(value ?? ''))}
              onChange={({ currentTarget: input }) => {
                onChange(multi ? Array.from(input.selectedOptions, option => option.value)
                  : input.value === emptyValue ? null : input.value)
              }}>
              {!multi && <option value="" disabled={!single || !field.nullable || field.required}>
                {t(single && field.nullable && !field.required ? 'No selection' : 'Choose an option')}
              </option>}
              {!multi && !single && field.nullable && !field.required && <option value={emptyValue}>{t('No selection')}</option>}
              {options.map(choice => <option key={choice.value} value={choice.value} disabled={choice.disabled}>{choice.label}</option>)}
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
                  <td>{display(conflict.record.values[field.key], language, field.currency)}</td>
                  {!deleting && <td>{display(state.tus[field.key]?.name ?? state.files[field.key]?.name ?? state.changed[field.key], language, field.currency)}</td>}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {!deleting && !!state.draft?.groups.length ? <>
        {state.draft.groups.map(group => <div key={group.key}>
          {conflict.record.repeaters && <>
            <h3>{t('Current value')}</h3>
            <Repeater prefix="current-" view={readonlyRows(group, language, conflict.record.repeaters[group.key])} />
          </>}
          <h3>{t('Your change')}</h3>
          <Repeater prefix="draft-" view={readonlyRows(group, language, state.draft!.rows[group.key])} />
        </div>)}
        <p>{t('Reopen the record to edit the latest version.')}</p>
      </> : <button type="button" className={deleting ? "flint-button flint-button-danger" : "flint-button"} onClick={event => apply(event.currentTarget)}
        disabled={state.busy || (!deleting && (!editorHasChanges('edit', state) || !editorUploadsReady(state)))}>
        {t(deleting ? 'Delete current record' : 'Apply my changes')}
      </button>}
    </section>
  )
}

function Editor(props: FormProps & { nested?: NestedEditor }) {
  const { nested } = props
  const prefix = nested ? 'related-' : ''
  const manages = useRelations(nested ? undefined : props.relationsUrl)
  const [editor] = useState(() => createEditor(props, location => router.visit(location), router, nested))
  const state = useSyncExternalStore(editor.subscribe, editor.getState)
  const { resource, mode } = props
  const { language, t } = useLocale()
  const title = t(mode === 'create' ? 'New record' : 'Edit record')
  const heading = recordTitle(resource, props.record && manages.values
    ? { ...props.record, values: { ...props.record.values, ...manages.values } } : props.record)
  const message = editorMessage(language, state)
  const form = useRef<HTMLFormElement>(null)
  const focusedValidation = useRef(0)
  const [background] = useState(() => formBackground(resource))
  const dialog = useRef<HTMLDialogElement>(null)
  const layout = formLayout(props)
  const sections = formSections(props, language, state.tus, state.values)
  const [selected, select] = useState(sections[0]!.key)
  const shown = sections.filter(shownSection)
  const active = shown.find(section => section.key === selected) ?? shown[0] ?? sections[0]!
  const relation = manages.relations.find(tab => tab.key === selected)
  const tabs = shown.length > 1 || manages.relations.length > 0
  const photo = previewField(resource, active)
  const file = photo && state.files[photo.key]
  const current = photo && state.values[photo.key]
  const [src, setSrc] = useState('')
  const [image, setImage] = useState<PreviewImage | null>(null)
  const viewer = useRef<HTMLDialogElement>(null)
  useLayoutEffect(() => {
    if (form.current) return revealInvalidTab(form.current, select)
  }, [tabs])
  useLayoutEffect(() => watchPreview(file, current, setSrc), [file, current])
  useLayoutEffect(() => {
    if (dialog.current) return manageFormDialog(dialog.current, props, editor.dismiss, router)
  }, [editor])
  useLayoutEffect(() => {
    if (state.busy || state.validation <= focusedValidation.current || !form.current) return
    const problem = sections.find(section => invalidSection(section, state))
    if (problem && (active !== problem || relation)) {
      select(problem.key)
      return
    }
    focusedValidation.current = state.validation
    focusInvalidEditorField(form.current)
  }, [state, active, sections])

  const content = (
    <div className="flint-edit" data-wide={!!resource.presentation?.previewField || !!state.draft?.groups.length || undefined}>
      {!background && !nested && <a className="flint-link-back" href={props.backUrl ?? resource.url} onClick={editor.leave}>
        {localized(language, resource.title, resource.titles)}
      </a>}
      <header className="flint-heading">
        <h1 id={prefix + "flint-editor-title"}>{heading || title}{heading && <small> #{props.record?.id}</small>}</h1>
        {!!props.formLinks?.length && <div className="flint-actions">
          {props.formLinks.map(link => <a key={link.url} className="flint-button flint-button-secondary" href={link.url}
            target={link.newTab ? '_blank' : undefined} rel={link.newTab ? 'noopener' : undefined}
            onClick={link.newTab ? undefined : event => void editor.leave(event, link.url)}>{localized(language, link.title, link.titles)}</a>)}
        </div>}
        {(nested || background) && <button type="button" className="flint-icon-button" aria-label={t('Close')} disabled={state.busy && state.code !== 'unconfirmed_mutation'}
          onClick={() => editor.dismiss()}><Icon name="close" /></button>}
      </header>
      <form ref={form} className="flint-panel flint-form" onSubmit={event => {
        event.preventDefault()
        event.stopPropagation()
        if (props.submitUrl) void editor.submit('save', false, (event.nativeEvent as SubmitEvent).submitter?.hasAttribute('data-continue'))
      }}>
        {tabs && <div role="tablist" aria-label={t('Form sections')} className="flint-form-tabs"
          onKeyDown={event => moveTab(event.nativeEvent, select)}>
          {sections.map((section, i) => <button key={section.key} type="button" role="tab" hidden={!shownSection(section)}
            id={prefix + 'flint-tab-' + i} aria-controls={prefix + 'flint-section-' + i} aria-selected={!relation && active === section}
            tabIndex={!relation && active === section ? 0 : -1} value={section.key} onClick={() => select(section.key)}>
            {section.label}
            {invalidSection(section, state) && <span className="flint-tab-error" aria-label={t('Errors in this section')}>!</span>}
            {section.upload && <span className="flint-tab-upload" data-failed={section.upload.failed || undefined}>{section.upload.label}</span>}
          </button>)}
          <RelationTabs relations={manages.relations} selected={selected} select={select} />
        </div>}
        {manages.failed && <button className="flint-button flint-button-secondary" type="button" onClick={manages.refresh}>{t('Reload records')}</button>}
        {message && <p role="alert" className="flint-alert" tabIndex={-1}
          data-validation-summary={state.code === 'check_fields' ? '' : undefined}>{message}</p>}
        {state.draft?.failed && <div className="flint-alert" role="alert">
          {t('Could not update the preview.')} <button type="button" className="flint-button flint-button-secondary"
            onClick={editor.retryPreview}>{t('Retry')}</button>
        </div>}
        {sections.map((section, i) => (
          <div key={section.key} data-tab-key={section.key} id={prefix + 'flint-section-' + i} role={tabs ? 'tabpanel' : undefined}
            aria-labelledby={tabs ? prefix + 'flint-tab-' + i : undefined} hidden={!!relation || section !== active}
            className="flint-form-section">
            <div className="flint-section-groups">
              {section.groups.map((group, n) => <FieldGroup key={n} group={group}>
                <div className="flint-section-fields" data-columns={group.columns}>
                  {group.fields.map(field => (
                    <div key={field.key} hidden={field.concealed} className="flint-form-control">
                      {field.repeater ? <Repeater prefix={prefix} view={editableRows(field.repeater, language, state, editor)}>
                        {(cell, uid) => <EditorField prefix={prefix + field.key + '-' + uid + '-'} previewAside={false}
                          {...cell} readOnlyFile={false} onChange={value => editor.setRow(field.repeater!, uid, cell.field.key, value)}
                          onFile={() => {}} onAdopt={() => {}} onRetry={() => {}} toggleRemoval={() => {}} />}
                      </Repeater> : field.computed ? <Result id={prefix + 'field-' + field.key} {...computedField(field, state, language)} />
                      : <EditorField prefix={prefix} previewAside={field === photo && !!src && !file} field={field}
                        {...controlProps(props, state, editor, field, language)}
                        images={props.richTextImages?.[field.key]} videoChoicesUrl={props.richTextVideoChoices?.[field.key]}
                        mediaUpload={props.richTextUploads?.[field.key]} value={state.values[field.key]}
                        readOnlyFile={mode === 'edit' && !field.update}
                        removal={editor.fileRemovalState(field)} toggleRemoval={() => editor.toggleFileRemoval(field)}
                        pending={editor.pendingUpload(field.key)} onAdopt={() => editor.adoptPendingUpload(field.key)}
                        processingRequired={props.tusUploads?.[field.key]?.processingRequired}
                        retryProcessing={props.fileProcessing?.[field.key]?.retryUrl ? () => void editor.retrySavedProcessing(field.key) : undefined}
                        selectedFile={state.files[field.key]?.name} upload={state.tus[field.key]} savedProcessing={state.savedProcessing[field.key]} onRetry={() => editor.retryFile(field.key)} onChange={value => editor.set(field.key, value)} canProcess={!!props.tusUploads?.[field.key]?.processingMetadata} onFile={(file, processing) => editor.setFile(field.key, file, processing)} />}
                    </div>
                  ))}
                </div>
              </FieldGroup>)}
            </div>
            {active === section && photo && src && <button className="flint-form-image" type="button"
              aria-label={t('Open image: {name}', { name: localized(language, photo.label, photo.labels) })}
              onClick={() => {
                setImage({ src, alt: localized(language, photo.label, photo.labels) })
                viewer.current?.showModal()
              }}>
              <img src={src} alt={localized(language, photo.label, photo.labels)} />
              <Icon name="search" />
            </button>}
          </div>
        ))}
        {manages.relations.map(tab => <RelationPanel key={tab.url} tab={tab} active={tab === relation} refresh={manages.refresh}
          renderForm={(form, callbacks) => <Editor {...form} nested={callbacks} />} />)}
        {props.hasRelations && !nested && <p className="flint-relation-note">{t('Save this record first to manage related records.')}</p>}
        <ConflictNotice fields={resource.fields} state={state} apply={trigger => {
          if (state.conflict?.operation === 'delete') void editor.remove(true, trigger)
          else void editor.submit('save', true)
        }} />
        <footer className="flint-actions flint-editor-actions">
          {props.deleteUrl && <button className="flint-button flint-button-danger" type="button"
            disabled={state.busy || !!state.conflict} onClick={event => void editor.remove(false, event.currentTarget)}>
            <Icon name="trash" />{t(resource.softDelete ? 'Move to trash' : 'Delete')}
          </button>}
          {nested ? <button type="button" className="flint-button flint-button-secondary" onClick={() => editor.dismiss()}>{t('Cancel')}</button>
            : <a href={props.backUrl ?? resource.url} onClick={editor.leave}>{t('Cancel')}</a>}
          {props.submitUrl && <button className="flint-button" type="submit" data-flint-save=""
            disabled={state.busy || !!state.conflict || !editorHasChanges(mode, state) || !editorUploadsReady(state)}>{t('Save')}</button>}
          {props.hasRelations && !nested && props.submitUrl && <button className="flint-button flint-button-secondary"
            type="submit" data-continue="" disabled={state.busy || !editorUploadsReady(state)}>{t('Save and continue editing')}</button>}
        </footer>
      </form>
    </div>
  )
  if (nested) return <>
    <dialog ref={dialog} className="flint-editor-dialog" data-related="" data-surface="modal" data-size={layout?.size}
      data-wide={!!resource.presentation?.previewField || !!state.draft?.groups.length || undefined} aria-labelledby={prefix + 'flint-editor-title'}>{content}</dialog>
    {resource.presentation?.previewField && <ImagePreview dialog={viewer} prefix={prefix} image={image} onClose={() => setImage(null)} />}
  </>
  return <Shell {...props} breadcrumbs={formBreadcrumbs(props, editor.correctEmptyPage)} title={title} active={resource.url}>
    {background ? <>
      <div className="flint-form-background" inert aria-hidden="true">
        <h1>{background.title}</h1>
        <DataGrid columns={background.columns} rows={background.rows} emptyLabel={t('No records found.')} />
      </div>
      <dialog ref={dialog} className="flint-editor-dialog" data-surface={background.surface} data-size={layout?.size}
        data-wide={!!resource.presentation?.previewField || !!state.draft?.groups.length || undefined} aria-labelledby="flint-editor-title">
        {content}
      </dialog>
    </> : content}
    {resource.presentation?.previewField && <ImagePreview dialog={viewer} image={image} onClose={() => setImage(null)} />}
  </Shell>
}

export function FormPage(props: FormProps) {
  return <Editor key={props.submitUrl ?? JSON.stringify([props.resource.url, props.record?.id, props.mode])} {...props} />
}
