import type { Router } from '@inertiajs/core'

import '../native/session-history.js'
import { confirmAction } from './feedback.ts'
import { currentLocale, translate } from './locale.ts'

interface DraftScope {
  keep(url: URL, method: string): boolean
  confirm(): Promise<boolean>
}

// A parent and a nested editor share one navigation prompt. Local dismissal
// of a child only applies to that child's draft.
type EditorRouter = Pick<Router, 'on' | 'visit'>
const guards = new WeakMap<EditorRouter, { count: number, release: () => void }>()

export function guardEditor(router: Pick<Router, 'on' | 'visit'>, scope?: DraftScope) {
  if (scope) return installGuard(router, scope)
  const guard = guards.get(router) ?? { count: 0, release: installGuard(router) }
  guards.set(router, guard)
  guard.count++
  return () => {
    if (--guard.count) return
    guards.delete(router)
    guard.release()
  }
}

export function confirmDiscard(trigger?: HTMLElement) {
  const { language } = currentLocale.getState()
  return confirmAction({
    title: translate(language, 'Discard unsaved changes?'),
    confirmLabel: translate(language, 'Discard changes'),
    cancelLabel: translate(language, 'Cancel'),
    danger: true,
    trigger,
  })
}

function installGuard(router: EditorRouter, scope?: DraftScope) {
  const listeners = new AbortController()
  const { signal } = listeners
  let resuming = false
  let approvedUnload = false

  async function confirm(trigger?: HTMLElement) {
    if (scope) return scope.confirm()
    const discard = await confirmDiscard(trigger)
    return discard && !signal.aborted
  }

  async function resume(visit: () => void, exit?: HTMLElement) {
    if (!await confirm(exit)) return
    resuming = true
    approvedUnload = !!exit
    try {
      visit()
    } finally {
      resuming = false
    }
  }

  const off = router.on('before', event => {
    if (event.defaultPrevented || resuming) return
    const visit = event.detail.visit
    if (visit.prefetch || scope?.keep(visit.url, visit.method)) return
    if (!scope && visit.headers['X-Flint-Form'] === '1') return
    // A partial refresh or Inertia's async reload keeps this editor mounted.
    if (visit.preserveState === true && visit.url.href === window.location.href &&
        (visit.only.length || (visit.async && visit.method === 'get'))) return
    void resume(() => router.visit(visit.url, visit))
    return false
  })

  window.addEventListener('flint:history-revalidate', event => {
    const { detail } = event as CustomEvent<{ destination?: string, defer: (confirm: () => Promise<boolean>) => void }>
    if (detail.destination && scope?.keep(new URL(detail.destination), 'get')) return
    detail.defer(async () => {
      if (!await confirm()) return false
      // Independent sessions revalidate history with a full document reload.
      approvedUnload = !detail.destination
      return true
    })
  }, { signal })

  window.addEventListener('beforeunload', event => {
    if (approvedUnload) {
      approvedUnload = false
      return
    }
    event.preventDefault()
    event.returnValue = true
  }, { signal })

  document.addEventListener('click', event => {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    const link = event.target instanceof Element && event.target.closest<HTMLAnchorElement>('a[data-flint-exit]')
    if (!link || (link.target && link.target !== '_self')) return
    event.preventDefault()
    void resume(() => window.location.assign(link.href), link)
  }, { signal })
  document.addEventListener('submit', event => {
    const form = event.target
    if (resuming || event.defaultPrevented || !(form instanceof HTMLFormElement) || !form.hasAttribute('data-flint-exit')) return
    event.preventDefault()
    void resume(() => form.requestSubmit(event.submitter), event.submitter ?? form)
  }, { signal })

  return () => {
    listeners.abort()
    off()
  }
}
