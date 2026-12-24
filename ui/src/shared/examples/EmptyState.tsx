import { Button, EmptyState } from '@assurrussa/flint-react'

export default function Example() {
  return (
    <EmptyState icon="package" title="No shipments yet" description="Create the first shipment to track delivery milestones.">
      <Button icon="plus">New shipment</Button>
    </EmptyState>
  )
}
