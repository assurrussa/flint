import type { ComponentType } from 'react'
import registeredFields from 'virtual:flint-fields'

import { GridImage } from '../datagrid/react/GridImage.tsx'
import type { Field, FieldChoice, FieldValue, ListRecord } from '../shared/contracts.ts'
import { display } from '../shared/list.ts'
import { isValidHexColor, normalizeTagList } from '../shared/extraFields.ts'
import '../shared/extraFields.css'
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
  if (field.kind === 'color' && typeof value === 'string' && isValidHexColor(value)) {
    return (
      <span className="flint-color-badge">
        <span className="flint-color-dot" style={{ background: value }} aria-hidden="true" />
        {value}
      </span>
    )
  }
  if (field.kind === 'tags' && Array.isArray(value)) {
    const tags = normalizeTagList(value)
    return tags.length ? <span className="flint-tags-chips">{tags.map(tag => <span key={tag} className="flint-tag-chip">{tag}</span>)}</span> : '—'
  }
  if (field.kind === 'keyvalue' && value && typeof value === 'object' && !Array.isArray(value)) {
    const entries = Object.entries(value)
    return entries.length ? entries.map(([k, v]) => `${k}: ${String(v ?? '')}`).join(', ') : '—'
  }
  if (field.kind === 'json_repeater' && Array.isArray(value)) {
    return value.length ? `${value.length}` : '—'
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
  const link = recordFieldHref(row.fieldLinks?.[field.key], field.externalLink)
  if (Custom) {
    const rendered = <Custom field={field} value={value ?? null} record={row.values} mode="index" />
    if (link) {
      return <a href={link} referrerPolicy={field.externalLink ? 'no-referrer' : undefined}>{rendered}</a>
    }
    if (secondary) return rendered
    return (
      <InlineEdit trackEditor={trackEditor} row={row} field={field} blocked={blocked} choices={choices}>
        {rendered}
      </InlineEdit>
    )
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
