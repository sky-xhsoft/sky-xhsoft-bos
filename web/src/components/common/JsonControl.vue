<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Field } from '../../api'
import { jsonError, jsonText } from './jsonDisplay'

const props = defineProps<{
  field: Field
  modelValue: unknown
  readonly?: boolean
  disabled?: boolean
  validationError?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
const touched = ref(false)
const expanded = ref(false)
const error = computed(() => (touched.value ? jsonError(props.modelValue) : ''))
const formatted = computed(() => jsonText(props.modelValue))
const lines = computed(() => formatted.value.split('\n'))
const collapsible = computed(() => lines.value.length > 12)
const preview = computed(() =>
  collapsible.value && !expanded.value ? lines.value.slice(0, 12).join('\n') : formatted.value,
)
watch(
  () => props.modelValue,
  () => {
    expanded.value = false
  },
)
function format() {
  touched.value = true
  if (!jsonError(props.modelValue)) emit('update:modelValue', formatted.value)
}
</script>
<template>
  <div class="json-control">
    <template v-if="readonly">
      <pre class="json-preview" :aria-label="field.label">{{ preview || '—' }}</pre>
      <a-button
        v-if="collapsible"
        type="text"
        :aria-label="expanded ? '收起' : '展开'"
        :aria-expanded="expanded"
        @click="expanded = !expanded"
      >
        {{ expanded ? '收起' : '展开' }}
      </a-button>
    </template>
    <template v-else>
      <a-textarea
        :model-value="modelValue == null ? '' : String(modelValue)"
        :disabled="disabled"
        :max-length="field.max_length"
        :textarea-attrs="{
          'aria-label': field.label,
          'aria-invalid': !!(error || validationError),
          rows: Math.max(2, field.display_rows ?? 6),
          spellcheck: false,
        }"
        @blur="touched = true"
        @update:model-value="emit('update:modelValue', $event)"
      />
      <a-button type="text" aria-label="格式化" :disabled="disabled" @click="format">
        格式化
      </a-button>
      <small v-if="error && !validationError" class="field-error" role="alert">{{ error }}</small>
    </template>
  </div>
</template>
<style scoped>
.json-control {
  width: 100%;
  min-width: 0;
}
.json-control :deep(textarea),
.json-preview {
  font-family: monospace;
}
.json-preview {
  margin: 0;
  padding: var(--density-small, 4px);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
