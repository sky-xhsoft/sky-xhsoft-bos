import { afterEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, type App } from 'vue'
import { Notification } from '@arco-design/web-vue'
import { useNotificationCards } from './useNotificationCards'
import type { NotificationFeed } from './notificationTypes'
vi.mock('@arco-design/web-vue', () => ({ Notification: { info: vi.fn(), clear: vi.fn() } }))
let app: App | undefined
let footer: HTMLElement | undefined
let card: HTMLElement | undefined
afterEach(() => {
  app?.unmount()
  app = undefined
  footer?.remove()
  card?.remove()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  vi.resetAllMocks()
})
function mount(isOpen: () => boolean) {
  let state!: ReturnType<typeof useNotificationCards>
  app = createApp(
    defineComponent({
      setup() {
        state = useNotificationCards(isOpen)
        return () => null
      },
    }),
  )
  app.mount(document.createElement('div'))
  return state
}
function feed(key: string): NotificationFeed {
  return {
    approval: [],
    workflow: [
      {
        key,
        category: 'workflow',
        title: key,
        summary: '内容',
        time: '',
        unread: true,
        tone: 'success',
      },
    ],
    job: [],
    unread: { approval: 0, workflow: 1, job: 0 },
  }
}
it('容器打开时仍记住seen但不弹卡；关闭后只提示新key，空首轮后使用单条标题', () => {
  let open = true
  const state = mount(() => open)
  state.announce(feed('seen'))
  open = false
  state.announce(feed('seen'))
  expect(Notification.info).not.toHaveBeenCalled()
  state.announce(feed('new'))
  expect(Notification.info).toHaveBeenCalledWith(
    expect.objectContaining({ title: 'new', content: '内容' }),
  )
  state.clear()
  expect(Notification.clear).toHaveBeenCalledTimes(1)
})
it('按底栏重定位并观察尺寸，下一卡断开旧observer，卸载移除事件和offset', () => {
  const observers: {
    callback: ResizeObserverCallback
    observe: ReturnType<typeof vi.fn>
    disconnect: ReturnType<typeof vi.fn>
  }[] = []
  vi.stubGlobal(
    'ResizeObserver',
    class {
      callback: ResizeObserverCallback
      observe = vi.fn()
      disconnect = vi.fn()
      constructor(callback: ResizeObserverCallback) {
        this.callback = callback
        observers.push(this)
      }
    },
  )
  footer = document.createElement('div')
  footer.className = 'reference-footer'
  document.body.append(footer)
  let top = window.innerHeight - 50
  vi.spyOn(footer, 'getBoundingClientRect').mockImplementation(() => new DOMRect(0, top, 300, 40))
  const state = mount(() => false)
  state.announce(feed('a'))
  expect(observers[0]!.observe).toHaveBeenCalledWith(footer)
  card = document.createElement('div')
  card.className = 'notification-card'
  document.body.append(card)
  top = window.innerHeight - 200
  window.dispatchEvent(new Event('scroll'))
  expect(document.documentElement.style.getPropertyValue('--notification-footer-offset')).toBe(
    '208px',
  )
  top = window.innerHeight - 300
  observers[0]!.callback([], {} as ResizeObserver)
  expect(document.documentElement.style.getPropertyValue('--notification-footer-offset')).toBe(
    '308px',
  )
  state.announce(feed('b'))
  expect(observers[0]!.disconnect).toHaveBeenCalledTimes(1)
  app!.unmount()
  app = undefined
  expect(observers[1]!.disconnect).toHaveBeenCalledTimes(1)
  window.dispatchEvent(new Event('resize'))
  expect(document.documentElement.style.getPropertyValue('--notification-footer-offset')).toBe('')
})
