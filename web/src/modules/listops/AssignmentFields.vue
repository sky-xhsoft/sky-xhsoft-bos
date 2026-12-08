<script setup lang="ts">
import { computed } from 'vue'
import { referenceParents } from '../catalog/references'
import type { Field } from '../../api'
import FieldControl from '../../components/common/FieldControl.vue'
import type { Assignments, Assignment } from './types'
const props = defineProps<{ fields: Field[]; formulas?: boolean; disabled?: boolean }>()
const values = defineModel<Assignments>({ required: true })
const referenceRecord = computed(() =>
  Object.fromEntries(
    Object.entries(values.value).map(([key, assignment]) => [
      key,
      assignment.mode === 'value' ? assignment.value : null,
    ]),
  ),
)
function enable(key: string, enabled: boolean | (string | number | boolean)[]) {
  const next = { ...values.value }
  if (enabled === true)
    next[key] = {
      mode: 'value',
      value: props.fields.find((field) => field.key === key)?.type === 'number' ? null : '',
    }
  else delete next[key]
  values.value = next
}
function mode(key: string, input: unknown) {
  values.value = {
    ...values.value,
    [key]: { ...values.value[key]!, mode: String(input) as Assignment['mode'] },
  }
}
function value(key: string, value: unknown) {
  const next = { ...values.value, [key]: { ...values.value[key]!, value } }
  for (const field of props.fields)
    if (next[field.key]?.mode === 'value' && referenceParents(field).includes(key))
      next[field.key] = { mode: 'value', value: null }
  values.value = next
}
</script>
<template>
  <div class="assignment-fields">
    <div v-for="field in fields" :key="field.key" class="assignment-row">
      <a-checkbox
        :model-value="!!values[field.key]"
        :disabled="disabled"
        @update:model-value="enable(field.key, $event)"
      >
        {{ field.label }}
      </a-checkbox>
      <template v-if="values[field.key]">
        <a-select
          popup-container=".a-more-modal"
          :aria-label="field.label + '赋值方式'"
          :model-value="values[field.key]!.mode"
          :disabled="disabled"
          @update:model-value="mode(field.key, $event)"
        >
          <a-option value="value">赋值（文字 NULL 也是文本）</a-option>
          <a-option value="null">清空为 NULL</a-option>
          <a-option v-if="field.type === 'text'" value="empty">空字符串</a-option>
          <a-option v-if="formulas && field.type !== 'text'" value="formula">公式</a-option>
        </a-select>
        <a-input
          v-if="values[field.key]!.mode === 'formula'"
          :input-attrs="{ 'aria-label': field.label + '公式' }"
          :model-value="String(values[field.key]!.value ?? '')"
          placeholder="${OLD*2} / ${OLD.字段+10}"
          :disabled="disabled"
          @update:model-value="value(field.key, $event)"
        />
        <FieldControl
          v-else-if="values[field.key]!.mode === 'value'"
          :field="field"
          :reference-record="referenceRecord"
          popup-container=".a-more-modal"
          :model-value="values[field.key]!.value"
          :disabled="disabled"
          @update:model-value="value(field.key, $event)"
        />
      </template>
    </div>
  </div>
</template>
<style scoped>
.assignment-fields {
  max-height: 360px;
  overflow: auto;
}
.assignment-row {
  display: grid;
  grid-template-columns: 180px 230px minmax(140px, 1fr);
  gap: 12px;
  align-items: center;
  margin: 10px 0;
}
@media (max-width: 640px) {
  .assignment-row {
    grid-template-columns: 1fr;
    padding-bottom: 12px;
    border-bottom: 1px solid #eee;
  }
}
</style>
