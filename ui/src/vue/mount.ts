import { createInertiaApp, router } from '@inertiajs/vue3'
import { createApp, h } from 'vue'
import type { DefineComponent } from 'vue'

import '../shared/style.css'
import '../shared/feedback.css'
import { clientPages } from '../shared/client.ts'
import type { FlintMountOptions } from '../shared/feedback.ts'

export function mountFlint(options: FlintMountOptions = {}) {
  const pages = clientPages<DefineComponent>(router, options, async () => {
    const { customPage } = await import('./CustomPage.ts')
    return component => customPage(component) as unknown as DefineComponent
  })
  if (!pages) return
  return createInertiaApp({
    progress: false,
    resolve: pages.resolve,
    setup({ el, App, props, plugin }) {
      pages.setup(props.initialPage.props, props.initialPage.flash?.notification)
      createApp({ render: () => h(App, props) }).use(plugin).mount(el)
    },
  })
}
