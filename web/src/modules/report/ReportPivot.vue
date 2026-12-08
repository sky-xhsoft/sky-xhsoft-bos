<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import {
  IconDownload,
  IconDragDotVertical,
  IconExpand,
  IconLayout,
  IconMenuFold,
  IconMenuUnfold,
  IconRefresh,
  IconShrink,
  IconPrinter,
  IconSort,
  IconSwap,
  IconUnorderedList,
} from '@arco-design/web-vue/es/icon'
import PivotGrid from './PivotGrid.vue'
import PivotAxisZone from './PivotAxisZone.vue'
import PivotField from './PivotField.vue'
import { usePivotDrag } from './usePivotDrag'
import {
  canPlace,
  checkField,
  fieldAxis,
  exportPivot,
  getPivot,
  initialPivot,
  moveField,
  moveFieldByStep,
  pivotAxes,
  pivotGridRecords,
  reportPivotTable,
  rotatePivot,
  runPivot,
  setMembers,
  setAllGroups,
  setPivotSort,
  toggleSubtotal,
  type GroupAxis,
  type Member,
  type MemberSelection,
  type PivotAxis,
  type PivotExportFormat,
  type PivotLayout,
  type PivotMetadata,
  type PivotPage,
  type PivotResult,
} from './reportPivot'

const props = defineProps<{ id: number; run: string }>()
const root = ref<HTMLElement>()
const catalogOpen = ref(true)
const compact = ref(false)
const query = ref('')
const reload = ref(0)
const meta = ref<PivotMetadata>()
const layout = ref<PivotLayout>()
const result = ref<PivotResult>()
const page = ref<PivotPage>({ row: 0, column: 0 })
const loading = ref(true)
const working = ref(false)
const error = ref('')
const actionError = ref('')
const dialog = ref<'sort' | 'fields' | 'export'>()
const sortField = ref(0)
const sortMeasure = ref(0)
const sortDirection = ref('asc')
const displayed = ref<number[]>([])
const exportFormat = ref<PivotExportFormat>('xlsx')
const exportTotals = ref(true)
const lifetime = new AbortController()
let printFrame: HTMLIFrameElement | undefined

const table = computed(() => (result.value ? reportPivotTable(result.value, true) : undefined))
const fields = computed(
  () =>
    new Map([
      ...(meta.value?.dimensions.map((d) => [d.id, d.label] as const) ?? []),
      ...(meta.value?.measures.map((m) => [-m.id, m.label] as const) ?? []),
    ]),
)
const sortFields = computed(() => [...(layout.value?.rows ?? []), ...(layout.value?.columns ?? [])])
const sortMeasures = computed(() => [
  ...(layout.value?.measures ?? []),
  ...(layout.value?.available.filter((id) => id < 0) ?? []),
])
const title = (id: number) => fields.value.get(id) ?? String(id)
const selection = (id: number) => layout.value?.view.members.find((value) => value.id === id)
const allowed = (id: number, target: PivotAxis) =>
  !!meta.value &&
  canPlace(meta.value, id, target) &&
  // The data area keeps at least one field: its last measure can only leave for 可用字段.
  !(
    layout.value &&
    layout.value.measures.length === 1 &&
    fieldAxis(layout.value, id) === 'measures' &&
    (target === 'rows' || target === 'columns' || target === 'pages')
  )
const axisLabel = (axis: PivotAxis) => pivotAxes.find(({ key }) => key === axis)!.label
const catalogGroups = computed(() => {
  const search = query.value.trim().toLocaleLowerCase()
  const match = (id: number) => title(id).toLocaleLowerCase().includes(search)
  return [
    { label: '维度', ids: (meta.value?.dimensions ?? []).map(({ id }) => id).filter(match) },
    { label: '度量', ids: (meta.value?.measures ?? []).map(({ id }) => -id).filter(match) },
  ]
})
const filterSummary = computed(() =>
  (layout.value?.view.members ?? [])
    .map((filter) => {
      const details =
        filter.values.length === 1 && !filter.exclude
          ? filter.values[0] === null
            ? '(空值)'
            : filter.values[0] || '(空字符串)'
          : (filter.exclude ? '排除 ' : '已选 ') + filter.values.length + ' 项'
      return title(filter.id) + ' · ' + details
    })
    .join('；'),
)
const { drag, start, update, finish, cancel } = usePivotDrag(root, allowed, place, () => {
  actionError.value = '此度量只能放在数据区'
})

