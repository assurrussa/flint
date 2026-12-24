import type { ConfirmationRequest, Notification } from './feedback.ts'
import { icons } from './icons.ts'

const displayTime = 5_000
const titles = { success: 'Success', info: 'Information', warning: 'Warning', error: 'Error' } as const
const symbols = {
  success: 'M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0ZM8 12l2.5 2.5L16 9',
  info: 'M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0ZM12 11v6m0-10v.1',
  warning: 'M10.3 4.5 3 17a2 2 0 0 0 1.7 3h14.6a2 2 0 0 0 1.7-3L13.7 4.5a2 2 0 0 0-3.4 0ZM12 9v4m0 3v.2',
  error: 'M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0ZM9 9l6 6m0-6-6 6',
} as const

function element<K extends keyof HTMLElementTagNameMap>(tag: K, className?: string, text?: string) {
  const el = document.createElement(tag)
  if (className) el.className = className
  if (text) el.textContent = text
  return el
}

function icon(shape: string) {
  const namespace = 'http://www.w3.org/2000/svg'
  const svg = document.createElementNS(namespace, 'svg')
  const path = document.createElementNS(namespace, 'path')
  svg.setAttribute('viewBox', '0 0 24 24')
  svg.setAttribute('aria-hidden', 'true')
  svg.setAttribute('fill', 'none')
  svg.setAttribute('stroke', 'currentColor')
  svg.setAttribute('stroke-width', '1.75')
  svg.setAttribute('stroke-linejoin', 'round')
  svg.setAttribute('stroke-linecap', 'round')
  path.setAttribute('d', shape)
  svg.append(path)
  return svg
}

function closeButton(label: string) {
  const button = element('button', 'flint-icon-button flint-feedback-close')
  button.type = 'button'
  button.setAttribute('aria-label', label)
  button.append(icon(icons.close))
  return button
}

type Translate = (message: string) => string

function confirmActionView(request: ConfirmationRequest, signal: AbortSignal, t: Translate): Promise<boolean> {
  const initiator = request.trigger ?? document.activeElement
  const dialog = element('dialog', 'flint-confirm')
  const symbol = element('span', 'flint-confirm-icon')
  symbol.dataset.danger = String(!!request.danger)
  symbol.append(icon(request.danger ? symbols.warning : symbols.info))
  const close = closeButton(t('Close'))
  const title = element('h2', undefined, request.title)
  title.id = 'flint-confirm-title'
  dialog.setAttribute('aria-labelledby', title.id)
  dialog.append(symbol, close, title)

  if (request.message) {
    const description = element('p', undefined, request.message)
    description.id = 'flint-confirm-description'
    dialog.setAttribute('aria-describedby', description.id)
    dialog.append(description)
  }

  const controls = element('div', 'flint-confirm-controls')
  const cancel = element('button', 'flint-button flint-button-secondary', request.cancelLabel ?? t('Cancel'))
  const proceed = element('button', request.danger ? 'flint-button flint-confirm-danger' : 'flint-button', request.confirmLabel)
  cancel.type = proceed.type = 'button'
  cancel.autofocus = true
  controls.append(cancel, proceed)
  dialog.append(controls)

  return new Promise(resolve => {
    let settled = false
    function finish(confirmed: boolean) {
      if (settled) return
      settled = true
      signal.removeEventListener('abort', abort)
      if (dialog.open) dialog.close()
      dialog.remove()
      if (initiator instanceof HTMLElement && initiator.isConnected) initiator.focus({ preventScroll: true })
      resolve(confirmed)
    }
    function abort() { finish(false) }

    cancel.addEventListener('click', abort)
    close.addEventListener('click', abort)
    proceed.addEventListener('click', () => finish(true))
    dialog.addEventListener('cancel', event => {
      event.preventDefault()
      abort()
    })
    dialog.addEventListener('close', abort, { once: true })
    signal.addEventListener('abort', abort, { once: true })
    document.body.append(dialog)
    try {
      dialog.showModal()
      cancel.focus({ preventScroll: true })
    } catch {
      abort()
    }
  })
}

function technicalDetails(diagnostic: NonNullable<Notification['diagnostic']>, t: Translate) {
  const details = element('details', 'flint-technical-details')
  const list = element('dl')
  list.append(
    element('dt', undefined, t('Operation')), element('dd', undefined, diagnostic.operation),
    element('dt', undefined, t('Error code')), element('dd', undefined, diagnostic.code),
  )
  details.append(element('summary', undefined, t('Technical details')), list, element('p', undefined, diagnostic.reason))
  return details
}

