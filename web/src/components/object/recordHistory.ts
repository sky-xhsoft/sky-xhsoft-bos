export type RequestRecord = {
  method: string
  path: string
  truncated?: boolean
  body?: unknown
  query?: unknown
}
export type RecordHistoryRow = {
  id: number
  action: string
  actor: string
  time: string
  request?: RequestRecord | null
}
