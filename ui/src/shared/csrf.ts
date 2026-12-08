import { panelURL } from './panelPath.ts'
type RequestHeaders = Record<string, string>
type ReadHeader = (name: string) => string | null | undefined

// Laravel host sessions use a marked 403, distinct from a policy refusal.
export function laravelCSRFRejected(status: number, header: ReadHeader) {
  return status === 403 && header('X-CSRF-Error') === 'token-mismatch'
}

function meta(name: string) {
  return typeof document === 'undefined'
    ? null
    : document.querySelector<HTMLMetaElement>(`meta[name="${name}"]`)
}

export function csrfToken() {
  return meta('csrf-token')?.content ?? ''
}

function isAdminPath(path: string) {
  return path === panelURL('/') || path.startsWith(panelURL('') + '/')
}

function isReturnDocument(path: string) {
  return path === panelURL('/auth/account') || (isAdminPath(path) &&
    !/^(?:auth|api|login|logout|setup|broadcasting|assets)(?:\/|$)/.test(path.slice(panelURL('').length + 1)))
}

function safeHash(hash: string) {
  return /^#[a-zA-Z0-9_.~-]{1,128}$/.test(hash) ? hash : ''
}

function returnTo(source: URL): string {
  if (source.pathname !== panelURL('/login')) {
    return isReturnDocument(source.pathname) ? source.pathname + source.search + safeHash(source.hash) : ''
  }

  const previous = source.searchParams.getAll('return_to')
  const target = previous[0]
  if (previous.length !== 1 || !target?.startsWith('/') || target.startsWith('//') || /[\\\r\n\t]/.test(target)) return ''
  try {
    const url = new URL(target, source)
    if (url.origin === source.origin && isReturnDocument(url.pathname)) {
      return target.split('#', 1)[0]! + safeHash(url.hash)
    }
  } catch {
    // The server still validates whether this is a registered return document.
  }
  return ''
}

export function csrfSignInURL(source: URL) {
  const target = returnTo(source)
  return target ? panelURL('/login') + '?' + new URLSearchParams({ return_to: target }) : panelURL('/login')
}

function adminDocument(action: string) {
  if (typeof window === 'undefined') return
  try {
    const source = new URL(window.location.href)
    const target = new URL(action, source)
    if (target.origin === source.origin && isAdminPath(target.pathname) && isAdminPath(source.pathname)) return source
  } catch {
    // An invalid or unresolvable action cannot acquire retry credentials.
  }
}

export function csrfOperation(url: string, method = 'POST') {
  const token = csrfToken()
  const binding = meta('flint-session-binding')?.content
  const safe = ['GET', 'HEAD', 'OPTIONS'].includes(method.toUpperCase())
  const source = binding && !safe ? adminDocument(url) : undefined
  const headers: RequestHeaders = { 'X-CSRF-TOKEN': token }
  if (source && binding) {
    headers['X-Flint-Session-Binding'] = binding
    headers['X-Requested-With'] = 'XMLHttpRequest'
  }
  let retried = false
  let redirected = false

  function recover(status: number, header: ReadHeader, active = () => true): RequestHeaders | undefined {
    if ((status !== 419 && status !== 401) || !source || redirected || !active() || window.location.href !== source.href ||
        meta('flint-session-binding')?.content !== binding) return

    const recovery = header('X-Flint-CSRF-Recovery')
    if (recovery === 'session-changed') {
      redirected = true
      window.location.assign(csrfSignInURL(source))
      return
    }
    if (status !== 419 || retried || recovery !== 'same-session' || header('X-Flint-CSRF-Mismatch') !== '1') return
    const refreshed = header('X-Flint-CSRF-Token')
    if (!refreshed || refreshed === token) return

    retried = true
    const currentToken = meta('csrf-token')
    if (currentToken?.content === token) currentToken.content = refreshed
    return { ...headers, 'X-CSRF-TOKEN': refreshed }
  }

  return { headers, recover }
}
