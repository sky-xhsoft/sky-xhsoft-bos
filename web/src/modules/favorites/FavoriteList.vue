<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, editable, type Field, type Model, type Row } from '../../api'
import ListQuery from '../../components/list/ListQuery.vue'
import { favoriteRows, favoriteKind, type Favorite } from './dataSources'
const props = defineProps<{
  table: string
  model: Model
  conditions: Field[]
  fields: Field[]
  rows: Row[]
  total: number
  page: number
  size: number
  loading: boolean
}>()
const filters = defineModel<Record<string, unknown>>({ required: true })
const emit = defineEmits<{
  search: []
  refresh: []
  page: [value: number]
  size: [value: number]
  select: [rows: Row[]]
  open: [id: number | null]
  remove: []
  configure: []
}>()
const selected = ref<(string | number)[]>([])
const rows = computed(() => props.rows as Favorite[])
const error = ref(''),
  busy = ref(false)
const dragging = ref<number>()
watch(
  () => props.rows,
  () => {
    selected.value = []
    emit('select', [])
  },
)
const selectedRows = computed(() => rows.value.filter((row) => selected.value.includes(row.id)))
function select(keys: (string | number)[]) {
  selected.value = keys
  emit('select', selectedRows.value)
}
function open(row: Favorite) {
  if (!row.active) return
  if (row.link.startsWith('table:'))
    window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail: row.link.slice(6) }))
  else if (row.target === '_popup')
    window.open(row.link, '_blank', 'popup,width=800,height=600,noopener,noreferrer')
  else window.open(row.link, row.target, 'noopener,noreferrer')
}
async function move(id: number, delta: number, before?: number) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const all = await favoriteRows(props.table, props.model)
    const index = all.findIndex((row) => row.id === id)
    const destination = before == null ? index + delta : all.findIndex((row) => row.id === before)
    if (index < 0 || destination < 0 || destination >= all.length || index === destination) return
    const moved = all[index]!
    if (!moved.writable) throw new Error('此收藏只读')
    const next = [...all]
    next.splice(index, 1)
    next.splice(destination, 0, moved)
    // Only owned entries participate. Other users' public entries cannot be reordered.
    const first = Math.min(index, destination),
      last = Math.max(index, destination)
    // Preserve unrelated ranks when the moved block has unique ordering values.
    const block = all.slice(first, last + 1)
    const unique = new Set(block.map((row) => row.order)).size === block.length
    const ranks = next.map((_, i) => (unique ? all[i]!.order : i))
    const affected = next.filter((row, i) => row.order !== ranks[i])
    if (affected.some((row) => !row.writable)) throw new Error('排序涉及只读收藏，无法移动')
    const originals = new Map(rows.value.map((row) => [row.id, row.version]))
    await api('/w/favorites/reorder?form=' + encodeURIComponent(props.table), 'POST', {
      kind: favoriteKind(props.model),
      items: affected.map((row) => ({
        id: row.id,
        table: row.table,
        version: originals.get(row.id) ?? row.version,
        order: ranks[next.indexOf(row)],
      })),
    })
    selected.value = []
    emit('select', [])
    window.dispatchEvent(new Event('xhsky-favorites-changed'))
    emit('refresh')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
const queryFields = computed(() =>
  props.conditions.map((field) =>
    props.model.source_options?.[field.key]
      ? { ...field, source_choices: props.model.source_options[field.key] }
      : field,
  ),
)
const canReorder = computed(() => {
  const field = props.model.fields.find((f) => f.key === 'order')
  return props.model.mask.includes('M') && !!field && editable(field, false)
})
function display(row: Favorite, field: Field) {
  const value = row[field.key]
  if (field.type === 'boolean') return value ? '是' : '否'
  return (
    props.model.source_options?.[field.key]?.find((option) => option.value === value)?.label ??
    value
  )
}
</script>
<template>
  <section class="favorites-page" data-testid="favorite-template-list">
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <ListQuery
      v-if="conditions.length"
      v-model="filters"
      :conditions="queryFields"
      :label="model.label"
      :loading="loading"
      @search="emit('search')"
    />
    <div class="favorite-toolbar">
      <a-button v-if="model.mask.includes('A')" type="primary" @click="emit('open', null)">
        新增
      </a-button>
      <a-button
        v-if="model.mask.includes('D')"
        status="danger"
        :disabled="!selectedRows.length || selectedRows.some((r) => !r.writable) || busy"
        @click="emit('remove')"
      >
        删除
      </a-button>
      <a-button
        v-if="canReorder"
        :disabled="selectedRows.length !== 1 || busy || !selectedRows[0]?.writable"
        @click="move(selectedRows[0]!.id, -1)"
      >
        上移
      </a-button>
      <a-button
        v-if="canReorder"
        :disabled="selectedRows.length !== 1 || busy || !selectedRows[0]?.writable"
        @click="move(selectedRows[0]!.id, 1)"
      >
        下移
      </a-button>
      <a-button :loading="loading" @click="emit('refresh')">刷新</a-button>
      <a-button @click="emit('search')">查找</a-button>
      <a-button @click="emit('configure')">视图设置</a-button>
    </div>
    <div class="favorite-scroll">
      <a-table
        :data="rows"
        :pagination="false"
        row-key="id"
        :row-selection="{ type: 'checkbox', showCheckedAll: true }"
        :selected-keys="selected"
        @selection-change="select"
      >
        <template #columns>
          <a-table-column v-for="field in fields" :key="field.key" :title="field.label">
            <template #cell="{ record }">
              <span
                v-if="field.key === 'name'"
                :draggable="canReorder && record.writable && !busy"
                @dragstart="dragging = record.id"
                @dragover.prevent
                @drop.prevent="canReorder && dragging != null && move(dragging, 0, record.id)"
                @dragend="dragging = undefined"
              >
                <a-button type="text" :disabled="!record.active" @click="open(record)">
                  {{ record.name }}
                </a-button>
              </span>
              <template v-else>{{ display(record as Favorite, field) }}</template>
            </template>
          </a-table-column>
          <a-table-column title="操作">
            <template #cell="{ record }">
              <a-button type="text" @click="emit('open', record.id)">
                {{ record._permissions?.M ? '修改' : '查看' }}
              </a-button>
            </template>
          </a-table-column>
        </template>
        <template #empty><a-empty description="暂无数据" /></template>
      </a-table>
    </div>
    <footer class="list-footer">
      <span v-if="canReorder">拖动行可调整排序</span>
      <a-pagination
        :current="page"
        :total="total"
        :page-size="size"
        show-total
        show-page-size
        @change="emit('page', $event)"
        @page-size-change="emit('size', $event)"
      />
    </footer>
  </section>
</template>
<style scoped>
.favorites-page {
  min-width: 0;
  background: var(--color-bg-2);
  border: 1px solid var(--border);
}
.favorite-toolbar {
  display: flex;
  align-items: center;
  gap: var(--density-small);
  padding: var(--density-gap);
  overflow: auto;
}
.favorite-toolbar > * {
  flex-shrink: 0;
}
.favorite-scroll {
  overflow: auto;
  min-height: var(--density-favorite-height);
}
.favorite-scroll :deep(.arco-table) {
  min-width: var(--density-dialog-medium);
}
.favorite-scroll [draggable='true'] {
  cursor: grab;
}
</style>
