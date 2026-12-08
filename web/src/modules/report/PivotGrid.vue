<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { IconMinus, IconPlus } from '@arco-design/web-vue/es/icon'
import {
  formatPivotValue,
  pivotHeaderLevels,
  type GroupAxis,
  type Member,
  type PivotAxis,
  type PivotTable,
} from './reportPivot'

const props = defineProps<{
  table?: PivotTable
  rowFields: number[]
  columnFields: number[]
  measures: number[]
  compact: boolean
  dropAxis?: PivotAxis
}>()
const emit = defineEmits<{ toggle: [axis: GroupAxis, path: Member[]] }>()
defineSlots<{
  zone(props: { axis: Exclude<PivotAxis, 'available'> }): unknown
  empty(): unknown
}>()

const scroll = ref<HTMLElement>()
const viewportWidth = ref(Infinity)
let viewportObserver: ResizeObserver | undefined
onMounted(() => {
  if (!scroll.value || typeof ResizeObserver === 'undefined') return
  viewportObserver = new ResizeObserver(([entry]) => {
    if (entry) viewportWidth.value = entry.contentRect.width
  })
  viewportObserver.observe(scroll.value)
})
onBeforeUnmount(() => viewportObserver?.disconnect())

const widths = ref<Record<string, number>>({})
const rowColumns = computed(() => {
  const cornerWidth = props.measures.length > 1 ? 240 : 152
  if (props.compact) return [{ key: 'compact', label: '行标签', width: 206 }]
  if (!props.rowFields.length) return [{ key: 'project', label: '项目', width: cornerWidth }]
  return props.rowFields.map((id, index) => ({
    key: 'row:' + id,
    label: props.table?.rowDimensions[index]?.label,
    width: props.rowFields.length === 1 ? cornerWidth : 152,
  }))
})
const rowGeometry = computed(() => {
  let left = 0
  return rowColumns.value.map((column) => {
    const width = widths.value[column.key] ?? column.width
    const geometry = { ...column, width, left }
    left += width
    return geometry
  })
})

const dataColumns = computed(() => {
  const dimensions = props.columnFields.join(',')
  return (
    props.table?.columns.flatMap((column) =>
      props.table!.facts.map((fact, index) => {
        const key = 'data:' + dimensions + ':' + column.key + ':' + props.measures[index]
        return { column, fact, key, width: widths.value[key] ?? 154 }
      }),
    ) ?? []
  )
})
const rowWidth = computed(() => rowGeometry.value.reduce((sum, col) => sum + col.width, 0))
const freezeLimit = computed(() => viewportWidth.value - 88)
const freezeCorner = computed(() => rowWidth.value <= freezeLimit.value)
function frozenCell(start: number, span = 1) {
  const last = rowGeometry.value[start + span - 1]
  return (
    last &&
    (last.left + last.width <= freezeLimit.value ||
      (start === 0 && span === 1 && last.width <= viewportWidth.value - 44))
  )
}
function rowOffset(start: number, span = 1) {
  return frozenCell(start, span) ? { left: rowGeometry.value[start]!.left + 'px' } : undefined
}
const tableWidth = computed(() => {
  const values = dataColumns.value.reduce((sum, col) => sum + col.width, 0)
  return rowWidth.value + Math.max(values, 230)
})
const columnHeaders = computed(() =>
  props.table && dataColumns.value.length && props.columnFields.length
    ? pivotHeaderLevels(props.table.columns, props.columnFields.length)
    : [[]],
)
const rowHeaders = computed(() => {
  const rows: (ReturnType<typeof pivotHeaderLevels>[number][number] & { level: number })[][] =
    props.table?.rows.map(() => []) ?? []
  pivotHeaderLevels(props.table?.rows ?? [], props.rowFields.length).forEach((cells, level) => {
    for (const cell of cells) rows[cell.start]!.push({ ...cell, level })
  })
  return rows
})
const totalClass = (level: number, count: number, folded: boolean) =>
  !level || folded ? undefined : level === count ? 'total' : 'subtotal'
