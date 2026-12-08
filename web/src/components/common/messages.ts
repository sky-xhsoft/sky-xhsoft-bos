import {
  Message as ArcoMessage,
  type MessageConfig,
  type MessageReturn,
} from '@arco-design/web-vue'
type Kind = 'info' | 'success' | 'warning' | 'error' | 'loading' | 'normal'
// A stable id replaces messages of the same type; the oldest distinct type yields at three.
export function createMessages(driver: Pick<typeof ArcoMessage, Kind>) {
  const active = new Map<Kind, MessageReturn>()
  function show(kind: Kind, value: string | MessageConfig) {
    const config = typeof value === 'string' ? { content: value } : value
    if (!active.has(kind) && active.size === 3) {
      const oldest = active.keys().next().value!
      active.get(oldest)?.close()
      active.delete(oldest)
    }
    const result = driver[kind]({
      ...config,
      id: 'xhsky-' + kind,
      position: 'top',
      duration: 3000,
      onClose: (id) => {
        active.delete(kind)
        config.onClose?.(id)
      },
    })
    active.set(kind, result)
    return result
  }
  return Object.fromEntries(
    (['info', 'success', 'warning', 'error', 'loading', 'normal'] as Kind[]).map((kind) => [
      kind,
      (value: string | MessageConfig) => show(kind, value),
    ]),
  ) as Record<Kind, (value: string | MessageConfig) => MessageReturn>
}
export const Message = createMessages(ArcoMessage)
