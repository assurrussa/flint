import type { ComponentType } from 'react'

export { sources } from '../shared/exampleSources.ts'
export const previews = import.meta.glob<ComponentType>(['../shared/examples/*.tsx', '!../shared/examples/Button.tsx'], {
  eager: true, import: 'default',
})
