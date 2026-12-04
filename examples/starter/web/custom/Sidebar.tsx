import type { SlotProps } from '@assurrussa/flint-react'

export default function Sidebar({ data }: SlotProps) {
  return <aside data-testid="consumer-sidebar">{String(data?.label ?? '')}</aside>
}
