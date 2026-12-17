import { csrfToken } from './csrf.ts'

interface GuestDocument {
  screen: 'login' | 'setup' | 'invitation' | 'security'
  language: string
  mode: string
  brand: string
  logo?: string
  logoLight?: string
  logoDark?: string
  labels: Record<string, string>
  view: GuestScreen
}
interface Field {
  name: string
  label: string
  hint?: string
  type?: 'text' | 'password' | 'email'
  auto?: string
  min?: number
  max?: number
  placeholder?: string
  value?: string
  concealed?: boolean
  choices?: { value: string; label: string }[]
}
interface Link { url: string; label: string; button?: boolean }
interface Form {
  action: string
  fields: Field[]
  hidden: Record<string, string>
  submit: string
  operation?: string
  variant?: string
  remember?: string
  forgot?: Link
}
interface GuestScreen {
  title: string
  summary?: string
  notice?: string
  message?: string
  info?: string
  provider?: Link
  forms: Form[]
  links: Link[]
  codes: string[]
  key?: string
  qr?: string
  manual?: Link
  utilities?: { english: string; russian: string; theme: string; themeLabel: string }
}

let page: GuestDocument | undefined

// These values belong to the current document, not the Inertia page object.
export function initializeGuestDocument() {
  const carrier = document.getElementById('flint-document-data')
  if (!carrier) return
  page = JSON.parse(carrier.textContent ?? '') as GuestDocument
  carrier.remove()
  const fragment = new URLSearchParams(location.hash.slice(1))
  const invitation = page.screen === 'invitation'
  const name = invitation ? 'proof' : 'token'
  const field = page.view.forms.flatMap(form => form.fields).find(field =>
    field.name === name && (invitation || field.auto === 'one-time-code'))
  const value = field && fragment.get(name)
  if (value) {
    // Remove the fragment before Inertia initializes page history.
    history.replaceState(history.state, '', location.pathname + location.search)
    if (invitation ? /^[a-f0-9]{64}$/.test(value) : value.length === 52) {
      field.value = value
      field.concealed = true
    }
  }
}

export function guestView() {
  if (!page) throw new Error('Missing Flint guest document')
  const doc = page
  const screen = doc.view
  const tokenCovered = screen.forms.some(form => form.fields.some(field => field.name === 'token' && field.concealed))
  return {
    screen, doc, t: (key: string) => doc.labels[key] ?? key, csrf: csrfToken(),
    manual: tokenCovered ? screen.manual : undefined,
    buttonClass: (form: Form) => form.variant ? `auth-button auth-button--${form.variant}` : 'auth-button',
  }
}

export const guestIcons: Record<string, string> = {
  language: 'M2 5h12M8 2v3m3 0c0 5-3 8-8 11m1-8c2 3 4 5 7 7m2 5 5-12 5 12m-8-4h6',
  light: 'M12 18a6 6 0 1 0 0-12 6 6 0 0 0 0 12ZM12 2v1m0 18v1M2 12h1m18 0h1M5 5l.7.7m12.6 12.6.7.7M5 19l.7-.7M18.3 5.7 19 5',
  dark: 'M20.8 14a9 9 0 1 1-10.9-10.8A9 9 0 0 0 20.8 14Z',
  system: 'M3 4h18v12H3zM8 20h8m-4-4v4',
  check: 'm5 12 5 5L19 7',
}
