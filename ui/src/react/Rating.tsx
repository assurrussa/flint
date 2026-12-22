import { useRef } from 'react'
import { moveStar, rate, starCount, type RatingProps } from '../shared/rating.ts'
import '../shared/inlineSection.css'
import { useLocale } from './locale.ts'

export function Rating({ onChange, ...props }: RatingProps & { onChange?: (value: string) => void }) {
  const { t, language } = useLocale()
  const pending = useRef(false)
  const max = starCount(props.stars)
  const selected = Number(props.value) || 0
  async function select(value: number, trigger: HTMLButtonElement) {
    if (pending.current || !onChange) return
    pending.current = true
    try {
      if (await rate(props, value, trigger, language)) onChange(String(value))
    } finally {
      pending.current = false
    }
  }
  return <div id={props.id} className="flint-rating" role="radiogroup" aria-label={props.label}
    aria-invalid={!!props.errorId} aria-describedby={props.errorId} onKeyDown={event => moveStar(event.nativeEvent)}>
    {Array.from({ length: max }, (_, i) => i + 1).map(value =>
      <button type="button" key={value} role="radio" aria-checked={selected === value}
        disabled={props.disabled || !onChange} tabIndex={(selected || 1) === value ? 0 : -1}
        aria-label={t('{value} out of {max}', { value, max })} data-filled={value <= selected || undefined}
        onClick={event => void select(value, event.currentTarget)}>★</button>)}
    <span aria-hidden="true">{selected || '—'} / {max}</span>
  </div>
}
