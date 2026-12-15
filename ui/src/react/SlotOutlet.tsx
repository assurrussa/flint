import type { ComponentType } from 'react'
import registry from 'virtual:flint-slots'

import type { SlotProps } from '../shared/contracts.ts'

const slots = registry as Record<string, ComponentType<SlotProps<unknown>> | undefined>

export function SlotOutlet({ entries, props }: { entries?: { id: string }[], props: SlotProps<unknown> }) {
  if (!entries?.length) return null
  return entries.map(({ id }) => {
    const Component = slots[id]
    return Component ? <Component key={id} {...props} data={props.slotProps?.[id]} /> : null
  })
}
