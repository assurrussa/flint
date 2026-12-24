import { Button, Card } from '@assurrussa/flint-react'

export default function Example() {
  return (
    <Card title="API status" description="Live webhook delivery health" actions={<Button variant="secondary">Inspect</Button>}>
      <p>99.98% of deliveries succeeded over the last 24 hours.</p>
    </Card>
  )
}
