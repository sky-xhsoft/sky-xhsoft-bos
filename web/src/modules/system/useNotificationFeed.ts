import { computed, ref, watch, onMounted, onUnmounted, type Ref } from 'vue'
import { api } from '../../api'
import { userOptions } from './options'
import type {
  NotificationFeed as Feed,
  NotificationCategory as Category,
} from './notificationTypes'
export function useNotificationFeed(all: Ref<boolean>, announce: (feed: Feed) => void) {
  const feed = ref<Feed>({
    approval: [],
    workflow: [],
    job: [],
    unread: { approval: 0, workflow: 0, job: 0 },
  })
  const loading = ref(false)
  const error = ref('')
  const unread = computed(
    () => feed.value.unread.approval + feed.value.unread.workflow + feed.value.unread.job,
  )
  let timer: ReturnType<typeof setTimeout> | undefined
  let disposed = false
  const interval = computed(() => Math.max(30, Number(userOptions.values.REFTIME) || 300) * 1000)

  let failures = 0
  async function load(limit = 20) {
    loading.value = true
    try {
      const result = await api<Feed>(`/me/notifications?limit=${limit}`)
      if (disposed) return
      feed.value = result
      error.value = ''
      failures = 0
      announce(result)
    } catch (e) {
      failures = Math.min(failures + 1, 6)
      error.value = (e as Error).message
    } finally {
      loading.value = false
    }
  }
  // One request at a time and one timer; hidden pages pause, failures back off.
  let polling = false
  async function poll() {
    clearTimeout(timer)
    if (disposed || document.hidden || polling) return
    polling = true
    try {
      await load(all.value ? 200 : 20)
    } finally {
      polling = false
    }
    if (!disposed && !document.hidden)
      timer = setTimeout(poll, Math.min(interval.value * 2 ** failures, 30 * 60000))
  }
  async function markRead(keys: string[]) {
    if (!keys.length) return
    await api('/me/notifications/read', 'POST', { keys })
    for (const category of ['approval', 'workflow', 'job'] as Category[])
      for (const item of feed.value[category])
        if (keys.includes(item.key) && item.unread) {
          item.unread = false
          feed.value.unread[category]--
        }
  }
  async function markAll() {
    await api('/me/notifications/read', 'POST', { all: true })
    await load(all.value ? 200 : 20)
  }
  function visibility() {
    if (!document.hidden) void poll()
  }
  watch(interval, () => void poll())
  onMounted(() => {
    document.addEventListener('visibilitychange', visibility)
    window.addEventListener('xhsky-workflow-changed', poll)
    window.addEventListener('xhsky-notifications-changed', poll)
    void poll()
  })
  onUnmounted(() => {
    disposed = true
    clearTimeout(timer)
    document.removeEventListener('visibilitychange', visibility)
    window.removeEventListener('xhsky-workflow-changed', poll)
    window.removeEventListener('xhsky-notifications-changed', poll)
  })
  return { feed, loading, error, unread, load, markRead, markAll }
}
