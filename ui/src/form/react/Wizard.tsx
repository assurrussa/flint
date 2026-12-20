import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { wizardControls, type WizardAction, type WizardProps } from '../wizard.ts'
import '../wizard.css'

export function WizardProgress(props: WizardProps) {
  const { index, steps, current, progress } = wizardControls(props)
  const heading = useRef<HTMLHeadingElement>(null)
  const previous = useRef(props.step)
  useLayoutEffect(() => {
    if (previous.current !== props.step) heading.current?.focus()
    previous.current = props.step
  }, [props.step])
  if (!current) return null
  return <div className="flint-wizard-progress">
    <ol aria-label={progress}>
      {steps.map((step, i) => <li key={step.key} aria-current={i === index ? 'step' : undefined} data-done={i < index || undefined}>
        <span aria-hidden="true">{i < index ? '✓' : i + 1}</span><strong>{step.title}</strong>
      </li>)}
    </ol>
    <h2 ref={heading} tabIndex={-1}>{current.title}<small>{index + 1} / {steps.length}</small></h2>
  </div>
}

export function WizardActions(props: WizardProps) {
  const [pending, setPending] = useState(false)
  const running = useRef(false)
  async function dispatch(action: WizardAction, count: number) {
    if (props.busy || running.current || count > 1) return
    running.current = true
    setPending(true)
    try {
      await props.onAction(action)
    } finally {
      running.current = false
      setPending(false)
    }
  }
  return <div className="flint-wizard-actions">
    {wizardControls(props).buttons.map(button => <button key={button.key} type="button" data-action={button.key}
      className={button.primary ? 'flint-button' : 'flint-button flint-button-secondary'}
      disabled={pending || props.busy} onClick={event => void dispatch(button.key, event.detail)}>{button.title}</button>)}
  </div>
}

export function Wizard({ children, ...props }: WizardProps & { children?: ReactNode }) {
  return <div className="flint-wizard" aria-busy={props.busy}>
    <WizardProgress {...props} />
    {children}
    <WizardActions {...props} />
  </div>
}
