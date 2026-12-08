<script setup lang="ts">
import { listTree } from '../../modules/tree/tree'
import { useCloseScope } from '../common/closeScope'
import { Message } from '../common/messages'
import { resolveExtension } from '../../views/extensions'
import ListEditorOverlays from './ListEditorOverlays.vue'
import ActionBar from '../../modules/catalog/ActionBar.vue'
import type { ListCopySource } from '../../modules/listops/types'
import type { RelatedTarget } from '../../modules/catalog/relatedTarget'
import { computed, defineAsyncComponent, nextTick, ref, watch } from 'vue'
import ListQuery from './ListQuery.vue'
import ChildQuickSearch from './ChildQuickSearch.vue'
import MoreActions from '../../modules/listops/MoreActions.vue'
import PrintButton from '../../modules/print/PrintButton.vue'
import type { MoreExtraAction, Tab } from '../../api'
import { childEditor } from '../../composables/childEditor'
import ListToolbar from './ListToolbar.vue'
import ListGrid from './ListGrid.vue'
import ListFooter from './ListFooter.vue'
import ListPager from './ListPager.vue'
import ViewConfig from './ViewConfig.vue'
import ListSubtotal from './ListSubtotal.vue'
import SmsReport from './SmsReport.vue'
import NewRowForm from '../object/NewRowForm.vue'
import { useListTable } from '../../composables/useListTable'
import type { Row, ParentRecord, Model } from '../../api'
const CopyPage = defineAsyncComponent(() => import('../../views/DataPage.vue'))
const props = defineProps<{
  table: string
  initialFilter?: Record<string, unknown>
  initialLayout?: number
  parent?: ParentRecord
  compact?: boolean
  readonly?: boolean
  relation?: Tab
  allowCustomPage?: boolean
}>()
const emit = defineEmits<{
  open: [id: number | null]
  jump: [table: string, id: number]
  selection: [rows: Row[]]
  model: [model: Model | undefined]
  loaded: [unfilteredTotal?: number]
  /** Effect 11 (url new: / list:) from the list toolbar's actions; the host page opens it. */
  related: [target: RelatedTarget]
}>()
/**
 * SYS_TABLE.URL (网页链接): a configured page replaces the single-object page of an existing
 * record (ButtonTableRowURLView: url?id=…; “url:_blank” opens a new window).
 */
