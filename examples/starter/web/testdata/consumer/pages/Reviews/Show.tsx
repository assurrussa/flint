import { Link } from '@inertiajs/react'
import type { PageProps } from '@assurrussa/flint-react'
import type { Detail } from '../reports'
import '../reports.css'

export default function ReviewDetail({ page, data }: PageProps<Detail>) {
  return <>
    {page.back?.url && <Link className="flint-link-back" href={page.back.url}>Back to reviews</Link>}
    <header className="flint-heading"><h1>{page.title}</h1></header>
    <article className="flint-panel flint-section review-detail">
      <h2>{data.title}</h2>
      <p>{data.author} · {data.published ? 'Published' : 'Pending'}</p>
      <blockquote>{data.body}</blockquote>
    </article>
  </>
}
