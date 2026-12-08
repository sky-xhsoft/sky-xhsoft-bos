import { describe, expect, it } from 'vitest'
import { effectScope, nextTick, reactive } from 'vue'
import type { ColDef, ICellRendererParams } from 'ag-grid-community'
import type { Model, Row, TreeConfig } from '../../api'
import { buildTree, flattenTree, listTree } from './tree'
import { useTreeGrid } from './useTreeGrid'

const config: TreeConfig = { parent: 'parent_id', summary: 'issummary' }
const row = (id: number, parent: number | null, summary = 'N'): Row => ({
  id,
  parent_id: parent,
  issummary: summary,
  name: `节点${id}`,
})
const ids = (rows: ReturnType<typeof flattenTree>) => rows.map(({ node }) => node.row.id)

describe('authorized tree result', () => {
  it('retains sibling order, roots missing parents, distinguishes empty summaries', () => {
    const tree = buildTree(
      [row(3, 1), row(1, null, 'Y'), row(2, 1), row(4, 999), row(5, null, 'Y')],
      config,
    )
    expect(ids(flattenTree(tree))).toEqual([1, 3, 2, 4, 5])
    expect(ids(flattenTree(tree, new Set()))).toEqual([1, 4, 5])
    expect(ids(flattenTree(tree, new Set([1])))).toEqual([1, 3, 2, 4, 5])
    expect(tree[2]?.summary).toBe(true)
    expect(tree[2]?.children).toEqual([])
    expect(flattenTree(tree).map((item) => item.depth)).toEqual([0, 1, 1, 0, 0])
  })
  it('renders every record exactly once with cycles, self references, and descendants', () => {
    const rows = [row(3, 1), row(1, 2, 'Y'), row(2, 1, 'Y'), row(4, 4), row(5, 6), row(6, 5)]
    const visible = ids(flattenTree(buildTree(rows, config)))
    expect(new Set(visible).size).toBe(6)
    expect(visible.slice().sort()).toEqual([1, 2, 3, 4, 5, 6])
  })
  it('supports a 5000-level chain without recursive traversal', () => {
    const rows = Array.from({ length: 5000 }, (_, i) => row(i + 1, i || null, 'Y'))
    const visible = flattenTree(buildTree(rows, config))
    expect(visible).toHaveLength(5000)
    expect(visible[4999]?.depth).toBe(4999)
  })
})

it('updates accessible expansion controls, treats labels as text, resets on reload, and locks during editing', async () => {
  const props = reactive({
    rows: [row(1, null, 'Y'), row(2, 1), row(3, null, 'Y')],
    columns: [{ field: 'name' }] as ColDef[],
    tree: config as TreeConfig | undefined,
    treeLabel: 'name',
    editing: false,
  })
  props.rows[0]!.name = '<img src=x onerror=alert(1)>'
  const scope = effectScope()
  const grid = scope.run(() => useTreeGrid(props))!
  const render = () => {
    const renderer = grid.displayColumns.value[0]!.cellRenderer as (
      p: ICellRendererParams<Row>,
    ) => HTMLElement
    return renderer({ data: props.rows[0] } as ICellRendererParams<Row>)
  }
  try {
    expect(grid.displayRows.value.map((r) => r.id)).toEqual([1, 3])
    expect(render().querySelector('img')).toBeNull()
    expect(render().textContent).toContain('<img src=x onerror=alert(1)>')
    expect(render().textContent).toContain('汇总')
    const button = render().querySelector('button')!
    expect(button.getAttribute('aria-expanded')).toBe('false')
    button.click()
    expect(grid.displayRows.value.map((r) => r.id)).toEqual([1, 2, 3])
    expect(render().querySelector('button')!.getAttribute('aria-expanded')).toBe('true')
    grid.collapseAll()
    expect(grid.displayRows.value).toHaveLength(2)
    grid.expandAll()
    props.editing = true
    grid.collapseAll()
    expect(grid.displayRows.value).toHaveLength(3)
    expect(render().querySelector('button')!.disabled).toBe(true)
    props.editing = false
    props.rows = [...props.rows]
    await nextTick()
    expect(grid.displayRows.value).toHaveLength(2)
    props.tree = undefined
    await nextTick()
    expect(grid.displayColumns.value).toEqual(props.columns)
    expect(grid.displayRows.value).toEqual(props.rows)
  } finally {
    scope.stop()
  }
})

it('uses the correct field permission scene for main and child trees', () => {
  const model = {
    tree: config,
    fields: [
      { key: 'parent_id', mask: '1111011111' },
      { key: 'issummary', mask: '1111111111' },
    ],
  } as Model
  expect(listTree(model)).toBeUndefined()
  expect(listTree(model, true)).toEqual(config)
  model.fields[0]!.mask = '1111101111'
  expect(listTree(model)).toEqual(config)
  expect(listTree(model, true)).toBeUndefined()
  model.fields.pop()
  expect(listTree(model)).toBeUndefined()
})
