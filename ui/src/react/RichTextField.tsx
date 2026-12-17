import { useEffect, useRef, useState } from 'react'
import type { RichTextOptions, mountRichText } from '../shared/richText.ts'
import { richTextVideoActions, uploadRichTextMedia } from '../shared/richTextUpload.ts'
import { richTextFormattingLabels } from '../shared/richTextFormattingLabels.ts'
import { useLocale } from './locale.ts'
import '../shared/editorMedia.css'

export function RichTextField({ id, value, disabled, required, errorId, images, videoChoicesUrl, mediaUpload, preset, change }: Omit<RichTextOptions, 'labels' | 'translate' | 'sendMedia' | 'videoActions'>) {
  const { t, language } = useLocale()
  const formatting = richTextFormattingLabels(language)
  const ref = useRef<HTMLDivElement>(null)
  const instance = useRef<ReturnType<typeof mountRichText> | null>(null)
  const current = useRef<RichTextOptions | null>(null)
  const [unavailable, setUnavailable] = useState(false)
  const props: RichTextOptions = {
    id, value, disabled, required, errorId, images, videoChoicesUrl, mediaUpload, preset, change, translate: t, sendMedia: uploadRichTextMedia, videoActions: richTextVideoActions,
    labels: {
      ...formatting,
      format: t('Text formatting'), bold: t('Bold'), italic: t('Italic'),
      unavailable: t('This formatted content cannot be opened.'),
      images: {
        insert: t('Insert image'), empty: formatting.emptyImages, close: t('Close'), unavailable: t('Image unavailable.'),
        previous: t('Move image up'), next: t('Move image down'), remove: t('Remove image from text'),
      },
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
