import { onScopeDispose } from 'vue'

/** Replaced views release only their own subscription to a shared GET. */
export function useLatestRequest() {
  let controller: AbortController | undefined
  function cancel() {
    controller?.abort()
  }
  function start() {
    cancel()
    controller = new AbortController()
    return controller.signal
  }
  onScopeDispose(cancel)
  return { start, cancel }
}
export function isCancelled(error: unknown) {
  return error instanceof Error && error.name === 'AbortError'
}
