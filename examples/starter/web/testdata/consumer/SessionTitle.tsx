import { useEffect, useRef, useState } from 'react'
import { Link } from '@inertiajs/react'
import { notify, panelRequest, type PageProps, type SectionDescriptor, type SectionResult } from '@assurrussa/flint-react'

export default function SessionTitle({ page, data }: PageProps<SectionDescriptor>) {
  const [section, setSection] = useState(data)
  const [title, setTitle] = useState(String(data.values.title))
  const [conflict, setConflict] = useState<SectionDescriptor>()
  const [error, setError] = useState('')
  const [status, setStatus] = useState<'ready' | 'saving' | 'closed'>('ready')
  const active = useRef<AbortController | undefined>(undefined)
  const edits = useRef(0)
  useEffect(() => () => active.current?.abort(), [])

  function edit(value: string) {
    edits.current++
    setTitle(value)
    setError('')
  }

  async function save() {
    if (active.current || conflict || status !== 'ready') return
    const submitted = edits.current
    const request = new AbortController()
    active.current = request
    setError('')
    setStatus('saving')
    try {
      const { response, data: result } = await panelRequest<SectionResult>(section.saveUrl, {
        method: 'PATCH', signal: request.signal, body: { snapshot: section.snapshot, values: { title } },
      })
      if (request.signal.aborted) return
      const latest = result?.sectionState?.sections[section.key]
      if (response.ok && latest) {
        setSection(latest)
        if (submitted === edits.current) setTitle(String(latest.values.title))
        notify({ type: 'success', message: 'Session title saved.' })
      } else if (response.status === 409 && latest) {
        setConflict(latest)
      } else if (response.status === 422 && result?.errorCodes?._form !== 'invalid_snapshot') {
        if (submitted === edits.current) setError(result?.errors?.title ?? result?.message ?? 'Check the title.')
      } else {
        throw new Error()
      }
      setStatus('ready')
    } catch {
      if (request.signal.aborted) return
      setStatus('closed')
      setError('Reopen the session to check its current title before editing again.')
    } finally {
      active.current = undefined
    }
  }

  function resolve(latest: SectionDescriptor, keepDraft: boolean) {
    if (!keepDraft) setTitle(String(latest.values.title))
    setSection(latest)
    setConflict(undefined)
  }

  return <>
    {page.back?.url && <Link className="flint-link-back" href={page.back.url}>Back to sessions</Link>}
    <header className="flint-heading"><h1>{page.title}</h1></header>
    <form className="flint-panel flint-form" onSubmit={event => { event.preventDefault(); void save() }}>
      <label className="flint-field">Session title
        <input value={title} onChange={event => edit(event.target.value)} readOnly={status === 'closed'} />
      </label>
      {error && <p role="alert" className="flint-field-error">{error}</p>}
      {conflict && <div>
        <p role="alert">Current title: {String(conflict.values.title)}</p>
        <div className="flint-actions">
          <button type="button" className="flint-button" onClick={() => resolve(conflict, false)}>Use current title</button>
          <button type="button" className="flint-button" onClick={() => resolve(conflict, true)}>Keep my draft</button>
        </div>
      </div>}
      <footer className="flint-actions">
        <button className="flint-button" disabled={status !== 'ready' || !!conflict || title === section.values.title}>Save title</button>
      </footer>
    </form>
  </>
}