const rowEditor = ref<InstanceType<typeof NewRowForm>>()
const editorPolicy = computed(() => childEditor(props.relation))
function openRecord(id: number | null) {
  if (closeScope.hasDirty() || closeScope.isBusy()) {
    error.value = '请先保存或取消子表修改'
    return
  }
  if (props.relation) {
    if (editorPolicy.value.panel) {
      void rowEditor.value?.activate(id)
      return
    }
    if (!editorPolicy.value.popup) return
  }
  const url = model.value?.row_url
  if (id === null || !url) {
    emit('open', id)
    return
  }
  const href = url + (url.includes('?') ? '&' : '?') + 'id=' + id
  window.open(href, model.value?.row_target || '_blank', 'noopener')
}
/** SYS_ACTION list menu items appear in 更多 (ListMenuItemAction). */
const listActions = ref<InstanceType<typeof ActionBar>>()
const listMenu = ref<MoreExtraAction[]>([])
const {
  adjacent,
  showCopy,
  showCopies,
  firstIds,
  highlightedIds,
  model,
  customPage,
  picking,
  fieldEditing,
  rows,
  total,
  subtotal,
  subtotalLoading,
  notice,
  page,
  start,
  size,
  timedOut,
  timeoutRefresh,
  timeoutWait,
  scroll,
  quickSearch,
  quickFields,
  refresh,
  layoutID,
  filters,
  selected,
  error,
  loading,
  grid,
  configOpen,
  editing,
  dirtyCount,
  saving,
  conditions,
  columns,
  filterSummary,
  operationContext,
  legends,
  changed,
  saveChanges,
  stageNewRow,
  stageExistingRow,
  toggleEditing,
  cancelChanges,
  favorite,
  refreshModel,
  applyView,
  turnPage,
  pageSize,
  remove,
  search,
  clearFilters,
  load,
  sortChanged,
  sortColumn,
  sortPriority,
  columnsReady,
  resized,
  remembered,
  reloadRows,
} = useListTable(props, listEmit)
function listEmit(event: 'open' | 'jump' | 'loaded', value?: number | string | null, id?: number) {
  if (event === 'open') openRecord(value as number | null)
  else if (event === 'jump') emit('jump', value as string, id!)
  else {
    if (rowEditor.value?.recordID != null) rowEditor.value.cancel()
    emit('loaded', typeof value === 'number' ? value : undefined)
  }
}
const copySource = ref<ListCopySource>()
const receipt = ref<{ id: number; source: ListCopySource; visible?: boolean }>()
function beginCopy(source: ListCopySource) {
  if (closeScope.hasDirty() || closeScope.isBusy()) {
    error.value = '请先保存或取消列表修改'
    return
  }
  if (copySource.value) return
  copySource.value = source
}
function singleCopy(id: number, pickedName?: string) {
  const row = rows.value.find((item) => item.id === id)
  if (!model.value || (!row && !pickedName)) return
  const name = [row?.[model.value.dk || ''], row?.[model.value.ak || ''] || row?.name]
    .filter((value, index, values) => value && values.indexOf(value) === index)
    .join(' ')
  beginCopy({ id, name: pickedName || name || model.value.label, parent: props.parent })
}
async function copied(id: number, again: boolean) {
  const source = copySource.value
  if (!source) return
  receipt.value = { id, source }
  copySource.value = undefined
  const refresh = showCopy(id)
  await nextTick()
  if (again && receipt.value?.id === id) beginCopy(source)
  const visible = await refresh
  if (receipt.value?.id !== id) return
  receipt.value.visible = visible
}
async function multiCopied(ids: number[]) {
  const visible = await showCopies(ids)
  const message = '已新增 ' + ids.length + ' 条记录'
  Message.success(visible === false ? message + '，新记录不在当前筛选结果中' : message)
}
watch(firstIds, (ids) => {
  if (!ids.includes(receipt.value?.id ?? 0)) receipt.value = undefined
})
function openCopied(id: number) {
  if (closeScope.hasDirty() || closeScope.isBusy()) {
    error.value = '请先保存或取消列表修改'
    return
  }
  emit('open', id)
}
watch([() => props.table, () => props.parent?.id, () => props.parent?.table], () => {
  receipt.value = undefined
  copySource.value = undefined
})
const tree = computed(() => listTree(model.value, props.compact))
const closeScope = useCloseScope(
  () => dirtyCount.value > 0,
  () => saving.value,
)
const canEdit = computed(
  () =>
    !props.readonly &&
    !props.relation?.locked_operations?.includes('M') &&
    !!model.value?.mask.includes('M') &&
    (!props.compact || model.value?.embedded_edit !== false),
)
const toolbarModel = computed(() => {
  if (!model.value) return undefined
  let mask = model.value.mask
  if (props.relation?.locked_operations)
    mask = [...mask].filter((op) => !props.relation?.locked_operations?.includes(op)).join('')
  if (props.readonly) mask = mask.replace(/[AMD]/g, '')
  if (props.relation && !editorPolicy.value.panel && !editorPolicy.value.popup)
    mask = mask.replace('A', '')
  return { ...model.value, mask }
})
watch(model, (value) => emit('model', value), { immediate: true })
watch(selected, (rows) => emit('selection', rows))
defineExpose({
  reload: load,
  hasDirty: closeScope.hasDirty,
  rows,
  page,
  start,
  size,
  total,
  adjacent,
})
</script>
<template>
  <div
    v-if="!customPage && (!allowCustomPage || model || error)"
    :class="['data-table', { compact }]"
  >
    <a-alert v-if="error" type="error" class="error-alert">{{ error }}</a-alert>
    <component
      :is="resolveExtension(model, 'list-body')"
      v-if="resolveExtension(model, 'list-body')"
      v-model="filters"
      :table="table"
      :model="model"
      :conditions="conditions"
      :fields="quickFields"
      :rows="rows"
      :total="total"
      :page="page"
      :size="size"
      :loading="loading"
      @search="search"
      @refresh="load"
      @page="turnPage"
      @size="pageSize"
      @select="selected = $event"
      @open="openRecord($event)"
      @remove="remove"
      @configure="configOpen = true"
    />
    <template v-else>
      <a-alert v-if="receipt" type="success" closable @close="receipt = undefined">
        已新增 1 条记录（复制自 {{ receipt.source.name }} #{{ receipt.source.id }}）
        <span v-if="receipt.visible === false">新记录不在当前筛选结果中</span>
        <a-link @click="openCopied(receipt.id)">打开新记录</a-link>
        <a-link @click="beginCopy(receipt.source)">再复制一条</a-link>
      </a-alert>
      <CopyPage
        v-if="copySource"
        :table="table"
        :label="model?.label || table"
        :list-copy="copySource"
        @copied="copied"
        @record-close="copySource = undefined"
      />
      <ListQuery
        v-if="!compact"
        v-model="filters"
        :conditions="conditions"
        :label="model?.label"
        :loading="loading"
        @search="search"
        @jump="(target, id) => emit('jump', target, id)"
      />
      <section class="grid-card" :inert="rowEditor?.hasDirty() || rowEditor?.isBusy() || undefined">
        <ListToolbar
          :compact="compact"
          :can-edit="canEdit"
          :model="toolbarModel"
          :editing="editing"
          :dirty-count="dirtyCount"
          :saving="saving"
          :selected-count="selected.length"
          :total="total"
          @toggle-editing="toggleEditing"
          @search="search"
          @configure="configOpen = true"
          @favorite="favorite"
          @create="openRecord(null)"
          @save="saveChanges"
          @cancel="cancelChanges"
          @remove="remove"
          @refresh="refresh"
        >
          <template v-if="compact && quickFields.length" #quick>
            <ChildQuickSearch :fields="quickFields" :loading="loading" @search="quickSearch" />
          </template>
          <template #extension><slot name="toolbar" /></template>
          <template #actions>
            <ActionBar
              v-if="!readonly"
              ref="listActions"
              :menu-in-more="!!model"
              :table="table"
              :placements="['listbutton', 'listmenuitem']"
              :ids="selected.map((r) => r.id)"
              :rows="selected"
              :dirty="dirtyCount > 0"
              :save="saveChanges"
              @menu="listMenu = $event"
              @refresh="load"
              @open="(target: string, id: number) => emit('jump', target, id)"
              @related="emit('related', $event)"
            />
          </template>
          <template #more>
            <PrintButton
              v-if="model?.list_print && !compact"
              :table="table"
              :ids="operationContext?.selectedIds ?? []"
              mode="L"
              :query="total ? operationContext?.appliedQuery : undefined"
              :dirty="dirtyCount > 0 || saving"
              :loading="loading"
            />
            <SmsReport
              v-if="model?.sms_report"
              :table="table"
              :label="model.label"
              :context="operationContext"
            />
            <MoreActions
              v-if="model && !readonly"
              :model="model"
              :context="operationContext"
              :total="total"
              :save="saveChanges"
              :discard="cancelChanges"
              :single-copy="singleCopy"
              :copy-parent-key="relation?.foreign_key"
              :extra-actions="listMenu"
              @copied="multiCopied"
              @action="listActions?.startByID($event)"
              @saved="reloadRows"
            />
          </template>
        </ListToolbar>
        <ListPager
          v-if="operationContext"
          :label="model?.label"
          :start="start"
          :row-count="rows.filter((row) => row.id > 0).length"
          :total="total"
          :size="size"
          :tree="!!tree"
          @scroll="scroll"
          @size="pageSize"
        />
        <ListGrid
          :legends="legends"
          :first-ids="firstIds"
          :highlighted-ids="highlightedIds"
          :inert="saving || loading"
          :filtered="filterSummary !== '无（全部记录）'"
          :rows="rows"
          :tree="tree"
          :tree-label="model?.dk || model?.ak"
          :columns="columns"
          :sort-priority="sortPriority"
          :loading="loading"
          :editing="editing"
          :compact="compact"
          :page-size="size"
          :widths="remembered"
          @clear="clearFilters"
          @ready="grid = $event"
          @columns-ready="columnsReady"
          @resized="resized"
          @changed="changed"
          @sort="sortChanged"
          @header-sort="sortColumn"
          @select="selected = $event"
          @open="openRecord($event)"
        />
        <a-alert v-if="notice" type="warning" class="list-notice" data-testid="list-notice">
          {{ notice }}
        </a-alert>
        <ListSubtotal
          v-if="model"
          :fields="model.fields"
          :rows="rows"
          :subtotal="subtotal"
          :loading="subtotalLoading"
        />
        <ListFooter
          v-if="operationContext"
          :filter-summary="filterSummary"
          :legends="legends"
          :editing="editing"
          :can-edit="canEdit"
          :compact="compact"
          @clear="clearFilters"
          @toggle-editing="toggleEditing"
          @refresh="refresh"
        />
        <div v-if="timedOut" class="timeout-box" role="alertdialog" aria-label="处理超时">
          <span>处理超时（网络不稳定或服务器忙），请选择</span>
          <a-button size="small" @click="timeoutRefresh">刷新页面</a-button>
          <a-button size="small" @click="timeoutWait">再等等</a-button>
        </div>
      </section>
    </template>
    <a-alert v-if="relation && editorPolicy.fallback" type="warning">
      商品/数量编辑尚未支持，当前使用标准行编辑
    </a-alert>
    <NewRowForm
      v-if="compact && editorPolicy.panel && toolbarModel"
      ref="rowEditor"
      :foreign-key="relation?.foreign_key"
      :readonly="readonly"
      :blocked="dirtyCount > 0"
      :model="toolbarModel"
      :table="table"
      :parent="parent"
      @saved="reloadRows"
      @staged="stageNewRow"
      @updated="stageExistingRow"
      @error="error = $event"
      @jump="(target, id) => emit('jump', target, id)"
    />
    <ListEditorOverlays
      :picking="picking"
      :field-editing="fieldEditing"
      @reference-confirmed="picking?.confirm($event)"
      @field-saved="fieldEditing?.confirm($event)"
      @close="$event === 'reference' ? (picking = undefined) : (fieldEditing = undefined)"
    />
    <ViewConfig
      v-if="model"
      v-model:visible="configOpen"
      :model="model"
      :current="layoutID"
      @apply="applyView"
      @refresh="refreshModel"
    />
  </div>
</template>

<style>
.timeout-box {
  display: flex;
  gap: 8px;
  align-items: center;
  padding: 6px 10px;
  margin-top: 6px;
  border: 1px solid var(--color-warning-light-3, #ffcf8b);
  background: var(--color-warning-light-1, #fff7e8);
  color: var(--color-text-1);
}
.inline-reference {
  display: flex;
  gap: 4px;
  align-items: center;
  height: 100%;
  min-width: 0;
}
.inline-reference .inline-cell-input {
  min-width: 0;
  flex: 1;
  margin-top: 0;
}
.inline-reference button {
  border: 0;
  background: transparent;
  color: #2766d8;
  cursor: pointer;
  padding: 0 2px;
}
.inline-cell-input[type='checkbox'] {
  width: 18px;
  height: 18px;
  accent-color: #2766d8;
}
textarea.inline-cell-input {
  resize: vertical;
  min-height: 28px;
}
.ag-cell:has(textarea.inline-cell-input:focus) {
  overflow: visible;
  z-index: 5;
}
.ag-row:has(textarea.inline-cell-input:focus) {
  z-index: 5;
}
textarea.inline-cell-input:focus {
  height: 80px;
}
</style>
