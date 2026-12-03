import { createInertiaApp } from '@inertiajs/react'
import { createRoot } from 'react-dom/client'

import '../shared/style.css'
import { AppearancePage } from './AppearancePage.tsx'
import { DashboardPage } from './DashboardPage.tsx'
import { FormPage } from './FormPage.tsx'
import { IndexPage } from './IndexPage.tsx'
import { ErrorPage } from './Shell.tsx'

export type { Field, FieldValue, ReactFieldProps } from '../shared/contracts.ts'

const pages = {
  'Flint/Dashboard': DashboardPage,
  'Flint/Settings/Appearance': AppearancePage,
  'Flint/Resources/Form': FormPage,
  'Flint/Resources/Index': IndexPage,
  'Flint/Error': ErrorPage,
}

export function mountFlint() {
  return createInertiaApp({
    resolve(name) {
      if (!Object.hasOwn(pages, name)) throw new Error(`Unknown Flint page: ${name}`)
      return pages[name as keyof typeof pages]
    },
    setup({ el, App, props }) {
      createRoot(el).render(<App {...props} />)
    },
  })
}
