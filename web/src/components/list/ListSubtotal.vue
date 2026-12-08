<script setup lang="ts">
// SUMMETHOD=sum fields (portalcontrol._updateSubtotal): 页合计 of the rows on the page,
// and automatic 总合计 of the whole query.
import { computed } from 'vue'
import type { Field, Row } from '../../api'
const props = defineProps<{
  fields: Field[]
  rows: Row[]
  subtotal?: Record<string, unknown>
  loading: boolean
}>()
const summed = computed(() => props.fields.filter((f) => f.summethod === 'sum'))
function format(value: number, field: Field) {
  const number = /^NUMBER\s*\(\s*\d+\s*(?:,\s*(\d+)\s*)?\)$/i.exec(field.coltype?.trim() ?? '')
  const digits = number ? Math.min(Number(number[1] ?? 0), 100) : undefined
  return value.toLocaleString('zh-CN', {
    minimumFractionDigits: digits ?? 0,
    maximumFractionDigits: digits ?? 6,
  })
}
const page = computed(() =>
  summed.value.map((f) => ({
    key: f.key,
    label: f.label,
    value: format(
      props.rows
        .filter((row) => row.id > 0)
        .reduce((sum, row) => sum + (Number(row[f.key]) || 0), 0),
      f,
    ),
  })),
)
const all = computed(() =>
  props.subtotal
    ? summed.value.map((f) => ({
        key: f.key,
        label: f.label,
        value: format(Number(props.subtotal?.[f.key]) || 0, f),
      }))
    : undefined,
)
</script>
<template>
  <div v-if="summed.length" class="list-subtotal" data-testid="list-subtotal">
    <span class="subtotal-group">
      <strong>页合计</strong>
      <span v-for="item in page" :key="item.key" class="subtotal-item">
        {{ item.label }}
        <span class="subtotal-value">{{ item.value }}</span>
      </span>
    </span>
    <span v-if="all" class="subtotal-group" data-testid="full-subtotal">
      <strong>总合计</strong>
      <span v-for="item in all" :key="item.key" class="subtotal-item">
        {{ item.label }}
        <span class="subtotal-value">{{ item.value }}</span>
      </span>
    </span>
    <span v-if="loading" role="status" class="subtotal-loading">总合计加载中…</span>
  </div>
</template>
<style scoped>
.list-subtotal {
  display: flex;
  flex: none;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--density-small) calc(2 * var(--density-gap));
  padding: var(--density-small) var(--density-gap);
  border-top: 1px solid var(--color-border-2);
  background: var(--color-fill-1);
  color: var(--color-text-2);
  font-size: var(--density-font);
}
.subtotal-group {
  display: inline-flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: var(--density-small) var(--density-gap);
  min-width: 0;
}
.subtotal-group strong {
  font-weight: 500;
}
.subtotal-item {
  white-space: nowrap;
}
.subtotal-value {
  color: var(--color-text-1);
  font-variant-numeric: tabular-nums;
}
.subtotal-item + .subtotal-item::before {
  content: '·';
  margin-right: var(--density-gap);
  color: var(--color-text-4);
}
</style>
