<script setup lang="ts">
import type { Field } from '../../api'
import type { Plan, Outcome, Assignments } from './types'
import DraftGrid from './DraftGrid.vue'
import AssignmentFields from './AssignmentFields.vue'
defineProps<{
  action: 'copy' | 'selected'
  plan?: Plan
  fields: Field[]
  outcome?: Outcome
  loading: boolean
}>()
const rows = defineModel<Record<string, unknown>[]>('rows', { required: true })
const assignments = defineModel<Assignments>('assignments', { required: true })
const strategy = defineModel<string>('strategy', { required: true })
const editMode = defineModel<string>('editMode', { required: true })
const emit = defineEmits<{ applyUniform: [] }>()
</script>
<template>
  <a-alert v-if="action === 'copy' && plan" type="info">
    已生成复制草稿，保存后才会新增记录。
  </a-alert>
  <p>
    {{
      action === 'selected'
        ? '仅修改选中的记录；整批成功才保存。'
        : '草稿可逐行编辑，关闭不会创建记录。'
    }}
  </p>
  <a-space wrap>
    <a-radio-group
      v-if="action === 'copy' && !plan"
      v-model="strategy"
      :options="[
        { value: 'per-row', label: '逐行处理，成功行保留' },
        { value: 'atomic', label: '全部成功才保存' },
      ]"
    />
    <a-radio-group
      v-if="action === 'selected'"
      v-model="editMode"
      :options="[
        { value: 'rows', label: '逐行编辑' },
        { value: 'uniform', label: '统一赋值' },
      ]"
    />
  </a-space>
  <template v-if="editMode === 'uniform' && action === 'selected'">
    <AssignmentFields v-model="assignments" :fields="fields" />
    <a-button @click="emit('applyUniform')">应用到选中草稿</a-button>
  </template>
  <DraftGrid
    v-if="plan"
    v-model="rows"
    :plan="plan"
    :fields="fields"
    :outcome="outcome"
    :disabled="loading"
  />
</template>
<style scoped src="./morePanels.css"></style>