const groupLabel = (collapsed: boolean, label: string) => (collapsed ? '展开 ' : '折叠 ') + label

let resize: { pointer: number; key: string; start: number; width: number } | undefined
function resizeColumn(event: PointerEvent, key: string, width: number) {
  if (event.button !== 0 || !event.isPrimary) return
  event.preventDefault()
  const handle = event.currentTarget as HTMLElement
  handle.focus()
  handle.setPointerCapture(event.pointerId)
  resize = { pointer: event.pointerId, key, start: event.clientX, width }
}
function setWidth(key: string, width: number) {
  widths.value[key] = Math.max(76, Math.min(520, width))
}
function resizeMove(event: PointerEvent) {
  if (resize?.pointer === event.pointerId)
    setWidth(resize.key, resize.width + event.clientX - resize.start)
}
function resizeByKey(event: KeyboardEvent, key: string, width: number) {
  if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
  event.preventDefault()
  setWidth(key, width + (event.key === 'ArrowLeft' ? -12 : 12))
}
</script>

<template>
  <section class="pivot-grid" aria-label="透视网格">
    <div class="grid-page"><slot name="zone" axis="pages" /></div>
    <div ref="scroll" class="pivot-scroll" tabindex="0" aria-label="透视表，可滚动">
      <table data-testid="ba-result" :style="{ width: 'max(100%, ' + tableWidth + 'px)' }">
        <colgroup>
          <col
            v-for="column in rowGeometry"
            :key="column.key"
            :style="{ width: column.width + 'px' }"
          />
          <col
            v-for="column in dataColumns"
            :key="column.key"
            :style="{ width: column.width + 'px' }"
          />
          <col />
        </colgroup>
        <thead>
          <tr>
            <td
              class="field-area"
              :class="{ frozen: freezeCorner, 'drop-target': dropAxis === 'measures' }"
              data-pivot-drop="measures"
              :colspan="rowColumns.length"
            >
              <slot name="zone" axis="measures" />
            </td>
            <td
              class="field-area"
              :class="{ 'drop-target': dropAxis === 'columns' }"
              data-pivot-drop="columns"
              :colspan="dataColumns.length + 1"
            >
              <slot name="zone" axis="columns" />
            </td>
          </tr>
          <tr v-for="(cells, level) in columnHeaders" :key="level">
            <td
              v-if="level === 0"
              class="field-area"
              :class="{ frozen: freezeCorner, 'drop-target': dropAxis === 'rows' }"
              data-pivot-drop="rows"
              :rowspan="columnHeaders.length"
              :colspan="rowColumns.length"
            >
              <slot name="zone" axis="rows" />
            </td>
            <th
              v-for="cell in cells"
              :key="cell.start"
              :colspan="cell.length * measures.length"
              :rowspan="cell.span"
              :class="['column-group', cell.kind, { 'drop-target': dropAxis === 'columns' }]"
              data-pivot-drop="columns"
              scope="colgroup"
            >
              <span class="heading-content" :title="cell.label">
                <button
                  v-if="cell.path"
                  type="button"
                  class="group-toggle"
                  :aria-label="groupLabel(cell.collapsed, cell.label)"
                  :aria-expanded="!cell.collapsed"
                  @click="emit('toggle', 'columns', cell.path)"
                >
                  <IconPlus v-if="cell.collapsed" />
                  <IconMinus v-else />
                </button>
                <span>{{ cell.label }}</span>
              </span>
            </th>
            <td
              v-if="level === 0"
              class="column-group grid-fill"
              :class="{ 'drop-target': dropAxis === 'columns' }"
              data-pivot-drop="columns"
              :colspan="cells.length ? 1 : dataColumns.length + 1"
              :rowspan="columnHeaders.length"
              aria-hidden="true"
            />
          </tr>
          <tr class="grid-leaves">
            <th
              v-for="(column, index) in rowGeometry"
              :key="column.key"
              scope="col"
              :class="{ frozen: frozenCell(index) }"
              :style="rowOffset(index)"
            >
              <span class="heading-content" :title="column.label">
                <span>{{ column.label }}</span>
              </span>
              <span
                class="column-resize"
                role="separator"
                tabindex="0"
                aria-orientation="vertical"
                :aria-label="'调整列宽 ' + column.label"
                :aria-valuemin="76"
                :aria-valuemax="520"
                :aria-valuenow="column.width"
                @pointerdown="resizeColumn($event, column.key, column.width)"
                @pointermove="resizeMove"
                @lostpointercapture="resize = undefined"
                @keydown="resizeByKey($event, column.key, column.width)"
              />
            </th>
            <th
              v-for="{ column, fact, key, width } in dataColumns"
              :key="key"
              scope="col"
              :class="totalClass(column.level, columnFields.length, column.collapsed)"
            >
              <span class="heading-content" :title="fact.label">
                <span>{{ fact.label }}</span>
              </span>
              <span
                class="column-resize"
                role="separator"
                tabindex="0"
                aria-orientation="vertical"
                :aria-label="
                  '调整列宽 ' + [...column.labels.filter(Boolean), fact.label].join(' / ')
                "
                :aria-valuemin="76"
                :aria-valuemax="520"
                :aria-valuenow="width"
                @pointerdown="resizeColumn($event, key, width)"
                @pointermove="resizeMove"
                @lostpointercapture="resize = undefined"
                @keydown="resizeByKey($event, key, width)"
              />
            </th>
            <td class="grid-fill" aria-hidden="true" />
          </tr>
        </thead>
        <tbody v-if="table?.rows.length">
          <tr
            v-for="(row, index) in table.rows"
            :key="row.key"
            :class="totalClass(row.level, rowFields.length, row.collapsed)"
          >
            <th
              v-if="!rowFields.length"
              scope="row"
              class="row-heading"
              :class="{ frozen: frozenCell(0), 'drop-target': dropAxis === 'rows' }"
              data-pivot-drop="rows"
            >
              汇总
            </th>
            <th
              v-else-if="compact"
              scope="row"
              class="row-heading"
              :class="{ frozen: frozenCell(0), 'drop-target': dropAxis === 'rows' }"
              data-pivot-drop="rows"
            >
              <span
                v-for="cell in rowHeaders[index]"
                :key="cell.level"
                class="heading-content tree-label"
                :style="{ paddingInlineStart: cell.level * 14 + 'px' }"
                :title="cell.label"
              >
                <button
                  v-if="cell.path"
                  type="button"
                  class="group-toggle"
                  :aria-label="groupLabel(cell.collapsed, cell.label)"
                  :aria-expanded="!cell.collapsed"
                  @click="emit('toggle', 'rows', cell.path)"
                >
                  <IconPlus v-if="cell.collapsed" />
                  <IconMinus v-else />
                </button>
                <span>{{ cell.label }}</span>
              </span>
            </th>
            <template v-else>
              <th
                v-for="cell in rowHeaders[index]"
                :key="cell.level"
                :scope="cell.length > 1 ? 'rowgroup' : 'row'"
                class="row-heading"
                :class="[
                  cell.kind,
                  { frozen: frozenCell(cell.level, cell.span), 'drop-target': dropAxis === 'rows' },
                ]"
                data-pivot-drop="rows"
                :style="rowOffset(cell.level, cell.span)"
                :rowspan="cell.length"
                :colspan="cell.span"
              >
                <span class="heading-content" :title="cell.label">
                  <button
                    v-if="cell.path"
                    type="button"
                    class="group-toggle"
                    :aria-label="groupLabel(cell.collapsed, cell.label)"
                    :aria-expanded="!cell.collapsed"
                    @click="emit('toggle', 'rows', cell.path)"
                  >
                    <IconPlus v-if="cell.collapsed" />
                    <IconMinus v-else />
                  </button>
                  <span>{{ cell.label }}</span>
                </span>
              </th>
            </template>
            <td
              v-for="{ column, fact, key } in dataColumns"
              :key="key"
              :class="totalClass(column.level, columnFields.length, column.collapsed)"
            >
              {{ formatPivotValue(row.cells.get(column.key)?.[fact.key], fact.format) }}
            </td>
            <td class="grid-fill" aria-hidden="true" />
          </tr>
        </tbody>
      </table>
      <slot v-if="!table?.rows.length" name="empty" />
    </div>
  </section>
