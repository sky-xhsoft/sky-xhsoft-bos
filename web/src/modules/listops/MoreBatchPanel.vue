<script setup lang="ts">
import { computed } from 'vue'
import type { Field } from '../../api'
import type { Plan, Assignments, Outcome } from './types'
import ChangeAssignments from './ChangeAssignments.vue'
import ChangePreview from './ChangePreview.vue'
const props = defineProps<{
  total: number
  plan?: Plan
  fields: Field[]
  allFields: Field[]
  filter: Record<string, unknown>
  outcome?: Outcome
}>()
const assignments = defineModel<Assignments>('assignments', { required: true })
const summary = computed(() => {
  const entries = Object.entries(props.filter)
  if (!entries.length) return '无（全部记录）'
  const render = (value: unknown): string => {
    if (Array.isArray(value)) return value.map(render).join('、')
    if (value && typeof value === 'object')
      return Object.entries(value)
        .map(
          ([key, item]) =>
            `${({ eq: '等于', ne: '不等于', like: '包含', gt: '大于', gte: '大于等于', lt: '小于', lte: '小于等于', in: '属于' } as Record<string, string>)[key] ?? key} ${render(item)}`,
        )
        .join('，')
    return String(value ?? '空')
  }
  return entries
    .map(
      ([key, value]) =>
        `${props.allFields.find((field) => field.key === key)?.label ?? key}：${render(value)}`,
    )
    .join('；')
})
</script>
<template>
  <h3>① 修改范围</h3>
  <div class="scope">
    共 {{ total }} 条 当前查询条件：{{ summary }}
    <p>预览时锁定成员及版本；预览后新增或被他人修改的记录不会被改动，届时会单独列出。</p>
  </div>
  <h3>② 设置修改</h3>
  <ChangeAssignments v-model="assignments" :fields="fields" :disabled="!!outcome" />
  <h3>
    ③ 预览
    <template v-if="plan">
      将修改 {{ plan.rows.filter((row) => !row.comparison_hidden && !row.unchanged).length }} 条
      无变化 {{ plan.rows.filter((row) => row.unchanged).length }} 条
    </template>
  </h3>
  <p v-if="plan">显示前 20 条；可下载完整预览</p>
  <ChangePreview
    v-if="plan"
    :plan="plan"
    :rows="plan.rows.map((row) => row.draft)"
    :fields="fields"
    :keys="Object.keys(assignments)"
    :outcome="outcome"
    :limit="20"
  />
</template>
<style scoped>
.scope {
  background: #f5f6f8;
  padding: 12px;
  border: 1px solid #e5e6eb;
}
.scope p {
  color: #86909c;
  margin-bottom: 0;
}
h3 {
  font-size: 14px;
}
</style>
