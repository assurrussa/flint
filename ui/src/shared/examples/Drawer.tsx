import { useState } from 'react'
import { Button, Drawer } from '@assurrussa/flint-react'

export default function Example() {
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button onClick={() => setOpen(true)}>Read draft</Button>
      <Drawer title="Night train" open={open} onClose={() => setOpen(false)}>
        The last train left the station at midnight.
      </Drawer>
    </>
  )
}
