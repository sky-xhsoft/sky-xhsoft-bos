<script setup lang="ts">
// Controls whose parameters come from SYS_COLUMN.DISPLAY_PROPS: condition, scope-condition,
// json-form, multi-ref-json, target-field, typed-value and line-list. The target table of the
// condition controls / target-field follows target_table_path from the edited record to a SYS_TABLE ID.
import { computed, defineAsyncComponent, inject, ref, watch } from 'vue'
import { api, type Field, type Model, type Ref } from '../../api'
import { isCancelled, useLatestRequest } from '../../composables/useLatestRequest'
import { extensionContext } from '../../views/extensionContext'
import { jsonIds, jsonIdsValue, lineListText, lineListValue } from './fieldDisplay'
const ConditionEditor = defineAsyncComponent(
  () => import('../../modules/workflow/ConditionEditor.vue'),
)
const JsonFormControl = defineAsyncComponent(() => import('./JsonFormControl.vue'))
const ScopeConditionControl = defineAsyncComponent(() => import('./ScopeConditionControl.vue'))
const props = defineProps<{
  field: Field
  modelValue: unknown
  disabled?: boolean
  record?: Record<string, unknown>
  popupContainer?: string
  validationError?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [value: unknown] }>()
const display = computed(() => props.field.display_props ?? {})
const kind = computed(() => props.field.display_type)
const error = ref('')
const target = ref<Model>()
const people = ref<Ref[]>([])
const reads = useLatestRequest()
const page = inject(extensionContext, undefined)

