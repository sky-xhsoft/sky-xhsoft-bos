<script setup lang="ts">
import type { Field } from '../../api'
import FieldControl from '../../components/common/FieldControl.vue'
import type { Assignments } from './types'
const props = defineProps<{ fields: Field[]; disabled?: boolean }>()
const values = defineModel<Assignments>({ required: true })
function add() {
  const field = props.fields.find((item) => !values.value[item.key])
  if (field) values.value = { ...values.value, [field.key]: { mode: 'value', value: null } }
}
function remove(key: string) {
  const next = { ...values.value }
  delete next[key]
  values.value = next
}
function changeField(key: string, nextKey: string) {
  if (key === nextKey || values.value[nextKey]) return
  const next = { ...values.value }
  delete next[key]
  next[nextKey] = { mode: 'value', value: null }
  values.value = next
}
</script>
<template>
  <div class="settings">
    <div v-for="(assignment, key) in values" :key="key" class="line">
      <a-select
        :model-value="key"
        :disabled="disabled"
        aria-label="修改字段"
        @update:model-value="changeField(String(key), String($event))"
      >
        <a-option
          v-for="field in fields"
          :key="field.key"
          :value="field.key"
          :disabled="!!values[field.key] && field.key !== key"
        >
          {{ field.label }}
        </a-option>
      </a-select>
      <a-select
        :model-value="assignment.mode"
        :disabled="disabled"
        aria-label="赋值方式"
        @update:model-value="
          values = { ...values, [key]: { ...assignment, mode: $event as 'value' | 'null' } }
        "
      >
        <a-option value="value">设为</a-option>
        <a-option value="null">清空</a-option>
      </a-select>
      <FieldControl
        v-if="assignment.mode === 'value' && fields.find((f) => f.key === key)"
        :field="fields.find((f) => f.key === key)!"
        :model-value="assignment.value"
        :disabled="disabled"
        popup-container=".a-more-modal"
        @update:model-value="values = { ...values, [key]: { ...assignment, value: $event } }"
      />
      <span v-else></span>
      <a-button type="text" :disabled="disabled" @click="remove(String(key))">删除</a-button>
    </div>
    <a-button
      type="text"
      :disabled="disabled || Object.keys(values).length >= fields.length"
      @click="add"
    >
      ＋ 添加字段
    </a-button>
    <span class="hint">可选：设为、清空；只列出你有修改权限的字段</span>
  </div>
</template>
<style scoped>
.settings {
  background: #f5f6f8;
  border: 1px solid #e5e6eb;
  padding: 12px;
}
.line {
  display: grid;
  grid-template-columns: 160px 100px minmax(150px, 220px) auto;
  gap: 8px;
  margin-bottom: 8px;
  align-items: center;
}
.hint {
  color: #86909c;
  font-size: 12px;
}
</style>
