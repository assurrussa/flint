import { type ActionDescriptor, type PageProps } from '@assurrussa/flint-react'
import ActionDesk from '../ActionDesk'
import type { DeskData } from './actionDesk'

export default function OrderDesk({ page, data, locale }: PageProps<DeskData<ActionDescriptor>>) {
  return <ActionDesk title={page.title} locale={locale} data={data} tickets={false} />
}
