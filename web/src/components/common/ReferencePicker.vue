<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import type { TableData } from '@arco-design/web-vue'
import { referenceText } from '../../modules/catalog/references'
import { useDragSelect } from './useDragSelect'
import ReferenceCreate from './ReferenceCreate.vue'
import { useConditionRows } from './useConditionRows'
import ReferenceConditions from './ReferenceConditions.vue'
import ReferenceSelectionSummary from './ReferenceSelectionSummary.vue'
import {
  useReferencePage,
  type ReferencePageProps,
  type ReferencePageEvents,
} from './useReferencePage'
const props = defineProps<ReferencePageProps>()
const emit = defineEmits<ReferencePageEvents>()
const narrow = window.matchMedia('(max-width: 700px)')
const compact = ref(narrow.matches)
const resize = () => (compact.value = narrow.matches)
onMounted(() => narrow.addEventListener('change', resize))
onUnmounted(() => narrow.removeEventListener('change', resize))
const {
  model,
  rows,
  total,
  page,
  pageSize,
  creating,
  filters,
  query,
  currentFilter,
  loading,
  error,
  selected,
  excluded,
  exclude,
  removing,
  rules,
  preview,
  previewBusy,
  selectedIDs,
  checkedIDs,
  includedCount,
  excludedCount,
  resultText,
  invert,
  removeAll,
  removeSelected,
  layout,
  conditionFields,
  rowRef,
  load,
  select,
  addAll,
  created,
  doubleClick,
  clickRow,
  resizePage,
  search,
  turnPage,
  confirm,
} = useReferencePage(props, emit)
// Keep condition expansion and measured column count for the lifetime of this picker.
const conditionForm = ref<HTMLFormElement>()
const conditionFormRef = { element: conditionForm }
const conditionRows = useConditionRows(
  conditionForm,
  () => conditionFields.value.map((f) => f.key),
  () => filters.value,
  3,
)
const columns = computed(
  () =>
    layout.value?.selections.map((s) => ({
      title: s.d,
      width: 160,
      ellipsis: true,
      tooltip: true,
      dataIndex: s.key,
      render: ({ record }: { record: TableData }) =>
        String(record[s.key + '_label'] ?? record[s.key] ?? '—'),
    })) ?? [
      {
        title: '名称',
        dataIndex: 'label',
        width: 160,
        render: ({ record }: { record: TableData }) =>
          referenceText({
            id: Number(record.id),
            label: String(record.label ?? record.id),
            ak: record.ak == null ? undefined : String(record.ak),
          }),
      },
      { title: 'ID', dataIndex: 'id', width: 160 },
    ],
)
/**
 * Single lookup: clicking a row's radio returns that row, also when it is already the current
 * value (the table then reports no selection change and the radio does not bubble a row click).
 */
