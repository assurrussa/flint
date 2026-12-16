import { createInertiaApp, router } from '@inertiajs/vue3'
import { createApp, h } from 'vue'
import type { DefineComponent } from 'vue'
import registry, { automaticPages } from 'virtual:flint-pages'

import '../shared/style.css'
import '../shared/feedback.css'
import type { ShellProps } from '../shared/contracts.ts'
import { installFeedback, notifyServer, type FlintMountOptions } from '../shared/feedback.ts'
import { initializeGuestDocument } from '../shared/guest.ts'
import { currentLocale, translate } from '../shared/locale.ts'
import { installNavigationBadges } from '../shared/navigationBadges.ts'
import { installSettingsNavigation } from '../shared/settingsDraft.ts'
import { customPage } from './CustomPage.ts'

const loaders = registry as Record<string, () => Promise<DefineComponent>>
const automatic = new Set(automaticPages)
const resolved = new Map<string, DefineComponent>()

export function mountFlint(options: FlintMountOptions = {}) {
  const root = typeof document === 'undefined' ? null : document.getElementById('app')
  if (root?.dataset.flintMounted) return
  if (root) root.dataset.flintMounted = '1'
  initializeGuestDocument()
  return createInertiaApp({
    progress: false,
    async resolve(name) {
      if (!Object.hasOwn(loaders, name)) throw new Error(`Unknown Flint page: ${name}`)
      const cached = resolved.get(name)
      if (cached) return cached
      const component = await loaders[name]!()
      const page = (automatic.has(name) ? customPage(component) : component) as unknown as DefineComponent
      resolved.set(name, page)
      return page
    },
    setup({ el, App, props, plugin }) {
      if (props.initialPage.component !== 'Flint/Guest') {
        if (props.initialPage.props.navigationBadges) installNavigationBadges(router)
        currentLocale.initialize(router, props.initialPage.props as ShellProps)
        installFeedback(router, message => translate(currentLocale.getState().language, message), options.feedback)
        notifyServer(props.initialPage.flash?.notification)
        installSettingsNavigation(router, props.initialPage.props)
      }
      createApp({ render: () => h(App, props) }).use(plugin).mount(el)
    },
  })
}
