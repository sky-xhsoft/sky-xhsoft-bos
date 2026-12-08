<script setup lang="ts">
// Child-table quick search (gridcontrol.quickSearch): 条件 [column] 满足 [value] [查找].
// The value is one expression (no OR split); an option column accepts the option text and
// converts it to the stored value (QueryInputHandler.checkCondition); a reference column
// matches the referenced table's AK. Empty value clears the quick search.
import { computed, ref, watch } from 'vue'
import type { Field } from '../../api'
import { optionChoices } from '../common/optionChoices'
const props = defineProps<{ fields: Field[]; loading: boolean }>()
const emit = defineEmits<{ search: [key: string | undefined, value: string] }>()
const column = ref<string>()
const value = ref('')
watch(
  () => props.fields.map((f) => f.key).join(','),
  () => {
    if (!props.fields.some((f) => f.key === column.value)) column.value = props.fields[0]?.key
  },
  { immediate: true },
)
const field = computed(() => props.fields.find((f) => f.key === column.value))
async function search() {
  if (props.loading) return
  let raw = field.value?.uppercase ? value.value.toUpperCase() : value.value
  const group = field.value?.option_group
  if (group && !field.value?.reference && raw.trim()) {
    try {
      const match = (await optionChoices(group)).find((o) => o.label === raw.trim())
      if (match) raw = raw.replace(raw.trim(), match.value)
    } catch {
      // Unknown options: search with the text as typed.
    }
  }
  emit('search', column.value, raw)
}
</script>
<template>
  <form class="child-quick-search" aria-label="子表查找" @submit.prevent="search">
    <span>条件</span>
    <a-select
      v-model="column"
      size="small"
      aria-label="查找字段"
      style="width: var(--child-quick-control-width)"
    >
      <a-option v-for="f in fields" :key="f.key" :value="f.key">{{ f.label }}</a-option>
    </a-select>
    <span>满足</span>
    <a-input
      v-model="value"
      size="small"
      :max-length="255"
      :input-attrs="{ 'aria-label': '查找值' }"
      :class="{ 'query-uppercase': field?.uppercase }"
    />
    <a-button size="small" html-type="submit" :disabled="loading">查找</a-button>
  </form>
</template>
<style scoped>
.child-quick-search {
  --child-quick-control-width: calc(10 * var(--density-font));
  display: flex;
  align-items: center;
  gap: var(--density-small);
  max-width: 100%;
  flex-wrap: wrap;
  font-size: var(--density-font, 12px);
}
.child-quick-search .arco-input-wrapper {
  width: var(--child-quick-control-width);
}
@media (max-width: 700px) {
  .child-quick-search {
    --child-quick-control-width: calc(8 * var(--density-font));
  }
}
.query-uppercase :deep(input) {
  text-transform: uppercase;
}
</style>
