import { createApp, h, nextTick, ref, type App, type VNode } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import NotificationItemList from './NotificationItemList.vue'
import type { NotificationItem } from './notificationTypes'

let app: App | undefined
let host: HTMLDivElement | undefined
function mount(render: () => VNode) {
  host = document.createElement('div')
  app = createApp({ render })
  app.mount(host)
  return host
}
afterEach(() => {
  app?.unmount()
  host?.remove()
})

it.each(['primary', 'success', 'danger', 'warning', 'neutral'] as const)(
  '%s条目保留语义、文本转义、时间格式和原对象事件，不修改输入',
  (tone) => {
    const item: NotificationItem = Object.freeze({
      key: 'job:1',
      category: 'job',
      title: '<b>任务</b>',
      summary: '<img src=x onerror=alert(1)>',
      actor: '管理员',
      time: 'original-time',
      unread: true,
      tone,
    })
    const formatTime = vi.fn(() => '已格式化时间')
    const open = vi.fn()
    const node = mount(() =>
      h(NotificationItemList, {
        items: Object.freeze([item]),
        formatTime,
        onOpen: open,
      }),
    )
    const list = node.firstElementChild!
    expect(list.tagName).toBe('UL')
    expect(list.children).toHaveLength(1)
    expect(list.children[0]!.tagName).toBe('LI')
    const button = list.querySelector('button')!
    expect(button.type).toBe('button')
    expect(button.classList.contains(tone)).toBe(true)
    expect(button.classList.contains('unread')).toBe(true)
    expect(button.querySelector('.notification-title')!.textContent).toBe(item.title)
    expect(button.querySelector('.notification-summary')!.textContent).toBe(item.summary)
    expect(button.querySelector('b,img')).toBeNull()
    expect(button.querySelector('.notification-dot')!.getAttribute('aria-hidden')).toBe('true')
    expect(button.querySelector('.notification-meta')!.textContent).toBe('管理员 · 已格式化时间')
    expect(formatTime).toHaveBeenCalledWith('original-time')
    button.click()
    expect(open).toHaveBeenCalledTimes(1)
    expect(open.mock.calls[0]![0]).toBe(item)
    expect(item.unread).toBe(true)
  },
)

it('响应父层已读/条目替换，全量模式只切换列表class，无actor时不多出分隔符', async () => {
  const items = ref<NotificationItem[]>([
    {
      key: 'workflow:2',
      category: 'workflow',
      title: '审批结果',
      summary: '完成',
      time: 'time',
      unread: true,
      tone: 'success',
    },
  ])
  const full = ref(false)
  const node = mount(() =>
    h(NotificationItemList, { items: items.value, full: full.value, formatTime: () => '刚刚' }),
  )
  expect(node.querySelector('.notification-list-full')).toBeNull()
  expect(node.querySelector('.notification-meta')!.textContent?.trim()).toBe('刚刚')
  items.value[0]!.unread = false
  full.value = true
  await nextTick()
  expect(node.querySelector('.notification-list-full')).not.toBeNull()
  expect(node.querySelector('.notification-item.unread')).toBeNull()
  items.value = []
  await nextTick()
  expect(node.querySelectorAll('li')).toHaveLength(0)
  expect(node.querySelector('ul')!.textContent).toBe('')
})
