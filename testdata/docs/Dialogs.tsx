import { useState } from 'react'
import { Drawer, Modal } from '@assurrussa/flint-react'

export default function Dialogs() {
  const [open, setOpen] = useState(false)
  const [drawer, setDrawer] = useState(false)
  const [removed, setRemoved] = useState(false)
  const [mounted, setMounted] = useState(true)
  const [note, setNote] = useState('')
  const Dialog = drawer ? Drawer : Modal
  return <>
    {!removed && <>
      <button onClick={() => { setDrawer(false); setOpen(true) }}>Modal</button>
      <button onClick={() => { setDrawer(true); setOpen(true) }}>Drawer</button>
    </>}
    <button id="list">Return to list</button>
    {mounted && <Dialog open={open} title="Edit" onClose={() => setOpen(false)}
      focusFallback={() => removed ? document.getElementById('list') : null}>
      <input aria-label="Note" value={note} onChange={event => setNote(event.target.value)} />
      <button onClick={() => setRemoved(true)}>Remove opener</button>
      <button onClick={() => setMounted(false)}>Unmount</button>
    </Dialog>}
  </>
}
