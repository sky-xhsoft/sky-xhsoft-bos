import { api, type Row } from '../../api'

export type Filters = Record<string, unknown>
export type Period = 'month' | 'last' | 'quarter' | 'year'
export const periods: Record<Period, string> = {
  month: '本月',
  last: '上月',
  quarter: '本季度',
  year: '本年',
}
export const money = (amount: number) =>
  '¥ ' + amount.toLocaleString('zh-CN', { maximumFractionDigits: 2 })
/** 成交额 / 目标 × 100%，取整；目标为空、非数字或不大于 0 时显示“—”。 */
export function attainment(amount: number, target: unknown): string {
  const goal = target == null || String(target).trim() === '' ? NaN : Number(target)
  return Number.isFinite(goal) && goal > 0 ? Math.round((100 * amount) / goal) + '%' : '—'
}
export function numeric(row: Record<string, unknown>, key: string): number {
  if (!(key in row) || (row[key] != null && !Number.isFinite(Number(row[key])))) {
    throw new Error('统计字段不可用：' + key)
  }
  return Number(row[key] ?? 0)
}
export const label = (row: Row, field: string) => String(row[field + '_label'] ?? row[field] ?? '—')
export const day = (date: Date) =>
  [
    date.getFullYear(),
    String(date.getMonth() + 1).padStart(2, '0'),
    String(date.getDate()).padStart(2, '0'),
  ].join('-')
// F3's published reminder rules use this business calendar for all CRM due dates.
const businessDay = new Intl.DateTimeFormat('en-CA', {
  timeZone: 'Asia/Shanghai',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
})
export function crmToday(instant = new Date()) {
  const parts = businessDay.formatToParts(instant)
  const part = (key: Intl.DateTimeFormatPartTypes) =>
    Number(parts.find((p) => p.type === key)?.value)
  return new Date(part('year'), part('month') - 1, part('day'))
}
export function daysAfter(date: Date, days: number) {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate() + days)
}
export function periodRange(period: Period, now: Date) {
  const month = now.getMonth()
  const start =
    period === 'year'
      ? 0
      : period === 'last'
        ? month - 1
        : period === 'quarter'
          ? Math.floor(month / 3) * 3
          : month
  const length = period === 'year' ? 12 : period === 'quarter' ? 3 : 1
  return {
    min: day(new Date(now.getFullYear(), start, 1)),
    max: day(new Date(now.getFullYear(), start + length, 0)),
  }
}
export async function listRows(
  table: string,
  filter: Filters,
  signal?: AbortSignal,
): Promise<Row[]> {
  const rows: Row[] = []
  for (let page = 1; ; page++) {
    const query = new URLSearchParams({
      filter: JSON.stringify(filter),
      page: String(page),
      page_size: '100',
      sort: 'id',
    })
    const result = await api<{ rows: Row[]; total: number; message?: string }>(
      `/data/${table}?${query}`,
      'GET',
      undefined,
      { signal },
    )
    if (result.message) throw new Error(result.message)
    rows.push(...result.rows)
    if (!result.rows.length || rows.length >= result.total) return rows
  }
}
export interface Drill {
  table: string
  label: string
  filter?: Filters
  ids?: number[]
}
export interface CrmRecord {
  table: string
  id: number | null
}
export interface Stage extends Row {
  name: string
  code: string
  terminal_flag: string
  won_flag: string
  probability: number
  sort_no: number
}
export async function stages(signal?: AbortSignal) {
  const rows = await listRows('crm_stage', { isactive: 'Y' }, signal)
  for (const row of rows) {
    if (
      ['name', 'code', 'terminal_flag', 'won_flag', 'probability', 'sort_no'].some(
        (key) => row[key] == null,
      )
    )
      throw new Error('阶段字典的显示字段不完整')
  }
  return (rows as Stage[]).sort((a, b) => a.sort_no - b.sort_no || a.id - b.id)
}
