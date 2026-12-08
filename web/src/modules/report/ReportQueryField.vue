<script setup lang="ts">
import { computed, ref } from 'vue'
import { IconCalendar } from '@arco-design/web-vue/es/icon'
import QueryCondition from '../../components/common/QueryCondition.vue'
import { dateBounds, dateCondition, type ReportCondition } from './reportQuery'

const props = defineProps<{ condition: ReportCondition; modelValue: unknown }>()
const emit = defineEmits<{ 'update:modelValue': [value: unknown] }>()
const dates = computed(() => dateBounds(props.modelValue))
const monthPicker = ref(false)
const month = computed(() => (props.modelValue as { input?: string } | null)?.input ?? '')
function updateMonth(value: string) {
  emit('update:modelValue', value ? { input: value } : null)
  monthPicker.value = false
}
function updateDate(index: 0 | 1, value: unknown) {
  const next = [...dates.value] as [string, string]
  next[index] = String(value ?? '')
  emit('update:modelValue', dateCondition(...next))
}
</script>

<template>
  <div class="report-condition">
    <span :class="{ required: condition.required }">{{ condition.field.label }}</span>
    <div v-if="condition.control === 'date-range'" class="report-dates">
      <a-date-picker
        :model-value="dates[0]"
        value-format="YYYYMMDD"
        format="YYYY-MM-DD"
        :placeholder="condition.field.label + '起始日期'"
        allow-clear
        @change="updateDate(0, $event)"
      />
      <span>至</span>
      <a-date-picker
        :model-value="dates[1]"
        value-format="YYYYMMDD"
        format="YYYY-MM-DD"
        :placeholder="condition.field.label + '结束日期'"
        allow-clear
        @change="updateDate(1, $event)"
      />
    </div>
    <div v-else-if="condition.control === 'year-month'" class="report-dates">
      <a-input
        :model-value="month"
        :input-attrs="{ 'aria-label': condition.field.label }"
        placeholder="YYYYMM"
        @update:model-value="emit('update:modelValue', $event ? { input: $event } : null)"
      />
      <a-popover v-model:popup-visible="monthPicker" trigger="click" position="bl">
        <a-button :aria-label="condition.field.label + '日历'">
          <IconCalendar aria-hidden="true" />
        </a-button>
        <template #content>
          <a-month-picker
            value-format="YYYYMM"
            hide-trigger
            @change="updateMonth(String($event ?? ''))"
          />
        </template>
      </a-popover>
    </div>
    <QueryCondition
      v-else
      :field="condition.field"
      :model-value="modelValue"
      :single-reference="condition.single"
      reserve-reference-scrollbar
      @update:model-value="emit('update:modelValue', $event)"
    />
  </div>
</template>

<style scoped>
.report-condition {
  display: grid;
  grid-template-columns: minmax(62px, max-content) minmax(0, 1fr);
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.required::after {
  content: ' *';
  color: rgb(var(--danger-6));
}
.report-dates {
  display: flex;
  gap: 4px;
  align-items: center;
  min-width: 0;
}
.report-dates > :deep(.arco-picker) {
  flex: 1 1 0;
  min-width: 0;
}
</style>
