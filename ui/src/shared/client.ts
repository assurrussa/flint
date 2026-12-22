import type { Router } from '@inertiajs/core'
import registry, { automaticPages, extensionMessages } from 'virtual:flint-pages'

import type { ShellProps } from './contracts.ts'
import type { FlintMountOptions } from './feedback.ts'
import { initializeGuestDocument } from './guest.ts'

const automatic = new Set(automaticPages)

// Inertia resolves the first component before setup. Load its panel services
// alongside it. Guest pages only need the private document and guest layout.
export function clientPages<T>(
  router: Router, options: FlintMountOptions, loadWrapper: () => Promise<(component: T) => T>,
) {
  const root = typeof document === 'undefined' ? null : document.getElementById('app')
  if (root?.dataset.flintMounted) return
  if (root) root.dataset.flintMounted = '1'
  initializeGuestDocument()

  const loaders = registry as Record<string, () => Promise<T>>
  const resolved = new Map<string, T>()
  let panel: typeof import('./boot.ts') | undefined
  return {
    async resolve(name: string) {
      if (!Object.hasOwn(loaders, name)) throw new Error('Unknown Flint page: ' + name)
      const cached = resolved.get(name)
      if (cached) return cached
      const services = name === 'Flint/Guest' ? undefined : panel ?? import('./boot.ts')
      const [component, wrap, boot] = await Promise.all([
        loaders[name]!(),
        automatic.has(name) ? loadWrapper() : undefined,
        services,
      ])
      if (boot && !panel) {
        const initialLanguage = typeof document !== 'undefined' ? document.documentElement?.lang : ''
        if (initialLanguage) await boot.ensureLocale(initialLanguage).catch(() => {})
      }
      panel = boot
      const page = wrap ? wrap(component) : component
      resolved.set(name, page)
      return page
    },
    setup(props: ShellProps & Record<string, unknown>, notification: unknown) {
      panel?.bootPanel(router, props, notification, options, extensionMessages)
    },
  }
}
