import { expect, it, vi } from 'vitest'
import { createMessages } from './messages'
it('merges same type, caps distinct messages at three and always expires at three seconds', () => {
  const close = vi.fn()
  const show = vi.fn(() => ({ close }))
  const messages = createMessages({
    info: show,
    success: show,
    warning: show,
    error: show,
    loading: show,
    normal: show,
  })
  messages.info('通知1')
  messages.info('通知2')
  messages.success('保存')
  messages.warning('提示')
  expect(close).not.toHaveBeenCalled()
  expect(show.mock.calls.map((call) => (call as unknown as [{ id: string }])[0].id)).toEqual([
    'xhsky-info',
    'xhsky-info',
    'xhsky-success',
    'xhsky-warning',
  ])
  messages.error({ content: '失败', duration: 0 })
  expect(close).toHaveBeenCalledTimes(1)
  expect(show).toHaveBeenLastCalledWith(
    expect.objectContaining({ id: 'xhsky-error', position: 'top', duration: 3000 }),
  )
})
