import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { inlineKey, inlineSummary, type InlineProps } from '../shared/inlineSection.ts'
import { Tooltip } from './Controls.tsx'
import { Icon } from './Icon.tsx'
import { Rating } from './Rating.tsx'
import { useLocale } from './locale.ts'

export function InlineSection({ children, cancel, save, change, ...props }: InlineProps & {
  children: ReactNode
  cancel: () => void
  save: () => void
  change: (key: string, value: string) => void
}) {
  const { t, language } = useLocale()
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const previous = useRef(props.section.snapshot)
  const expanded = open || props.conflict || props.dirty || props.failed
  const { rating, text, tooltip } = inlineSummary(props, language)
  const { title } = props
  useLayoutEffect(() => {
    if (previous.current !== props.section.snapshot && !props.dirty) setOpen(false)
    previous.current = props.section.snapshot
  }, [props.section.snapshot, props.dirty])
  const focus = (selector: string) => requestAnimationFrame(() => root.current?.querySelector<HTMLElement>(selector)?.focus())
  function discard() {
    if (props.saving || props.stopped) return
    cancel()
    setOpen(false)
    focus('button')
  }
  return <div className="flint-inline-section flint-field-group" ref={root} data-inline-section={props.section.key}
    onKeyDown={event => { if (expanded) inlineKey(event.nativeEvent, discard, save) }}>
    {!expanded || (rating && props.saving) ? <div className="flint-inline-summary">
      <strong>{title}{tooltip && <Tooltip text={t(tooltip)}>{tipID =>
        <span tabIndex={0} className="flint-field-tip" aria-label={title} aria-describedby={tipID}>ⓘ</span>}
      </Tooltip>}</strong>
      {rating ? <Rating {...rating} onChange={value => { change(props.fields[0].key, value); save() }} /> :
        <>
          <span>{text}</span>
          <button type="button" disabled={props.stopped} className="flint-icon-button" aria-label={t('Edit {title}', { title })}
            onClick={() => { setOpen(true); focus('input:enabled,textarea:enabled,select:enabled') }}>
            <Icon name="pencil" />
          </button>
        </>}
    </div> : <>
      <div className="flint-inline-summary">
        <strong>{title}</strong><span />
        <button type="button" className="flint-icon-button" disabled={props.saving || props.stopped}
          aria-label={t('Cancel {title}', { title })} onClick={discard}><Icon name="close" /></button>
      </div>
      {children}
    </>}
  </div>
}
