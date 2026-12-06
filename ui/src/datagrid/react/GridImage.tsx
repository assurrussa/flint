import { useState } from 'react'
import type { GridImageDisplay, GridValue } from '../contract.ts'
import { gridImageURL } from '../media.ts'

export function GridImage({ value, display, alt }: { value?: GridValue; display: GridImageDisplay; alt: string }) {
  const src = gridImageURL(value)
  const [failed, setFailed] = useState<string>()
  return src && failed !== src ? (
    <img className="datagrid-image" data-shape={display} src={src} alt={alt} loading="lazy"
      decoding="async" referrerPolicy="no-referrer" onError={() => setFailed(src)} />
  ) : <span className="datagrid-image-empty" data-shape={display}>—</span>
}