void getPivot(props.id, props.run, lifetime.signal)
  .then((data) => {
    meta.value = data
    layout.value = initialPivot(data)
  })
  .catch((e: Error) => {
    if (lifetime.signal.aborted) return
    error.value = e.message
    loading.value = false
  })

onBeforeUnmount(() => {
  lifetime.abort()
  printFrame?.remove()
})

watch(
  layout,
  () => {
    page.value = { row: 0, column: 0 }
    result.value = undefined
  },
  { flush: 'sync' },
)
watch([layout, page, reload], async ([next, nextPage], _, onCleanup) => {
  if (!next) return
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  error.value = ''
  actionError.value = ''
  if (!next.measures.length) {
    result.value = undefined
    loading.value = false
    return
  }
  loading.value = true
  try {
    const data = await runPivot(props.id, props.run, next, controller.signal, nextPage)
    if (!controller.signal.aborted) result.value = data
  } catch (e) {
    if (controller.signal.aborted) return
    error.value = (e as Error).message
    result.value = undefined
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
})

function place(id: number, target: PivotAxis, before?: number) {
  if (layout.value && allowed(id, target))
    layout.value = moveField(layout.value, id, target, before)
}
function step(field: number, direction: -1 | 1) {
  if (layout.value) layout.value = moveFieldByStep(layout.value, field, direction)
}
function moveChoice(field: number, choice: string) {
  if (!layout.value) return
  if (choice === 'earlier' || choice === 'later') step(field, choice === 'earlier' ? -1 : 1)
  else if (choice === 'footer') layout.value = toggleSubtotal(layout.value, field)
  else if (choice === 'sort') openSort(field)
  else if (choice === 'asc' || choice === 'desc')
    layout.value = setPivotSort(layout.value, field, 0, choice === 'desc')
  else {
    const target = pivotAxes.find(({ key }) => key === choice)
    if (target) place(field, target.key)
  }
}
function check(field: number, checked: boolean) {
  if (layout.value) layout.value = checkField(layout.value, field, checked)
}
function toggleTotals() {
  if (!layout.value) return
  const show = !layout.value.row_totals && !layout.value.column_totals
  layout.value = { ...layout.value, row_totals: show, column_totals: show }
}
function setGroups(collapsed: boolean) {
  if (layout.value) layout.value = setAllGroups(layout.value, collapsed)
}
function filter(field: number, member: MemberSelection) {
  if (layout.value) layout.value = setMembers(layout.value, field, member)
}
function toggleGroup(axis: GroupAxis, path: Member[]) {
  if (!layout.value || loading.value) return
  const key = layout.value.view.collapse_all
    ? (`expanded_${axis}` as const)
    : (`collapsed_${axis}` as const)
  const groups = layout.value.view[key]
  const encoded = JSON.stringify(path)
  const remaining = groups.filter((group) => JSON.stringify(group) !== encoded)
  if (remaining.length === groups.length && groups.length >= 500) {
    actionError.value = '每个区域最多设置 500 个单独展开或折叠的分组'
    return
  }
  layout.value = {
    ...layout.value,
    view: {
      ...layout.value.view,
      [key]: remaining.length === groups.length ? [...groups, path] : remaining,
    },
  }
}
function selectSortField(id: number) {
  sortField.value = id
  const rule = layout.value?.view.sorts.find((value) => value.id === id)
  sortMeasure.value = rule?.measure ?? 0
  sortDirection.value = rule?.desc ? 'desc' : 'asc'
}
function openSort(field?: number) {
  const first = field ?? sortFields.value[0]
  if (first === undefined) return
  selectSortField(first)
  dialog.value = 'sort'
}
function saveSort() {
  if (!layout.value) return
  layout.value = setPivotSort(
    layout.value,
    sortField.value,
    sortMeasure.value,
    sortDirection.value === 'desc',
  )
  dialog.value = undefined
}
function openFields() {
  if (!layout.value) return
  displayed.value = [...layout.value.measures]
  dialog.value = 'fields'
}
function saveFields() {
  let next = layout.value
  if (!next || displayed.value.length === 0) return
  for (const field of next.measures) {
    if (!displayed.value.includes(field)) next = moveField(next, field, 'available')
  }
  for (const field of displayed.value) {
    if (next.available.includes(field)) next = moveField(next, field, 'measures')
  }
  layout.value = next
  dialog.value = undefined
}
function browse(axis: 'row' | 'column', step: number) {
  if (!result.value) return
  page.value = {
    row: result.value.row_page + (axis === 'row' ? step : 0),
    column: result.value.column_page + (axis === 'column' ? step : 0),
  }
}
function openExport() {
  actionError.value = ''
  dialog.value = 'export'
}
async function download() {
  if (!layout.value || !meta.value) return
  working.value = true
  actionError.value = ''
  try {
    await exportPivot(
      props.id,
      props.run,
      layout.value,
      meta.value.name,
      exportFormat.value,
      exportTotals.value,
      lifetime.signal,
    )
    dialog.value = undefined
  } catch (e) {
    if (!lifetime.signal.aborted) actionError.value = (e as Error).message
  } finally {
    working.value = false
  }
}
async function print() {
  if (!layout.value || !meta.value) return
  working.value = true
  actionError.value = ''
  try {
    const full = await runPivot(props.id, props.run, layout.value, lifetime.signal)
    if (lifetime.signal.aborted) return
    printFrame?.remove()
    printFrame = document.createElement('iframe')
    printFrame.title = '透视表打印预览'
    Object.assign(printFrame.style, {
      position: 'fixed',
      left: '-1200px',
      top: '0',
      width: '1000px',
      height: '1px',
      border: '0',
    })
    document.body.append(printFrame)
    const doc = printFrame.contentDocument!
    doc.title = meta.value.name
    const style = doc.createElement('style')
    style.textContent =
      'body{font:12px sans-serif;color:#222}table{border-collapse:collapse;width:100%}' +
      'th,td{border:1px solid #aaa;padding:5px;text-align:left;overflow-wrap:anywhere}' +
      'thead{display:table-header-group}tr{break-inside:avoid}'
    doc.head.append(style)
    const heading = doc.createElement('h1')
    heading.textContent = meta.value.name
    const count = doc.createElement('p')
    count.textContent = '事实数据 ' + full.source_rows + ' 行'
    const grid = doc.createElement('table')
    const [headers, ...rows] = pivotGridRecords(reportPivotTable(full, true))
    const caption = grid.createTHead().insertRow()
    for (const text of headers!) {
      const cell = doc.createElement('th')
      cell.scope = 'col'
      cell.textContent = text
      caption.append(cell)
    }
    const body = grid.createTBody()
    for (const record of rows) {
      const row = body.insertRow()
      for (const text of record) row.insertCell().textContent = text
    }
    doc.body.append(heading, count, grid)
    printFrame.contentWindow!.print()
  } catch (e) {
    if (!lifetime.signal.aborted) actionError.value = (e as Error).message
  } finally {
    working.value = false
  }
}
</script>

<template>
  <section ref="root" class="report-pivot" data-testid="report-pivot" @keydown.esc.capture="cancel">
    <template v-if="layout && meta">
      <div class="pivot-toolbar" role="toolbar" aria-label="透视表工具">
        <div class="tools">
          <a-button
            size="small"
            :type="catalogOpen ? 'secondary' : 'text'"
            :aria-pressed="catalogOpen"
            @click="catalogOpen = !catalogOpen"
          >
            <template #icon>
              <IconMenuFold v-if="catalogOpen" />
              <IconMenuUnfold v-else />
            </template>
            字段列表
          </a-button>
          <a-button size="small" type="text" @click="layout = rotatePivot(layout)">
            <template #icon><IconSwap /></template>
            旋转坐标轴
          </a-button>
          <a-button size="small" type="text" :aria-pressed="compact" @click="compact = !compact">
            <template #icon><IconLayout /></template>
            {{ compact ? '表格式' : '树形行头' }}
          </a-button>
        </div>
        <div class="tools">
          <a-button size="small" type="text" :disabled="!sortFields.length" @click="openSort()">
            <template #icon><IconSort /></template>
            数据排序
          </a-button>
          <a-button size="small" type="text" @click="openFields">
            <template #icon><IconUnorderedList /></template>
            选择数据显示列
          </a-button>
          <a-button
            size="small"
            type="text"
            :aria-pressed="layout.row_totals || layout.column_totals"
            @click="toggleTotals"
          >
            <template #icon><span class="sum-icon" aria-hidden="true">Σ</span></template>
            显示合计
          </a-button>
        </div>
        <div class="tools">
          <a-button
            size="small"
            type="text"
            :disabled="layout.rows.length < 2 && layout.columns.length < 2"
            @click="setGroups(false)"
          >
            <template #icon><IconExpand /></template>
            展开全部
          </a-button>
          <a-button
            size="small"
            type="text"
            :disabled="layout.rows.length < 2 && layout.columns.length < 2"
            @click="setGroups(true)"
          >
            <template #icon><IconShrink /></template>
            折叠全部
          </a-button>
        </div>
        <div class="tools file-tools">
          <a-button
            size="small"
            type="text"
            :disabled="loading || working || !result?.source_rows"
            @click="print"
          >
            <template #icon><IconPrinter /></template>
            打印预览
          </a-button>
          <a-button
            size="small"
            type="text"
            :disabled="loading || !layout.measures.length"
            @click="reload++"
          >
            <template #icon><IconRefresh /></template>
            刷新
          </a-button>
          <a-button
            v-if="meta.can_export"
            type="primary"
            size="small"
            :disabled="loading || working || !result?.source_rows"
            @click="openExport"
          >
            <template #icon><IconDownload /></template>
            导出
          </a-button>
        </div>
      </div>
      <div class="pivot-workspace">
        <div class="pivot-results" :aria-busy="loading">
          <a-alert v-if="error || (actionError && dialog !== 'export')" type="error">
            {{ error || actionError }}
          </a-alert>
          <PivotGrid
            :table="result?.source_rows ? table : undefined"
            :row-fields="layout.rows"
            :column-fields="layout.columns"
            :measures="layout.measures"
            :compact="compact"
            :drop-axis="drag?.drop?.axis"
            @toggle="toggleGroup"
          >
            <template #zone="{ axis }">
              <PivotAxisZone
                :axis="axis"
                :label="axisLabel(axis)"
                :empty="!layout[axis].length"
                :active="drag?.drop?.axis === axis"
                :insert-at-end="drag?.drop?.axis === axis && drag.drop.before === undefined"
              >
                <PivotField
                  v-for="(field, index) in layout[axis]"
                  :id="props.id"
                  :key="field"
                  :run="props.run"
                  :field="field"
                  :label="title(field)"
                  :axis="axis"
                  :class="{
                    'pivot-insertion': drag?.drop?.axis === axis && drag.drop.before === field,
                  }"
                  :selection="selection(field)"
                  :sort="layout.view.sorts.find((rule) => rule.id === field)"
                  :subtotal="
                    (axis === 'rows' || axis === 'columns') && index + 1 < layout[axis].length
                      ? layout.view.footers.includes(field)
                      : undefined
                  "
                  :allowed="allowed"
                  :earlier="index > 0"
                  :later="index + 1 < layout[axis].length"
                  @start="start($event, field)"
                  @update="update"
                  @finish="finish"
                  @cancel="cancel"
                  @step="step(field, $event)"
                  @choice="moveChoice(field, $event)"
                  @change="filter(field, $event)"
                />
              </PivotAxisZone>
            </template>
            <template #empty>
              <div class="pivot-empty">
                <a-spin v-if="loading" tip="正在汇总…" />
                <a-empty
                  v-else-if="!layout.measures.length"
                  description="请在数据区放入至少一个字段"
                />
                <a-empty v-else-if="!error && result" description="没有符合条件的数据" />
              </div>
            </template>
          </PivotGrid>
        </div>
        <aside
          v-if="catalogOpen"
          class="field-catalog"
          :class="{ 'drop-axis': drag?.drop?.axis === 'available' }"
          aria-label="字段列表"
          data-testid="pivot-available"
          data-pivot-drop="available"
        >
          <div class="catalog-heading">
            <strong>字段列表</strong>
            <span v-if="drag?.drop?.axis === 'available'">松开移除字段</span>
          </div>
          <div class="catalog-search">
            <a-input
              v-model="query"
              allow-clear
              size="small"
              placeholder="搜索字段"
              aria-label="搜索字段"
            />
          </div>
          <div class="catalog-fields">
            <template v-for="group in catalogGroups" :key="group.label">
              <section v-if="group.ids.length" class="catalog-group" :aria-label="group.label">
                <div class="catalog-group-label">{{ group.label }}</div>
                <PivotField
                  v-for="field in group.ids"
                  :id="props.id"
                  :key="field"
                  :run="props.run"
                  :field="field"
                  :label="title(field)"
                  :axis="fieldAxis(layout, field)!"
                  :allowed="allowed"
                  catalog
                  @start="start($event, field)"
                  @update="update"
                  @finish="finish"
                  @cancel="cancel"
                  @step="step(field, $event)"
                  @choice="moveChoice(field, $event)"
                >
                  <input
                    class="field-checkbox"
                    type="checkbox"
                    :aria-label="title(field) + ' 加入透视表'"
                    :checked="fieldAxis(layout, field) !== 'available'"
                    @change="check(field, ($event.target as HTMLInputElement).checked)"
                  />
                  <template #assignment>
                    <span v-if="fieldAxis(layout, field) !== 'available'" class="field-assignment">
                      {{ axisLabel(fieldAxis(layout, field)!) }}
                    </span>
                  </template>
                </PivotField>
              </section>
            </template>
            <div
              v-if="catalogGroups.every((group) => !group.ids.length)"
              class="catalog-group-label"
            >
              无匹配字段
            </div>
          </div>
        </aside>
      </div>
    </template>
    <a-alert v-else-if="error" type="error">{{ error }}</a-alert>
    <a-spin v-else class="initial-loading" tip="正在打开透视表…" />
    <Teleport to="body">
      <div
        v-if="drag"
        class="pivot-drag-ghost"
        :class="{ invalid: !drag.drop }"
        :style="{ left: drag.x + 'px', top: drag.y + 'px' }"
        aria-hidden="true"
      >
        <IconDragDotVertical />
        {{ title(drag.field) }}
        <span v-if="drag.invalid">此区域不可放置</span>
      </div>
    </Teleport>
    <div class="pivot-status" aria-live="polite">
      <span v-if="result && !loading" class="pivot-count">
        事实数据 {{ result.source_rows.toLocaleString('zh-CN') }} 行
      </span>
      <span v-if="result && !loading && result.source_rows">
        {{ result.row_groups }} 行组 · {{ result.column_groups }} 列组
      </span>
      <span v-if="loading">正在读取授权结果</span>
      <span v-if="layout" class="filter-summary" :title="filterSummary">
        筛选 {{ filterSummary || '无' }}
      </span>
      <div
        v-if="result && !loading && (result.row_pages > 1 || result.column_pages > 1)"
        class="pivot-pagination"
      >
        <template v-for="axis in ['row', 'column'] as const" :key="axis">
          <div v-if="result[`${axis}_pages`] > 1">
            {{ axis === 'row' ? '行' : '列' }} {{ result[`${axis}_page`] + 1 }}/{{
              result[`${axis}_pages`]
            }}
            <a-button
              size="mini"
              :disabled="result[`${axis}_page`] === 0"
              @click="browse(axis, -1)"
            >
              上一页
            </a-button>
            <a-button
              size="mini"
              :disabled="result[`${axis}_page`] + 1 === result[`${axis}_pages`]"
              @click="browse(axis, 1)"
            >
              下一页
            </a-button>
          </div>
        </template>
      </div>
    </div>

    <a-modal
      v-if="dialog === 'sort' && layout"
      :visible="true"
      title="数据排序"
      role="dialog"
      aria-modal="true"
      aria-label="数据排序"
      ok-text="应用排序"
      :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
      @ok="saveSort"
      @cancel="dialog = undefined"
    >
      <div class="pivot-form">
        <label>
          行或列字段
          <select
            aria-label="行或列字段"
            :value="sortField"
            @change="selectSortField(Number(($event.target as HTMLSelectElement).value))"
          >
            <option v-for="field in sortFields" :key="field" :value="field">
              {{ title(field) }}
            </option>
          </select>
        </label>
        <label>
          排序依据
          <select v-model="sortMeasure" aria-label="排序依据">
            <option :value="0">字段成员值</option>
            <option v-for="field in sortMeasures" :key="field" :value="-field">
              {{ title(field) }}{{ field > 0 ? '（计数）' : ''
              }}{{ layout.available.includes(field) ? '（隐藏）' : '' }}
            </option>
          </select>
        </label>
        <label>
          顺序
          <select v-model="sortDirection" aria-label="顺序">
            <option value="asc">升序</option>
            <option value="desc">降序</option>
          </select>
        </label>
      </div>
    </a-modal>
    <a-modal
      v-if="dialog === 'fields' && layout"
      :visible="true"
      title="选择数据显示列"
      role="dialog"
      aria-modal="true"
      aria-label="选择数据显示列"
      :ok-button-props="{ disabled: !displayed.length }"
      :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
      @ok="saveFields"
      @cancel="dialog = undefined"
    >
      <div class="pivot-form">
        <div class="data-choices">
          <div
            v-for="group in [
              { label: '已显示', ids: layout.measures },
              { label: '可选', ids: layout.available },
            ]"
            :key="group.label"
          >
            <strong>{{ group.label }}</strong>
            <div v-if="!group.ids.length" class="empty-choice">—</div>
            <a-checkbox
              v-for="field in group.ids"
              :key="field"
              :model-value="displayed.includes(field)"
              @change="
                (selected) =>
                  (displayed = selected
                    ? [...displayed, field]
                    : displayed.filter((id) => id !== field))
              "
            >
              {{ title(field) }}{{ field > 0 ? '（计数）' : '' }}
            </a-checkbox>
          </div>
        </div>
        <a-alert v-if="!displayed.length" type="warning">请至少保留一个数据列</a-alert>
      </div>
    </a-modal>
    <a-modal
      v-if="dialog === 'export'"
      :visible="true"
      title="导出统计数据"
      role="dialog"
      aria-modal="true"
      aria-label="导出统计数据"
      ok-text="下载"
      :ok-loading="working"
      :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
      @ok="download"
      @cancel="dialog = undefined"
    >
      <div class="pivot-form">
        <label>
          文件格式
          <select v-model="exportFormat" aria-label="文件格式">
            <option value="xlsx">Excel 工作簿 (.xlsx)</option>
            <option value="csv">CSV (.csv)</option>
          </select>
        </label>
        <a-checkbox v-model="exportTotals">包含当前合计</a-checkbox>
        <a-alert v-if="actionError" type="error">{{ actionError }}</a-alert>
      </div>
    </a-modal>
  </section>
