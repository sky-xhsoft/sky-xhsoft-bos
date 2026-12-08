<script setup lang="ts">
import type { Ref } from 'vue'
import type { Field } from '../../api'
import QueryCondition from './QueryCondition.vue'
import type { useConditionRows } from './useConditionRows'
const props = defineProps<{
  fields: Field[]
  modelValue: Record<string, unknown>
  fallback: boolean
  query: string
  form: { element: Ref<HTMLFormElement | undefined> }
  conditionRows: ReturnType<typeof useConditionRows>
}>()
const emit = defineEmits<{
  'update:modelValue': [value: Record<string, unknown>]
  'update:query': [value: string]
  search: []
}>()
function update(key: string, value: unknown) {
  const values = props.modelValue
  values[key] = value
  emit('update:modelValue', values)
}
</script>
<template>
  <form :ref="form.element" class="reference-conditions" @submit.prevent="emit('search')">
    <div
      v-for="(f, index) in fields"
      v-show="conditionRows.shown(index)"
      :key="f.key"
      class="reference-condition"
    >
      <span>{{ f.label }}：</span>
      <QueryCondition
        :model-value="modelValue[f.key]"
        :field="f"
        :record="modelValue"
        all-label="--请选择--"
        @update:model-value="update(f.key, $event)"
      />
    </div>
    <label v-if="fallback">
      <span>名称</span>
      <a-input
        :model-value="query"
        aria-label="查找名称"
        @update:model-value="emit('update:query', $event)"
      />
    </label>
    <button type="submit" class="visually-hidden" tabindex="-1" aria-hidden="true">查找</button>
  </form>
  <button
    v-if="conditionRows.overflow.value"
    type="button"
    class="query-more"
    :aria-expanded="conditionRows.open.value"
    :disabled="conditionRows.hiddenFilled.value"
    :title="conditionRows.hiddenFilled.value ? '隐藏的条件已有值，清空后才能收起' : undefined"
    @click="conditionRows.toggle"
  >
    {{ conditionRows.open.value ? '收起 ▴' : '更多条件 ▾' }}
  </button>
</template>
<style scoped>
.reference-conditions {
  max-height: 220px;
  overflow: auto;
  padding-right: 4px;
}
.visually-hidden {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  border: 0;
  padding: 0;
}
</style>
