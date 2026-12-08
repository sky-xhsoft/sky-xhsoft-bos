<script setup lang="ts">
import { computed, watch } from 'vue'
import type { Field } from '../../api'
import type { Plan, Outcome, Assignments } from './types'
import ChangeAssignments from './ChangeAssignments.vue'
import ChangePreview from './ChangePreview.vue'
import DraftGrid from './DraftGrid.vue'
const props = defineProps<{ plan?: Plan; fields: Field[]; outcome?: Outcome; loading: boolean }>()
const rows = defineModel<Record<string, unknown>[]>('rows', { required: true })
const assignments = defineModel<Assignments>('assignments', { required: true })
const editMode = defineModel<string>('editMode', { required: true })
watch(
  [assignments, editMode],
  () => {
    if (!props.plan || editMode.value !== 'uniform') return
    rows.value = props.plan.rows.map((row) => ({
      ...row.draft,
      ...Object.fromEntries(
        Object.entries(assignments.value).map(([key, value]) => [
          key,
          value.mode === 'null' ? null : value.value,
        ]),
      ),
    }))
  },
  { deep: true },
)
const keys = computed(() =>
  editMode.value === 'uniform'
    ? Object.keys(assignments.value)
    : props.fields
        .filter((field) =>
          props.plan?.rows.some(
            (row, i) =>
              JSON.stringify(row.record.values[field.key] ?? null) !==
              JSON.stringify(rows.value[i]?.[field.key] ?? null),
          ),
        )
        .map((field) => field.key),
)
</script>
<template>
  <a-radio-group v-model="editMode" type="button">
    <a-radio value="uniform">统一赋值</a-radio>
    <a-radio value="rows">逐行编辑</a-radio>
  </a-radio-group>
  <span class="hint">统一赋值：给选中的每条记录设置相同的值；逐行编辑：在下方表格中逐格修改</span>
  <div v-if="editMode === 'uniform'" class="settings">
    <p>要修改的字段</p>
    <ChangeAssignments v-model="assignments" :fields="fields" />
  </div>
  <DraftGrid
    v-if="plan && editMode === 'rows'"
    v-model="rows"
    :plan="plan"
    :fields="fields"
    :outcome="outcome"
    :disabled="loading"
  />
  <ChangePreview
    v-if="plan"
    :plan="plan"
    :rows="rows"
    :fields="fields"
    :keys="keys"
    :outcome="outcome"
  />
</template>
<style scoped>
.hint {
  color: #86909c;
  font-size: 12px;
}
.settings {
  margin-top: 14px;
}
.settings p {
  margin-bottom: 4px;
}
</style>
