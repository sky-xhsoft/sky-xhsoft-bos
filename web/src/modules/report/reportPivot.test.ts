import { expect, it } from 'vitest'
import {
  canPlace,
  checkField,
  formatPivotValue,
  moveFieldByStep,
  pivotHeaderLevels,
  pivotInsertionIndex,
  setAllGroups,
  setPivotSort,
  toggleSubtotal,
  initialPivot,
  moveField,
  pivotExportInput,
  pivotGridRecords,
  reportPivotTable,
  rotatePivot,
  setMembers,
  toggleMember,
  type PivotMetadata,
} from './reportPivot'

const meta: PivotMetadata = {
  name: '授课统计',
  dimensions: [
    { id: 1, label: '联系人', position: 'V' },
    { id: 2, label: '产品', position: 'H' },
    { id: 3, label: '学期', position: 'P' },
    { id: 4, label: '团队', position: 'V' },
  ],
  measures: [
    { id: 1, label: '金额', can_group: true },
    { id: 5, label: '计算金额' },
  ],
  can_export: true,
}

it('drags and reorders fields in each area and preserves field identity across axes', () => {
  const initial = initialPivot(meta)
  expect(initial).toMatchObject({ rows: [1, 4], columns: [2], pages: [3], measures: [-1, -5] })
  expect(initial.view.footers).toEqual([1])
  const columns = moveField(initial, 3, 'columns', 2)
  expect(columns.columns).toEqual([3, 2])
  const pages = moveField(columns, 2, 'pages')
  const data = moveField(pages, 2, 'measures', -1)
  expect(data.measures).toEqual([2, -1, -5])
  const parked = moveField(data, -5, 'available')
  expect(parked.available).toEqual([-5])
  const rows = moveField(parked, -1, 'rows', 4)
  expect(rows.rows).toEqual([1, -1, 4])
  expect(moveField(rows, 4, 'rows', 1).rows).toEqual([4, 1, -1])
  expect(canPlace(meta, -1, 'pages')).toBe(true)
  expect(canPlace(meta, -5, 'columns')).toBe(false)
  expect(canPlace(meta, -5, 'measures')).toBe(true)
  expect(initial.measures).toEqual([-1, -5])
})

it('keeps independent NULL and empty member selections when moving and rotating', () => {
  const blank = { exclude: true, values: [] }
  const exclusions = toggleMember(toggleMember(blank, null), '')
  const filtered = setMembers(initialPivot(meta), 3, exclusions)
  const moved = moveField(filtered, 3, 'rows')
  expect(moved.view.members).toEqual([{ id: 3, exclude: true, values: [null, ''] }])
  expect(moveField(moved, 3, 'measures').view.members).toEqual([])
  const inverted = setMembers(moved, 3, { ...exclusions, exclude: false })
  const rotated = rotatePivot(inverted)
  expect(rotated).toMatchObject({ columns: [1, 4, 3], rows: [2] })
  expect(rotated.view).toMatchObject({
    footers: [1],
    members: [{ id: 3, exclude: false, values: [null, ''] }],
  })
  expect(setMembers(rotated, 3, blank).view.members).toEqual([])
})

it('exports the working layout with server fact ids and independent totals', () => {
  const layout = moveField(initialPivot(meta), 2, 'measures', -1)
  layout.view.sorts = [{ id: 1, measure: -2, desc: true }]
  layout.view.collapsed_rows = [['联系人甲']]
  expect(pivotExportInput(layout, 'csv', false)).toEqual({
    rows: [1, 4],
    columns: [],
    pages: [3],
    measures: [-2, 1, 5],
    row_totals: false,
    column_totals: false,
    format: 'csv',
    view: { ...layout.view, page: undefined },
  })
})

it('orders sparse axes independently and keeps subtotals distinct from equal labels', () => {
  const table = reportPivotTable({
    name: '授课统计',
    revision: 0,
    source_rows: 2,
    columns: [
      { key: 'd0', label: '联系人', axis: 'V' },
      { key: 'd1', label: '团队', axis: 'V' },
      { key: 'd2', label: '产品', axis: 'H' },
      { key: 'f0', label: '金额', axis: 'F' },
    ],
    rows: [
      {
        d0: null,
        d1: null,
        d2: null,
        g_d0: 1,
        g_d1: 1,
        g_d2: 1,
        f0: '12',
        pivot_row_order: 4,
        pivot_column_order: 3,
      },
      {
        d0: '联系人甲',
        d1: '小计',
        d2: '配件',
        f0: '4',
        pivot_row_order: 2,
        pivot_column_order: 1,
      },
      { d0: '联系人乙', d1: null, d2: '设备', f0: '8', pivot_row_order: 1, pivot_column_order: 2 },
      {
        d0: '联系人甲',
        d1: null,
        g_d1: 1,
        d2: '配件',
        f0: '4',
        pivot_row_order: 3,
        pivot_column_order: 1,
      },
    ],
  })
  expect(table.columns.map((c) => c.labels[0])).toEqual(['配件', '设备', '合计'])
  expect(table.rows.map((r) => [r.labels, r.level])).toEqual([
    [['联系人乙', '(空)'], 0],
    [['联系人甲', '小计'], 0],
    [['联系人甲', '小计'], 1],
    [['合计', ''], 2],
  ])
  expect(table.rows[3]?.cells.get(table.columns[2]!.key)?.f0).toBe('12')
})

