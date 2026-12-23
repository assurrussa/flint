import { Card, Columns } from '@assurrussa/flint-react'

export default function Example() {
  return (
    <Columns cols={2} gap="md">
      <Card title="Revenue"><p>$42,800</p></Card>
      <Card title="Orders"><p>184</p></Card>
    </Columns>
  )
}
