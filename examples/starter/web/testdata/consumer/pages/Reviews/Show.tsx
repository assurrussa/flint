import { PageHeader, Panel, type PageProps } from '@assurrussa/flint-react'
import type { Detail } from '../reports'
import '../reports.css'

export default function ReviewDetail({ page, data }: PageProps<Detail>) {
  return <>
    <PageHeader title={page.title} back={page.back?.url ? { url: page.back.url, label: 'Back to reviews' } : undefined} />
    <Panel className="review-detail" title={data.title}>
      <p>{data.author} · {data.published ? 'Published' : 'Pending'}</p>
      <blockquote>{data.body}</blockquote>
    </Panel>
  </>
}