it('uses hierarchical server ranks and exports visible collapsed groups for printing', () => {
  const table = reportPivotTable(
    {
      name: '授课统计',
      revision: 0,
      source_rows: 2,
      columns: [
        { key: 'd0', label: '联系人', axis: 'V' },
        { key: 'd1', label: '团队', axis: 'V' },
        { key: 'f0', label: '金额', axis: 'F', format: '0.0' },
      ],
      rows: [
        { d0: '联系人甲', g_d1: 1, f0: '4', pivot_row_order: 1, pivot_row_collapsed: true },
        { d0: '联系人乙', d1: '实际团队', f0: '8', pivot_row_order: 2 },
        { d0: '联系人乙', g_d1: 1, f0: '8', pivot_row_order: 3 },
      ],
    },
    true,
  )
  expect(pivotHeaderLevels(table.rows, 2)[0]).toMatchObject([
    { start: 0, span: 2, collapsed: true, path: ['联系人甲'] },
    { start: 1, span: 1, length: 2, path: ['联系人乙'] },
  ])
  expect(pivotGridRecords(table)).toEqual([
    ['联系人', '团队', '金额'],
    ['联系人甲', '', '4.0'],
    ['联系人乙', '实际团队', '8.0'],
    ['联系人乙', '合计', '8.0'],
  ])
})

it('inserts at split points, preserves no-op moves and supports keyboard reordering', () => {
  const rects = [
    { left: 10, right: 70 },
    { left: 75, right: 155 },
  ]
  expect([0, 39, 40, 90, 115, 160].map((x) => pivotInsertionIndex(rects, x))).toEqual([
    0, 0, 1, 1, 2, 2,
  ])
  expect(pivotInsertionIndex([], 12)).toBe(0)
  const initial = initialPivot(meta)
  expect(moveField(initial, 1, 'rows', 4)).toBe(initial)
  expect(moveFieldByStep(initial, 1, -1)).toBe(initial)
  const next = moveFieldByStep(initial, 1, 1)
  expect(next.rows).toEqual([4, 1])
  expect(moveFieldByStep(next, 1, -1).rows).toEqual([1, 4])
})

it('removes a field by dropping in the list and checks it into its default area', () => {
  const filtered = setMembers(initialPivot(meta), 2, { exclude: false, values: ['配件'] })
  const removed = moveField(filtered, 2, 'available')
  expect(removed).toMatchObject({
    available: [2],
    columns: [],
    view: { members: [] },
  })
  expect(checkField(removed, 2, true).rows).toEqual([1, 4, 2])
  const unchecked = checkField(removed, -1, false)
  expect(unchecked.available).toEqual([2, -1])
  expect(checkField(unchecked, -1, true).measures).toEqual([-5, -1])
  expect(checkField(removed, 3, true)).toBe(removed)
})

it('sets field menu sort and subtotal rules independently of filtering and rotates expansion paths', () => {
  const filter = { exclude: false, values: ['B'] }
  const filtered = setMembers(initialPivot(meta), 1, filter)
  const ranked = setPivotSort(setPivotSort(filtered, 1, 0, false), 1, 5, true)
  const folded = setAllGroups(toggleSubtotal(ranked, 1), true)
  folded.view.expanded_rows = [['B']]
  const rotated = rotatePivot(folded)
  expect(rotated.view).toMatchObject({
    footers: [],
    sorts: [{ id: 1, measure: 5, desc: true }],
    members: [{ id: 1, ...filter }],
    collapse_all: true,
    expanded_rows: [],
    expanded_columns: [['B']],
  })
  expect(toggleSubtotal(rotated, 1).view.footers).toEqual([1])
  expect(setAllGroups(rotated, false).view).toMatchObject({
    collapse_all: false,
    expanded_columns: [],
  })
})

it('merges contiguous real headings while distinguishing total and empty members', () => {
  const table = reportPivotTable(
    {
      name: '授课统计',
      revision: 0,
      source_rows: 3,
      columns: [
        { key: 'd0', label: '联系人', axis: 'H' },
        { key: 'd1', label: '团队', axis: 'H' },
        { key: 'f0', label: '金额', axis: 'F' },
      ],
      rows: [
        { d0: '总计', d1: '', f0: '1', pivot_column_order: 1 },
        { d0: '总计', d1: null, f0: '2', pivot_column_order: 2 },
        { d0: '总计', d1: null, g_d1: 1, f0: '3', pivot_column_order: 3 },
        { d0: null, d1: null, g_d0: 1, g_d1: 1, f0: '3', pivot_column_order: 4 },
      ],
    },
    true,
  )
  const [parents, children] = pivotHeaderLevels(table.columns, 2)
  expect(parents).toMatchObject([
    { label: '总计', path: ['总计'], length: 3, span: 1 },
    { label: '总计', kind: 'total', length: 1, span: 2 },
  ])
  expect(children?.map((heading) => heading.label)).toEqual(['(空字符串)', '(空)', '小计'])
  expect(formatPivotValue('12345678901234567890.125')).toBe('12,345,678,901,234,567,890.125')
  expect(formatPivotValue('1234.125', '#,##0.0')).toBe('1,234.1')
  expect(formatPivotValue(null, '#,##0')).toBe('—')
})
