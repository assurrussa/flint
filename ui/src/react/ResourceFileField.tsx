import { useRef, useState } from 'react'
import type { PendingUpload } from '../shared/contracts.ts'
import type { FileRemoval } from '../shared/editor.ts'
import { fileFieldHint, fileUploadUsesEditor, fileUploadStatusLabel, fileUploadDiscardLabel, mediaProcessingLabel, pendingUploadExpiry, savedFileProcessingLabel } from '../shared/fileField.ts'
import type { FileFieldConfig } from '../shared/fileField.ts'
import { uploadUpdatesLabel } from '../shared/tusRealtime.ts'
import type { MediaProcessingStatus, UploadStatus } from '../shared/tusUpload.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

export function ResourceFileField({ id, label, previewAside, config, required, errorId, disabled, readOnly, current, selected, upload, pending, adopt, savedProcessing, removal, canProcess, processingRequired, select, retry, retryProcessing, toggleRemoval }: {
  id: string
  previewAside?: boolean
  label: string
  config: FileFieldConfig
  required?: boolean
  errorId?: string
  disabled: boolean
  readOnly?: boolean
  current?: string
  selected?: string
  upload?: UploadStatus
  pending?: PendingUpload
  adopt: () => void
  savedProcessing?: MediaProcessingStatus
  removal?: FileRemoval
  canProcess?: boolean
  processingRequired?: boolean
  select: (value?: File, processing?: boolean) => void
  retry: () => void
  retryProcessing?: () => void
  toggleRemoval: () => void
}) {
  const { language, t } = useLocale()
  const input = useRef<HTMLInputElement>(null)
  const [processing, setProcessing] = useState(false)
  const name = upload?.name || selected
  const background = upload ? upload.processing : savedProcessing
  const hasSelection = !!(name || current)
  const editorOnly = fileUploadUsesEditor(config)
  const offersProcessing = !readOnly && !editorOnly && (canProcess || !!config.processingMode)
  const automatic = processingRequired || config.processingMode === 'automatic'
  const { formats, limit } = fileFieldHint(config, language)
  const hint = editorOnly ? t('Upload MP4 through the text editor.')
    : [formats, limit && t('Up to') + ' ' + limit].filter(Boolean).join(' · ')
  const hintID = hint ? id + '-file-hint' : undefined
  function chooseProcessing(checked: boolean) {
    setProcessing(checked)
    const file = input.current?.files?.[0]
    if (config.mode === 'multipart' && file) select(file, checked)
  }
  return <div className="flint-file-field">
    {!readOnly && <div className="flint-file-picker">
      <span className="flint-file-picker-icon"><Icon name="upload" /></span>
      <div className="flint-file-details">
        <span className="flint-file-name">{name || t(current ? 'Saved file' : 'No file selected')}</span>
        {hint && <span className="flint-file-hint" id={hintID}>{hint}</span>}
      </div>
      <span className="flint-file-choice" data-disabled={disabled || editorOnly ? '' : undefined}>
        <span aria-hidden="true">{t(hasSelection ? 'Replace file' : 'Choose file')}</span>
        <input id={id} ref={input} type="file" accept={config.mediaTypes.join(',')} disabled={disabled || editorOnly}
          aria-invalid={!!errorId} aria-required={required} aria-describedby={[hintID, errorId].filter(Boolean).join(' ') || undefined}
          onChange={event => select(event.currentTarget.files?.[0], processing && offersProcessing)} />
      </span>
    </div>}
    {pending && <div className="flint-file-section">
      <span>{t('Prepared file')} · {pending.name}</span>
      <span className="flint-file-hint">{t('Available until')} <time dateTime={pending.expiresAt}>{pendingUploadExpiry(pending.expiresAt, language)}</time></span>
      <div className="flint-file-actions"><button type="button" className="flint-clear" disabled={disabled} onClick={adopt}>{t('Use this file')}</button></div>
    </div>}
    {offersProcessing && <div className="flint-file-section">
      {automatic ? <span>{t(config.mode === 'multipart' ? 'New files are processed automatically.' : 'New MP4 uploads automatically get a compressed copy.')}</span> : <label className="flint-file-processing">
        <input type="checkbox" checked={processing} disabled={disabled || !!upload}
          onChange={event => chooseProcessing(event.currentTarget.checked)} />
        {t('Create a compressed copy')}
      </label>}
      <span className="flint-file-hint">{t('The file can be saved before processing finishes.')}</span>
    </div>}
    {upload && <div className="flint-file-section">
      <div role="status" className="flint-file-progress" data-failed={upload.step === 'failed' ? '' : undefined}>
        <span>{t(fileUploadStatusLabel[upload.step])}</span>
        {upload.updates && <span className="flint-file-hint" data-upload-updates={upload.updates}>{t(uploadUpdatesLabel[upload.updates])}</span>}
        {upload.step === 'ready' && <span className="flint-file-hint">{t('Save this record to attach the file.')}</span>}
        {upload.step === 'uploading' && <>
          <span aria-hidden="true">{Math.round(upload.percent)}%</span>
          <progress max={100} value={upload.percent} aria-label={t('Uploading file')} />
        </>}
      </div>
      <div className="flint-file-actions">
        {upload.step === 'failed' && <button type="button" className="flint-clear" onClick={retry} disabled={disabled}>{t('Retry upload')}</button>}
        <button type="button" className="flint-clear" disabled={disabled} onClick={() => {
          if (input.current) input.current.value = ''
          select()
          input.current?.focus()
        }}>{t(fileUploadDiscardLabel[upload.step])}</button>
      </div>
    </div>}
    {background && <div className="flint-file-section">
      <div role="status" className="flint-file-progress">
        <span>{t((readOnly ? savedFileProcessingLabel : mediaProcessingLabel)[background.state])}</span>
        {background.updates && <span className="flint-file-hint" data-upload-updates={background.updates}>{t(uploadUpdatesLabel[background.updates])}</span>}
      </div>
      {background.copyUrl && <a className="flint-file-download" href={background.copyUrl}>{t(readOnly ? 'Download processed file' : 'Download compressed copy')}</a>}
      {!upload && !selected && removal !== 'staged' && background.retryable && retryProcessing &&
        <button type="button" className="flint-clear" disabled={disabled} onClick={retryProcessing}>{t(readOnly ? 'Retry processing' : 'Retry compressed copy')}</button>}
    </div>}
    {(current || removal) && <div className="flint-file-section">
      {current && name && <span className="flint-file-hint">{t('Saved file')}</span>}
      {current && (
        config.preview === 'image' ? !previewAside && <img src={current} className="flint-file-preview" alt={label} />
        : config.preview === 'video' ? <video controls preload="metadata" className="flint-file-preview" src={current} />
        : config.preview === 'audio' ? <audio controls preload="metadata" className="flint-file-preview" src={current} />
        : <a className="flint-file-download" href={current}>{t('Download')}</a>
      )}
      {removal && <div className="flint-file-actions">
        {removal === 'staged' && <span role="status">{t('File will be removed when you save.')}</span>}
        <button className="flint-clear" data-remove={removal === 'available' ? '' : undefined} type="button"
          disabled={disabled} onClick={toggleRemoval}>{t(removal === 'staged' ? 'Undo removal' : 'Remove file')}</button>
      </div>}
    </div>}
  </div>
}