async function targetModel(signal: AbortSignal): Promise<Model | undefined> {
  const path = display.value.target_table_path ?? []
  const tables = display.value.target_path_tables ?? []
  if (!path.length || tables.length !== path.length) return undefined
  let row: Record<string, unknown> = props.record ?? {}
  for (let i = 0; i < path.length - 1; i++) {
    const id = Number(row[path[i]!])
    if (!id) return undefined
    row = await api<Record<string, unknown>>(`/data/${tables[i]}/${id}`, 'GET', undefined, {
      signal,
    })
  }
  const tableID = Number(row[path[path.length - 1]!])
  if (!tableID) return undefined
  // A condition on the SYS_TABLE object screen that targets the edited table itself
  // needs no request: the screen already holds this record and its model (I5a).
  const view = page?.editor.current.value
  const current = page?.editor.model.value
  if (
    path.length === 1 &&
    path[0] === 'id' &&
    tables[0] === 'sys_table' &&
    view?.table === 'sys_table' &&
    view.id === tableID &&
    current?.name === 'sys_table'
  )
    return current
  const table = await api<Record<string, unknown>>(`/data/sys_table/${tableID}`, 'GET', undefined, {
    signal,
  })
  return api<Model>(`/meta/${String(table.name).toLowerCase()}`, 'GET', undefined, { signal })
}
watch(
  () => [props.field, props.record?.[display.value.target_table_path?.[0] ?? '']],
  async () => {
    if (!['condition', 'scope-condition', 'target-field'].includes(kind.value ?? '')) return
    target.value = undefined
    const signal = reads.start()
    try {
      const next = await targetModel(signal)
      if (signal.aborted) return
      target.value = next
      error.value = ''
    } catch (e) {
      if (!signal.aborted && !isCancelled(e)) error.value = (e as Error).message
    }
  },
  { immediate: true },
)
watch(
  () => [kind.value, display.value.reference_id],
  async () => {
    if (kind.value !== 'multi-ref-json' || !display.value.reference_id) return
    try {
      people.value = await api<Ref[]>(`/references/${display.value.reference_id}`)
    } catch (e) {
      if (!isCancelled(e)) error.value = (e as Error).message
    }
  },
  { immediate: true },
)
const targetFields = computed(
  () =>
    target.value?.fields
      .filter(
        (f) =>
          (display.value.field_filter !== 'physical' || (f.physical && f.key !== 'version')) &&
          (!display.value.reference_table ||
            f.reference_name?.toLowerCase() === display.value.reference_table.toLowerCase()),
      )
      .map((f) => ({ value: display.value.value === 'key' ? f.key : f.id, label: f.label })) ?? [],
)
const scopeFields = computed(() => target.value?.fields.filter((f) => f.physical) ?? [])
const valueType = computed(() => {
  const code = props.record?.[display.value.type_field ?? '']
  return (code == null ? undefined : display.value.types?.[String(code)]) ?? 'text'
})
</script>
<template>
  <JsonFormControl
    v-if="kind === 'json-form'"
    :field="field"
    :model-value="modelValue"
    :disabled="disabled"
    :validation-error="validationError"
    @update:model-value="emit('update:modelValue', $event)"
  />
  <ScopeConditionControl
    v-else-if="kind === 'scope-condition'"
    :field="field"
    :fields="scopeFields"
    :model-value="modelValue"
    :disabled="disabled"
    :popup-container="popupContainer"
    :validation-error="validationError"
    @update:model-value="emit('update:modelValue', $event)"
  />
  <ConditionEditor
    v-else-if="kind === 'condition'"
    :label="field.label"
    :model-value="modelValue"
    :table="target?.name"
    :disabled="disabled"
    @update:model-value="emit('update:modelValue', $event)"
  />
  <a-select
    v-else-if="kind === 'multi-ref-json'"
    :aria-label="field.label"
    multiple
    allow-search
    allow-clear
    :model-value="jsonIds(modelValue, display.item_key)"
    :options="people.map((person) => ({ value: person.id, label: person.label }))"
    :disabled="disabled"
    :popup-container="popupContainer"
    @update:model-value="
      emit('update:modelValue', jsonIdsValue(($event as number[]) ?? [], display.item_key))
    "
  />
  <a-select
    v-else-if="kind === 'target-field'"
    :aria-label="field.label"
    allow-search
    allow-clear
    :model-value="(modelValue ?? undefined) as string | number | undefined"
    :options="targetFields"
    :disabled="disabled"
    :placeholder="display.placeholder"
    :popup-container="popupContainer"
    @update:model-value="emit('update:modelValue', $event === '' ? null : $event)"
  />
  <template v-else-if="kind === 'typed-value'">
    <a-select
      v-if="valueType === 'boolean'"
      :aria-label="field.label"
      :popup-container="popupContainer"
      :model-value="String(modelValue ?? '')"
      :disabled="disabled"
      :options="[
        { value: 'true', label: '是 / true' },
        { value: 'false', label: '否 / false' },
      ]"
      @update:model-value="emit('update:modelValue', $event)"
    />
    <a-date-picker
      v-else-if="valueType === 'date' || valueType === 'datetime'"
      :aria-label="field.label"
      :popup-container="popupContainer"
      :show-time="valueType === 'datetime'"
      :model-value="String(modelValue ?? '')"
      :disabled="disabled"
      @update:model-value="emit('update:modelValue', $event)"
    />
    <a-textarea
      v-else-if="valueType === 'textarea'"
      :textarea-attrs="{ 'aria-label': field.label }"
      :model-value="String(modelValue ?? '')"
      :disabled="disabled"
      :auto-size="{ minRows: 3, maxRows: 10 }"
      @update:model-value="emit('update:modelValue', $event)"
    />
    <a-input
      v-else
      :model-value="String(modelValue ?? '')"
      :disabled="disabled"
      :input-attrs="{ 'aria-label': field.label }"
      @update:model-value="emit('update:modelValue', $event)"
    />
  </template>
  <a-textarea
    v-else-if="kind === 'line-list'"
    :textarea-attrs="{ 'aria-label': field.label }"
    :model-value="lineListText(modelValue, display.item_key)"
    :disabled="disabled"
    :auto-size="{ minRows: 3, maxRows: 8 }"
    :placeholder="display.placeholder"
    @update:model-value="emit('update:modelValue', lineListValue($event, display.item_key))"
  />
  <small v-if="error" class="field-error">{{ error }}</small>
</template>
