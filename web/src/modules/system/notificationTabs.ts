import type { NotificationCategory as Category } from './notificationTypes'
export interface FeedTab {
  key: Category
  category_key?: string
  title: string
  empty: string
}

// Titles and empty-state texts are SYS_NOTIFICATION_SOURCE.LABEL / EMPTY_TEXT.
export function feedTabs(
  sources?: { key: Category; category_key?: string; title: string; empty_text?: string }[],
): FeedTab[] {
  return (sources ?? []).map(({ empty_text, ...source }) => ({
    ...source,
    empty: empty_text ?? '',
  }))
}
