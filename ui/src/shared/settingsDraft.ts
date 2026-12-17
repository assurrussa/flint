import { panelURL } from './panelPath.ts'
import type { router as inertiaRouter } from '@inertiajs/core'

import { createProjectEditor, type ProjectAppearance } from './appearance.ts'
import { confirmAction } from './feedback.ts'
import { currentLocale, translate } from './locale.ts'
import type { ShellProps } from './contracts.ts'
import { confirmDiscard as confirmFormDiscard, guardEditor } from './editorGuard.ts'

let editor: ReturnType<typeof createProjectEditor> | undefined
let unsubscribe: (() => void) | undefined

let startGuard: (() => () => void) | undefined
let releaseGuard: (() => void) | undefined
const changedForms = new Set<HTMLFormElement>()

function updateGuard() {
  if (changedForms.size || editor?.getState().dirty) releaseGuard ??= startGuard?.()
  else stopGuard()
}

// Only mount on native profile and branding forms. Credentials, CSRF fields
// and file contents are never copied into the draft, history or storage.
export function guardAccountForm(form: HTMLFormElement | null) {
  if (!form) return
  const snapshot = () => JSON.stringify(Array.from(form.elements, control => {
    if (control instanceof HTMLInputElement) {
      if (control.type === 'hidden' || control.type === 'password') return
      if (control.type === 'file') return control.files?.length
      if (control.type === 'checkbox' || control.type === 'radio') return control.checked
      return control.value
    }
    if (control instanceof HTMLSelectElement || control instanceof HTMLTextAreaElement) return control.value
  }))
  const initial = snapshot()
  function track() {
    if (initial === snapshot()) changedForms.delete(form!)
    else changedForms.add(form!)
    updateGuard()
  }
  function submit(event: SubmitEvent) {
    if (event.defaultPrevented) return
    changedForms.delete(form!)
    updateGuard()
    queueMicrotask(() => { if (event.defaultPrevented && form?.isConnected) track() })
  }
  form.addEventListener('input', track)
  form.addEventListener('change', track)
  form.addEventListener('submit', submit)
  return () => {
    form.removeEventListener('input', track)
    form.removeEventListener('change', track)
    form.removeEventListener('submit', submit)
    changedForms.delete(form)
    updateGuard()
  }
}

function stopGuard() {
  releaseGuard?.()
  releaseGuard = undefined
}

export function settingsDraft(project: ProjectAppearance) {
  if (!editor) {
    const draft = createProjectEditor(project)
    editor = draft
    unsubscribe = draft.subscribe(updateGuard)
  }
  return editor
}

function discardDraft() {
  unsubscribe?.()
  unsubscribe = undefined
  editor?.discard()
  editor = undefined
  updateGuard()
}

export async function reloadSettingsDraft() {
  await confirmExit(() => window.location.reload(), 'Reload current settings')
}

async function confirmDiscard(label: string) {
  if (changedForms.size) return confirmFormDiscard()
  const draft = editor
  if (!draft?.getState().dirty) return true
  const source = window.location.href
  const language = currentLocale.getState().language
  const confirmed = await confirmAction({
    title: translate(language, 'Leave without applying appearance changes?'),
    confirmLabel: translate(language, label),
    danger: true,
  })
  // A host can still cancel the resumed visit or the request can fail.
  // Keep the mounted editor and its guard until the page actually changes.
  return confirmed && draft === editor && source === window.location.href
}

async function confirmExit(resume: () => void, label = 'Leave page') {
  if (changedForms.size || editor?.getState().dirty) {
    if (!await confirmDiscard(label)) return
    // This path is specific to native document changes. Avoid a second
    // beforeunload dialog without detaching the mounted editor.
    changedForms.clear()
    editor?.discard()
    updateGuard()
  }
  resume()
}

type PageProps = ShellProps & Record<string, unknown>

function localPaths(urls: (string | undefined)[]) {
  const paths = new Set<string>()
  for (const value of urls) {
    if (!value) continue
    const url = new URL(value, window.location.origin)
    if (url.origin === window.location.origin) paths.add(url.pathname)
  }
  return paths
}

export function installSettingsNavigation(router: Pick<typeof inertiaRouter, 'on' | 'reload' | 'visit'>, initial: PageProps) {
  let paths = new Set<string>()
  let formActions = new Set<string>()
  function receive(props: PageProps, path: string) {
    formActions = localPaths(props.settingsFormActions ?? [])
    if (props.settingsItems) {
      const hub = props.profile?.settingsUrl ?? props.navigation?.find(item => item.id === 'flint.settings')?.url
      const links = props.settingsItems.filter(item => item.group !== 'security' || item.settingsPage)
      paths = localPaths([path, hub, props.profile?.accountUrl, props.profile?.securityUrl, ...links.map(item => item.url)])
    } else if (!paths.has(path)) {
      paths.clear()
      discardDraft()
    }
  }
  receive(initial, window.location.pathname)
  startGuard = () => {
    // Standalone ProjectAppearance has no settings hub or settingsItems.
    paths.add(window.location.pathname)
    return guardEditor(router, {
      keep: (url, method) => !changedForms.size && url.origin === window.location.origin &&
        (paths.has(url.pathname) || (method === 'post' && formActions.has(url.pathname))),
      confirm: () => confirmDiscard('Leave page'),
    })
  }
  let pendingSaveOnExit = false
  router.on('before', event => {
    if (event.defaultPrevented || changedForms.size) return
    const visit = event.detail.visit
    const { url, method, prefetch, replace } = visit
    const sameOrigin = url.origin === window.location.origin
    const base = panelURL()
    const panelDestination = sameOrigin && (base === '/' || url.pathname === base || url.pathname.startsWith(base + '/'))
    const destinationIsSettings = sameOrigin && paths.has(url.pathname)
    const sameSettingsForm = method === 'post' && sameOrigin && formActions.has(url.pathname)
    if (sameSettingsForm || destinationIsSettings === paths.has(window.location.pathname)) return
    if (prefetch) return false
    if (!panelDestination && method === 'get') {
      void confirmExit(() => {
        if (replace) window.location.replace(url.href)
        else window.location.assign(url.href)
      })
      return false
    }
  })
  function receivePage({ props, url }: { props: PageProps, url: string }) {
    receive(props, new URL(url, window.location.origin).pathname)
  }
  router.on('navigate', event => receivePage(event.detail.page))
  // Inertia skips navigate for a successful replacement of a history entry.
  router.on('success', event => receivePage(event.detail.page))
  window.addEventListener('pagehide', event => {
    if (!event.persisted) {
      discardDraft()
      return
    }
    pendingSaveOnExit = Boolean(editor?.getState().busy)
    if (!pendingSaveOnExit) editor?.discard()
  })
  window.addEventListener('pageshow', event => {
    if (!event.persisted || !paths.has(window.location.pathname)) return
    if (pendingSaveOnExit) {
      discardDraft()
      window.location.reload()
    } else {
      router.reload()
    }
  })
}