</template>

<style scoped>
.report-pivot {
  display: flex;
  flex: 1;
  flex-direction: column;
  height: min(76dvh, 850px);
  min-width: 0;
  min-height: 0;
  color: var(--color-text-1);
  font-size: 13px;
}
:global(.pivot-preview-modal.arco-modal-fullscreen .report-pivot) {
  height: auto;
}
.pivot-toolbar,
.pivot-status {
  display: flex;
  flex: none;
  flex-wrap: wrap;
  align-items: center;
  background: var(--color-bg-2);
  padding: 6px 10px;
}
.pivot-toolbar {
  gap: 4px;
  border-bottom: 1px solid var(--color-border-3);
}
.tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px;
}
.tools + .tools {
  padding-inline-start: 5px;
  border-inline-start: 1px solid var(--color-border-2);
}
.tools :deep(.arco-btn) {
  padding-inline: 7px;
}
.tools :deep([aria-pressed='true']) {
  color: rgb(var(--primary-6));
  background: var(--color-primary-light-1);
}
.file-tools {
  margin-inline-start: auto;
}
.sum-icon {
  font-size: 15px;
  line-height: 1;
}
.pivot-workspace,
.pivot-results {
  display: flex;
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}
.pivot-results {
  flex-direction: column;
  background: var(--color-bg-2);
}
.pivot-empty,
.initial-loading {
  display: grid;
  min-height: 100px;
  justify-items: center;
  align-content: center;
}
.initial-loading {
  flex: 1;
}
.field-catalog {
  display: flex;
  flex: 0 0 243px;
  flex-direction: column;
  border-inline-start: 1px solid var(--color-border-3);
  background: var(--color-fill-1);
  overflow: hidden;
}
.field-catalog.drop-axis {
  background: var(--color-primary-light-1);
  box-shadow: inset 0 0 0 2px rgb(var(--primary-6));
}
.catalog-heading {
  display: flex;
  justify-content: space-between;
  gap: 5px;
  align-items: center;
  padding: 9px 10px 5px;
}
.catalog-heading span,
.field-assignment {
  color: var(--color-text-3);
  font-size: 11px;
  white-space: nowrap;
}
.field-checkbox {
  flex: none;
  width: 14px;
  height: 14px;
  margin: 0 3px;
  accent-color: rgb(var(--primary-6));
  cursor: pointer;
}
.catalog-search {
  padding: 3px 9px 5px;
}
.catalog-fields {
  min-height: 0;
  padding-inline: 5px;
  overflow: auto;
}
.catalog-group {
  padding-bottom: 5px;
}
.catalog-group-label {
  padding: 4px 6px;
  color: var(--color-text-2);
  font-size: 12px;
  font-weight: 600;
}
.pivot-status {
  gap: 4px 14px;
  border-top: 1px solid var(--color-border-3);
  min-height: 34px;
  color: var(--color-text-2);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.pivot-count {
  color: var(--color-text-1);
  font-weight: 600;
}
.filter-summary {
  flex: 1 1 140px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pivot-pagination,
.pivot-pagination > div {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  align-items: center;
}
.pivot-pagination {
  gap: 12px;
}
.pivot-drag-ghost {
  position: fixed;
  z-index: 3000;
  display: flex;
  gap: 5px;
  align-items: center;
  padding: 5px 8px;
  transform: translate(10px, 12px);
  border: 1px solid rgb(var(--primary-5));
  border-radius: var(--border-radius-small);
  background: var(--color-primary-light-1);
  box-shadow: 0 3px 10px var(--color-fill-3);
  color: var(--color-text-1);
  font-size: 12px;
  pointer-events: none;
}
.pivot-drag-ghost.invalid {
  border-color: var(--color-border-3);
  background: var(--color-bg-2);
  color: var(--color-text-2);
}
:global(body:has(.pivot-drag-ghost) *) {
  cursor: grabbing !important;
}
:global(body:has(.pivot-drag-ghost.invalid) *) {
  cursor: not-allowed !important;
}
.pivot-form,
.pivot-form > label:not(.arco-checkbox),
.data-choices > div {
  display: grid;
  gap: 6px;
}
.pivot-form {
  gap: 12px;
}
.pivot-form select {
  width: 100%;
  min-height: 32px;
  padding: 4px 8px;
  background: var(--color-bg-2);
  border: 1px solid var(--color-border-3);
  border-radius: var(--border-radius-small);
  color: var(--color-text-1);
  font: inherit;
}
.data-choices {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}
.data-choices > div {
  align-content: start;
  padding: 8px;
  border: 1px solid var(--color-border-2);
  border-radius: var(--border-radius-small);
}
@media (max-width: 720px) {
  .report-pivot {
    height: min(84dvh, calc(100dvh - 66px));
  }
  .pivot-toolbar,
  .pivot-status {
    padding-inline: 5px;
  }
  .tools + .tools {
    padding-inline-start: 0;
    border-inline-start: 0;
  }
  .tools :deep(.arco-btn) {
    padding-inline: 4px;
  }
  .file-tools {
    margin-inline-start: 0;
  }
  .pivot-workspace {
    flex-direction: column;
  }
  .field-catalog {
    flex: 0 1 175px;
    min-height: 0;
    max-height: 42%;
    border-inline-start: 0;
    border-top: 1px solid var(--color-border-3);
  }
  .catalog-fields {
    display: grid;
    grid-template-columns: minmax(0, 1.15fr) minmax(0, 1fr);
    gap: 5px;
  }
  .field-assignment {
    display: none;
  }
  .filter-summary {
    flex-basis: 100%;
  }
}
</style>
