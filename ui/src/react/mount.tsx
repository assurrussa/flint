import { createInertiaApp, router } from '@inertiajs/react'
import type { ComponentType } from 'react'
import { createRoot } from 'react-dom/client'

import '../shared/style.css'
import '../shared/feedback.css'
import { clientPages } from '../shared/client.ts'
import type { FlintMountOptions } from '../shared/feedback.ts'

export function mountFlint(options: FlintMountOptions = {}) {
  const pages = clientPages<ComponentType<any>>(router, options, async () => (await import('./CustomPage.tsx')).customPage)
  if (!pages) return
  return createInertiaApp({
    progress: false,
    resolve: pages.resolve,
    setup({ el, App, props }) {
      pages.setup(props.initialPage.props, props.initialPage.flash?.notification)
      createRoot(el).render(<App {...props} />)
    },
  })
}
