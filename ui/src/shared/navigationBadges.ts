import type { Router } from '@inertiajs/core'

let refresh: (() => void) | undefined

/** Request fresh, server-authorized badges without replacing the current form. */
export function refreshNavigationBadges() {
  refresh?.()
}

export function installNavigationBadges(router: Pick<Router, 'reload' | 'on'>) {
  const active = new Set<string>()
  let cancel: (() => void) | undefined
  let pending = false

  // A new visit takes priority over an in-flight badge reload.
  router.on('before', event => {
    if (!cancel || event.detail.visit.prefetch) return
    pending = false
    cancel()
  })

  // Track accepted visits, including our own. A partial reload for the old
  // query can otherwise arrive after a page/filter change on the same path.
  router.on('start', ({ detail: { visit } }) => {
    if (!visit.prefetch) active.add(visit.id)
  })
  router.on('finish', ({ detail: { visit } }) => {
    if (!active.delete(visit.id)) return
    if (visit.cancelled) pending = false
    if (pending && !active.size) {
      // Inertia emits finish before onFinish, and interrupts an old visit
      // immediately before starting its replacement.
      queueMicrotask(() => {
        if (pending && !active.size) refreshNavigationBadges()
      })
    }
  })

  refresh = () => {
    if (active.size) {
      pending = true
      return
    }
    pending = false
    router.reload({
      only: ['navigationBadges'],
      preserveErrors: true,
      showProgress: false,
      onCancelToken: token => { cancel = token.cancel },
      onBeforeUpdate: page => {
        // Preserve the current query and fragment on same-page responses.
        // Inertia 3.8 leaves preserveUrl set globally after a validation error.
        const { href, pathname, search, hash } = window.location
        if (new URL(page.url, href).pathname === pathname) page.url = pathname + search + hash
      },
      onHttpException: () => false,
      onNetworkError: () => false,
      onFinish: () => { cancel = undefined },
    })
  }
}
