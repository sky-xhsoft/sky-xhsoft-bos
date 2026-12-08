import { api } from '../../api'
import { definitionPath, type Filter } from './definition'
export interface ResultColumn {
  key: string
  label: string
  axis: string
  format?: string
  hidden?: boolean
}
export interface Result {
  name: string
  revision: number
  source_rows: number
  columns: ResultColumn[]
  rows: Record<string, unknown>[]
}
export interface RunInput {
  revision: number
  filters: Filter[]
  parameters: Record<string, string[]>
}
export const runReport = (id: number, query: boolean, input: RunInput) =>
  api<Result>(`${definitionPath(id, query)}/run`, 'POST', input)
export function downloadBlob(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = name
  anchor.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
export async function exportReport(
  id: number,
  query: boolean,
  input: RunInput,
  format: 'csv' | 'xlsx',
  layout: 'pivot' | 'flat' = 'pivot',
) {
  const me = await api<{ csrf: string }>('/me')
  const response = await fetch(`/api${definitionPath(id, query)}/export`, {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', 'X-XHSKY-CSRF': me.csrf },
    body: JSON.stringify({ ...input, format, layout }),
  })
  if (!response.ok) throw new Error((await response.json()).error)
  downloadBlob(await response.blob(), `报表.${format}`)
}
export function formatValue(value: unknown, format = '') {
  if (value === null || value === undefined) return '—'
  const raw = String(value)
  if (!format || !/^-?\d+(\.\d+)?$/.test(raw)) return raw
  const negative = raw.startsWith('-')
  const [whole = '0', fraction = ''] = raw.replace(/^-/, '').split('.')
  const percent = format.endsWith('%')
  const digits = format.includes('.') ? format.split('.')[1]!.replace('%', '').length : 0
  const scale = digits + (percent ? 2 : 0)
  const text = whole + fraction.padEnd(scale + 1, '0')
  const cut = whole.length + scale
  let scaled = BigInt(text.slice(0, cut) || '0')
  if (Number(text[cut] ?? '0') >= 5) scaled++
  // Percent multiplies by 100; rounding therefore keeps two more source decimals.
  const decimalDigits = digits
  const out = scaled.toString().padStart(decimalDigits + 1, '0')
  let integer = decimalDigits ? out.slice(0, -decimalDigits) : out
  if (format.includes(',')) integer = integer.replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  return (
    (negative && scaled !== 0n ? '-' : '') +
    integer +
    (decimalDigits ? '.' + out.slice(-decimalDigits) : '') +
    (percent ? '%' : '')
  )
}
export function pivot(result: Result, cube = false, workspace = false) {
  const rows = result.columns.filter((c) => c.axis === 'V')
  const cols = result.columns.filter((c) => c.axis === 'H')
  const facts = result.columns.filter((c) => c.axis === 'F')
  const tuple = (row: Record<string, unknown>, columns: ResultColumn[]) =>
    columns.map((c) => [row[c.key], row[`g_${c.key}`] ?? 0])
  const labels = (row: Record<string, unknown>, columns: ResultColumn[], collapsed: boolean) => {
    let grouped = false
    return columns
      .filter((c) => !c.hidden)
      .map((c, i) => {
        if (grouped) return ''
        if (row[`g_${c.key}`] === 1) {
          grouped = cube
          if (collapsed) return ''
          return cube && i > 0 && !workspace ? '小计' : '合计'
        }
        if (row[c.key] === null) return '(空)'
        if (workspace && row[c.key] === '') return '(空字符串)'
        return String(row[c.key])
      })
  }
  type Heading = { key: string; labels: string[]; level: number; rank: number; collapsed: boolean }
  const heading = (
    key: string,
    row: Record<string, unknown>,
    dims: ResultColumn[],
    axis: string,
  ) => ({
    key,
    labels: labels(row, dims, row[`pivot_${axis}_collapsed`] === true),
    collapsed: row[`pivot_${axis}_collapsed`] === true,
    level: totalLevel(key),
    rank: cube ? Number(row[`pivot_${axis}_order`] ?? 0) : 0,
  })
  const order = (a: Heading, b: Heading) =>
    workspace ? a.rank - b.rank : a.level - b.level || a.rank - b.rank
  const rowMap = new Map<string, Heading & { cells: Map<string, Record<string, unknown>> }>()
  const colMap = new Map<string, Heading>()
  for (const row of result.rows) {
    const rKey = JSON.stringify(tuple(row, rows)),
      cKey = JSON.stringify(tuple(row, cols))
    if (!rowMap.has(rKey))
      rowMap.set(rKey, { ...heading(rKey, row, rows, 'row'), cells: new Map() })
    rowMap.get(rKey)!.cells.set(cKey, row)
    if (!colMap.has(cKey)) colMap.set(cKey, heading(cKey, row, cols, 'column'))
  }
  return {
    rowDimensions: rows.filter((c) => !c.hidden),
    rows: [...rowMap.values()].sort(order),
    columns: [...colMap.values()].sort(order),
    facts,
  }
}

function totalLevel(key: string): number {
  return (JSON.parse(key) as [unknown, number][]).reduce((sum, part) => sum + part[1], 0)
}
