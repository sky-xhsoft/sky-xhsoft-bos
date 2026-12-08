import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, nextTick, type App } from 'vue'
import NotificationCenter from './NotificationCenter.vue'
import { applyOptions, resetOptions, userOptions } from './options'
import { api } from '../../api'
vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('@arco-design/web-vue', () => ({ Notification: { info: vi.fn(), clear: vi.fn() } }))
vi.mock('@arco-design/web-vue/es/icon', () => ({ IconNotification: {} }))
import { Notification } from '@arco-design/web-vue'
let app: App | undefined
let node: HTMLDivElement | undefined
let hidden = false
const empty = { approval: [], workflow: [], job: [], unread: { approval: 0, workflow: 0, job: 0 } }
async function flush() {
  await nextTick()
  await vi.advanceTimersByTimeAsync(0)
}
async function mount(refresh = '60') {
  vi.useFakeTimers()
  vi.spyOn(document, 'hidden', 'get').mockImplementation(() => hidden)
  applyOptions({ definitions: [], values: { REFTIME: refresh }, sources: {}, version: 1 })
  const silent = defineComponent({ setup: () => () => null })
  node = document.createElement('div')
  document.body.append(node)
  app = createApp(NotificationCenter)
  for (const tag of [
    'a-trigger',
    'a-modal',
    'a-badge',
    'a-button',
    'a-tabs',
    'a-tab-pane',
    'a-alert',
    'a-empty',
  ])
    app.component(tag, silent)
  app.mount(node)
  await flush()
}
afterEach(() => {
  app?.unmount()
  node?.remove()
  app = undefined
  hidden = false
  resetOptions()
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.mocked(api).mockReset()
  vi.mocked(Notification.info).mockReset()
})
describe('消息中心轮询', () => {
  it('慢请求不重叠，改刷新间隔只保留一个timer，隐藏暂停、恢复立即请求、卸载停止', async () => {
    let resolve: (value: unknown) => void = () => {}
    vi.mocked(api).mockImplementation(
      () =>
        new Promise((done) => {
          resolve = done
        }),
    )
    await mount()
    expect(api).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(600000)
    expect(api).toHaveBeenCalledTimes(1)
    userOptions.values.REFTIME = '120'
    await flush()
    expect(api).toHaveBeenCalledTimes(1)
    vi.mocked(api).mockResolvedValue(empty)
    resolve(empty)
    await flush()
    await vi.advanceTimersByTimeAsync(119999)
    expect(api).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(api).toHaveBeenCalledTimes(2)
    hidden = true
    document.dispatchEvent(new Event('visibilitychange'))
    await vi.advanceTimersByTimeAsync(600000)
    expect(api).toHaveBeenCalledTimes(2)
    hidden = false
    document.dispatchEvent(new Event('visibilitychange'))
    await flush()
    expect(api).toHaveBeenCalledTimes(3)
    app?.unmount()
    app = undefined
    await vi.advanceTimersByTimeAsync(600000)
    expect(api).toHaveBeenCalledTimes(3)
  })
  it('失败退避，成功后恢复正常间隔', async () => {
    vi.mocked(api).mockRejectedValue(new Error('down'))
    await mount('60')
    expect(api).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(60000)
    expect(api).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(60000)
    expect(api).toHaveBeenCalledTimes(2)
    vi.mocked(api).mockResolvedValue(empty)
    await vi.advanceTimersByTimeAsync(240000)
    expect(api).toHaveBeenCalledTimes(3)
    await vi.advanceTimersByTimeAsync(60000)
    expect(api).toHaveBeenCalledTimes(4)
  })
  it('登录时未读合并成一张卡片，之后只提示新消息，已提示的不再重复', async () => {
    const item = (key: string, unread = true) => ({
      key,
      category: 'workflow',
      title: '报价单 ' + key,
      summary: '审批已通过',
      time: '2026-11-14T10:00:00Z',
      unread,
      tone: 'success',
    })
    vi.mocked(api).mockResolvedValue({ ...empty, workflow: [item('notice:1'), item('notice:2')] })
    await mount('60')
    expect(Notification.info).toHaveBeenCalledTimes(1)
    expect(vi.mocked(Notification.info).mock.calls[0]![0]).toMatchObject({
      title: '您有 2 条未读消息',
      position: 'bottomRight',
      class: 'notification-card',
    })
    vi.mocked(api).mockResolvedValue({
      ...empty,
      workflow: [item('notice:3'), item('notice:1'), item('notice:2')],
    })
    await vi.advanceTimersByTimeAsync(60000)
    expect(Notification.info).toHaveBeenCalledTimes(2)
    expect(vi.mocked(Notification.info).mock.calls[1]![0]).toMatchObject({
      title: '报价单 notice:3',
      content: '审批已通过',
    })
    await vi.advanceTimersByTimeAsync(60000)
    expect(Notification.info).toHaveBeenCalledTimes(2)
  })
  it('按可见底栏位置预留空间，卸载时清除偏移', async () => {
    const footer = document.createElement('div')
    footer.className = 'list-footer'
    document.body.append(footer)
    vi.spyOn(footer, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 640, 400, 40))
    vi.mocked(api).mockResolvedValue({
      ...empty,
      workflow: [{ key: 'offset:1', category: 'workflow', unread: true }],
    })
    try {
      await mount()
      expect(document.documentElement.style.getPropertyValue('--notification-footer-offset')).toBe(
        `${Math.max(128, window.innerHeight - 640 + 8)}px`,
      )
      app?.unmount()
      app = undefined
      expect(document.documentElement.style.getPropertyValue('--notification-footer-offset')).toBe(
        '',
      )
    } finally {
      footer.remove()
    }
  })
})
