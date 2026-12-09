// A live signal is only a hint to check the authenticated receipt sooner.
// Keep a single pending hint and never log or trust its event payload.
export function receiptWake(pause: (signal: AbortSignal, ms: number) => Promise<void>) {
  let pending = false
  let waking: AbortController | undefined
  return {
    notify() {
      if (waking) waking.abort()
      else pending = true
    },
    async pause(signal: AbortSignal, ms: number) {
      signal.throwIfAborted()
      if (pending) { pending = false; return }
      const current = new AbortController()
      waking = current
      try {
        await pause(AbortSignal.any([signal, current.signal]), ms)
      } catch (error) {
        if (signal.aborted || !current.signal.aborted) throw error
      } finally {
        waking = undefined
      }
      signal.throwIfAborted()
    },
  }
}
