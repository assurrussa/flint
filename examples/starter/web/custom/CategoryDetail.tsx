import type { RecordDetailProps } from '@assurrussa/flint-react'

export default function CategoryDetail({ id, values }: RecordDetailProps) {
  return <article data-testid="consumer-category-detail" data-record-id={id}>
    <strong>{values.name}</strong>
    <p>{values.description}</p>
  </article>
}
