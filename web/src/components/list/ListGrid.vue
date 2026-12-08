<script setup lang="ts">
import { optionRowClasses, styleTones, type LegendGroup } from './optionStyles'
import { AgGridVue } from 'ag-grid-vue3'
import {
  AllCommunityModule,
  ModuleRegistry,
  themeQuartz,
  type ColDef,
  type GridApi,
  type RowClassParams,
  type CellValueChangedEvent,
  type ColumnResizedEvent,
  type SortChangedEvent,
} from 'ag-grid-community'
import type { Row, TreeConfig } from '../../api'
import { computed, nextTick, ref, watch } from 'vue'
import { useGridViewport } from '../../composables/useGridViewport'
import { useTreeGrid } from '../../modules/tree/useTreeGrid'
import { useDragSelect } from '../common/useDragSelect'
// Registered with the grid itself so AG Grid stays out of the startup bundle (P1).
ModuleRegistry.registerModules([AllCommunityModule])
const props = defineProps<{
  firstIds?: number[]
  highlightedIds?: number[]
  legends?: LegendGroup[]
  rows: Row[]
  columns: ColDef[]
  loading: boolean
  editing: boolean
  sortPriority: (key: string) => number | undefined
  compact?: boolean
  pageSize?: number
  filtered?: boolean
  tree?: TreeConfig
  treeLabel?: string
  /** Column widths the user chose before, by column id. */
  widths?: Record<string, number>
}>()
const { displayRows, displayColumns, expandAll, collapseAll } = useTreeGrid(props)
// A copied child can belong to a collapsed tree branch. Show it once at the top.
const gridRows = computed(() => {
  if (!props.tree || !props.firstIds?.length) return displayRows.value
  const first = props.rows.filter((row) => props.firstIds!.includes(row.id))
  return [...first, ...displayRows.value.filter((row) => !props.firstIds!.includes(row.id))]
})
const sizedColumns = computed(() =>
  displayColumns.value.map((column) => {
    const id = column.colId ?? column.field
    const width = id ? props.widths?.[String(id)] : undefined
    return width ? { ...column, width } : column
  }),
)
const emit = defineEmits<{
  clear: []
  ready: [api: GridApi]
  columnsReady: []
  headerSort: [key: string, multi: boolean]
  changed: [event: CellValueChangedEvent]
  sort: [event: SortChangedEvent]
  resized: []
  select: [rows: Row[]]
  open: [id: number]
}>()
const context = {
  sortColumn: (key: string, multi: boolean) => emit('headerSort', key, multi),
  sortPriority: (key: string) => props.sortPriority(key),
}
const rowClassRules = {
  'list-copied-row': (params: RowClassParams<Row>) =>
    !!params.data && !!props.highlightedIds?.includes(params.data.id),
  ...Object.fromEntries(
    styleTones.map((tone) => [
      'list-row-' + tone,
      (params: RowClassParams<Row>) =>
        optionRowClasses(props.legends ?? [], params.data).includes('list-row-' + tone),
    ]),
  ),
}
const theme = themeQuartz.withParams({
  accentColor: 'rgb(var(--primary-6))',
  selectedRowBackgroundColor: 'var(--color-primary-light-2)',
  rowHoverColor: 'var(--color-primary-light-1)',
  backgroundColor: 'var(--color-bg-2)',
  foregroundColor: 'var(--color-text-1)',
  headerBackgroundColor: 'var(--color-fill-2)',
  headerTextColor: 'var(--color-text-2)',
  borderColor: 'var(--color-border-2)',
  fontFamily: 'Inter, "PingFang SC", "Microsoft YaHei", sans-serif',
  fontSize: 'var(--density-font)',
  rowHeight: 'var(--density-row)',
  headerHeight: 'var(--density-grid-header)',
  wrapperBorderRadius: 'var(--density-radius)',
})
const container = ref<HTMLElement>()
let gridApi: GridApi | undefined
watch(gridRows, async (rows) => {
  if (!props.tree || !gridApi || gridApi.isDestroyed()) return
  const visible = new Set(rows.map((row) => row.id))
  gridApi.forEachNode((node) => {
    if (node.isSelected() && !visible.has(node.data?.id)) node.setSelected(false)
  })
  await nextTick()
  if (!gridApi.isDestroyed()) gridApi.refreshCells({ columns: ['_bb_tree'], force: true })
})
// Drag over rows to check them (portalcontrol._initGridSelectionControl, jQuery selectable).
useDragSelect(
  container,
  '.ag-center-cols-container .ag-row',
  (indexes) => {
    if (!gridApi || gridApi.isDestroyed()) return
    gridApi.forEachNode((node) => {
      if (node.rowIndex != null && indexes.includes(node.rowIndex)) node.setSelected(true)
    })
  },
  (row) => Number(row.getAttribute('row-index') ?? -1),
)
watch([() => props.legends, () => props.highlightedIds], () => {
  if (gridApi && !gridApi.isDestroyed()) gridApi.redrawRows()
})
const { measureChrome } = useGridViewport(container, () => !!props.compact)
// Only a finished drag by the user counts; API-driven resizes (restoring widths) are not saved again.
function columnResized(event: ColumnResizedEvent) {
  if (event.finished && event.source === 'uiColumnResized') emit('resized')
}
function selectCopiedRow(api: GridApi) {
  const ids = props.highlightedIds
  if (!ids?.length) return
  for (const id of ids) api.getRowNode(String(id))?.setSelected(true)
  const first = api.getRowNode(String(ids[0]))
  if (first) api.ensureNodeVisible(first, 'top')
}
function ready(api: GridApi) {
  gridApi = api
  emit('ready', api)
  measureChrome()
}
</script>
<template>
  <div
    ref="container"
    :class="['list-grid-container', { 'child-grid-container': compact, 'bb-tree-grid': tree }]"
    :style="
      compact
        ? { '--child-grid-rows': tree ? (pageSize ?? 10) : Math.max(pageSize ?? 10, rows.length) }
        : undefined
    "
  >
    <div v-if="tree" class="bb-tree-tools" aria-label="树形显示">
      <a-button size="small" :disabled="editing || loading" @click="expandAll">全部展开</a-button>
      <a-button size="small" :disabled="editing || loading" @click="collapseAll">全部收起</a-button>
      <span>显示 {{ displayRows.length }} / {{ rows.length }} 条</span>
    </div>
    <AgGridVue
      :theme="theme"
      :suppress-no-rows-overlay="true"
      :context="context"
      :row-data="gridRows"
      :row-class-rules="rowClassRules"
      :get-row-id="(params) => String(params.data.id)"
      :column-defs="sizedColumns"
      :row-selection="{ mode: 'multiRow', enableClickSelection: false }"
      :selection-column-def="{ pinned: 'left', width: 44 }"
      :loading="loading"
      :sorting-order="['asc', 'desc']"
      multi-sort-key="ctrl"
      :stop-editing-when-cells-lose-focus="true"
      :locale-text="{
        noRowsToShow: '没有符合条件的数据',
        loadingOoo: '正在加载…',
        ariaRowSelect: '选择行',
        ariaRowDeselect: '取消选择行',
        ariaSelectAllRows: '选择全部行',
      }"
      :class="['list-grid', { 'list-grid-compact': compact }]"
      @cell-value-changed="emit('changed', $event)"
      @grid-ready="ready($event.api)"
      @row-data-updated="selectCopiedRow($event.api)"
      @new-columns-loaded="emit('columnsReady')"
      @sort-changed="emit('sort', $event)"
      @column-resized="columnResized"
      @selection-changed="emit('select', $event.api.getSelectedRows())"
      @row-double-clicked="!editing && $event.data && emit('open', $event.data.id)"
    />
    <div v-if="!loading && !rows.length" class="grid-empty">
      <span aria-hidden="true">▤</span>
      <p>暂无数据</p>
      <a-button v-if="filtered" type="text" @click="emit('clear')">清除过滤</a-button>
    </div>
  </div>
</template>

<style>
.list-grid .ag-row.list-copied-row .ag-cell {
  background-color: var(--color-success-light-2, #e3f6e7);
}
.bb-tree-grid {
  display: flex;
  flex-direction: column;
}
.bb-tree-grid > .list-grid {
  flex: 1 1 auto;
  min-height: calc(var(--density-grid-header) + 10 * var(--density-row) + 18px);
}
.bb-tree-tools {
  display: flex;
  align-items: center;
  gap: var(--density-gap);
  padding: var(--density-small) var(--density-gap);
  flex: none;
}
.bb-tree-cell {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.bb-tree-toggle {
  display: inline-block;
  width: 20px;
  padding: 0;
  border: 0;
  color: var(--color-text-2);
  background: transparent;
  cursor: pointer;
  text-align: center;
  flex: none;
}
.bb-tree-summary,
.bb-tree-detail {
  color: var(--color-text-3);
  flex: none;
}
.bb-tree-summary {
  color: rgb(var(--primary-6));
  font-weight: 600;
}
</style>
