<script setup lang="ts">
import { useLatestRequest, isCancelled } from '../../composables/useLatestRequest'
import { dataApi as api } from '../../views/dataSources'
import { type FieldGroup } from '../../api'
import { ref, watch } from 'vue'
import ObjectFields from './ObjectFields.vue'
import RecordHistoryTable from './RecordHistoryTable.vue'
import type { RecordHistoryRow } from './recordHistory'
const props = defineProps<{
  groups: FieldGroup[]
  isNew: boolean
  readonly?: boolean
  table?: string
  id?: number | null
  active?: boolean
}>()
const history = ref<RecordHistoryRow[]>([])
const total = ref(0)
const page = ref(1)
const error = ref('')
let version = 0
const reads = useLatestRequest()
async function load() {
  const signal = reads.start()
  const request = ++version
  if (!props.active || !props.id || !props.table) return
  try {
    const data = await api<{ rows: typeof history.value; total: number }>(
      `/data/${props.table}/${props.id}/logs?page=${page.value}`,
      'GET',
      undefined,
      { signal },
    )
    if (!signal.aborted && request === version) {
      history.value = data.rows
      total.value = data.total
      error.value = ''
    }
  } catch (e) {
    if (request === version && !isCancelled(e)) error.value = (e as Error).message
  }
}
watch(
  () => [props.id, props.table],
  () => {
    ++version
    page.value = 1
    history.value = []
    total.value = 0
  },
)
watch(() => [props.active, props.id, props.table, page.value], load, { immediate: true })
const form = defineModel<Record<string, unknown>>({ required: true })
const emit = defineEmits<{ dirty: []; jump: [table: string, id: number] }>()
</script>
<template>
  <section v-if="groups.length || table" class="object-card object-logs" aria-label="对象日志">
    <RecordHistoryTable
      :rows="history"
      :total="total"
      :page="page"
      :error="error"
      :show-table="!!table"
      @page="page = $event"
    />
    <ObjectFields
      v-model="form"
      :groups="groups"
      :readonly="readonly"
      :is-new="isNew"
      @dirty="emit('dirty')"
      @jump="(table, id) => emit('jump', table, id)"
    />
  </section>
</template>
<style scoped>
.object-logs {
  min-width: 0;
}
.object-logs :deep(table) {
  table-layout: fixed;
  width: 100%;
}
.object-logs :deep(.arco-table-cell) {
  white-space: normal;
  overflow-wrap: anywhere;
}
</style>
