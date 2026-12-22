import { confirmAction } from './feedback.ts'
import { translate, type Language } from './locale.ts'

export interface RatingProps {
  id?: string
  label: string
  stars?: number
  value?: string | number | null
  disabled?: boolean
  once?: boolean
  confirm?: boolean
  errorId?: string
}

export function starCount(stars = 5) {
  return Number.isInteger(stars) && stars > 0 && stars <= 100 ? stars : 5
}

export function moveStar(event: KeyboardEvent) {
  const button = event.target
  if (!(button instanceof HTMLButtonElement)) return
  const stars = Array.from(button.parentElement?.querySelectorAll<HTMLButtonElement>('[role=radio]') ?? [])
  const index = stars.indexOf(button)
  if (index < 0) return
  const next = {
    ArrowLeft: index - 1, ArrowUp: index - 1,
    ArrowRight: index + 1, ArrowDown: index + 1,
    Home: 0, End: stars.length - 1,
  }[event.key]
  if (next === undefined) return
  event.preventDefault()
  const target = stars[(next + stars.length) % stars.length]
  target.focus()
  target.click()
}

export async function rate(props: RatingProps, value: number, trigger: HTMLButtonElement, language: Language) {
  if (props.disabled || value === Number(props.value)) return false
  if (props.confirm && !await confirmAction({
    title: translate(language, 'Rate {value}?', { value }),
    message: props.once ? translate(language, 'This rating is final. You cannot change it later.') : undefined,
    confirmLabel: translate(language, 'Confirm rating'), trigger,
  })) return false
  return trigger.isConnected && !trigger.disabled
}
