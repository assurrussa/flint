import { useEffect, useRef, useState } from 'react'
import type { RichTextOptions, mountRichText } from '../shared/richText.ts'
import { useLocale } from './locale.ts'

export function RichTextField({ id, value, disabled, required, errorId, change }: Omit<RichTextOptions, 'labels'>) {
  const { t } = useLocale()
  const ref = useRef<HTMLDivElement>(null)
  const instance = useRef<ReturnType<typeof mountRichText> | null>(null)
  const current = useRef<RichTextOptions | null>(null)
  const [unavailable, setUnavailable] = useState(false)
  const props: RichTextOptions = {
    id, value, disabled, required, errorId, change,
    labels: {
      format: t('Text formatting'), bold: t('Bold'), italic: t('Italic'),
      unavailable: t('This formatted content cannot be opened.'),
    },
  }
  useEffect(() => {
    current.current = props
    instance.current?.update(props)
  })
  useEffect(() => {
    let disposed = false
    const root = ref.current
    if (!root) return
    void import('../shared/richText.ts').then(({ mountRichText }) => {
      if (!disposed && current.current) instance.current = mountRichText(root, current.current)
    }).catch(() => { if (!disposed) setUnavailable(true) })
    return () => {
      disposed = true
      instance.current?.destroy()
      instance.current = null
    }
  }, [])
  return <>
    <div ref={ref} className="flint-richtext" />
    {unavailable && <p role="status" className="flint-field-error">{props.labels.unavailable}</p>}
  </>
}
