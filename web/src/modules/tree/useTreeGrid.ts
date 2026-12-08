import { computed, ref, watch } from 'vue'
import type { ColDef, ICellRendererParams } from 'ag-grid-community'
import type { Row, TreeConfig } from '../../api'
import { buildTree, flattenTree } from './tree'

export function useTreeGrid(props: {
  rows: Row[]
  columns: ColDef[]
  tree?: TreeConfig
  treeLabel?: string
  editing: boolean
}) {
  const expanded = ref(new Set<number>())
  watch([() => props.rows, () => props.tree], () => (expanded.value = new Set()))
  const roots = computed(() => (props.tree ? buildTree(props.rows, props.tree) : []))
  const all = computed(() => flattenTree(roots.value))
  const visible = computed(() => flattenTree(roots.value, expanded.value))
  const details = computed(() => new Map(all.value.map((item) => [item.node.row.id, item])))
  const displayRows = computed(() =>
    props.tree ? visible.value.map(({ node }) => node.row) : props.rows,
  )
  function expandAll() {
    if (!props.editing)
      expanded.value = new Set(
        all.value.filter(({ node }) => node.children.length).map(({ node }) => node.row.id),
      )
  }
  function collapseAll() {
    if (!props.editing) expanded.value = new Set()
  }
  function toggle(id: number) {
    if (props.editing) return
    const next = new Set(expanded.value)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    expanded.value = next
  }
  const treeColumn: ColDef = {
    colId: '_bb_tree',
    headerName: '树型结构',
    width: 280,
    minWidth: 150,
    sortable: false,
    editable: false,
    cellRenderer: (params: ICellRendererParams<Row>) => {
      const detail = details.value.get(params.data?.id ?? 0)
      const cell = document.createElement('span')
      if (!detail) return cell
      const { node, depth } = detail
      cell.className = 'bb-tree-cell'
      cell.style.paddingInlineStart = `${Math.min(depth, 30) * 16}px`
      cell.dataset.depth = String(depth)
      const label = String(node.row[props.treeLabel ?? 'id'] ?? node.row.id)
      if (node.children.length) {
        const button = document.createElement('button')
        const open = expanded.value.has(node.row.id)
        button.type = 'button'
        button.className = 'bb-tree-toggle'
        button.textContent = open ? '▾' : '▸'
        button.setAttribute('aria-label', `${open ? '收起' : '展开'} ${label}`)
        button.setAttribute('aria-expanded', String(open))
        button.disabled = props.editing
        button.addEventListener('click', (event) => {
          event.stopPropagation()
          toggle(node.row.id)
        })
        button.addEventListener('dblclick', (event) => event.stopPropagation())
        cell.append(button)
      } else {
        const spacer = document.createElement('span')
        spacer.className = 'bb-tree-toggle'
        spacer.textContent = '·'
        spacer.setAttribute('aria-hidden', 'true')
        cell.append(spacer)
      }
      const kind = document.createElement('small')
      kind.className = node.summary ? 'bb-tree-summary' : 'bb-tree-detail'
      kind.textContent = node.summary ? '汇总' : '明细'
      const text = document.createElement('span')
      text.textContent = label
      cell.append(kind, text)
      return cell
    },
  }
  const displayColumns = computed(() =>
    props.tree ? [treeColumn, ...props.columns] : props.columns,
  )
  return { displayRows, displayColumns, expandAll, collapseAll }
}