</template>

<style scoped>
.pivot-grid {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  background: var(--color-bg-2);
}
.grid-page {
  border-bottom: 1px solid var(--color-border-3);
}
.pivot-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  --sheet-line: color-mix(in srgb, var(--color-border-2) 38%, transparent);
  background-image:
    repeating-linear-gradient(to bottom, transparent 0 28px, var(--sheet-line) 28px 29px),
    repeating-linear-gradient(to right, transparent 0 153px, var(--sheet-line) 153px 154px);
}
table {
  table-layout: fixed;
  border-collapse: separate;
  border-spacing: 0;
  white-space: nowrap;
}
th,
td {
  position: relative;
  height: 29px;
  padding: 4px 9px;
  border-right: 1px solid var(--color-border-2);
  border-bottom: 1px solid var(--color-border-2);
  text-align: left;
  box-sizing: border-box;
}
thead {
  position: sticky;
  z-index: 3;
  top: 0;
}
thead th {
  background: var(--color-fill-2);
  font-weight: 600;
  font-size: 12px;
}
.frozen {
  position: sticky;
  left: 0;
  z-index: 1;
}
.drop-target {
  background: var(--color-primary-light-2) !important;
  outline: 2px dashed var(--color-primary-6);
  outline-offset: -3px;
}
.field-area {
  height: auto;
  padding: 0;
  background: var(--color-primary-light-1);
  border-color: var(--color-border-3);
}
.column-group {
  background: var(--color-primary-light-1);
}
.grid-leaves th {
  border-bottom-color: var(--color-border-3);
}
.heading-content {
  display: flex;
  align-items: center;
  gap: 4px;
}
.heading-content > span {
  overflow: hidden;
  text-overflow: ellipsis;
}
.row-heading {
  vertical-align: top;
  font-weight: 500;
  background: var(--color-bg-2);
}
.tree-label + .tree-label {
  margin-top: 4px;
}
tbody td {
  text-align: right;
  background: var(--color-bg-2);
  font-variant-numeric: tabular-nums;
  overflow: hidden;
  text-overflow: ellipsis;
}
tbody tr:nth-child(even) > :not(.total, .subtotal) {
  background: var(--color-fill-1);
}
.subtotal,
tbody tr.subtotal > * {
  background: var(--color-fill-2);
  font-weight: 600;
}
.total,
tbody tr.total > * {
  background: var(--color-primary-light-2);
  font-weight: 600;
}
tbody tr:hover > *,
tbody tr:hover > :not(.total, .subtotal) {
  background: var(--color-primary-light-1);
}
.grid-fill {
  padding-inline: 0;
  border-right: 0;
}
.grid-leaves .grid-fill {
  background: var(--color-fill-1);
}
tbody tr > .grid-fill,
tbody tr:hover > .grid-fill {
  background: transparent;
}
.group-toggle {
  display: inline-grid;
  flex: none;
  place-items: center;
  width: 17px;
  height: 17px;
  padding: 0;
  border: 1px solid var(--color-border-3);
  border-radius: var(--border-radius-small);
  background: var(--color-bg-2);
  color: var(--color-text-2);
  cursor: pointer;
}
.group-toggle:hover {
  color: rgb(var(--primary-6));
}
.column-resize {
  position: absolute;
  z-index: 1;
  inset: 0 0 0 auto;
  width: 7px;
  cursor: col-resize;
  touch-action: none;
}
.column-resize:hover,
.column-resize:focus-visible {
  background: var(--color-primary-light-3);
}
</style>
