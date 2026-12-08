<script setup lang="ts">
import { useLatestRequest, isCancelled } from '../../composables/useLatestRequest'
// Reference field of forms and conditions (split from FieldControl, P4). A single reference is
// the original AK text box with typed suggestions (ReferenceInput, R6); 🔍 opens the lookup
// (or the dropdown table for ISDROPDOWN tables). The current value shows the row's own label
// (<key>_label) or one id lookup (P3), never a full candidate list.
import { referenceSelectionLabel, type ReferenceSelection } from './referenceSelection'
import { computed, ref, watch } from 'vue'
import { IconSearch, IconLaunch } from '@arco-design/web-vue/es/icon'
import { api, type Field, type Ref } from '../../api'
import { referenceParams, referenceText } from '../../modules/catalog/references'
import SelectionTags from './SelectionTags.vue'
import ReferencePicker from './ReferencePicker.vue'
import DropdownTable from './DropdownTable.vue'
import ReferenceInput from './ReferenceInput.vue'
import type { Choice } from './selectionControl'
import { Message } from './messages'
const props = defineProps<{
  field: Field
  modelValue: unknown
  disabled?: boolean
  query?: boolean
  referenceParentValue?: unknown
  referenceRecord?: Record<string, unknown>
  popupContainer?: string
  /** Fields of the same form, to name a missing dependency before a lookup. */
  siblings?: Field[]
}>()
const emit = defineEmits<{
  'update:modelValue': [value: unknown]
  jump: [table: string, id: number]
}>()
const picking = ref(false)
/**
 * object_query.reconstructQueryURL: a lookup whose filter depends on other fields first asks
 * for each required, empty one ("请首先输入X信息") and focuses it.
 */
