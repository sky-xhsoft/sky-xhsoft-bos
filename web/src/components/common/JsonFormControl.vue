<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Field, JsonFormProperty } from '../../api'
import { jsonError, jsonText } from './jsonDisplay'

const props = defineProps<{
  field: Field
  modelValue: unknown
  disabled?: boolean
  validationError?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [value: unknown] }>()
const invalid = ref('')
const draft = ref<Record<string, unknown>>({})
const schema = computed(() => props.field.display_props?.schema ?? {})
const error = computed(() => props.validationError || invalid.value)

function objectValue(value: unknown): Record<string, unknown> {
  if (value && typeof value === 'object' && !Array.isArray(value))
    return value as Record<string, unknown>
  return {}
}
watch(
  () => props.modelValue,
  (value) => {
    invalid.value = ''
    if (value == null || value === '') {
      draft.value = {}
      return
    }
    if (typeof value === 'object' && !Array.isArray(value)) {
      draft.value = objectValue(value)
      return
    }
    try {
      const parsed = JSON.parse(String(value)) as unknown
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed))
        throw new Error('必须是对象')
      draft.value = objectValue(parsed)
    } catch (e) {
      draft.value = {}
      invalid.value = '不是有效的 JSON 对象：' + (e as Error).message
    }
  },
  { immediate: true, deep: true },
)
function change(key: string, value: unknown) {
  invalid.value = ''
  draft.value = { ...draft.value, [key]: value }
  emit('update:modelValue', draft.value)
}
function add(key: string, property: JsonFormProperty) {
  const rows = Array.isArray(draft.value[key]) ? [...(draft.value[key] as unknown[])] : []
  rows.push(property.fields ? {} : property.item?.type === 'boolean' ? false : '')
  change(key, rows)
}
function remove(key: string, index: number) {
  const rows = [...((draft.value[key] as unknown[]) ?? [])]
  rows.splice(index, 1)
  change(key, rows)
}
function changeItem(key: string, index: number, value: unknown, itemKey?: string) {
  const rows = [...((draft.value[key] as unknown[]) ?? [])]
  rows[index] = itemKey ? { ...objectValue(rows[index]), [itemKey]: value } : value
  change(key, rows)
}
function option(property: JsonFormProperty, value: unknown) {
  return property.options?.find((item) => item.value === String(value))
}
</script>
<template>
  <div class="json-form-control">
    <a-alert v-if="invalid" type="error">{{ invalid }}</a-alert>
    <div v-for="(property, key) in invalid ? {} : schema" :key="key" class="json-form-property">
      <label :for="`${field.key}-${key}`">
        {{ property.label }}
        <b v-if="property.required">*</b>
      </label>
      <select
        v-if="property.type === 'select'"
        :id="`${field.key}-${key}`"
        :aria-label="property.label"
        :disabled="disabled"
        :value="String(draft[key] ?? '')"
        @change="change(key, ($event.target as HTMLSelectElement).value)"
      >
        <option v-if="!property.required" value="">未设置</option>
        <option v-for="item in property.options" :key="item.value" :value="item.value">
          {{ item.label }}
        </option>
        <option
          v-if="draft[key] != null && draft[key] !== '' && !option(property, draft[key])"
          :value="String(draft[key])"
        >
          {{ draft[key] }}（未登记）
        </option>
      </select>
      <label v-else-if="property.type === 'boolean'" class="json-form-boolean">
        <input
          :id="`${field.key}-${key}`"
          type="checkbox"
          :aria-label="property.label"
          :disabled="disabled"
          :checked="draft[key] === true"
          @change="change(key, ($event.target as HTMLInputElement).checked)"
        />
        是
      </label>
      <input
        v-else-if="property.type === 'text'"
        :id="`${field.key}-${key}`"
        :aria-label="property.label"
        :disabled="disabled"
        :value="String(draft[key] ?? '')"
        :placeholder="property.placeholder"
        @input="change(key, ($event.target as HTMLInputElement).value)"
      />
      <div v-else-if="property.type === 'list'" class="json-form-list">
        <div
          v-for="(row, index) in Array.isArray(draft[key]) ? draft[key] : []"
          :key="index"
          class="json-form-list-row"
        >
          <template v-if="property.fields">
            <span
              v-for="(item, itemKey) in property.fields"
              :key="itemKey"
              class="json-form-list-field"
            >
              <label :for="`${field.key}-${key}-${index}-${itemKey}`">{{ item.label }}</label>
              <select
                v-if="item.type === 'select'"
                :id="`${field.key}-${key}-${index}-${itemKey}`"
                :aria-label="`${property.label} ${index + 1} ${item.label}`"
                :disabled="disabled"
                :value="String((row as Record<string, unknown>)?.[itemKey] ?? '')"
                @change="
                  changeItem(key, index, ($event.target as HTMLSelectElement).value, itemKey)
                "
              >
                <option v-if="!item.required" value="">未设置</option>
                <option v-for="entry in item.options" :key="entry.value" :value="entry.value">
                  {{ entry.label }}
                </option>
              </select>
              <input
                v-else-if="item.type === 'boolean'"
                :id="`${field.key}-${key}-${index}-${itemKey}`"
                type="checkbox"
                :aria-label="`${property.label} ${index + 1} ${item.label}`"
                :disabled="disabled"
                :checked="(row as Record<string, unknown>)?.[itemKey] === true"
                @change="
                  changeItem(key, index, ($event.target as HTMLInputElement).checked, itemKey)
                "
              />
              <input
                v-else
                :id="`${field.key}-${key}-${index}-${itemKey}`"
                :aria-label="`${property.label} ${index + 1} ${item.label}`"
                :disabled="disabled"
                :value="String((row as Record<string, unknown>)?.[itemKey] ?? '')"
                :placeholder="item.placeholder"
                @input="changeItem(key, index, ($event.target as HTMLInputElement).value, itemKey)"
              />
            </span>
          </template>
          <template v-else-if="property.item">
            <select
              v-if="property.item.type === 'select'"
              :aria-label="`${property.label} ${index + 1}`"
              :disabled="disabled"
              :value="String(row ?? '')"
              @change="changeItem(key, index, ($event.target as HTMLSelectElement).value)"
            >
              <option value="">请选择</option>
              <option
                v-for="entry in property.item.options"
                :key="entry.value"
                :value="entry.value"
              >
                {{ entry.label }}
              </option>
            </select>
            <input
              v-else-if="property.item.type === 'boolean'"
              type="checkbox"
              :aria-label="`${property.label} ${index + 1}`"
              :disabled="disabled"
              :checked="row === true"
              @change="changeItem(key, index, ($event.target as HTMLInputElement).checked)"
            />
            <input
              v-else
              :aria-label="`${property.label} ${index + 1}`"
              :disabled="disabled"
              :value="String(row ?? '')"
              :placeholder="property.item.placeholder"
              @input="changeItem(key, index, ($event.target as HTMLInputElement).value)"
            />
          </template>
          <a-button
            type="text"
            :disabled="disabled"
            :aria-label="`删除${property.label} ${index + 1}`"
            @click="remove(key, index)"
          >
            删除
          </a-button>
        </div>
        <a-button
          type="dashed"
          :disabled="disabled"
          :aria-label="`添加${property.label}`"
          @click="add(key, property)"
        >
          添加{{ property.label }}
        </a-button>
      </div>
    </div>
    <details v-if="!Object.keys(schema).length || invalid" class="json-form-raw">
      <summary>查看原始 JSON</summary>
      <a-textarea
        v-if="invalid && !disabled"
        :textarea-attrs="{ 'aria-label': field.label + ' JSON' }"
        :model-value="typeof modelValue === 'string' ? modelValue : jsonText(modelValue)"
        @update:model-value="emit('update:modelValue', $event)"
      />
      <pre v-else>{{
        modelValue == null
          ? ''
          : typeof modelValue === 'object'
            ? jsonText(modelValue)
            : String(modelValue)
      }}</pre>
      <small v-if="!invalid && jsonError(modelValue)">{{ jsonError(modelValue) }}</small>
    </details>
    <small v-if="error && !invalid" class="field-error" role="alert">{{ error }}</small>
  </div>
</template>
<style scoped>
.json-form-control,
.json-form-list {
  display: grid;
  gap: var(--density-gap, 8px);
  min-width: 0;
}
.json-form-property {
  display: grid;
  grid-template-columns: minmax(90px, 140px) minmax(0, 1fr);
  gap: 8px;
  align-items: start;
}
.json-form-property > label {
  padding-top: 7px;
}
.json-form-list-row {
  display: flex;
  flex-wrap: wrap;
  align-items: end;
  gap: 8px;
  padding: 8px;
  border: 1px solid var(--color-border-2);
  border-radius: var(--density-radius, 4px);
}
.json-form-list-field {
  display: grid;
  gap: 4px;
  min-width: 100px;
  flex: 1;
}
input:not([type='checkbox']),
select {
  min-width: 0;
  width: 100%;
  padding: 6px 8px;
  border: 1px solid var(--color-border-3);
  border-radius: var(--density-radius, 4px);
  background: var(--color-bg-2);
  color: var(--color-text-1);
}
.json-form-boolean {
  display: flex;
  gap: 6px;
}
.json-form-raw pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
@media (max-width: 600px) {
  .json-form-property {
    grid-template-columns: 1fr;
  }
  .json-form-property > label {
    padding-top: 0;
  }
}
</style>
