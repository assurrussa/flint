import { useEffect, useRef, useState } from 'react'
import { Link } from '@inertiajs/react'
import { notify, panelRequest, refreshNavigationBadges, refreshNotificationCenter, type PageProps } from '@assurrussa/flint-react'
import type { Review } from '../reports'
import '../reports.css'

export default function Reviews({ page, data }: PageProps<Review[]>) {
  const [rows, setRows] = useState(data)
  const [pending, setPending] = useState(false)
  const active = useRef<AbortController | undefined>(undefined)
  useEffect(() => () => active.current?.abort(), [])

  async function approve(url: string) {
    if (active.current) return
    const request = new AbortController()
    active.current = request
    setPending(true)
    try {
      const result = await panelRequest<{ published: boolean }>(url, { method: 'POST', signal: request.signal })
      if (request.signal.aborted) return
      if (!result.response.ok || !result.data.published) throw new Error()
      setRows(items => items.map(row => row.approveUrl === url ? { ...row, approveUrl: undefined } : row))
      notify({ type: 'success', message: 'Review approved.' })
      refreshNavigationBadges()
      refreshNotificationCenter()
    } catch {
      if (!request.signal.aborted) notify({ type: 'error', message: 'Reload to check the review status.' })
    } finally {
      active.current = undefined
      setPending(false)
    }
  }

  return <>
    <header className="flint-heading"><h1>{page.title}</h1></header>
    <section className="flint-panel review-queue">
      <table aria-label="Review queue">
        <thead><tr><th>Review</th><th>Author</th><th>Publication</th></tr></thead>
        <tbody>{rows.map(row => <tr key={row.url}>
          <th scope="row"><Link href={row.url}>{row.title}</Link></th>
          <td>{row.author}</td>
          <td>{row.approveUrl
            ? <button type="button" className="flint-button" disabled={pending}
                onClick={() => void approve(row.approveUrl!)}>Approve</button>
            : 'Published'}</td>
        </tr>)}</tbody>
      </table>
    </section>
  </>
}
