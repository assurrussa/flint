import type { router as inertiaRouter } from '@inertiajs/core'

import { createProjectEditor, type ProjectAppearance } from './appearance.ts'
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
  return path === '/admin/settings' || path === '/admin/settings/interface' || path === '/admin/settings/appearance'
}

export function installSettingsNavigation(router: Pick<typeof inertiaRouter, 'on' | 'reload'>) {
  let pendingSaveOnExit = false
  // Native history can confirm a document exit. Inertia cannot cancel popstate.
  router.on('before', event => {
    if (event.defaultPrevented) return
    const { url, method, prefetch, replace } = event.detail.visit
    const destinationIsSettings = url.origin === window.location.origin && inSettings(url.pathname)
    if (destinationIsSettings === inSettings(window.location.pathname)) return
    if (prefetch) return false
    if (method === 'get') {
      if (replace) window.location.replace(url.href)
      else window.location.assign(url.href)
      return false
    }
    if (editor?.getState().dirty) {
      return window.confirm(translate(currentLocale.getState().language, 'Leave without applying appearance changes?'))
    }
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
