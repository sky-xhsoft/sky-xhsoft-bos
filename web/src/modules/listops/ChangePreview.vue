<script setup lang="ts">
import { computed } from 'vue'
import type { Field } from '../../api'
import type { Plan, Outcome } from './types'
const props = defineProps<{
  plan: Plan
  rows: Record<string, unknown>[]
  fields: Field[]
  keys: string[]
  outcome?: Outcome
  limit?: number
}>()
const changes = computed(() =>
  props.plan.rows.reduce(
    (sum, row, i) =>
      row.comparison_hidden
        ? sum
        : sum +
          props.keys.filter(
            (key) =>
              JSON.stringify(row.record.values[key] ?? null) !==
              JSON.stringify(props.rows[i]?.[key] ?? null),
          ).length,
    0,
  ),
)
function display(value: unknown) {
  return value == null || value === ''
    ? '（空）'
    : typeof value === 'object'
      ? Object.values(value).join('、')
      : String(value)
}
function label(values: Record<string, unknown>, key: string) {
  return display(values[key + '_label'] ?? values[key + '_ak'] ?? values[key])
}
function changed(i: number, key: string) {
  return (
    JSON.stringify(props.plan.rows[i]?.record.values[key] ?? null) !==
    JSON.stringify(props.rows[i]?.[key] ?? null)
  )
}
function result(index: number) {
  return props.outcome?.rows.find((row) => row.index === index)
}
</script>
<template>
  <div class="heading">
    <strong>修改预览</strong>
    <span>{{ plan.rows.length }} 条记录 · {{ changes }} 处变化</span>
  </div>
  <div class="scroll">
    <table>
      <thead>
        <tr>
          <th>#</th>
          <th>记录</th>
          <th v-for="key in keys" :key="key">
            {{ fields.find((f) => f.key === key)?.label ?? key }}
          </th>
          <th>结果</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="(row, i) in plan.rows.slice(0, limit || plan.rows.length)" :key="row.index">
          <td>{{ row.index }}</td>
          <td>{{ row.record.id }}</td>
          <td v-for="key in keys" :key="key">
            <span v-if="row.comparison_hidden">—</span>
            <template v-else-if="changed(i, key)">
              <del>{{ label(row.record.values, key) }}</del>
              →
              <mark>{{ label(rows[i] ?? {}, key) }}</mark>
            </template>
            <span v-else class="muted">{{ label(row.record.values, key) }}（不变）</span>
          </td>
          <td v-if="row.comparison_hidden">比较结果不可见</td>
          <td v-else>
            {{
              result(row.index)?.error ||
              (result(row.index)?.success ? '成功' : row.unchanged ? '无变化，跳过' : '待保存')
            }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
<style scoped>
.heading {
  margin: 14px 0;
}
.heading span {
  color: #165dff;
  margin-left: 8px;
}
.scroll {
  overflow: auto;
  max-height: 280px;
}
table {
  width: 100%;
  border-collapse: collapse;
}
th,
td {
  text-align: left;
  border: 1px solid #e5e6eb;
  padding: 8px;
  white-space: nowrap;
}
th {
  background: #f2f5fa;
}
del,
.muted {
  color: #a9b2c0;
}
mark {
  background: #fff4e5;
}
</style>
