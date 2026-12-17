import { useEffect, useRef, useState } from 'react'
import type { HtmlEditorOptions, mountHtmlEditor } from '../shared/htmlEditor.ts'
import { useLocale } from './locale.ts'
import '../shared/editorMedia.css'

export function HtmlEditor<T extends string | null = string>(props: HtmlEditorOptions<T>) {
  const { t } = useLocale()
  const root = useRef<HTMLDivElement>(null)
  const instance = useRef<ReturnType<typeof mountHtmlEditor<T>> | null>(null)
  const current = useRef<HtmlEditorOptions<T>>(props)
  const [unavailable, setUnavailable] = useState(false)
  useEffect(() => {
    current.current = { ...props, translate: props.translate ?? t }
    instance.current?.update(current.current)
  })
  useEffect(() => {
    let disposed = false
    void import('../shared/htmlEditor.ts').then(({ mountHtmlEditor }) => {
      if (!disposed && root.current) instance.current = mountHtmlEditor(root.current, current.current)
    }).catch(() => { if (!disposed) setUnavailable(true) })
    return () => {
      disposed = true
      instance.current?.destroy()
      instance.current = null
    }
  }, [])
  return <>
    <div ref={root} className="flint-html-editor" />
    {unavailable && <p role="status" className="flint-field-error">{t('This formatted content cannot be opened.')}</p>}
  </>
}
