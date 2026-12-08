import { expect, it, vi } from 'vitest'
import { Modal } from '@arco-design/web-vue'
import { confirmDiscard } from './discard'
vi.mock('@arco-design/web-vue', () => ({ Modal: { confirm: vi.fn() } }))
it('closes clean dialogs directly; dirty dialogs retain edits until explicit destructive confirmation', () => {
  const close = vi.fn()
  confirmDiscard(false, close)
  expect(close).toHaveBeenCalledTimes(1)
  confirmDiscard(true, close)
  expect(close).toHaveBeenCalledTimes(1)
  expect(Modal.confirm).toHaveBeenCalledWith(
    expect.objectContaining({
      okText: '放弃修改',
      cancelText: '继续编辑',
      okButtonProps: { status: 'danger' },
    }),
  )
  const options = vi.mocked(Modal.confirm).mock.calls[0]![0]
  options.onOk!()
  expect(close).toHaveBeenCalledTimes(2)
})
