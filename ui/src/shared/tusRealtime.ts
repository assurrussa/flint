import type { TusLive } from './contracts.ts'
import type { csrfOperation } from './csrf.ts'

function sameOriginPath(base: URL, path: string) {
  if (typeof path !== 'string' || (!path.startsWith('/') && !/^https?:\/\//i.test(path)) ||
      path.startsWith('//') || path.includes('\\')) return
  try {
    const url = new URL(path, base)
    if (url.origin === base.origin && !url.username && !url.password && !url.hash) return url
  } catch { /* the authenticated poll remains available */ }
}

export function uploadHintURLs(base: URL, live: TusLive, authPath: string) {
  if (typeof live.key !== 'string' || !/^[A-Za-z0-9_-]{1,128}$/.test(live.key) ||
      typeof live.channel !== 'string' || !/^flint-upload\.[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(live.channel) ||
      live.authUrl !== authPath) return
  const auth = sameOriginPath(base, live.authUrl)
  const client = sameOriginPath(base, live.clientUrl)
  if (auth && !auth.search && client && client.pathname.endsWith('.js')) return { auth, client }
}

export function watchUploadHints(
  base: URL, live: TusLive, authPath: string, signal: AbortSignal, notify: () => void, authorize: typeof csrfOperation,
) {
  const urls = uploadHintURLs(base, live, authPath)
  if (!urls || signal.aborted) return () => {}
  const { auth, client } = urls
  const lifetime = new AbortController()
  const active = AbortSignal.any([signal, lifetime.signal])
  let disconnect: (() => void) | undefined

  async function authorizeChannel(socketId: string, channelName: string) {
    if (active.aborted || channelName !== 'private-' + live.channel) throw new Error('Invalid upload subscription.')
    const csrf = authorize(auth.href)
    const request = AbortSignal.any([active, AbortSignal.timeout(8_000)])
    const send = (headers: Record<string, string>) => fetch(auth, {
      method: 'POST', credentials: 'same-origin', redirect: 'error', signal: request,
      headers: { ...headers, Accept: 'application/json' },
      body: new URLSearchParams({ socket_id: socketId, channel_name: channelName }),
    })
    let response = await send(csrf.headers)
    const recovery = csrf.recover(response.status, name => response.headers.get(name), () => !request.aborted)
    if (recovery) response = await send(recovery)
    if (!response.ok) throw new Error('Upload subscription unavailable.')
    const token = await response.json() as { auth?: string }
    if (request.aborted || typeof token.auth !== 'string') throw new Error('Upload subscription expired.')
    return { auth: token.auth }
  }

  // The application serves its Echo connector using its own asset namespace.
  // Keeping that asset separate prevents a lazy chunk from reimporting the
  // unversioned Flint app entry and mounting Inertia a second time.
  void import(/* @vite-ignore */ client.href).then(({ connectUploadHints }) => {
    if (active.aborted || typeof connectUploadHints !== 'function') return
    const close = connectUploadHints({
      base, key: live.key, channel: live.channel, authorize: authorizeChannel,
      notify: () => { if (!active.aborted) notify() },
    })
    if (typeof close === 'function') disconnect = close
  }).catch(() => { /* receipt polling still works without this transport */ })

  return () => { lifetime.abort(); disconnect?.() }
}
