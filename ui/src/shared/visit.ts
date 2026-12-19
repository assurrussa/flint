import type { ReloadOptions } from '@inertiajs/core'

// Inertia starts an ordinary, uncached request synchronously. A host veto
// in inertia:before skips both onStart and onFinish.
export function visitStarted(send: (onStart: () => void) => void) {
  let started = false
  send(() => { started = true })
  return started
}

// The write is already committed. Only a fresh page can replace the old
// controls. An ignored async visit can still call onSuccess with stale props.
export function readAfterWrite(visit: (options: ReloadOptions) => void) {
  return new Promise<boolean>(resolve => {
    let updated = false
    const started = visitStarted(onStart => visit({
      onStart,
      headers: { 'Cache-Control': 'no-cache' },
      onBeforeUpdate: () => { updated = true },
      onSuccess: () => resolve(updated),
      onNetworkError: () => false,
      onHttpException: () => false,
      onCancel: () => resolve(false),
      onFinish: () => resolve(false),
    }))
    if (!started) resolve(false)
  }).catch(() => false)
}
