import { useState } from 'react'
import { ColorField } from '@assurrussa/flint-react'

export default function Example() {
  const [color, setColor] = useState('#1d56b5')
  return <ColorField id="brand-color" value={color} disabled={false} onChange={setColor} />
}
