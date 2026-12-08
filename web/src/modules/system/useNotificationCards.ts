import { onMounted, onUnmounted } from 'vue'
import { Notification } from '@arco-design/web-vue'
import { feedTabs } from './notificationTabs'
import type { NotificationFeed as Feed } from './notificationTypes'
export function useNotificationCards(isOpen: () => boolean) {
  const seen = new Set<string>()
  let first = true
  let cardResize: ResizeObserver | undefined
  /** A list footer can sit halfway down a short page, not just at the viewport bottom. */
  function positionCards() {
    const footers = [
      ...document.querySelectorAll<HTMLElement>(
        '.list-subtotal, .list-footer, .reference-pagination, .reference-footer',
      ),
    ]
    const tops = footers
      .map((el) => el.getBoundingClientRect())
      .filter((rect) => rect.height > 0 && rect.top > 0 && rect.top < window.innerHeight)
      .map((rect) => rect.top)
    const offset = Math.max(128, window.innerHeight - Math.min(window.innerHeight, ...tops) + 8)
    document.documentElement.style.setProperty('--notification-footer-offset', `${offset}px`)
    return footers
  }
  function repositionCards() {
    if (document.querySelector('.notification-card')) positionCards()
  }
  /** One card for what is new since the last poll; on login, one card for all unread. */
  function announce(result: Feed) {
    const fresh = [...result.approval, ...result.workflow, ...result.job].filter(
      (item) => item.unread && !seen.has(item.key),
    )
    for (const item of [...result.approval, ...result.workflow, ...result.job]) seen.add(item.key)
    if (!fresh.length) {
      first = false
      return
    }
    if (isOpen()) {
      first = false
      return
    }
    const footers = positionCards()
    cardResize?.disconnect()
    if (typeof ResizeObserver !== 'undefined') {
      cardResize = new ResizeObserver(repositionCards)
      for (const footer of footers) cardResize.observe(footer)
    }
    const single = fresh.length === 1 && !first ? fresh[0] : undefined
    Notification.info({
      title: single ? single.title : `您有 ${fresh.length} 条${first ? '未读' : '新'}消息`,
      content: single
        ? single.summary
        : feedTabs(result.sources)
            .map((t) => [t.title, fresh.filter((item) => item.category === t.key).length] as const)
            .filter(([, count]) => count)
            .map(([title, count]) => `${title} ${count} 条`)
            .join(' · ') + '，点击顶栏“消息”查看',
      position: 'bottomRight',
      duration: 6000,
      closable: true,
      class: 'notification-card',
    })
    first = false
  }
  onMounted(() => {
    window.addEventListener('resize', repositionCards)
    window.addEventListener('scroll', repositionCards, true)
  })
  onUnmounted(() => {
    window.removeEventListener('resize', repositionCards)
    window.removeEventListener('scroll', repositionCards, true)
    cardResize?.disconnect()
    document.documentElement.style.removeProperty('--notification-footer-offset')
  })
  return { announce, clear: () => Notification.clear() }
}
