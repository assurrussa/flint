import { lazy, Suspense, type ComponentType, useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react'
import slots from 'virtual:flint-slots'
import { Link, router } from '@inertiajs/react'

import type { ListProps, ListRecord, Resource, ShellProps } from '../shared/contracts.ts'
import { createListActions, rowActionTrigger } from '../shared/list.ts'
import { localizedTitle } from '../shared/locale.ts'
import { pageShell } from '../shared/page.ts'
import { recordTitle } from '../shared/presentation.ts'
import { actionCatalog, recordActionControls, type ActionControl } from '../shared/recordActions.ts'
import {
  loadRecordAttachments, loadRecordFileSizes, recordAttachmentsURL,
  recordDetailProps, recordDetailSlot, showBreadcrumbs, type RecordAttachments, type RecordDetailProps,
} from '../shared/recordDetail.ts'
import { recordLanguagesView } from '../shared/recordLanguages.ts'
import { DetailLayout } from './DetailLayout.tsx'
import { Icon } from './Icon.tsx'
import { ImagePreview, type PreviewImage } from './ImagePreview.tsx'
import { useLocale } from './locale.ts'
import { Alert, PageHeader } from './primitives.tsx'
import { RecordDetailFields } from './RecordDetailFields.tsx'
import { RecordLanguage } from './RecordLanguage.tsx'
import { RepeaterPreview } from './Repeater.tsx'
import { Shell } from './Shell.tsx'
import { SlotOutlet } from './SlotOutlet.tsx'
import '../shared/list.css'
import '../shared/presentation.css'

const ActionDialog = lazy(async () => ({ default: (await import('./ActionDialog.tsx')).ActionDialog }))

export interface ShowPageProps extends ShellProps {
  resource: Resource
  record: ListRecord
  backUrl: string
  formQuery?: string
  detailAttachments?: boolean
  recordActions?: ListProps['recordActions']
}

export function ShowPage(props: ShowPageProps) {
  const { resource, record, backUrl } = props
  const { language, t } = useLocale()
  const title = localizedTitle(language, resource)
  const detailFields = resource.fields.filter(field => field.read && !field.hideOnDetail)
  const [contentLocale, selectLocale] = useState('')
  const content = useMemo(() => recordLanguagesView(resource.fields, contentLocale, language), [resource.fields, contentLocale, language])
  const shownRecord = content.detail(record) ?? record
  const heading = recordTitle(resource, shownRecord) ?? `${title} #${record.id}`
  const formSuffix = props.formQuery ? '?' + props.formQuery : ''
  const Detail = slots[recordDetailSlot(resource.key)] as ComponentType<RecordDetailProps> | undefined

  const listCtx = useMemo<ListProps>(() => ({
    ...props,
    rows: [record],
    page: 1,
    pageSize: 1,
    total: 1,
  }), [props, record])
  const backUrlRef = useRef(backUrl)
  backUrlRef.current = backUrl
  const [actions] = useState(() => createListActions(router, {
    onDeleted: location => router.visit(backUrlRef.current || location),
  }))
  const { busy, error, message, needsRefresh, actionForm } = useSyncExternalStore(actions.subscribe, actions.getState)
  const blocked = busy || needsRefresh
  const catalog = useMemo(() => actionCatalog(listCtx), [props.recordActions, record])

  const [fileSizes, setFileSizes] = useState<{ row: ListRecord, sizes: Record<string, number> }>()
  useEffect(() => {
    if (Detail || !record.fileInfo) return
    const request = new AbortController()
    void loadRecordFileSizes(record, request.signal, resource.fields).then(sizes => {
      if (!request.signal.aborted) setFileSizes({ row: record, sizes })
    })
    return () => request.abort()
  }, [Detail, record, resource.fields])

  const [attachments, setAttachments] = useState<{ row: ListRecord; data: RecordAttachments } | null>(null)
  const attachmentsLink = !Detail && props.detailAttachments ? recordAttachmentsURL(resource.url, record.id) : ''
  useEffect(() => {
    setAttachments(null)
    if (!attachmentsLink) return
    const request = new AbortController()
    void loadRecordAttachments(attachmentsLink, request.signal).then(result => {
      if (!request.signal.aborted) setAttachments({ row: record, data: result })
    })
    return () => request.abort()
  }, [attachmentsLink, record])
  const gallery = attachments?.row === record && attachments.data.link === attachmentsLink ? attachments.data : null

  const imageDialog = useRef<HTMLDialogElement>(null)
  const [image, setImage] = useState<PreviewImage | null>(null)
  function openImage(src: string, alt: string) {
    setImage({ src, alt })
    imageDialog.current?.showModal()
  }
  function previewImage(label: string, fullSize?: string) {
    return { label: t('Open image: {name}', { name: label }), open: (src: string, alt: string) => openImage(fullSize || src, alt) }
  }

  function actionButtons(controls: ActionControl[]) {
    return controls.map(control => {
      const style = 'flint-button ' + (control.action.danger ? 'flint-button-danger' : 'flint-button-secondary')
      return (
        <button key={control.action.key} type="button" className={'flint-record-action ' + style}
          disabled={blocked || !!control.disabled} title={control.disabled} aria-label={control.label}
          data-flint-tooltip={!control.disabled && control.action.tooltip ? t(control.action.tooltip) : undefined}
          aria-description={control.disabled} aria-haspopup={control.confirm || control.action.form ? 'dialog' : undefined}
          onClick={event => void actions.beginAction(listCtx, control, rowActionTrigger(event.currentTarget))}>
          {control.icon && <Icon name={control.icon} />}
          <span>{control.label}{control.disabled && <small>{control.disabled}</small>}</span>
        </button>
      )
    })
  }

  const refreshRecord = () => { void router.reload({ preserveState: true, preserveScroll: true } as never) }

  return (
    <Shell {...pageShell(props)} breadcrumbs={showBreadcrumbs(props.breadcrumbs, resource.url, backUrl, heading)}
      title={heading} active={resource.url}>
      <PageHeader title={heading} hint={`${title} #${record.id}`} back={{ url: backUrl, label: t('Back to list') }}>
        {actionButtons(recordActionControls(catalog, record, language))}
        {record.editUrl && (
          <Link href={record.editUrl + formSuffix} className="flint-button">
            <Icon name="pencil" />{t('Edit')}
          </Link>
        )}
        {record.restoreUrl && (
          <button type="button" className="flint-button flint-button-secondary" disabled={blocked}
            onClick={() => void actions.restore(listCtx, record)}>
            <Icon name="refresh" />{t('Restore')}
          </button>
        )}
        {record.deleteUrl && (
          <button type="button" className="flint-button flint-button-danger" disabled={blocked}
            onClick={event => void actions.confirmRemove(listCtx, record, rowActionTrigger(event.currentTarget))}>
            <Icon name="trash" />{t(resource.softDelete ? 'Move to trash' : 'Delete')}
          </button>
        )}
        {record.forceDeleteUrl && (
          <button type="button" className="flint-button flint-button-danger" disabled={blocked}
            onClick={event => void actions.confirmForceDelete(listCtx, record, rowActionTrigger(event.currentTarget))}>
            <Icon name="trash" />{t('Delete permanently')}
          </button>
        )}
      </PageHeader>
      <section className="flint-panel flint-record-detail flint-record-show" aria-label={heading}>
        {message && <Alert tone={error ? 'error' : 'info'}>{t(message)}</Alert>}
        <RecordLanguage locales={content.locales} value={content.current} onChange={selectLocale} />
        {Detail ? <Detail key={record.id} {...recordDetailProps(shownRecord, detailFields)} /> : (
          <DetailLayout key={record.id} relationsUrl={record.relationsUrl} layout={resource.presentation?.viewLayout}
            fields={detailFields} historyUrl={record.historyUrl} refreshRecord={refreshRecord}>
            {group => (
              <RecordDetailFields resource={resource} viewed={record} shownRecord={shownRecord}
                fields={group.fields} columns={group.columns}
                fileSizes={fileSizes?.row === record ? fileSizes.sizes : undefined}
                previewImage={previewImage} />
            )}
          </DetailLayout>
        )}
        {!Detail && record.repeaterUrl && (
          <RepeaterPreview key={`repeaters-${record.id}:${record.revision}`} url={record.repeaterUrl} />
        )}
        {attachmentsLink && (
          <section className="flint-record-attachments" aria-label={t('Attachments')}>
            <h3>{t('Attachments')}</h3>
            {!gallery ? <p role="status">{t('Loading attachments…')}</p>
              : gallery.failed ? <p role="status">{t('Could not load attachments.')}</p>
              : gallery.items.length === 0 ? <p>{t('No media attachments.')}</p>
              : (
                <ul>
                  {gallery.items.map(item => (
                    <li key={item.id}>
                      {item.kind === 'video' ? <video src={item.url} controls playsInline preload="none" aria-label={item.label} />
                        : item.kind === 'file' ? <a href={item.url} download>{item.label}</a>
                        : item.openInNewTab === true ? (
                          <a href={item.url} target="_blank" rel="noopener" aria-label={t('Open image: {name}', { name: item.label })}>
                            <img src={item.url} alt={item.label} loading="lazy" />
                          </a>
                        ) : (
                          <button type="button" aria-haspopup="dialog" aria-label={t('Open image: {name}', { name: item.label })}
                            onClick={() => openImage(item.url, item.label)}>
                            <img src={item.url} alt={item.label} loading="lazy" />
                          </button>
                        )}
                      {item.kind !== 'file' && <span>{item.label}</span>}
                    </li>
                  ))}
                </ul>
              )}
          </section>
        )}
        <SlotOutlet entries={props.slots?.['resource.detail']} props={{ ...listCtx, resource, record }} />
      </section>
      {actionForm && (
        <Suspense fallback={<span className="flint-sr-only" role="status">{t('Loading…')}</span>}>
          <ActionDialog draft={actionForm} busy={busy} cancel={actions.cancelAction}
            change={actions.changeActionField} submit={() => void actions.submitAction(listCtx)} />
        </Suspense>
      )}
      <ImagePreview dialog={imageDialog} image={image} onClose={() => setImage(null)} />
    </Shell>
  )
}
