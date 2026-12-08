<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref } from 'vue'
import type { IHeaderParams } from 'ag-grid-community'
const props = defineProps<{ params: IHeaderParams }>()
const direction = ref<'asc' | 'desc' | null>(null)
const priority = computed(() => props.params.context.sortPriority(props.params.column.getColId()))
function update() {
  const orders = props.params.api
    .getColumnState()
    .filter((column) => column.sort)
    .sort((a, b) => (a.sortIndex ?? 0) - (b.sortIndex ?? 0))
  const index = orders.findIndex((column) => column.colId === props.params.column.getColId())
  direction.value = orders[index]?.sort ?? null
}
function sort(event: MouseEvent) {
  const multi = event.ctrlKey || event.metaKey || event.altKey || event.shiftKey
  props.params.context.sortColumn(props.params.column.getColId(), multi)
}
onMounted(() => {
  update()
  props.params.api.addEventListener('sortChanged', update)
})
onBeforeUnmount(() => {
  if (!props.params.api.isDestroyed()) props.params.api.removeEventListener('sortChanged', update)
})
</script>
<template>
  <button
    type="button"
    class="xhsky-sort-header"
    title="点击排序，再次点击反向；Ctrl / Shift / Alt + 点击增加排序列"
    @click.stop="sort"
    @keydown.stop
  >
    {{ params.displayName }}
    <span v-if="direction" aria-hidden="true">{{ direction === 'asc' ? '↑' : '↓' }}</span>
    <small v-if="priority" aria-hidden="true">{{ priority }}</small>
  </button>
</template>
<style>
.xhsky-sort-header {
  border: 0;
  background: transparent;
  color: inherit;
  cursor: pointer;
  width: 100%;
  height: 100%;
  text-align: left;
  padding: 0;
  font: inherit;
}
</style>
