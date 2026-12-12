import { refreshNavigationBadges, type SlotProps } from '@assurrussa/flint-react'

export default function Sidebar({ data, navigationBadges }: SlotProps) {
  return <aside>
    <span data-testid="consumer-sidebar">{String(data?.label ?? '')}</span>
    <button type="button" onClick={refreshNavigationBadges}>
      Refresh products ({navigationBadges?.['flint.resource.demo-products']?.count ?? 0})
    </button>
  </aside>
}
