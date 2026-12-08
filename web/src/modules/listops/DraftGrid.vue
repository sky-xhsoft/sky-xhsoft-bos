<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Field } from '../../api'
import { referenceParents } from '../catalog/references'
import FieldControl from '../../components/common/FieldControl.vue'
import type { Plan, Outcome } from './types'
const props = defineProps<{ plan: Plan; fields: Field[]; outcome?: Outcome; disabled?: boolean }>()
const rows = defineModel<Record<string, unknown>[]>({ required: true })
const shown = ref<string[]>([])
watch(
  () => props.plan.id,
  () => {
    shown.value = props.fields
      .filter((field, i) => field.required || i < 8)
      .map((field) => field.key)
  },
  { immediate: true },
)
const visible = computed(() =>
  shown.value
    .map((key) => props.fields.find((field) => field.key === key))
    .filter((field): field is Field => !!field),
)
function result(index: number) {
  return props.outcome?.rows.find((row) => row.index === index)
}
function update(row: number, key: string, value: unknown) {
  rows.value = rows.value.map((values, i) => {
    if (i !== row) return values
    const next = { ...values, [key]: value }
    for (const field of props.fields)
      if (referenceParents(field).includes(key)) next[field.key] = null
    return next
  })
}
function referenceRecord(index: number) {
  const original = props.plan.rows[index]?.record.values ?? {}
  const current = { ...original, ...rows.value[index] }
  for (const field of props.fields)
    if (field.reference && String(current[field.key]) !== String(original[field.key])) {
      delete current[field.key + '_label']
      delete current[field.key + '_ak']
    }
  return current
}
</script>
<template>
  <a-select
    v-model="shown"
    popup-container=".a-more-modal"
    multiple
    aria-label="草稿显示字段"
    :options="fields.map((field) => ({ value: field.key, label: field.label }))"
    placeholder="选择要编辑的字段"
  />
  <div class="draft-scroll">
    <table class="a-draft-table">
      <thead>
        <tr>
          <th>文件行 / 序号</th>
          <th>来源记录</th>
          <th v-for="field in visible" :key="field.key">
            {{ field.label }}{{ field.required ? ' *' : '' }}
          </th>
          <th>结果</th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="(row, index) in plan.rows"
          :key="row.index"
          :class="{ failed: result(row.index)?.error }"
        >
          <td>{{ row.index }}</td>
          <td>{{ row.record.id || '新增' }}</td>
          <td v-for="field in visible" :key="field.key">
            <FieldControl
              :field="field"
              :reference-record="referenceRecord(index)"
              popup-container=".a-more-modal"
              :aria-label="'第' + row.index + '行' + field.label"
              :model-value="rows[index]?.[field.key]"
              :disabled="disabled || result(row.index)?.success"
              @update:model-value="update(index, field.key, $event)"
            />
          </td>
          <td>
            {{
              result(row.index)?.success
                ? '已保存 #' + result(row.index)?.id
                : result(row.index)?.error || row.error || '尚未保存'
            }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
<style scoped>
.draft-scroll {
  overflow: auto;
  margin: 16px 0;
  max-height: 420px;
}
.a-draft-table {
  border-collapse: collapse;
  min-width: 100%;
}
th,
td {
  border: 1px solid #e5e6eb;
  padding: 8px;
  white-space: nowrap;
  min-width: 130px;
}
th {
  background: #f2f5fa;
  text-align: left;
  position: sticky;
  top: 0;
  z-index: 1;
}
td:has(.control-wrap) {
  min-width: 220px;
}
.failed td {
  background: #fff0f0;
}
</style>
