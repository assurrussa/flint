import { useState } from 'react'
import type { GridImageDisplay, GridValue } from '../contract.ts'
import { gridImageURL } from '../media.ts'

export function GridImage({ value, display, alt, preview, detail }: {
  value?: GridValue; display: GridImageDisplay; alt: string
  preview?: { label: string; open: (src: string, alt: string) => void }; detail?: boolean
}) {
  const src = gridImageURL(value)
  const [failed, setFailed] = useState<string>()
  if (!src || failed === src) return <span className="datagrid-image-empty" data-shape={display}>—</span>
  const image = <img className="datagrid-image" data-shape={display} data-detail={detail || undefined} src={src} alt={alt}
    loading="lazy" decoding="async" referrerPolicy="no-referrer" onError={() => setFailed(src)} />
  return preview ? <button type="button" className="datagrid-image-trigger" aria-label={preview.label}
    onClick={() => preview.open(src, alt)}>{image}</button> : image
}
