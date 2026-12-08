import { inject, onUnmounted, provide, type InjectionKey } from 'vue'
import { Message } from './messages'
import { confirmDiscard } from './discard'
interface Guard {
  dirty: () => boolean
  busy: () => boolean
}
const closeScope: InjectionKey<Set<Guard>> = Symbol('dialog-close-scope')

// Nested editors register with their nearest container, including teleported dialogs.
export function useCloseGuard(dirty: () => boolean, busy: () => boolean = () => false) {
  const parent = inject(closeScope, undefined)
  const guard = { dirty, busy }
  parent?.add(guard)
  onUnmounted(() => parent?.delete(guard))
  return (close: () => void) => {
    if (busy()) Message.warning('正在处理操作，请稍后再关闭')
    else confirmDiscard(dirty(), close)
  }
}
export function useCloseScope(dirty: () => boolean, busy: () => boolean) {
  const children = new Set<Guard>()
  const hasDirty = () => dirty() || [...children].some((child) => child.dirty())
  const isBusy = () => busy() || [...children].some((child) => child.busy())
  const requestClose = useCloseGuard(hasDirty, isBusy)
  provide(closeScope, children)
  return { requestClose, hasDirty, isBusy }
}
