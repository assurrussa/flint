import type { FailureDetails } from './contracts.ts'
import { mountFeedbackView } from './feedbackView.ts'
import type { IconDefinition } from './icons.ts'

export interface FeedbackRouter {
  on(event: 'start', callback: (event: { detail: { visit: { id: string; showProgress?: boolean; prefetch?: boolean } } }) => void): () => void
  on(event: 'finish', callback: (event: { detail: { visit: { id: string; showProgress?: boolean; prefetch?: boolean } } }) => void): () => void
  on(event: 'navigate', callback: () => void): () => void
}

export interface ConfirmationRequest {
  title: string
  message?: string
  confirmLabel: string
  cancelLabel?: string
  danger?: boolean
  /** Interaction that opened the dialog, if it did not receive focus. */
  trigger?: HTMLElement
}

export interface NotificationAction {
  label: string
  onSelect: () => void
}

export interface Notification extends FailureDetails {
  /** Assigned only to locally queued work. */
  operationId?: string
  type: 'success' | 'info' | 'warning' | 'error'
  title?: string
  message: string
  /** Optional inline action button (for example, Toast Undo). */
  action?: NotificationAction
}

export function readNotification(value: unknown): Notification | undefined {
  if (!value || typeof value !== 'object') return
  const { type, title, message } = value as Partial<Notification>
  if (type !== 'success' && type !== 'info' && type !== 'warning' && type !== 'error') return
  if (typeof title !== 'string' || !title.trim() || typeof message !== 'string' || !message.trim()) return
  return { type, title, message }
}

export function notifyServer(value: unknown, details?: FailureDetails): void {
  const notification = readNotification(value)
  if (notification) notify({ ...notification, requestId: details?.requestId, diagnostic: details?.diagnostic })
}

export interface FeedbackOptions {
  /** Custom confirmation provider. Close its view when the signal is aborted. */
  confirm?: false | ((request: ConfirmationRequest, signal: AbortSignal) => boolean | Promise<boolean>)
  /** Custom notification provider. Callers still render essential inline feedback. */
  notify?: false | ((notification: Notification) => void)
  /** Remove a queued notice previously sent to the custom notify provider. */
  dismissOperation?: (operationId: string) => void
}

export interface FlintMountOptions {
  feedback?: FeedbackOptions
  icons?: Record<string, IconDefinition>
}

let active: ReturnType<typeof install> | undefined

function ensureStandaloneFeedback() {
  if (active || typeof document === 'undefined' || !document.body) return active
  active = install({ on: () => () => {} }, message => message, {})
  return active
}

export function feedbackWithin(dialog: HTMLDialogElement) {
  return (active ?? ensureStandaloneFeedback())?.within(dialog)
}

export function hasConfirmationOverride() {
  return active?.customConfirmation === true
}

export function confirmAction(request: ConfirmationRequest): Promise<boolean> {
  return (active ?? ensureStandaloneFeedback())?.confirm(request) ?? Promise.resolve(false)
}

export function notify(notification: Notification): void {
  ;(active ?? ensureStandaloneFeedback())?.notify(notification)
}

export function dismissOperationNotice(id: string) {
  active?.dismissOperation(id)
}

export function beginProgress(): () => void {
  return active?.beginProgress() ?? (() => {})
}

export function installFeedback(router: FeedbackRouter, translate: (message: string) => string, options: FeedbackOptions = {}) {
  active?.dispose()
  const installed = install(router, translate, options)
  active = installed
  return () => {
    if (active !== installed) return
    installed.dispose()
    active = undefined
  }
}

function install(router: FeedbackRouter, translate: (message: string) => string, options: FeedbackOptions) {
  const view = mountFeedbackView(translate, options.notify === undefined)
  const ask = options.confirm ?? view.confirm
  const publish = options.notify ?? view.notify
  const dismiss = typeof options.notify === 'function' ? options.dismissOperation : undefined
  const queuedNotices = new Set<string>()

  function dismissOperation(id: string) {
    if (!dismiss) return view.dismissOperation(id)
    // Polling can return the same completed rows repeatedly, including jobs
    // queued in another session. Only withdraw notices this provider received.
    if (!queuedNotices.delete(id)) return
    try { dismiss(id) } catch { console.error('Flint notification provider failed.') }
  }

  let pending: AbortController | undefined
  let requests = 0
  let delay: ReturnType<typeof setTimeout> | undefined

  function track() {
    if (++requests === 1) delay = setTimeout(() => { view.progress.hidden = false }, 250)
    let ended = false
    return () => {
      if (ended) return
      ended = true
      if (--requests !== 0) return
      clearTimeout(delay)
      view.progress.hidden = true
    }
  }

  const visits = new Map<string, () => void>()
  const off = [
    router.on('start', ({ detail: { visit } }) => {
      if (!visit.showProgress || visit.prefetch) return
      pending?.abort()
      visits.set(visit.id, track())
    }),
    router.on('finish', ({ detail: { visit } }) => {
      visits.get(visit.id)?.()
      visits.delete(visit.id)
    }),
    router.on('navigate', () => {
      pending?.abort()
      view.clearSensitive()
    }),
  ]

  function resetPage() {
    pending?.abort()
    for (const id of queuedNotices) dismissOperation(id)
    view.clear()
  }
  let hasHiddenDiagnostics = false
  function hidePage() {
    resetPage()
    for (const details of Array.from(document.querySelectorAll<HTMLElement>('[data-flint-diagnostic]'))) {
      details.hidden = true
      hasHiddenDiagnostics = true
    }
  }
  function restorePage(event: PageTransitionEvent) {
    if (event.persisted && hasHiddenDiagnostics) window.location.reload()
  }
  window.addEventListener('pagehide', hidePage)
  window.addEventListener('pageshow', restorePage)

  return {
    within: view.within,
    dismissOperation,
    customConfirmation: options.confirm !== undefined,
    confirm(request: ConfirmationRequest): Promise<boolean> {
      if (!ask || pending) return Promise.resolve(false)
      const source = window.location.href
      const trigger = request.trigger ?? document.activeElement
      const controller = new AbortController()
      const { signal } = controller
      pending = controller

      return new Promise(resolve => {
        function finish(confirmed: boolean) {
          signal.removeEventListener('abort', cancel)
          if (pending === controller) pending = undefined
          resolve(confirmed === true && !signal.aborted && source === window.location.href && !!trigger?.isConnected)
        }
        function cancel() { finish(false) }
        signal.addEventListener('abort', cancel, { once: true })
        // Defer the invocation so provider exceptions use the same fail-closed path.
        Promise.resolve().then(() => !signal.aborted && ask(request, signal)).then(finish, cancel)
      })
    },
    notify(notification: Notification) {
      if (!publish) return
      if (dismiss && notification.operationId) {
        dismissOperation(notification.operationId)
        queuedNotices.add(notification.operationId)
      }
      // Feedback extensions must not turn a confirmed mutation into an unknown write.
      try { publish(notification) } catch { console.error('Flint notification provider failed.') }
    },
    beginProgress: track,
    dispose() {
      resetPage()
      for (const unsubscribe of off) unsubscribe()
      window.removeEventListener('pagehide', hidePage)
      window.removeEventListener('pageshow', restorePage)
      clearTimeout(delay)
      view.dispose()
    },
  }
}
