import { afterEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, nextTick, ref, type App } from 'vue'
import { api } from '../../api'
import { useNotificationFeed } from './useNotificationFeed'
import type { NotificationFeed } from './notificationTypes'
vi.mock('../../api', () => ({ api: vi.fn() }))
let app: App | undefined
afterEach(() => {
  app?.unmount()
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.resetAllMocks()
})
function mount(all = false) {
  let state!: ReturnType<typeof useNotificationFeed>
  const announce = vi.fn()
  app = createApp(
    defineComponent({
      setup() {
        state = useNotificationFeed(ref(all), announce)
        return () => null
      },
    }),
  )
  app.mount(document.createElement('div'))
  return { state, announce }
}
function feed(): NotificationFeed {
  return {
    approval: [],
    workflow: [],
    job: [
      {
        key: 'job:1',
        category: 'job',
        title: '任务',
        summary: '完成',
        time: '',
        unread: true,
        tone: 'success',
      },
    ],
    unread: { approval: 0, workflow: 0, job: 1 },
  }
}
it('迟到的成功响应在卸载后不替换feed、不播卡片、不再安排timer或响应外部事件', async () => {
  vi.useFakeTimers()
  vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
  let resolve!: (v: NotificationFeed) => void
  vi.mocked(api).mockImplementation(() => new Promise((done) => (resolve = done)))
  const { state, announce } = mount()
  expect(api).toHaveBeenCalledTimes(1)
  app!.unmount()
  app = undefined
  resolve(feed())
  await nextTick()
  await vi.advanceTimersByTimeAsync(0)
  expect(state.feed.value.job).toEqual([])
  expect(announce).not.toHaveBeenCalled()
  window.dispatchEvent(new Event('xhsky-workflow-changed'))
  document.dispatchEvent(new Event('visibilitychange'))
  await vi.advanceTimersByTimeAsync(3600000)
  expect(api).toHaveBeenCalledTimes(1)
})
it('相同key重复标读仅扣一次，失败不改未读；全部标读沿用全量limit', async () => {
  vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
  vi.mocked(api).mockImplementation(async (p) => (p === '/me/notifications/read' ? {} : feed()))
  const { state } = mount(true)
  await vi.waitFor(() => expect(state.unread.value).toBe(1))
  expect(api).toHaveBeenCalledWith('/me/notifications?limit=200')
  await state.markRead([])
  expect(api).toHaveBeenCalledTimes(1)
  vi.mocked(api).mockRejectedValueOnce(Error('未标读'))
  await expect(state.markRead(['job:1'])).rejects.toThrow('未标读')
  expect(state.unread.value).toBe(1)
  await state.markRead(['job:1'])
  await state.markRead(['job:1'])
  expect(state.unread.value).toBe(0)
  expect(state.feed.value.job[0]!.unread).toBe(false)
  await state.markAll()
  expect(api).toHaveBeenCalledWith('/me/notifications/read', 'POST', { all: true })
  expect(vi.mocked(api).mock.calls.at(-1)).toEqual(['/me/notifications?limit=200'])
})
