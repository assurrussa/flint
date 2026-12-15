import type { ComponentType } from 'react'

import { pageShell, type PageProps } from '../shared/page.ts'
import { Shell } from './Shell.tsx'

export function customPage(Content: ComponentType<PageProps<unknown>>) {
  return function CustomPage(props: PageProps<unknown>) {
    return <Shell {...pageShell(props)}><Content {...props} /></Shell>
  }
}
