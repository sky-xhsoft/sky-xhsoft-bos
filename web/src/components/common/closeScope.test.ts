import { createApp, h, nextTick, ref } from 'vue'
import { expect, it, vi } from 'vitest'
import { Modal } from '@arco-design/web-vue'
import { Message } from './messages'
import { useCloseGuard, useCloseScope } from './closeScope'
vi.mock('./messages', () => ({ Message: { warning: vi.fn() } }))
vi.mock('@arco-design/web-vue', () => ({ Modal: { confirm: vi.fn() } }))
it('checks nested teleported editors, blocks busy closure, retains drafts on cancel and unregisters removed editors', async () => {
  const dirty = ref(false),
    busy = ref(false),
    mounted = ref(true)
  const close = vi.fn()
  let requestClose!: (close: () => void) => void
  const Leaf = {
    setup() {
      useCloseGuard(
        () => dirty.value,
        () => busy.value,
      )
      return () => null
    },
  }
  const Nested = {
    setup() {
      useCloseScope(
        () => false,
        () => false,
      )
      return () => (mounted.value ? h(Leaf) : null)
    },
  }
  const app = createApp({
    setup() {
      requestClose = useCloseScope(
        () => false,
        () => false,
      ).requestClose
      return () => h(Nested)
    },
  })
  const node = document.createElement('div')
  app.mount(node)
  try {
    requestClose(close)
    expect(close).toHaveBeenCalledTimes(1)
    dirty.value = true
    busy.value = true
    requestClose(close)
    expect(Modal.confirm).not.toHaveBeenCalled()
    expect(Message.warning).toHaveBeenCalledWith('正在处理操作，请稍后再关闭')
    busy.value = false
    requestClose(close)
    expect(close).toHaveBeenCalledTimes(1)
    const confirm = vi.mocked(Modal.confirm).mock.calls[0]![0]
    expect(confirm.okButtonProps).toEqual({ status: 'danger' })
    // Cancel performs no mutation; the next close must still ask.
    requestClose(close)
    expect(Modal.confirm).toHaveBeenCalledTimes(2)
    confirm.onOk!()
    expect(close).toHaveBeenCalledTimes(2)
    mounted.value = false
    await nextTick()
    requestClose(close)
    expect(close).toHaveBeenCalledTimes(3)
    expect(Modal.confirm).toHaveBeenCalledTimes(2)
  } finally {
    app.unmount()
  }
})
