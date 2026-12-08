<script setup lang="ts">
import type { DefinitionField, Filter } from './definition'
const props = defineProps<{ fields: DefinitionField[]; table: string; disabled?: boolean }>()
const filters = defineModel<Filter[]>({ default: () => [] })
function add() {
  const field = props.fields[0]
  if (field)
    filters.value.push({
      field: `${props.table}.${field.key}`.toUpperCase(),
      op: 'eq',
      values: [''],
    })
}
</script>
<template>
  <section class="ba-filters">
    <strong>过滤条件（全部满足）</strong>
    <div v-for="(filter, i) in filters" :key="i" class="filter-row">
      <a-select
        v-model="filter.field"
        aria-label="过滤字段"
        :disabled="disabled"
        :options="fields.map((f) => ({ value: `${table}.${f.key}`.toUpperCase(), label: f.label }))"
      />
      <a-select
        v-model="filter.op"
        aria-label="过滤运算符"
        :disabled="disabled"
        :options="[
          { value: 'eq', label: '等于' },
          { value: 'ne', label: '不等于' },
          { value: 'contains', label: '包含' },
          { value: 'gt', label: '大于' },
          { value: 'ge', label: '大于等于' },
          { value: 'lt', label: '小于' },
          { value: 'le', label: '小于等于' },
          { value: 'in', label: '包含任一值' },
          { value: 'notIn', label: '排除这些值' },
          { value: 'between', label: '区间' },
          { value: 'isNull', label: '为空' },
          { value: 'notNull', label: '非空' },
        ]"
        @change="filter.values = ['isNull', 'notNull'].includes(filter.op) ? [] : ['']"
      />
      <a-input
        v-if="!['isNull', 'notNull', 'in', 'notIn', 'between'].includes(filter.op)"
        :model-value="filter.values.join('\n')"
        :input-attrs="{ 'aria-label': '过滤值' }"
        :disabled="disabled"
        placeholder="日期YYYY-MM-DD；区间/多值用换行分隔"
        @update:model-value="filter.values = String($event).split('\n')"
      />
      <a-textarea
        v-if="['in', 'notIn', 'between'].includes(filter.op)"
        :model-value="filter.values.join('\n')"
        :textarea-attrs="{ 'aria-label': '多个过滤值' }"
        :disabled="disabled"
        placeholder="每行一个值；区间填两行"
        @update:model-value="filter.values = String($event).split('\n')"
      />
      <a-button :disabled="disabled" @click="filters.splice(i, 1)">移除过滤</a-button>
    </div>
    <a-button :disabled="disabled || filters.length >= 32" @click="add">添加过滤</a-button>
  </section>
</template>
<style scoped>
.ba-filters {
  display: grid;
  gap: 8px;
  margin: 12px 0;
}
.filter-row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.filter-row > * {
  flex: 1;
  min-width: 140px;
}
</style>
