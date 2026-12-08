<script setup lang="ts">
// One query condition, as the original list / lookup query forms (QueryUtils + object_query.js):
// - text / number / date: one text box; the server parses the original input syntax
//   (= != * ? % is null in, > < ~, YYYYMMDD and ~ ranges); value is { input: text }.
// - date: a calendar icon fills YYYYMMDD (appends after a trailing "~").
// - option: single select "--全部--" (value is the option value).
// - reference: type the referenced table's AK (value { input }), or use the filter icon to open
//   the multi-select lookup; the selection then shows read-only and the icon clears it.
// - ISUPPERCASE fields upper-case the input.
import { computed, ref, watch } from 'vue'
import { IconCalendar, IconClose, IconFilter } from '@arco-design/web-vue/es/icon'
import { api, type Field, type Ref } from '../../api'
import { referenceParams, referenceText } from '../../modules/catalog/references'
import { optionChoices, type OptionChoice } from './optionChoices'
import ReferencePicker from './ReferencePicker.vue'
import { legacySelectionText, type ReferenceSelection } from './referenceSelection'

const props = defineProps<{
  field: Field
  modelValue: unknown
  record?: Record<string, unknown>
  /** First option of option selects: "--全部--" on lists, "--请选择--" in lookups. */
  allLabel?: string
  singleReference?: boolean
  reserveReferenceScrollbar?: boolean
}>()
const emit = defineEmits<{
  'update:modelValue': [value: unknown]
  jump: [table: string, id: number]
}>()

const picking = ref(false)
const calendar = ref(false)
const isOption = computed(() => !!props.field.option_group && !props.field.reference)
const selection = computed(() => {
  const v = props.modelValue as ReferenceSelection | null
  return v && typeof v === 'object' && !('input' in v) && (v.ids || v.rules || v.excluded_ids)
    ? v
    : undefined
})
const text = computed(() => {
  const v = props.modelValue
  if (v == null || v === '') return ''
  if (typeof v === 'object') {
    const o = v as { input?: string; min?: unknown; max?: unknown }
    if (o.input != null) return String(o.input)
    // Saved views may still carry { min, max } ranges.
    const lo = o.min ?? ''
    const hi = o.max ?? ''
    if (lo !== '' && hi !== '') return `${compactDate(lo)}~${compactDate(hi)}`
    if (lo !== '') return `>=${compactDate(lo)}`
    if (hi !== '') return `<=${compactDate(hi)}`
    return ''
  }
  return String(v)
})
async function confirmReference(value: unknown) {
  if (!props.singleReference || value == null) {
    emit('update:modelValue', value)
    return
  }
  const id = Number(value)
  const picked: ReferenceSelection = { ids: [id] }
  emit('update:modelValue', picked)
  try {
    const params = referenceParams(props.field, props.record)
    const rows = await api<Ref[]>(`/references/${props.field.reference}?id=${id}&limit=1${params}`)
    if (rows[0] && selection.value?.ids?.[0] === id)
      emit('update:modelValue', { ...picked, labels: [referenceText(rows[0])] })
  } catch {
    // The referenced ID can still be used if its display label is unavailable.
  }
}

function compactDate(v: unknown) {
  const s = String(v)
  return props.field.type === 'date' && /^\d{4}-\d{2}-\d{2}$/.test(s) ? s.replaceAll('-', '') : s
}
function input(value: string) {
  const v = props.field.uppercase ? value.toUpperCase() : value
  emit('update:modelValue', v === '' ? null : { input: v })
}
function pickDate(value: unknown) {
  if (!value) return
  const day = String(value).slice(0, 10).replaceAll('-', '')
  const current = text.value
  input(current.endsWith('~') ? current + day : day)
  calendar.value = false
}

// Option values for single-select option conditions.
const options = ref<OptionChoice[]>([])
watch(
  [() => props.field, () => props.field.option_group, () => props.field.reference],
  async ([field, group], _previous, onCleanup) => {
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    options.value = []
    if (field.source_choices) {
      options.value = field.source_choices
      return
    }
    if (!group || field.reference) return
    try {
      const choices = await optionChoices(group, controller.signal)
      if (!controller.signal.aborted) options.value = choices
    } catch {
      if (!controller.signal.aborted) options.value = []
    }
  },
  { immediate: true },
)
</script>
<template>
  <div class="query-condition" :data-field="field.key">
    <a-select
      v-if="isOption"
      :aria-label="field.label"
      :model-value="modelValue == null || modelValue === '' ? '' : String(modelValue)"
      @update:model-value="emit('update:modelValue', $event === '' ? null : $event)"
    >
      <a-option value="">{{ allLabel ?? '--全部--' }}</a-option>
      <a-option v-for="o in options" :key="o.value" :value="o.value">{{ o.label }}</a-option>
    </a-select>
    <template v-else-if="field.reference">
      <a-input
        v-if="selection"
        :model-value="legacySelectionText(selection)"
        :input-attrs="{ 'aria-label': field.label, title: legacySelectionText(selection) }"
        readonly
        class="query-condition-set"
      />
      <a-input
        v-else
        :model-value="text"
        :input-attrs="{ 'aria-label': field.label }"
        :class="{ 'query-uppercase': field.uppercase }"
        @update:model-value="input"
      />
      <a-button
        v-if="selection"
        class="reference-icon"
        :aria-label="'清除' + field.label + '条件'"
        title="点击清除当前条件设置"
        @click="emit('update:modelValue', null)"
      >
        <IconClose aria-hidden="true" />
      </a-button>
      <a-button
        v-else
        class="reference-icon"
        :aria-label="field.label + (singleReference ? '过滤' : '多选过滤')"
        title="Find"
        @click="picking = true"
      >
        <IconFilter aria-hidden="true" />
      </a-button>
      <ReferencePicker
        v-model:visible="picking"
        :field="field"
        :multiple="!singleReference"
        :reserve-scrollbar="reserveReferenceScrollbar"
        :model-value="singleReference ? selection?.ids?.[0] : selection"
        :initial-input="text"
        :reference-record="record"
        @confirm="confirmReference"
        @jump="(table, id) => emit('jump', table, id)"
      />
    </template>
    <template v-else>
      <a-input
        :model-value="text"
        :input-attrs="{ 'aria-label': field.label }"
        :class="{ 'query-uppercase': field.uppercase }"
        @update:model-value="input"
      />
      <a-popover
        v-if="field.type === 'date'"
        v-model:popup-visible="calendar"
        trigger="click"
        position="bl"
      >
        <a-button class="reference-icon" :aria-label="field.label + '日历'">
          <IconCalendar aria-hidden="true" />
        </a-button>
        <template #content>
          <a-date-picker hide-trigger @change="pickDate" />
        </template>
      </a-popover>
    </template>
  </div>
</template>
<style scoped>
.query-condition {
  display: flex;
  gap: 4px;
  align-items: center;
  min-width: 0;
}
.query-condition > :first-child {
  flex: 1;
  min-width: 0;
}
.query-uppercase :deep(input) {
  text-transform: uppercase;
}
.query-condition-set :deep(input) {
  color: var(--color-text-2);
}
</style>
