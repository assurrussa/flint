import type { ComponentType } from 'react'
import registeredFields from 'virtual:flint-fields'

import { GridImage } from '../datagrid/react/GridImage.tsx'
import type { Field, FieldChoice, FieldValue, ListRecord } from '../shared/contracts.ts'
import { display } from '../shared/list.ts'
import type { Language } from '../shared/locale.ts'
import type { FieldDisplayProps } from '../shared/primitives.ts'
import { fieldBadge } from '../shared/recordActions.ts'
import { recordFieldHref, recordFilePreviewURL, recordFileSize, recordMediaSource } from '../shared/recordDetail.ts'
import { Icon } from './Icon.tsx'
import { InlineEdit } from './InlineEdit.tsx'
import { useLocale } from './locale.ts'

const displayRenderers = registeredFields as Record<string, ComponentType<FieldDisplayProps> | undefined>

export function recordValue(field: Field, value: FieldValue | undefined, language: Language, booleanIcon = false) {
  const badge = fieldBadge(field, value, language)
  if (badge) {
    return (
      <span className="flint-record-badge" tabIndex={badge.tooltip ? 0 : undefined}
        data-flint-tooltip={badge.tooltip} data-tone={badge.tone}>
        {badge.label}
      </span>
    )
  }
  if (booleanIcon && typeof value === 'boolean') {
    return (
      <span className="flint-list-boolean" data-value={String(value)}>
        <Icon name={value ? 'check' : 'close'} />{display(value, language)}
      </span>
    )
  }
  return display(value, language, field.currency, undefined, field.kind)
}

export interface IndexCellProps {
  row: ListRecord
  field: Field
  label: string
  value: FieldValue | undefined
  secondary: boolean
  blocked: boolean
  choices?: FieldChoice[]
  trackEditor: () => () => void
  previewImage: (label: string, fullSize?: string) => { label: string; open: (src: string, alt: string) => void }
}

export function IndexCell({
  row, field, label, value, secondary, blocked, choices, trackEditor, previewImage,
}: IndexCellProps) {
  const { language, t } = useLocale()
  const customKey = field.indexComponent ?? field.displayComponent
  const Custom = customKey ? displayRenderers[customKey] : undefined
  if (Custom) {
    return <Custom field={field} value={value ?? null} record={row.values} mode="index" />
  }
  if (field.display) {
    return <GridImage value={typeof value === 'string' ? value : null} display={field.display} alt={label} preview={previewImage(label)} />
  }
  const file = row.fileInfo?.[field.key]
  const source = file ? recordMediaSource(value) : ''
  const primary = recordFilePreviewURL(source, 'primary')
  if (file && source) {
    return (
      <div className="flint-list-file-preview">
        {file.preview === 'image' && (
          <GridImage value={recordFilePreviewURL(source)} display="image" alt={label} preview={previewImage(label, primary)} />
        )}
        <div>
          <div className="flint-list-file-links">
            {file.preview && <a href={primary} target="_blank" rel="noopener">{t('Open file')}</a>}
            <a href={source} download>{t('Download')}</a>
          </div>
          {(file.mime || file.size !== undefined) && (
            <small className="flint-file-meta">
              {[file.mime, file.size === undefined ? '' : recordFileSize(file.size, language)].filter(Boolean).join(' · ')}
            </small>
          )}
        </div>
      </div>
    )
  }
  if (typeof value === 'string' && value && field.upload) {
    return <a href={value} download>{t('Download')}</a>
  }
  const link = recordFieldHref(row.fieldLinks?.[field.key], field.externalLink)
  if (link) {
    return <a href={link} referrerPolicy={field.externalLink ? 'no-referrer' : undefined}>{recordValue(field, value, language)}</a>
  }
  if (secondary) return recordValue(field, value, language)
  return (
    <InlineEdit trackEditor={trackEditor} row={row} field={field} blocked={blocked} choices={choices}>
      {recordValue(field, value, language, true)}
    </InlineEdit>
  )
}
