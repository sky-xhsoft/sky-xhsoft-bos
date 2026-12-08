import type { Model, Row } from './types'

export type ListResult = {
  rows: Row[]
  total: number
  start?: number
  subtotal?: Record<string, unknown>
  subtotal_unavailable?: boolean
  message?: string
}
export type ListScreen = ListResult & {
  model: Model
  query: {
    filter: Record<string, unknown>
    sort: string
    direction: string
    page_size: number
    layout: number
  }
}
export type ObjectScreen = { model: Model; record: Row; parent_key?: string }
export type RecordCounts = { tabs: string[]; counts: Record<string, number> }
