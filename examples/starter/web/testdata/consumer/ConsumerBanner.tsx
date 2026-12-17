import { Panel, type SlotProps } from '@assurrussa/flint-react'

interface BannerData {
  label: string
}

export default function ConsumerBanner({ data, resource, record, mode }: SlotProps<BannerData>) {
  const parts = [data?.label ?? 'Consumer slot']
  if (resource?.key) parts.push(`resource:${resource.key}`)
  if (record?.id) parts.push(`record:${record.id}`)
  if (mode) parts.push(`mode:${mode}`)
  return (
    <Panel padded={false}>
      <div data-consumer-slot={data?.label ?? 'slot'} style={{ padding: '0.5rem 0.75rem', marginBlock: '0.5rem' }}>
        <strong>{parts.join(' · ')}</strong>
      </div>
    </Panel>
  )
}
