import { useState } from 'react'
import { Rating } from '@assurrussa/flint-react'

export default function Example() {
  const [value, setValue] = useState('3')
  return <Rating label="Quality" value={value} confirm onChange={setValue} />
}