function openPicker() {
  for (const key of props.field.reference_parents ?? []) {
    const value = referenceRecord.value?.[key]
    const sibling = props.siblings?.find((f) => f.key === key)
    if ((value == null || value === '') && sibling?.required) {
      Message.warning(`请首先输入${sibling.label}信息`)
      document.querySelector<HTMLElement>(`[aria-label="${sibling.label}"]`)?.focus()
      return
    }
  }
  if (props.field.reference_dropdown && !multipleReference.value) dropdown.value = !dropdown.value
  else picking.value = true
}
const dropdown = ref(false)
/** Alt+/ opens the lookup (handleObjectInputKey). */
function lookupKey(event: KeyboardEvent) {
  if (event.altKey && (event.key === '/' || event.code === 'Slash')) {
    event.preventDefault()
    if (!props.disabled) openPicker()
  }
}
const referenceRecord = computed(() => ({
  ...props.referenceRecord,
  ...(props.field.reference_parent && props.referenceParentValue !== undefined
    ? { [props.field.reference_parent]: props.referenceParentValue }
    : {}),
}))
const multipleReference = computed(() => !!props.query || !!props.field.multiple)
const referenceTags = computed(() => [
  ...(multiValue.value?.ids ?? []).map((id, i) => ({
    label: multiValue.value?.labels?.[i] ?? String(id),
    excluded: !!multiValue.value?.exclude,
  })),
  ...(multiValue.value?.excluded_ids ?? []).map((id, i) => ({
    label: multiValue.value?.excluded_labels?.[i] ?? String(id),
    excluded: true,
  })),
])
const multiValue = computed(() =>
  typeof props.modelValue === 'object' ? (props.modelValue as ReferenceSelection | null) : null,
)
function chosen(value: unknown) {
  emit('update:modelValue', value)
}
/** The current single reference (id, AK, description) shown in the input. */
const currentRef = ref<Ref>()
const choices = computed<Choice[]>(() =>
  currentRef.value ? [{ label: referenceText(currentRef.value), value: currentRef.value.id }] : [],
)
function picked(row: Ref | null) {
  loadError.value = ''
  currentRef.value = row ?? undefined
  emit('update:modelValue', row ? row.id : null)
}
const loadError = ref('')
let loadVersion = 0
let currentContext = ''
let currentField: Field | undefined
const reads = useLatestRequest()
/** The current value's label: the row's own label, otherwise one id lookup. */
async function loadCurrent() {
  const version = ++loadVersion
  const signal = reads.start()
  loadError.value = ''
  if (multipleReference.value) return
  const current = Number(props.modelValue)
  if (!(current > 0)) {
    currentRef.value = undefined
    return
  }
  const context = referenceParams(props.field, referenceRecord.value)
  if (
    currentRef.value?.id === current &&
    currentContext === context &&
    currentField === props.field
  )
    return
  currentContext = context
  currentField = props.field
  const historical = props.referenceRecord?.[props.field.key + '_label']
  if (historical) {
    const historicalAK = props.referenceRecord?.[props.field.key + '_ak']
    currentRef.value = {
      id: current,
      label: String(historical),
      ak: historicalAK == null ? undefined : String(historicalAK),
    }
    return
  }
  try {
    const rows = await api<Ref[]>(
      `/references/${props.field.reference}?id=${current}&limit=1${referenceParams(props.field, referenceRecord.value)}`,
      'GET',
      undefined,
      { signal },
    )
    if (signal.aborted || version !== loadVersion) return
    currentRef.value = rows[0] ?? { id: current, label: String(current) }
  } catch (e) {
    if (!signal.aborted && version === loadVersion && !isCancelled(e))
      loadError.value = (e as Error).message
  }
}
watch(
  () => [props.field, props.modelValue, referenceParams(props.field, referenceRecord.value)],
  () => loadCurrent(),
  { immediate: true },
)
/** A single pick from the lookup dialog: show its AK at once, then emit. */
function loadPicked(id: number | null) {
  // Re-selecting the current row must keep its AK and dependent field values.
  // An unchanged id does not trigger the modelValue watcher after clearing it.
  if (id !== null && id === Number(props.modelValue)) {
    void loadCurrent()
    return
  }
  currentRef.value = undefined
  emit('update:modelValue', id)
}
defineExpose({ choices })
</script>
<template>
  <div class="reference-control" style="position: relative" @keydown="lookupKey">
    <SelectionTags
      v-if="multipleReference"
      :label="field.label"
      :items="referenceTags"
      :condition="
        multiValue?.rules?.some((r) => r.filter)
          ? referenceSelectionLabel(multiValue).replace(/^条件：/, '')
          : undefined
      "
      :placeholder="query ? '全部' : '请选择'"
      :disabled="disabled"
      @open="openPicker"
      @clear="
        emit(
          'update:modelValue',
          multiValue?._revision ? { ids: [], _revision: multiValue._revision } : null,
        )
      "
    />
    <ReferenceInput
      v-else
      :field="field"
      :current="currentRef"
      :disabled="disabled"
      :reference-record="referenceRecord"
      :reference-parent-value="referenceParentValue"
      @select="picked"
      @error="loadError = $event"
    />
    <a-tooltip :content="query ? '选择多项过滤' : '选择引用（DK，显示名称）'">
      <a-button
        class="reference-icon"
        :aria-label="field.label + (query ? '多选过滤' : '选择引用')"
        :disabled="disabled"
        @click="openPicker"
      >
        <IconSearch aria-hidden="true" />
      </a-button>
    </a-tooltip>
    <a-button
      v-if="!multipleReference && field.reference_name && modelValue"
      :aria-label="'跳转' + field.label"
      type="text"
      class="reference-jump reference-icon"
      @click="emit('jump', field.reference_name, Number(modelValue))"
    >
      <IconLaunch aria-hidden="true" />
    </a-button>
    <DropdownTable
      v-if="dropdown"
      :field="field"
      :reference-record="referenceRecord"
      :reference-parent-value="referenceParentValue"
      @select="
        (row) => {
          dropdown = false
          picked(row)
        }
      "
      @close="dropdown = false"
    />
    <ReferencePicker
      v-model:visible="picking"
      :field="field"
      :multiple="multipleReference"
      :model-value="modelValue"
      :model-label="choices.find((choice) => String(choice.value) === String(modelValue))?.label"
      :reference-parent-value="referenceParentValue"
      :reference-record="referenceRecord"
      @confirm="(v: unknown) => (typeof v === 'number' ? loadPicked(v) : chosen(v))"
      @jump="(table: string, id: number) => emit('jump', table, id)"
    />
  </div>
  <small v-if="loadError" class="field-error">{{ loadError }}</small>
</template>
