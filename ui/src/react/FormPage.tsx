import { router } from '@inertiajs/react'
import { TableScroll } from './TableScroll.tsx'
import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react'

import type { Field, FieldChoice, FormProps } from '../shared/contracts.ts'
import { createEditor, editorHasChanges, editorMessage, editorUploadsReady, focusInvalidEditorField, formBreadcrumbs } from '../shared/editor.ts'
import type { EditorState, NestedEditor } from '../shared/editor.ts'
import { display } from '../shared/list.ts'
import { localized, localizedTitle } from '../shared/locale.ts'
import { panelURL } from '../shared/panelPath.ts'
import { computedField, controlProps, editableRows, readonlyRows } from '../shared/repeater.ts'
import { Repeater, Result } from './Repeater.tsx'
import { WizardProgress, WizardActions } from '../form/react/Wizard.tsx'
import { wizardView } from '../shared/wizard.ts'
import '../shared/resourceWizard.css'
import { useLocale } from './locale.ts'
import { Shell } from './Shell.tsx'
import { SlotOutlet } from './SlotOutlet.tsx'
import { Icon } from './Icon.tsx'
import { ImagePreview, type PreviewImage } from './ImagePreview.tsx'
import { DataGrid } from '../datagrid/react/DataGrid.tsx'
import { RelationPanel, RelationTabs, useRelations } from './RelationTable.tsx'
import { EditorField } from './EditorField.tsx'
import { RecordLanguage } from './RecordLanguage.tsx'
import { invalidLanguage, recordLanguages } from '../shared/recordLanguages.ts'
import { FieldGroup } from './FieldGroup.tsx'
import { SectionActions } from './SectionActions.tsx'
import { wholeFormBlocked } from '../shared/sectionEditor.ts'
import { firstInvalidSection, formBackground, formLayout, formSections, hasFormReturnLink, invalidSection, shownSection, manageFormDialog, moveTab, previewField, recordTitle, revealInvalidTab, watchFormTabs, watchPreview } from '../shared/presentation.ts'
import '../shared/list.css'
import '../shared/presentation.css'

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
        <TableScroll>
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
        </TableScroll>
      )}
      {conflict.reopen ? <>
        {state.draft?.groups.map(group => <div key={group.key}>
          {conflict.record.repeaters && <>
            <h3>{t('Current value')}</h3>
            <Repeater prefix="current-" view={readonlyRows(group, language, conflict.record.repeaters[group.key])} />
          </>}
          <h3>{t('Your change')}</h3>
          <Repeater prefix="draft-" view={readonlyRows(group, language, state.draft!.rows[group.key])} />
        </div>)}
        <p>{t('Reopen the record to edit the latest version.')}</p>
      </> : <button type="button" className={deleting ? "flint-button flint-button-danger" : "flint-button"} onClick={event => apply(event.currentTarget)}
        disabled={wholeFormBlocked(state) || (!deleting && (!editorHasChanges('edit', state) || !editorUploadsReady(state)))}>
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
  const [extraChoices, setExtraChoices] = useState<Record<string, FieldChoice[]>>({})
  const state = useSyncExternalStore(editor.subscribe, editor.getState)
  const { resource, mode } = props
  const { language, t } = useLocale()
  const title = t(mode === 'create' ? 'New record' : 'Edit record')
  const heading = recordTitle(resource, props.record && manages.values
    ? { ...props.record, values: { ...props.record.values, ...manages.values } } : props.record, state.section)
  const message = editorMessage(language, state)
  const form = useRef<HTMLFormElement>(null)
  const focusedValidation = useRef(0)
  const [background] = useState(() => formBackground(resource))
  const page = !background && !nested
  const saveInHeading = page && mode === 'edit'
  const [expanded, setExpanded] = useState(false)
  const expandLabel = t(expanded ? 'Restore editor width' : 'Expand editor')
  const dialog = useRef<HTMLDialogElement>(null)
  const layout = formLayout(props)
  const sections = formSections(props, language, state.tus, state.values, state)
  const languages = recordLanguages(props.resource.fields, sections.flatMap(section => section.fields))
  const [contentLocale, selectLocale] = useState(languages[0])
  const inlineOnly = !!state.section && sections.every(tab => tab.groups.every(group => group.inline))
  const [selected, select] = useState(sections[0]!.key)
  const shown = sections.filter(shownSection)
  const wizardPage = editor.wizard && wizardView(props, state, sections, language, editor.wizard.move)
  const active = shown.find(section => section.key === (wizardPage?.step ?? selected)) ?? shown[0] ?? sections[0]!
  const relation = manages.relations.find(tab => tab.key === selected)
  const tabs = !wizardPage && (shown.length > 1 || manages.relations.length > 0)
  const preview = previewField(resource, active)
  const photo = !relation && !preview?.concealed ? preview : undefined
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
    const problem = firstInvalidSection(sections, state)
    const requiredLocale = invalidLanguage(problem, state)
    if (requiredLocale && contentLocale !== requiredLocale) {
      selectLocale(requiredLocale)
      return
    }
    if (problem && wizardPage && wizardPage.step !== problem.key) {
      editor.wizard?.reveal(problem.key)
      return
    }
    if (problem && (active !== problem || relation)) {
      select(problem.key)
      return
    }
    focusedValidation.current = state.validation
    focusInvalidEditorField(form.current, state.validationSection)
  }, [state, active, sections])

  const formBeforeSlots = !nested ? props.slots?.['resource.form.before'] : undefined
  const formAfterSlots = !nested ? props.slots?.['resource.form.after'] : undefined
  const formAsideSlots = !nested ? props.slots?.['resource.form.aside'] : undefined
  const formSlotProps = { ...props, resource, record: props.record, mode }
  const previewAside = photo && !formAsideSlots?.length && !props.hasRelations && !state.conflict &&
    (!!src || (saveInHeading && !!props.deleteUrl))
  const hasIndependentSections = !!state.section && Object.keys(state.section.base.sections).length > 0
  const saveLabel = t(hasIndependentSections ? 'Save all changes' : 'Save')
  const closeInsteadOfCancel = !!background && !nested && hasIndependentSections
    && !editorHasChanges(mode, state) && !state.conflict
    && !state.section?.pending && !state.section?.conflicts.size
  const leaveLabel = t(closeInsteadOfCancel ? 'Close' : 'Cancel')
  const save = !inlineOnly && props.submitUrl && <button className="flint-button" type="submit" data-flint-save=""
    form={saveInHeading ? 'flint-page-editor' : undefined}
    disabled={wholeFormBlocked(state) || !!state.conflict || !editorHasChanges(mode, state) || !editorUploadsReady(state)}>
    <Icon name="check" />{saveLabel}
  </button>

  const formElement = (
      <form ref={form} id={page ? 'flint-page-editor' : undefined} data-editor-page={page ? mode : undefined}
            data-preview={previewAside || undefined} noValidate={!!wizardPage} data-wizard={wizardPage?.step}
            className="flint-panel flint-form" onSubmit={event => {
        event.preventDefault()
        event.stopPropagation()
        if (inlineOnly) return
        if (wizardPage) return void wizardPage.advance()
        if (props.submitUrl) void editor.submit('save', false, (event.nativeEvent as SubmitEvent).submitter?.hasAttribute('data-continue'))
      }}>
        {wizardPage && <>
          <button hidden type="submit" tabIndex={-1} disabled={wizardPage.controls.busy} />
          <WizardProgress {...wizardPage.controls} />
          {wizardPage.notice && <p role="status" className="flint-wizard-notice">{wizardPage.notice}</p>}
        </>}
        {!relation && !wizardPage?.summary && <RecordLanguage locales={languages} value={contentLocale} onChange={selectLocale} />}
        {tabs && <div ref={watchFormTabs} role="tablist" aria-label={t('Form sections')} className="flint-form-tabs"
          onKeyDown={event => moveTab(event.nativeEvent, select)}>
          {sections.map((section, i) => <button key={section.key} type="button" role="tab" data-flint-tooltip={section.tooltip} hidden={!shownSection(section)}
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
          data-validation-summary={state.code === 'check_fields' ? '' : undefined}>
          {message} {state.code === 'sso_unavailable' && <a data-flint-exit href={panelURL('/login')}>{t('Sign in again')}</a>}
        </p>}
        {state.draft?.failed && <div className="flint-alert" role="alert">
          {t('Could not update the preview.')} <button type="button" className="flint-button flint-button-secondary"
            onClick={editor.retryPreview}>{t('Retry')}</button>
        </div>}
        {sections.map((section, i) => (
          <div key={section.key} data-tab-key={section.key} id={prefix + 'flint-section-' + i} role={tabs ? 'tabpanel' : undefined}
            aria-labelledby={tabs ? prefix + 'flint-tab-' + i : undefined} hidden={!!relation || !!wizardPage?.summary || section !== active}
            inert={state.wizard?.pending === 'load' || state.wizard?.pending === 'check' || undefined}
            className="flint-form-section">
            <div className="flint-section-groups">
              {section.groups.map((group, n) => <FieldGroup key={n} group={group} editor={editor}>
                <div className="flint-section-fields" data-columns={group.columns}>
                  {group.fields.map(field => (
                    <div key={field.key} hidden={field.concealed || !!field.translationInput && field.translationInput.locale !== contentLocale} className="flint-form-control"
                         data-col-span={field.colSpan === -1 || (field.colSpan && field.colSpan >= 4) ? 'full' : field.colSpan && field.colSpan > 1 ? String(field.colSpan) : undefined}
                         onBlur={field.precognitive ? () => void editor.validateField(field.key) : undefined}>
                      {field.repeater ? <Repeater prefix={prefix} view={editableRows(field.repeater, language, state, editor)}>
                        {(cell, uid) => <EditorField prefix={prefix + field.key + '-' + uid + '-'} previewAside={false}
                          {...cell} readOnlyFile={false} onChange={value => editor.setRow(field.repeater!, uid, cell.field.key, value)}
                          onFile={() => {}} onAdopt={() => {}} onRetry={() => {}} toggleRemoval={() => {}} />}
                      </Repeater> : field.computed ? <Result id={prefix + 'field-' + field.key} {...computedField(field, state, language)} />
                      : (() => {
                        const ctrl = controlProps(props, state, editor, field, language)
                        const added = extraChoices[field.key]
                        const mergedChoices = added?.length
                          ? [...added.filter(c => !ctrl.choices?.some(e => e.value === c.value)), ...(ctrl.choices ?? [])]
                          : ctrl.choices
                        return <EditorField prefix={prefix} previewAside={field === photo && !!src && !file} field={field}
                        record={state.values}
                        {...ctrl}
                        choices={mergedChoices}
                        pivotValues={state.pivotValues[field.key]}
                        pivotChoices={props.choices}
                        pivotErrors={state.errors}
                        onPivotChange={(itemId, pivotKey, val) => editor.setPivot(field.key, itemId, pivotKey, val)}
                        quickCreate={props.quickCreateForms?.[field.key]}
                        onQuickCreated={created => setExtraChoices(prev => ({
                          ...prev,
                          [field.key]: [{ value: created.id, label: created.label }, ...(prev[field.key] ?? []).filter(c => c.value !== created.id)],
                        }))}
                        gallery={props.galleries?.[field.key]}
                        onGallerySaved={() => router.reload({ only: ['record', 'galleries'] })}
                        images={props.richTextImages?.[field.key]} videoChoicesUrl={props.richTextVideoChoices?.[field.key]}
                        mediaUpload={props.richTextUploads?.[field.key]} value={state.values[field.key]}
                        readOnlyFile={mode === 'edit' && !field.update}
                        removal={editor.fileRemovalState(field)} toggleRemoval={() => editor.toggleFileRemoval(field)}
                        pending={editor.pendingUpload(field.key)} onAdopt={() => editor.adoptPendingUpload(field.key)}
                        processingRequired={props.tusUploads?.[field.key]?.processingRequired}
                        retryProcessing={props.fileProcessing?.[field.key]?.retryUrl ? () => void editor.retrySavedProcessing(field.key) : undefined}
                        selectedFile={state.files[field.key]?.name} upload={state.tus[field.key]} savedProcessing={state.savedProcessing[field.key]} onRetry={() => editor.retryFile(field.key)} onChange={value => editor.set(field.key, value)} canProcess={!!props.tusUploads?.[field.key]?.processingMetadata} onFile={(file, processing) => editor.setFile(field.key, file, processing)} />
                      })()}
                    </div>
                  ))}
                </div>
                {group.controls && <SectionActions group={group} editor={editor} />}
              </FieldGroup>)}
            </div>
          </div>
        ))}
        {wizardPage?.summary && <dl className="flint-wizard-review">
          {wizardPage.summary.map(row => <div key={row.key}><dt>{row.label}</dt><dd>{row.text}</dd></div>)}
        </dl>}
        {manages.relations.map(tab => <RelationPanel key={tab.url} tab={tab} active={tab === relation} refresh={manages.refresh}
          renderForm={(form, callbacks) => <Editor {...form} nested={callbacks} />} />)}
        {props.hasRelations && !nested && <p className="flint-relation-note">{t('Save this record first to manage related records.')}</p>}
        <ConflictNotice fields={resource.fields} state={state} apply={trigger => {
          if (state.conflict?.operation === 'delete') void editor.remove(true, trigger)
          else void editor.submit('save', true)
        }} />
        <div className="flint-editor-tools">
          {photo && src && <button className="flint-form-image" type="button"
            aria-label={t('Open image: {name}', { name: localized(language, photo.label, photo.labels) })}
            onClick={() => {
              setImage({ src, alt: localized(language, photo.label, photo.labels) })
              viewer.current?.showModal()
            }}>
            <img src={src} alt={localized(language, photo.label, photo.labels)} />
            <Icon name="search" />
          </button>}
          <footer className="flint-actions flint-editor-actions">
            {props.deleteUrl && <button className="flint-button flint-button-danger" type="button"
              disabled={wholeFormBlocked(state) || !!state.conflict} onClick={event => void editor.remove(false, event.currentTarget)}>
              <Icon name="trash" />{t(resource.softDelete ? 'Move to trash' : 'Delete')}
            </button>}
            {nested ? <button type="button" className="flint-button flint-button-secondary" onClick={() => editor.dismiss()}>{t('Cancel')}</button>
              : <a href={props.backUrl ?? resource.url} onClick={editor.leave}>{leaveLabel}</a>}
            {wizardPage ? <WizardActions {...wizardPage.controls} /> : !saveInHeading && save}
            {!inlineOnly && !wizardPage && props.hasRelations && !nested && props.submitUrl && <button className="flint-button flint-button-secondary"
              type="submit" data-continue="" disabled={wholeFormBlocked(state) || !editorUploadsReady(state)}>{t('Save and continue editing')}</button>}
          </footer>
        </div>
      </form>
  )

  const content = (
    <div className="flint-edit" data-page-size={page ? layout?.size : undefined}
      data-wide={!!resource.presentation?.previewField || !!state.draft?.groups.length || !!formAsideSlots?.length || undefined}>
      <header className="flint-heading">
        {page && !hasFormReturnLink(props) && <a className="flint-button flint-button-secondary flint-editor-back"
          href={props.backUrl ?? resource.url} onClick={editor.leave} title={localizedTitle(language, resource)}
          aria-label={localizedTitle(language, resource)}><Icon name="back" /></a>}
        <h1 id={prefix + "flint-editor-title"}>{heading || title}{heading && <small> #{props.record?.id}</small>}</h1>
        {(!!props.formLinks?.length || (saveInHeading && props.submitUrl)) && <div className="flint-actions">
          {props.formLinks?.map(link => <a key={link.url} className="flint-button flint-button-secondary" href={link.url}
            target={link.newTab ? '_blank' : undefined} rel={link.newTab ? 'noopener' : undefined}
            onClick={link.newTab ? undefined : event => void editor.leave(event, link.url)}>{localizedTitle(language, link)}</a>)}
          {saveInHeading && save}
        </div>}
        {background?.surface === 'drawer' && layout?.size !== 'full' &&
          <button type="button" className="flint-icon-button flint-editor-expand" aria-label={expandLabel} title={expandLabel}
            onClick={() => setExpanded(value => !value)}><Icon name={expanded ? 'collapse' : 'expand'} /></button>}
        {(nested || background) && <button type="button" className="flint-icon-button" aria-label={t('Close')} disabled={!!state.section?.pending || state.busy && state.code !== 'unconfirmed_mutation'}
          onClick={() => editor.dismiss()}><Icon name="close" /></button>}
      </header>
      <SlotOutlet entries={formBeforeSlots} props={formSlotProps} />
      {formAsideSlots?.length ? (
        <div className="flint-form-shell">
          {formElement}
          <aside className="flint-form-aside">
            <SlotOutlet entries={formAsideSlots} props={formSlotProps} />
          </aside>
        </div>
      ) : formElement}
      <SlotOutlet entries={formAfterSlots} props={formSlotProps} />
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
      <dialog ref={dialog} className="flint-editor-dialog" data-surface={background.surface} data-size={layout?.size} data-expanded={expanded || undefined}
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
