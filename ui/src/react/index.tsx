import { createInertiaApp } from '@inertiajs/react'
import type { ComponentType } from 'react'
import { createRoot } from 'react-dom/client'
import registry from 'virtual:flint-pages'

import '../shared/style.css'
import type { ShellProps } from '../shared/contracts.ts'
import { currentLocale } from '../shared/locale.ts'

export type { Field, FieldValue, ReactFieldProps, ShellProps, SlotProps } from '../shared/contracts.ts'
export { Shell } from './Shell.tsx'

const pages = registry as Record<string, ComponentType>

export function mountFlint() {
  return createInertiaApp({
    resolve(name) {
      if (!Object.hasOwn(pages, name)) throw new Error(`Unknown Flint page: ${name}`)
      return pages[name]!
    },
    setup({ el, App, props }) {
      currentLocale.receive(props.initialPage.props as ShellProps)
      createRoot(el).render(<App {...props} />)
    },
  })
}
