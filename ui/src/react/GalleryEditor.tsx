import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react'

import type { GalleryState } from '../shared/contracts.ts'
import { createGalleryEditor, type GalleryEditorOptions } from '../shared/galleryEditor.ts'
import '../shared/galleryEditor.css'
import { Alert, Badge, Button } from './primitives.tsx'
import { useLocale } from './locale.ts'

export interface GalleryEditorProps {
  id: string
  label: string
  gallery: GalleryState
  options?: GalleryEditorOptions
  onSaved?: (gallery: GalleryState) => void
}

export function GalleryEditor({ id, label, gallery, options, onSaved }: GalleryEditorProps) {
  const { t } = useLocale()
  const fileInputRef = useRef<HTMLInputElement>(null)
  const [dragIndex, setDragIndex] = useState<number | null>(null)
  const [dropActive, setDropActive] = useState(false)

  const controller = useMemo(
    () => createGalleryEditor(gallery, {
      ...options,
      onSaved: next => {
        options?.onSaved?.(next)
        onSaved?.(next)
      },
    }),
    [gallery.field, gallery.saveUrl],
  )
  const state = useSyncExternalStore(controller.subscribe, controller.getState)

  useEffect(() => {
    controller.syncProp(gallery)
  }, [controller, gallery])

  useEffect(() => () => controller.dispose(), [controller])

  const activeCount = state.items.filter(item => !item.removed).length
  const hasFailed = state.items.some(item => !item.removed && item.status === 'failed')
  const acceptAttr = state.upload?.mediaTypes?.join(',')

  return (
    <div className="flint-gallery-editor" data-gallery-editor={state.field} aria-label={label}>
      <div className="flint-gallery-toolbar">
        <div className="flint-gallery-actions">
          <Badge tone="neutral">{t('Items: {count}', { count: activeCount })}</Badge>
          {state.maxItems > 0 && <Badge tone="neutral">{`${activeCount} / ${state.maxItems}`}</Badge>}
        </div>
        {state.canSave && (
          <div className="flint-gallery-actions">
            {state.dirty && (
              <Button variant="secondary" disabled={state.write.busy} onClick={() => controller.discard()}>
                {t('Discard changes')}
              </Button>
            )}
            <Button
              disabled={!state.dirty || state.busyUploading || hasFailed || state.write.busy}
              onClick={() => void controller.save()}
              data-gallery-save={state.field}
            >
              {state.write.busy ? t('Saving...') : t('Save gallery')}
            </Button>
          </div>
        )}
      </div>

      {state.write.phase === 'conflict' && (
        <Alert tone="warning" title={t('This gallery changed since you opened it.')}>
          <p>{t('Reload the latest gallery before saving again.')}</p>
          <Button variant="secondary" onClick={() => void controller.reload()}>{t('Reload gallery')}</Button>
        </Alert>
      )}

      {state.write.message && state.write.phase !== 'conflict' && (
        <Alert tone="danger">{t(state.write.message)}</Alert>
      )}

      {state.canUpload && activeCount < state.maxItems && (
        <div
          className="flint-gallery-dropzone"
          data-drag-over={dropActive ? 'true' : undefined}
          onDragOver={event => {
            event.preventDefault()
            setDropActive(true)
          }}
          onDragLeave={() => setDropActive(false)}
          onDrop={event => {
            event.preventDefault()
            setDropActive(false)
            if (event.dataTransfer?.files?.length) {
              controller.addFiles(event.dataTransfer.files)
            }
          }}
        >
          <span>{t('Drop files here or choose files to upload.')}</span>
          <input
            ref={fileInputRef}
            id={id}
            type="file"
            multiple
            accept={acceptAttr}
            hidden
            onChange={event => {
              if (event.currentTarget.files?.length) {
                controller.addFiles(event.currentTarget.files)
                event.currentTarget.value = ''
              }
            }}
          />
          <Button variant="secondary" onClick={() => fileInputRef.current?.click()} data-gallery-add={state.field}>
            {t('Add files')}
          </Button>
        </div>
      )}

      {state.items.length === 0 ? (
        <p className="flint-gallery-empty">{t('No gallery items yet.')}</p>
      ) : (
        <ol className="flint-gallery-grid" data-gallery-list={state.field}>
          {state.items.map((item, index) => {
            const isCover = state.allowCover && !item.removed && state.coverUid === item.uid
            return (
              <li
                key={item.uid}
                className="flint-gallery-card"
                data-gallery-item={item.id ?? item.uid}
                data-status={item.status}
                data-cover={isCover ? 'true' : undefined}
                data-removed={item.removed ? 'true' : undefined}
                draggable={state.canSave && !item.removed}
                onDragStart={() => setDragIndex(index)}
                onDragOver={event => {
                  if (dragIndex !== null && state.canSave) event.preventDefault()
                }}
                onDrop={event => {
                  event.preventDefault()
                  if (dragIndex !== null) {
                    controller.moveItem(dragIndex, index)
                    setDragIndex(null)
                  }
                }}
                onDragEnd={() => setDragIndex(null)}
              >
                <div className="flint-gallery-media">
                  {item.kind === 'image' && item.previewUrl ? (
                    <img src={item.previewUrl} alt={item.label} />
                  ) : item.kind === 'video' && item.previewUrl ? (
                    <video src={item.previewUrl} controls preload="metadata" />
                  ) : (
                    <span>{item.label}</span>
                  )}
                </div>

                <div className="flint-gallery-meta">
                  <span className="flint-gallery-name" title={item.label}>{item.label}</span>
                  <div className="flint-gallery-badges">
                    {isCover && <Badge tone="info">{t('Cover')}</Badge>}
                    {item.status === 'uploading' && <Badge tone="warning">{t('Uploading...')}</Badge>}
                    {item.status === 'staged' && <Badge tone="warning">{t('Uploaded, unsaved')}</Badge>}
                    {item.status === 'failed' && <Badge tone="danger">{t('Upload failed')}</Badge>}
                    {item.removed && <Badge tone="danger">{t('Marked for removal')}</Badge>}
                  </div>
                  {item.error && <p className="flint-field-error" role="alert">{t(item.error)}</p>}
                </div>

                {state.canSave && (
                  <div className="flint-gallery-controls">
                    {item.status === 'failed' && (
                      <Button variant="secondary" onClick={() => controller.retryUpload(item.uid)} data-gallery-retry={item.uid}>
                        {t('Retry')}
                      </Button>
                    )}
                    {!item.removed && (
                      <>
                        <Button
                          variant="secondary"
                          disabled={index === 0}
                          aria-label={t('Move {name} earlier', { name: item.label })}
                          onClick={() => controller.moveItem(index, index - 1)}
                          data-gallery-earlier={item.id ?? item.uid}
                        >
                          ←
                        </Button>
                        <Button
                          variant="secondary"
                          disabled={index === state.items.length - 1}
                          aria-label={t('Move {name} later', { name: item.label })}
                          onClick={() => controller.moveItem(index, index + 1)}
                          data-gallery-later={item.id ?? item.uid}
                        >
                          →
                        </Button>
                        {state.allowCover && !isCover && item.status !== 'failed' && (
                          <Button
                            variant="secondary"
                            onClick={() => controller.setCover(item.uid)}
                            data-gallery-cover={item.id ?? item.uid}
                          >
                            {t('Set as cover')}
                          </Button>
                        )}
                      </>
                    )}
                    {(item.status !== 'saved' || state.canDelete) && (
                      <Button
                        variant={item.removed ? 'secondary' : 'danger'}
                        onClick={() => controller.toggleRemove(item.uid)}
                        data-gallery-remove={item.id ?? item.uid}
                      >
                        {item.removed ? t('Undo remove') : t('Remove')}
                      </Button>
                    )}
                  </div>
                )}
              </li>
            )
          })}
        </ol>
      )}

      <p className="flint-sr-only" role="status" aria-live="polite">{state.announcement}</p>
    </div>
  )
}
