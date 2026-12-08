import { api, csrfToken } from '../../api'
import { downloadBlob, formatValue, pivot, type Result } from './runtime'

export const pivotAxes = [
  { key: 'rows', position: 'V', label: '行维度' },
  { key: 'columns', position: 'H', label: '列维度' },
  { key: 'pages', position: 'P', label: '页维度' },
  { key: 'measures', label: '数据区' },
  { key: 'available', label: '可用字段' },
] as const

export type PivotAxis = (typeof pivotAxes)[number]['key']
export type GroupAxis = 'rows' | 'columns'
export interface PivotField {
  id: number
  label: string
  can_group?: boolean
}
export interface PivotDimension extends PivotField {
  position: 'V' | 'H' | 'P'
}
export interface PivotMetadata {
  name: string
  dimensions: PivotDimension[]
  measures: PivotField[]
  can_export: boolean
}
export type Member = string | null
export type MemberSelection = { exclude: boolean; values: Member[] }
export type PivotSort = { id: number; measure: number; desc: boolean }
export type PivotPage = { row: number; column: number }
export interface PivotLayout {
  rows: number[]
  columns: number[]
  pages: number[]
  measures: number[]
  available: number[]
  row_totals: boolean
  column_totals: boolean
  view: {
    members: (MemberSelection & { id: number })[]
    sorts: PivotSort[]
    footers: number[]
    collapsed_rows: Member[][]
    collapsed_columns: Member[][]
    collapse_all: boolean
    expanded_rows: Member[][]
    expanded_columns: Member[][]
  }
}
export interface PivotResult extends Result {
  row_page: number
  column_page: number
  row_pages: number
  column_pages: number
  row_groups: number
  column_groups: number
}

export function initialPivot(data: PivotMetadata): PivotLayout {
  const fields = (position: PivotDimension['position']) =>
    data.dimensions.filter((d) => d.position === position).map((d) => d.id)
  const rows = fields('V')
  return {
    rows,
    columns: fields('H'),
    pages: fields('P'),
    measures: data.measures.map((m) => -m.id),
    available: [],
    row_totals: true,
    column_totals: true,
    view: {
      members: [],
      sorts: [],
      footers: rows.slice(0, 1),
      collapsed_rows: [],
      collapsed_columns: [],
      collapse_all: false,
      expanded_rows: [],
      expanded_columns: [],
    },
  }
}

export function canPlace(meta: PivotMetadata, id: number, target: PivotAxis) {
  return (
    id > 0 ||
    target === 'measures' ||
    target === 'available' ||
    meta.measures.some((field) => -field.id === id && field.can_group)
  )
}

export function fieldAxis(layout: PivotLayout, id: number) {
  return pivotAxes.find(({ key }) => layout[key].includes(id))?.key
}

export function pivotInsertionIndex(items: { left: number; right: number }[], x: number) {
  const index = items.findIndex(({ left, right }) => x < (left + right) / 2)
  return index === -1 ? items.length : index
}

export function moveField(layout: PivotLayout, id: number, target: PivotAxis, before?: number) {
  const source = fieldAxis(layout, id)
  if (!source || id === before) return layout
  const sourceIndex = layout[source].indexOf(id)
  if (source === target && layout[source][sourceIndex + 1] === before) return layout
  const next = { ...layout, view: { ...layout.view } }
  for (const { key } of pivotAxes) next[key] = layout[key].filter((value) => value !== id)
  const index = before === undefined ? -1 : next[target].indexOf(before)
  next[target].splice(index < 0 ? next[target].length : index, 0, id)
  if (target === 'available' || target === 'measures') {
    next.view.members = layout.view.members.filter((f) => f.id !== id)
  }
  next.view.sorts = layout.view.sorts.filter(
    (rule) =>
      (next.rows.includes(rule.id) || next.columns.includes(rule.id)) &&
      (rule.measure !== -id || target === 'measures' || (target === 'available' && id < 0)),
  )
  for (const axis of ['rows', 'columns'] as const) {
    if (source === axis || target === axis) {
      next.view[`collapsed_${axis}`] = []
      next.view[`expanded_${axis}`] = []
    }
  }
  return next
}

export function moveFieldByStep(layout: PivotLayout, id: number, step: -1 | 1) {
  const axis = fieldAxis(layout, id)
  if (!axis || axis === 'available') return layout
  const ids = layout[axis]
  const index = ids.indexOf(id)
  if (index + step < 0 || index + step >= ids.length) return layout
  return moveField(layout, id, axis, ids[index + (step === 1 ? 2 : -1)])
}

export function checkField(layout: PivotLayout, id: number, checked: boolean) {
  const current = fieldAxis(layout, id)
  if (!checked) return moveField(layout, id, 'available')
  return current === 'available' ? moveField(layout, id, id > 0 ? 'rows' : 'measures') : layout
}

export function setPivotSort(layout: PivotLayout, id: number, measure: number, desc: boolean) {
  const sorts = layout.view.sorts.filter((rule) => rule.id !== id)
  return { ...layout, view: { ...layout.view, sorts: [...sorts, { id, measure, desc }] } }
}

export function toggleSubtotal(layout: PivotLayout, id: number) {
  const footers = layout.view.footers
  return {
    ...layout,
    view: {
      ...layout.view,
      footers: footers.includes(id) ? footers.filter((field) => field !== id) : [...footers, id],
    },
  }
}

export function setAllGroups(layout: PivotLayout, collapsed: boolean): PivotLayout {
  return {
    ...layout,
    view: {
      ...layout.view,
      collapse_all: collapsed,
      collapsed_rows: [],
      collapsed_columns: [],
      expanded_rows: [],
      expanded_columns: [],
    },
  }
}