export function mountFeedbackView(t: Translate, showCards: boolean) {
  const host = element('div', 'flint-feedback')
  const progress = element('div', 'flint-request-progress')
  progress.hidden = true
  progress.setAttribute('aria-hidden', 'true')
  host.append(progress)
  const cards = element('section', 'flint-notifications')
  const status = element('div', 'flint-sr-only')
  const alert = element('div', 'flint-sr-only')
  status.setAttribute('aria-live', 'polite')
  alert.setAttribute('aria-live', 'assertive')
  for (const announcer of [status, alert]) announcer.setAttribute('aria-relevant', 'additions')
  if (showCards) host.append(cards, status, alert)
  document.body.append(host)

  const notices = new Map<HTMLElement, { remove: () => void; sensitive: boolean }>()

  function dismissOperation(id: string) {
    for (const [card, notice] of notices) {
      if (card.dataset.operationId === id) notice.remove()
    }
  }

  function notify(notice: Notification) {
    cards.setAttribute('aria-label', t('Notifications'))
    const transient = notice.type === 'success' || notice.type === 'info'
    const title = notice.title ?? t(titles[notice.type])
    const card = element('article', 'flint-notification')
    card.dataset.type = notice.type
    if (notice.operationId) {
      dismissOperation(notice.operationId)
      card.dataset.operationId = notice.operationId
    }
    const symbol = element('span', 'flint-notification-icon')
    symbol.append(icon(symbols[notice.type]))
    const close = closeButton(t('Close notification'))
    card.append(symbol, element('strong', 'flint-notification-title', title), close)
    const content = element('div', 'flint-notification-content')
    content.append(element('p', undefined, notice.message))
    if (notice.action?.label && typeof notice.action.onSelect === 'function') {
      const actionWrap = element('div', 'flint-notification-actions')
      const actionBtn = element('button', 'flint-notification-action', notice.action.label)
      actionBtn.type = 'button'
      let handled = false
      actionBtn.addEventListener('click', () => {
        if (handled) return
        handled = true
        remove()
        void Promise.resolve().then(() => notice.action!.onSelect()).catch(() => {
          console.error('Flint notification action failed.')
        })
      })
      actionWrap.append(actionBtn)
      content.append(actionWrap)
    }
    if (notice.requestId) content.append(element('p', 'flint-notification-id', `${t('Request ID')} · ${notice.requestId}`))
    if (notice.diagnostic) content.append(technicalDetails(notice.diagnostic, t))
    card.append(content)

    const announcement = element('span', undefined, `${title}. ${notice.message}`)
    const announcer = notice.type === 'error' ? alert : status
    let timer: ReturnType<typeof setTimeout> | undefined
    let started = 0
    let remaining = displayTime
    let hovering = false
    let focused = false
    let previousFocus: HTMLElement | undefined

    function remove() {
      clearTimeout(timer)
      const restore = card.contains(document.activeElement)
      card.remove()
      announcement.remove()
      notices.delete(card)
      if (restore && previousFocus?.isConnected) previousFocus.focus({ preventScroll: true })
    }

    function updateTimer() {
      if (hovering || focused) {
        card.dataset.paused = 'true'
        if (timer === undefined) return
        clearTimeout(timer)
        timer = undefined
        remaining -= performance.now() - started
      } else {
        delete card.dataset.paused
        if (timer !== undefined) return
        started = performance.now()
        timer = setTimeout(remove, Math.max(0, remaining))
      }
    }

    close.addEventListener('click', remove)
    card.addEventListener('focusin', event => {
      if (event.relatedTarget instanceof HTMLElement && !card.contains(event.relatedTarget)) previousFocus = event.relatedTarget
      focused = true
      if (transient) updateTimer()
    })
    card.addEventListener('focusout', event => {
      focused = event.relatedTarget instanceof Node && card.contains(event.relatedTarget)
      if (transient) updateTimer()
    })
    if (transient) {
      const time = element('div', 'flint-notification-time')
      time.setAttribute('aria-hidden', 'true')
      time.style.setProperty('--flint-notification-duration', `${displayTime}ms`)
      card.append(time)
      card.addEventListener('pointerenter', () => { hovering = true; updateTimer() })
      card.addEventListener('pointerleave', () => { hovering = false; updateTimer() })
    }

    notices.set(card, { remove, sensitive: !!notice.diagnostic })
    cards.prepend(card)
    announcer.append(announcement)
    if (transient) updateTimer()
  }

  return {
    progress,
    // A native modal makes everything outside it inert, including live regions.
    within(dialog: HTMLDialogElement) {
      const previous = host.parentElement
      dialog.append(host)
      return () => {
        if (host.parentElement === dialog) {
          const owner = previous?.isConnected && previous.matches('dialog[open]') ? previous : document.body
          owner.append(host)
        }
      }
    },
    notify,
    dismissOperation,
    confirm: (request: ConfirmationRequest, signal: AbortSignal) => confirmActionView(request, signal, t),
    clear() {
      for (const { remove } of notices.values()) remove()
    },
    clearSensitive() {
      for (const { remove, sensitive } of notices.values()) if (sensitive) remove()
    },
    dispose: () => host.remove(),
  }
}