function radioClick(event: MouseEvent) {
  if (props.multiple || !(event.target as Element).closest('.arco-radio')) return
  const tr = (event.target as Element).closest('tr.arco-table-tr')
  const trs = [
    ...(tableHost.value?.querySelectorAll('.arco-table-body tbody tr.arco-table-tr') ?? []),
  ]
  const row = rows.value[trs.indexOf(tr as Element)]
  if (!row) return
  selected.value = { [row.id]: rowRef(row) }
  confirm()
}
const tableHost = ref<HTMLElement>()
// Drag over rows to check several at once (jQuery selectable on q_grid_table).
useDragSelect(tableHost, '.arco-table-body tbody tr.arco-table-tr', (indexes) => {
  if (!props.multiple) return
  const keys = new Set(checkedIDs.value)
  for (const i of indexes) {
    const row = rows.value[i]
    if (row) keys.add(row.id)
  }
  select([...keys])
})
</script>
<template>
  <a-modal
    v-if="visible"
    role="dialog"
    aria-modal="true"
    modal-class="reference-modal"
    :visible="visible"
    :title="'查找 - ' + (model?.label ?? field.label)"
    width="var(--density-dialog-lookup-width)"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    :mask-closable="false"
    ok-text="确定"
    cancel-text="取消"
    @ok="confirm"
    @cancel="emit('update:visible', false)"
  >
    <a-alert v-if="error" type="error" class="error-alert">{{ error }}</a-alert>
    <div class="reference-picker">
      <ReferenceSelectionSummary
        v-if="multiple"
        v-model:removing="removing"
        :selected="selected"
        :excluded="excluded"
        :rules="rules"
        :preview="preview"
        :selected-count="selectedIDs.length"
        @invert="invert"
        @remove-all="removeAll"
        @remove-selected="removeSelected"
      />
      <section class="reference-search">
        <ReferenceConditions
          v-model="filters"
          v-model:query="query"
          :fields="conditionFields"
          :form="conditionFormRef"
          :condition-rows="conditionRows"
          :fallback="!model"
          @search="search"
        />
        <div class="reference-toolbar">
          <a-button type="primary" :loading="loading" :disabled="loading" @click="search">
            查找
          </a-button>
          <a-button
            v-if="multiple"
            size="small"
            :loading="loading"
            :disabled="loading"
            @click="addAll"
          >
            {{ exclude ? '排除全部' : '添加全部' }}
          </a-button>
          <a-checkbox v-if="multiple" v-model="exclude">排除</a-checkbox>
        </div>
        <div
          ref="tableHost"
          :class="{ 'reserve-reference-scrollbar': reserveScrollbar }"
          @click.capture="radioClick"
        >
          <a-table
            :data="rows"
            :columns="columns"
            row-key="id"
            :pagination="false"
            :loading="loading"
            :row-class="
              (record) =>
                excluded[Number(record.id)] || preview?.excluded_ids.includes(Number(record.id))
                  ? 'reference-row-excluded'
                  : ''
            "
            :row-selection="{
              type: multiple ? 'checkbox' : 'radio',
              showCheckedAll: multiple,
              selectedRowKeys: checkedIDs,
            }"
            :scroll="{ x: Math.max(450, columns.length * 160 + 48), y: 280 }"
            @selection-change="select"
            @row-dblclick="doubleClick"
            @row-click="clickRow"
          />
        </div>
        <div class="reference-pagination">
          <a-pagination
            :current="page"
            :simple="compact"
            :page-size="pageSize"
            :total="total"
            size="small"
            show-total
            show-page-size
            :page-size-options="[10, 20, 30, 50, 100]"
            @page-size-change="resizePage"
            @change="turnPage"
          />
          <span>
            [
            <button type="button" class="row-open" @click="load">刷新</button>
            ]
          </span>
        </div>
        <div class="reference-summary">
          <div>* 当前过滤设置: {{ currentFilter }}</div>
          <div v-if="multiple">* 多选结果: {{ resultText }}</div>
        </div>
      </section>
    </div>
    <template #footer>
      <div class="reference-footer">
        <div class="reference-footer-secondary">
          <a-button v-if="model?.mask.includes('A')" @click="creating = true">新增</a-button>
        </div>
        <span v-if="multiple">
          包含 {{ preview?.included ?? includedCount }} 项 · 排除
          {{ preview?.excluded ?? excludedCount }} 项
          <span v-if="rules.some((r) => r.filter)">· 按条件选择</span>
        </span>
        <span v-else class="reference-selected-summary">
          已选：{{ Object.values(selected)[0]?.label || '无' }}
        </span>
        <a-button
          v-if="multiple"
          type="primary"
          :disabled="loading || previewBusy"
          @click="confirm"
        >
          确定
        </a-button>
        <a-button @click="emit('update:visible', false)">取消</a-button>
      </div>
    </template>
  </a-modal>
  <ReferenceCreate
    v-if="creating && field.reference_name"
    :table="field.reference_name"
    @close="creating = false"
    @created="created"
  />
</template>
<style scoped>
:global(.reference-modal .arco-modal-body) {
  max-height: calc(100dvh - 180px);
  overflow: auto;
}
/* Keep the overlay scrollbar below the last row, including short result lists. */
.reserve-reference-scrollbar :deep(.arco-scrollbar:has(> .arco-table-body)) {
  padding-bottom: 15px;
}

.reference-range {
  display: flex;
  gap: 5px;
  align-items: center;
  min-width: 0;
}
.reference-search {
  min-width: 0;
}
.reference-pagination {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.reference-summary {
  margin-top: 4px;
  color: var(--color-text-2);
  font-size: 12px;
  font-style: italic;
}
</style>
