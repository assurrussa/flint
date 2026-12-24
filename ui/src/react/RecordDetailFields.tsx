import type { ComponentType } from 'react'
import registeredFields from 'virtual:flint-fields'

import { GridImage } from '../datagrid/react/GridImage.tsx'
import type { Field, ListRecord, Resource } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import type { FieldDisplayProps } from '../shared/primitives.ts'
import { recordFieldHref, recordFilePreviewURL, recordFileSize, recordMediaSource } from '../shared/recordDetail.ts'
import { Tooltip } from './Controls.tsx'
import { recordValue } from './IndexCell.tsx'
import { useLocale } from './locale.ts'

const displayRenderers = registeredFields as Record<string, ComponentType<FieldDisplayProps> | undefined>

export interface RecordDetailFieldsProps {
  resource: Resource
  viewed: ListRecord
  shownRecord: ListRecord
  fields: Field[]
  columns?: number
  fileSizes?: Record<string, number>
  previewImage: (label: string, fullSize?: string) => { label: string; open: (src: string, alt: string) => void }
}

export function RecordDetailFields({
  resource, viewed, shownRecord, fields, columns, fileSizes, previewImage,
}: RecordDetailFieldsProps) {
  const { language, t } = useLocale()
  return (
    <dl data-columns={columns}>
      {fields.map(field => {
        const label = localized(language, field.label, field.labels)
        const value = shownRecord.values[field.key]
        const source = field.upload ? recordMediaSource(value) : ''
        const media = viewed.fileInfo?.[field.key]
        const preview = media?.preview ?? field.upload?.preview
        const previewSource = media?.preview ? recordFilePreviewURL(source) : source
        const size = media?.size ?? fileSizes?.[field.key]
        const link = recordFieldHref(viewed.fieldLinks?.[field.key], field.externalLink)
        const Custom = field.displayComponent ? displayRenderers[field.displayComponent] : undefined
        const tip = viewed.fieldTooltips?.[field.key] || (field.tooltip && t(field.tooltip))
        return (
          <div key={field.key} data-field-key={field.key} data-featured={resource.presentation?.previewField === field.key && !!source || undefined}>
            <dt>
              {label}
              {tip && (
                <Tooltip text={tip}>{id => <span tabIndex={0} className="flint-field-tip" aria-describedby={id}>ⓘ</span>}</Tooltip>
              )}
            </dt>
            <dd>
              {Custom ? (
                <Custom field={field} value={value ?? null} record={shownRecord.values} mode="detail" />
              ) : field.display ? (
                <GridImage value={typeof value === 'string' ? value : null} display={field.display}
                  alt={label} detail preview={previewImage(label)} />
              ) : source ? (
                <div className="flint-record-media">
                  {preview === 'video' && <video src={previewSource} controls playsInline preload="metadata" aria-label={label} />}
                  {preview === 'audio' && <audio src={source} controls preload="metadata" aria-label={label} />}
                  {media?.preview === 'image' ? (
                    <GridImage value={previewSource} display="image" alt={label} detail
                      preview={previewImage(label, recordFilePreviewURL(source, 'primary'))} />
                  ) : preview === 'image' && <img src={source} alt={label} loading="lazy" />}
                  {media?.preview && <a href={recordFilePreviewURL(source, 'primary')} target="_blank" rel="noopener">{t('Open file')}</a>}
                  <a href={source} download>{t('Download')}</a>
                </div>
              ) : link ? (
                <a href={link} referrerPolicy={field.externalLink ? 'no-referrer' : undefined}>{recordValue(field, value, language)}</a>
              ) : recordValue(field, value, language)}
              {media?.mime && <small className="flint-file-meta">{media.mime}</small>}
              {size !== undefined && <small className="flint-file-meta">{recordFileSize(size, language)}</small>}
            </dd>
          </div>
        )
      })}
    </dl>
  )
}
