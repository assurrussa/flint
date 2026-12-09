import { panelURL } from './panelPath.ts'
import type { router as inertiaRouter } from '@inertiajs/core'

import { createProjectEditor, type ProjectAppearance } from './appearance.ts'
import { confirmAction } from './feedback.ts'
import { currentLocale, translate } from './locale.ts'

let editor: ReturnType<typeof createProjectEditor> | undefined
let unsubscribe: (() => void) | undefined

function warnBeforeUnload(event: BeforeUnloadEvent) {
  event.preventDefault()
  event.returnValue = true
}

export function settingsDraft(project: ProjectAppearance) {
  if (!editor) {
    const draft = createProjectEditor(project)
    editor = draft
    unsubscribe = draft.subscribe(() => {
      if (draft.getState().dirty) window.addEventListener('beforeunload', warnBeforeUnload)
      else window.removeEventListener('beforeunload', warnBeforeUnload)
    })
  }
  return editor
}

function discardDraft() {
  unsubscribe?.()
  unsubscribe = undefined
  window.removeEventListener('beforeunload', warnBeforeUnload)
  editor?.discard()
  editor = undefined
}

function inSettings(path: string) {
  return [
    '/settings', '/settings/interface', '/settings/appearance', '/settings/notifications',
    '/auth/account', '/settings/admin-invitations', '/settings/admin-invitations/recovery',
  ].some(section => path === panelURL(section))
}

export async function reloadSettingsDraft() {
  await confirmExit(() => window.location.reload(), 'Reload current settings')
}

async function confirmDiscard(label: string) {
  const draft = editor
  if (!draft?.getState().dirty) return true
  const source = window.location.href
  const language = currentLocale.getState().language
  const confirmed = await confirmAction({
    title: translate(language, 'Leave without applying appearance changes?'),
    confirmLabel: translate(language, label),
    danger: true,
  })
  if (!confirmed || draft !== editor || source !== window.location.href) return false
  discardDraft()
  return true
}

async function confirmExit(resume: () => void, label = 'Leave page') {
  if (!editor?.getState().dirty || await confirmDiscard(label)) resume()
}

export function installSettingsNavigation(router: Pick<typeof inertiaRouter, 'on' | 'reload' | 'visit'>) {
  window.addEventListener('flint:history-revalidate', event => {
    if (editor?.getState().dirty) {
      (event as CustomEvent<{ defer: (confirm: () => Promise<boolean>) => void }>).detail.defer(() => confirmDiscard('Leave page'))
    }
  })
  let pendingSaveOnExit = false
  router.on('before', event => {
    if (event.defaultPrevented) return
    const visit = event.detail.visit
    const { url, method, prefetch, replace } = visit
    const sameOrigin = url.origin === window.location.origin
    const base = panelURL()
    const panelDestination = sameOrigin && (base === '/' || url.pathname === base || url.pathname.startsWith(base + '/'))
    const destinationIsSettings = sameOrigin && inSettings(url.pathname)
    const sameSettingsForm = method === 'post' && url.origin === window.location.origin && (
      (window.location.pathname === panelURL('/settings/notifications') && url.pathname === panelURL('/settings/notifications/test')) ||
      (window.location.pathname === panelURL('/settings/admin-invitations') && url.pathname === panelURL('/settings/admin-invitations/resend'))
    )
    if (sameSettingsForm || destinationIsSettings === inSettings(window.location.pathname)) return
    if (prefetch) return false
    if (!panelDestination && method === 'get') {
      void confirmExit(() => {
        if (replace) window.location.replace(url.href)
        else window.location.assign(url.href)
      })
      return false
    }
    if (editor?.getState().dirty) {
      void confirmExit(() => router.visit(url, visit))
      return false
    }
  })
  document.addEventListener('click', event => {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    if (!editor?.getState().dirty || !(event.target instanceof Element)) return
    const link = event.target.closest<HTMLAnchorElement>('a[data-flint-exit]')
    if (!link) return
    event.preventDefault()
    void confirmExit(() => window.location.assign(link.href))
  })
  document.addEventListener('submit', event => {
    const form = event.target
    if (event.defaultPrevented || !editor?.getState().dirty || !(form instanceof HTMLFormElement) || !form.hasAttribute('data-flint-exit')) return
    event.preventDefault()
    void confirmExit(() => form.requestSubmit(event.submitter))
  })
  router.on('navigate', event => {
    if (!inSettings(new URL(event.detail.page.url, window.location.origin).pathname)) discardDraft()
  })
  window.addEventListener('pagehide', event => {
    if (!event.persisted) {
      discardDraft()
      return
    }
    pendingSaveOnExit = Boolean(editor?.getState().busy)
    if (!pendingSaveOnExit) editor?.discard()
  })
  window.addEventListener('pageshow', event => {
    if (!event.persisted || !inSettings(window.location.pathname)) return
    if (pendingSaveOnExit) {
      discardDraft()
      window.location.reload()
    } else {
      router.reload()
    }
  })
}
