import { useState } from 'react'
import { Checkbox } from '@assurrussa/flint-react'

export default function Example() {
  const [subscribed, setSubscribed] = useState(true)
  return (
    <Checkbox checked={subscribed} onChange={event => setSubscribed(event.currentTarget.checked)}>
      Email me weekly
    </Checkbox>
  )
}
