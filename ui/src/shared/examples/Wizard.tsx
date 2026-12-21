import { useState } from 'react'
import { Wizard, type WizardAction } from '@assurrussa/flint-react/form'

const steps = [{ key: 'venue', title: 'Venue' }, { key: 'review', title: 'Review' }]

export default function Example() {
  const [step, setStep] = useState('venue')
  const [name, setName] = useState('Harbour Hall')
  const [confirmed, setConfirmed] = useState('')

  function move(action: WizardAction) {
    if (action === 'finish') setConfirmed(name)
    setStep(action === 'next' ? 'review' : 'venue')
  }

  return (
    <Wizard steps={steps} step={step} onAction={move}>
      {step === 'venue'
        ? <label>Venue name <input value={name} onChange={event => setName(event.target.value)} /></label>
        : <p>{name}</p>}
      {confirmed && <output>Confirmed {confirmed}</output>}
    </Wizard>
  )
}
