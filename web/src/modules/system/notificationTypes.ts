export type NotificationCategory = 'approval' | 'workflow' | 'job'
export interface NotificationItem {
  key: string
  category: NotificationCategory
  title: string
  summary: string
  actor?: string
  time: string
  unread: boolean
  tone: 'primary' | 'success' | 'danger' | 'warning' | 'neutral'
  table?: string
  document_id?: number
  open_record?: boolean
  phase_id?: number
}

export interface NotificationFeed {
  sources?: {
    key: NotificationCategory
    category_key?: string
    title: string
    empty_text?: string
  }[]
  approval: NotificationItem[]
  workflow: NotificationItem[]
  job: NotificationItem[]
  unread: Record<NotificationCategory, number>
}
