import { DescriptionList } from '@assurrussa/flint-react'

export default function Example() {
  return (
    <DescriptionList columns={2} items={[
      { label: 'Order ID', value: '#1042' },
      { label: 'Status', value: 'Paid' },
    ]} />
  )
}
