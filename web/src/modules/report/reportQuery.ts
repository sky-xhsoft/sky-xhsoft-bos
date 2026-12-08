import { api, csrfToken, type Field } from '../../api'
import { randomKey } from '../../api/randomKey'
import { downloadBlob } from './runtime'

export interface ReportCondition {
  key: string
  field: Field
  default?: unknown
  required: boolean
  single?: boolean
  control?: 'date-range' | 'year-month'
}

export interface ReportQuery {
  id: number
  name: string
  description: string
  templates: { id: number; name: string }[]
  revision: number
  conditions: ReportCondition[]
  can_modify: boolean
  can_export: boolean
  warnings: string[]
  runtime_status: string
  dimensions: { id: number; description: string; position_: string; columnlink?: string }[]
  dimension_limit: number
  preferred_dimensions: number[]
}

export interface ReportHistoryItem {
  run_id: string
  name: string
  size_bytes: number
  created_at: string | null
  status: string
  message?: string
  pivot: boolean
}

export interface ReportHistory {
  items: ReportHistoryItem[]
  can_download: boolean
  statistics: { last_ms: number; last_rows: number; average_ms: number; average_rows: number }
  quota: { total_bytes: number; used_bytes: number; remaining_bytes: number; source: 'default' }
}

export interface ReportQueryInput {
  revision: number
  conditions: Record<string, unknown>
  dimension_ids?: number[]
}

const path = (id: number) => `/e/report-query/${id}`

export const getReportQuery = (id: number, template?: number) =>
  api<ReportQuery>(path(id) + (template ? `?template=${template}` : ''))
export const getReportHistory = (id: number) => api<ReportHistory>(path(id) + '/history')
export const submitReport = (id: number, input: ReportQueryInput) =>
  api<{ run_id: string; status: string }>(path(id) + '/jobs', 'POST', input, {
    'Idempotency-Key': randomKey(),
  })
const historyPath = (id: number, run: string) => path(id) + `/history/${run}`
export const reportFileURL = (id: number, run: string, download = false) =>
  '/api' + historyPath(id, run) + (download ? '?download=1' : '')
export const deleteReportFile = (id: number, run: string) =>
  api<void>(historyPath(id, run), 'DELETE')
export async function quickExport(id: number, input: ReportQueryInput) {
  const response = await fetch('/api' + path(id) + '/quick-export', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', 'X-XHSKY-CSRF': csrfToken() },
    body: JSON.stringify(input),
  })
  if (!response.ok) throw new Error((await response.json()).error)
  downloadBlob(await response.blob(), '报表.csv')
}

export function initialConditions(fields: ReportCondition[]) {
  return Object.fromEntries(fields.map(({ key, default: value }) => [key, value ?? null]))
}

export function dateBounds(value: unknown): [string, string] {
  const raw = ((value as { input?: string } | null)?.input ?? '')
    .replaceAll(/(\d{4})[-/](\d{2})[-/](\d{2})/g, '$1$2$3')
    .replace(/^=(?![=])/, '')
  if (raw.startsWith('>=')) return [raw.slice(2), '']
  if (raw.startsWith('<=')) return ['', raw.slice(2)]
  const [from = '', to = from] = raw.split('~')
  return [from, to]
}

export function dateCondition(from: string, to: string) {
  const start = from.replaceAll('-', '')
  const end = to.replaceAll('-', '')
  if (start && end) return { input: `${start}~${end}` }
  if (start || end) return { input: start ? '>=' + start : '<=' + end }
  return null
}

export function pendingReport(item: ReportHistoryItem) {
  return ['queued', 'running', 'retry_wait'].includes(item.status)
}
