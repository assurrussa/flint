import { Badge, Stack } from '@assurrussa/flint-react'

export default function Example() {
  return (
    <Stack direction="horizontal" gap="sm" wrap>
      <Badge tone="info">Pending</Badge>
      <Badge tone="success">Published</Badge>
    </Stack>
  )
}