export function rotatePivot(layout: PivotLayout): PivotLayout {
  return {
    ...layout,
    rows: layout.columns,
    columns: layout.rows,
    row_totals: layout.column_totals,
    column_totals: layout.row_totals,
    view: {
      ...layout.view,
      collapsed_rows: layout.view.collapsed_columns,
      collapsed_columns: layout.view.collapsed_rows,
      expanded_rows: layout.view.expanded_columns,
      expanded_columns: layout.view.expanded_rows,
    },
  }
}

export function setMembers(layout: PivotLayout, id: number, selection: MemberSelection) {
  const members = layout.view.members.filter((filter) => filter.id !== id)
  if (!selection.exclude || selection.values.length) members.push({ id, ...selection })
  return { ...layout, view: { ...layout.view, members } }
}

export function toggleMember(selection: MemberSelection, value: Member): MemberSelection {
  return {
    ...selection,
    values: selection.values.includes(value)
      ? selection.values.filter((item) => item !== value)
      : [...selection.values, value],
  }
}

export function reportPivotTable(result: Result, workspace = false) {
  return pivot(result, true, workspace)
}

export type PivotTable = ReturnType<typeof reportPivotTable>
export type PivotHeading = PivotTable['columns'][number]

export function groupPath(heading: PivotHeading, depth: number): Member[] {
  return (JSON.parse(heading.key) as [Member, number][]).slice(0, depth).map(([member]) => member)
}

export function pivotHeaderLevels(headings: PivotHeading[], depth: number) {
  const paths = headings.map((heading) => groupPath(heading, depth - heading.level))
  return Array.from({ length: depth }, (_, level) => {
    const cells: {
      start: number
      length: number
      span: number
      label: string
      path?: Member[]
      collapsed: boolean
      kind?: 'total' | 'subtotal'
    }[] = []
    let previousKey: string | undefined
    headings.forEach((heading, start) => {
      const path = paths[start]!
      const isTotal = level === path.length && !heading.collapsed
      if (level > path.length || (level === path.length && heading.collapsed)) {
        previousKey = undefined
        return
      }
      const collapsed = heading.collapsed && level + 1 === path.length
      const prefix = path.slice(0, level + 1)
      const key = JSON.stringify([prefix, isTotal, collapsed])
      if (key === previousKey) {
        cells.at(-1)!.length++
        return
      }
      previousKey = key
      const kind = isTotal ? (level === 0 ? 'total' : 'subtotal') : undefined
      cells.push({
        start,
        length: 1,
        span: isTotal || collapsed ? depth - level : 1,
        label: kind ? (kind === 'total' ? '总计' : '小计') : heading.labels[level]!,
        path: !kind && level + 1 < depth ? prefix : undefined,
        collapsed,
        kind,
      })
    })
    return cells
  })
}

export function formatPivotValue(value: unknown, format?: string) {
  if (format || !/^-?\d+(\.\d+)?$/.test(String(value))) return formatValue(value, format)
  const [whole, fraction] = String(value).split('.')
  const grouped = whole!.replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  return fraction === undefined ? grouped : grouped + '.' + fraction
}

export function pivotGridRecords(table: PivotTable) {
  const captions = table.columns.flatMap((column) =>
    table.facts.map((fact) => [...column.labels.filter(Boolean), fact.label].join(' / ')),
  )
  return [
    [
      ...(table.rowDimensions.length
        ? table.rowDimensions.map((dimension) => dimension.label)
        : ['项目']),
      ...captions,
    ],
    ...table.rows.map((row) => [
      ...(row.labels.length ? row.labels : ['汇总']),
      ...table.columns.flatMap((column) =>
        table.facts.map((fact) => formatValue(row.cells.get(column.key)?.[fact.key], fact.format)),
      ),
    ]),
  ]
}

const path = (id: number, run: string) => `/e/report-query/${id}/history/${run}/pivot`
export const getPivot = (id: number, run: string, signal: AbortSignal) =>
  api<PivotMetadata>(path(id, run), 'GET', undefined, { signal })
function requestLayout(layout: PivotLayout, page?: PivotPage) {
  return {
    rows: layout.rows,
    columns: layout.columns,
    pages: layout.pages,
    measures: layout.measures.map((id) => -id),
    row_totals: layout.row_totals,
    column_totals: layout.column_totals,
    view: { ...layout.view, page },
  }
}
export const runPivot = (
  id: number,
  run: string,
  layout: PivotLayout,
  signal: AbortSignal,
  page?: PivotPage,
) => api<PivotResult>(path(id, run), 'POST', requestLayout(layout, page), { signal })
export const pivotMembers = (
  id: number,
  run: string,
  field: number,
  query: string,
  signal: AbortSignal,
) =>
  api<{ items: Member[]; more: boolean }>(
    path(id, run) + `/members/${field}?q=${encodeURIComponent(query)}`,
    'GET',
    undefined,
    { signal },
  )

export type PivotExportFormat = 'xlsx' | 'csv'
export function pivotExportInput(
  layout: PivotLayout,
  format: PivotExportFormat,
  includeTotals: boolean,
) {
  return {
    ...requestLayout(layout),
    row_totals: includeTotals && layout.row_totals,
    column_totals: includeTotals && layout.column_totals,
    format,
  }
}

export async function exportPivot(
  id: number,
  run: string,
  layout: PivotLayout,
  name: string,
  format: PivotExportFormat,
  includeTotals: boolean,
  signal: AbortSignal,
) {
  const response = await fetch('/api' + path(id, run) + '/export', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', 'X-XHSKY-CSRF': csrfToken() },
    body: JSON.stringify(pivotExportInput(layout, format, includeTotals)),
    signal,
  })
  if (!response.ok) throw new Error((await response.json()).error)
  downloadBlob(await response.blob(), name + '.' + format)
}
