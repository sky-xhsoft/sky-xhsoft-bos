<script setup lang="ts">
// Lookup for tables marked 下拉 (SYS_TABLE.ISDROPDOWN=Y): the original DropdownQuery shows a small
// table under the input instead of the search dialog. Rows: radio, AK, DK; tool row: refresh,
// new, first / previous / next / last. Clicking the radio or double-clicking a row returns it.
import { computed, onUnmounted, ref, watch } from 'vue'
import {
  IconLeft,
  IconPlus,
  IconRefresh,
  IconRight,
  IconToLeft,
  IconToRight,
} from '@arco-design/web-vue/es/icon'
import { api, type Field, type Ref } from '../../api'
import { referenceParams } from '../../modules/catalog/references'
import ReferenceCreate from './ReferenceCreate.vue'
const props = defineProps<{
  field: Field
  referenceRecord?: Record<string, unknown>
  referenceParentValue?: unknown
}>()
const emit = defineEmits<{ select: [ref: Ref]; close: [] }>()
const size = 10
const all = ref<Ref[]>([])
const start = ref(0)
const loading = ref(false)
const error = ref('')
const creating = ref(false)
const host = ref<HTMLElement>()
const shown = computed(() => all.value.slice(start.value, start.value + size))
async function load() {
  loading.value = true
  error.value = ''
  try {
    all.value = await api<Ref[]>(
      `/references/${props.field.reference}?limit=10000${referenceParams(props.field, props.referenceRecord)}${props.referenceParentValue ? `&parent_id=${Number(props.referenceParentValue)}` : ''}`,
    )
    start.value = Math.min(start.value, Math.max(0, all.value.length - size))
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    loading.value = false
  }
}
function scroll(kind: 'begin' | 'prev' | 'next' | 'end') {
  const total = all.value.length
  if (kind === 'begin') start.value = 0
  else if (kind === 'prev') start.value = Math.max(0, start.value - size)
  else if (kind === 'next')
    start.value = start.value + size >= total ? start.value : start.value + size
  else start.value = Math.max(0, total - size)
}
function outside(event: MouseEvent) {
  if (!creating.value && host.value && !host.value.contains(event.target as Node)) emit('close')
}
watch(
  () => props.field.id,
  () => load(),
  { immediate: true },
)
window.addEventListener('mousedown', outside)
onUnmounted(() => window.removeEventListener('mousedown', outside))
function created(id: number) {
  creating.value = false
  load().then(() => {
    const row = all.value.find((r) => r.id === id)
    if (row) emit('select', row)
  })
}
</script>
<template>
  <div ref="host" class="dropdown-table" role="listbox" :aria-label="field.label + '下拉选择'">
    <div v-if="loading" class="dropdown-table-message">服务器处理中</div>
    <div v-else-if="error" class="dropdown-table-message field-error">{{ error }}</div>
    <div v-else-if="!all.length" class="dropdown-table-message">没有数据</div>
    <table v-else>
      <tbody>
        <tr
          v-for="(row, i) in shown"
          :key="row.id"
          :class="i % 2 ? 'odd-row' : 'even-row'"
          :title="String(row.id)"
          @dblclick="emit('select', row)"
        >
          <td>
            <input
              type="radio"
              name="dropdown-table"
              :aria-label="row.ak ?? row.label"
              @click="emit('select', row)"
            />
          </td>
          <td>{{ row.ak ?? row.label }}</td>
          <td>{{ row.ak && row.ak !== row.label ? row.label : '' }}</td>
        </tr>
      </tbody>
    </table>
    <div class="dropdown-table-tools">
      <button type="button" aria-label="刷新" @click="load"><IconRefresh /></button>
      <button v-if="field.reference_name" type="button" aria-label="新增" @click="creating = true">
        <IconPlus />
      </button>
      <span>-</span>
      <button type="button" aria-label="首页" @click="scroll('begin')"><IconToLeft /></button>
      <button type="button" aria-label="上页" @click="scroll('prev')"><IconLeft /></button>
      <button type="button" aria-label="下页" @click="scroll('next')"><IconRight /></button>
      <button type="button" aria-label="末页" @click="scroll('end')"><IconToRight /></button>
    </div>
    <ReferenceCreate
      v-if="creating && field.reference_name"
      :table="field.reference_name"
      @close="creating = false"
      @created="created"
    />
  </div>
</template>
<style scoped>
.dropdown-table {
  position: absolute;
  z-index: 1001;
  top: 100%;
  left: 0;
  min-width: 180px;
  max-width: 360px;
  background: var(--color-bg-popup, #fff);
  border: 1px solid var(--color-border-2, #e5e6eb);
  box-shadow: 0 4px 10px rgb(0 0 0 / 10%);
  font-size: 12px;
}
.dropdown-table table {
  width: 100%;
  border-collapse: collapse;
}
.dropdown-table td {
  padding: 2px 6px;
  white-space: nowrap;
  height: 20px;
}
.dropdown-table tr:hover {
  background: var(--color-fill-2, #f2f3f5);
  cursor: pointer;
}
.odd-row {
  background: var(--color-fill-1, #f7f8fa);
}
.dropdown-table-message {
  padding: 8px;
  text-align: center;
  color: var(--color-text-3);
}
.dropdown-table-tools {
  display: flex;
  gap: 2px;
  align-items: center;
  border-top: 1px solid var(--color-border-2, #e5e6eb);
  padding: 2px 4px;
}
.dropdown-table-tools button {
  border: 0;
  background: transparent;
  cursor: pointer;
  padding: 2px 4px;
  color: var(--color-text-2);
}
</style>
