import { createInertiaApp } from '@inertiajs/vue3'
import { createApp, h } from 'vue'
import type { DefineComponent } from 'vue'

import '../shared/style.css'
import AppearancePage from './AppearancePage.vue'
import DashboardPage from './DashboardPage.vue'
import ErrorPage from './ErrorPage.vue'
import FormPage from './FormPage.vue'
import IndexPage from './IndexPage.vue'

export type { Field, FieldValue, VueFieldProps } from '../shared/contracts.ts'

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
      // The server chooses the page and sends its props through Inertia.
      return pages[name as keyof typeof pages] as unknown as DefineComponent
    },
    setup({ el, App, props, plugin }) {
      createApp({ render: () => h(App, props) }).use(plugin).mount(el)
    },
  })
}
