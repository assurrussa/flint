import { useState } from 'react'
import { Wizard, type WizardAction } from '@assurrussa/flint-react-components/form'

export default function WizardExample() {
  const [step, setStep] = useState('details')
  const [contact, setContact] = useState(true)
  const [venue, setVenue] = useState('')
  const [phone, setPhone] = useState('')
  const [saved, setSaved] = useState(0)
  const steps = [
    { key: 'details', title: 'Venue' },
    { key: 'phone', title: 'Phone', optional: true, hidden: !contact },
    { key: 'check', title: 'Review' },
  ]
  async function move(action: WizardAction) {
    if (action === 'finish') {
      await new Promise(resolve => setTimeout(resolve, 150))
      setSaved(count => count + 1)
      return
    }
    if (action === 'skip') setPhone('')
    if (action === 'back') setStep(step === 'check' && contact ? 'phone' : 'details')
    else setStep(step === 'details' && contact ? 'phone' : 'check')
  }
  return <Wizard steps={steps} step={step} busy={saved !== 0} onAction={move}>
    {step === 'details' ? <>
      <label>Venue name <input value={venue} onChange={event => setVenue(event.target.value)} /></label>
      <label><input type="checkbox" checked={contact} onChange={event => setContact(event.target.checked)} /> Add phone</label>
    </> : step === 'phone' ?
      <label>Phone number <input value={phone} onChange={event => setPhone(event.target.value)} /></label> :
      <p>{venue} {contact && phone}</p>}
    <output>Saved {saved}</output>
  </Wizard>
}
