<script setup lang="ts">
import { computed, ref } from 'vue'
import DataPage from '../../views/DataPage.vue'
import type { Drill } from './data'
const props = defineProps<{ target: Drill }>()
const emit = defineEmits<{ close: [] }>()
const list = ref<InstanceType<typeof DataPage>>()
const part = ref(0)
// Keep derived sets within the generic filter's bind and URL limits.
const chunks = computed(() => Math.ceil((props.target.ids?.length ?? 0) / 250))
const filter = computed(() => {
  if (!props.target.ids) return props.target.filter
  const ids = props.target.ids.slice(part.value * 250, (part.value + 1) * 250)
  return { ...props.target.filter, id: ids.length ? { input: 'IN (' + ids.join(',') + ')' } : 0 }
})
function close() {
  list.value?.requestClose(() => emit('close'))
}
function changePart(event: Event) {
  const select = event.target as HTMLSelectElement
  const next = Number(select.value)
  select.value = String(part.value)
  list.value?.requestClose(() => {
    part.value = next
  })
}
</script>
<template>
  <section class="crm-source">
    <header class="crm-toolbar">
      <button type="button" @click="close">返回</button>
      <select v-if="chunks > 1" aria-label="结果分段" :value="part" @change="changePart">
        <option v-for="n in chunks" :key="n" :value="n - 1">
          第 {{ (n - 1) * 250 + 1 }}–{{ Math.min(n * 250, target.ids!.length) }} 条
        </option>
      </select>
    </header>
    <DataPage
      :key="part"
      ref="list"
      :table="target.table"
      :label="target.label"
      :initial-filter="filter"
      generic-list
    />
  </section>
</template>
