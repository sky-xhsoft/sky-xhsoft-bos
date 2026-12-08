<script setup lang="ts">
// scope-condition: edit a range condition tree (predicate / and / or / not /
// true / false) against the target table's published fields. The value is
// stored as the tree's JSON text. "切换到 JSON" keeps the advanced raw editor;
// a historical text filter (legacy_filter) opens in that raw mode and is kept
// verbatim. Opening a value never writes it back: an empty condition shows as
// "不限" without becoming an explicit one.
import { computed, ref, watch } from 'vue'
import type { Field } from '../../api'
import ScopeEditor, { type Scope } from '../../modules/catalog/ScopeEditor.vue'

const props = defineProps<{
  field: Field
  fields: Field[]
  modelValue: unknown
  disabled?: boolean
  popupContainer?: string
  validationError?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

function parse(value: unknown): Scope | undefined {
  if (value && typeof value === 'object' && 'kind' in value) return value as Scope
  if (typeof value !== 'string') return undefined
  try {
    const parsed: unknown = JSON.parse(value)
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed) && 'kind' in parsed)
      return parsed as Scope
  } catch {
    return undefined
  }
  return undefined
}
function empty(value: unknown) {
  return value == null || (typeof value === 'string' && !value.trim())
}
function rawText(value: unknown) {
  if (empty(value)) return ''
  const scope = parse(value)
  return scope
    ? JSON.stringify(scope, null, 2)
    : typeof value === 'string'
      ? value
      : JSON.stringify(value, null, 2)
}

const scope = ref<Scope>(parse(props.modelValue) ?? { kind: 'true' })
// The text last received or sent; a deep change of the tree is emitted once.
let last = empty(props.modelValue)
  ? JSON.stringify(scope.value)
  : String(
      typeof props.modelValue === 'string' ? props.modelValue : JSON.stringify(props.modelValue),
    )
const raw = ref(!empty(props.modelValue) && !parse(props.modelValue))
const text = ref(rawText(props.modelValue))
const legacy = computed(() => props.field.display_props?.legacy_filter === true)
const jsonError = computed(() => {
  if (!raw.value || !text.value.trim()) return ''
  try {
    JSON.parse(text.value)
  } catch (e) {
    return legacy.value && !text.value.trim().startsWith('{')
      ? ''
      : `不是有效的 JSON：${(e as Error).message}`
  }
  return parse(text.value) ? '' : '不是有效的范围条件'
})
const rows = computed(() => props.field.display_rows ?? 6)
const cols = computed(() => props.field.display_width ?? undefined)

watch(
  () => props.modelValue,
  (value) => {
    const incoming = typeof value === 'string' ? value : value == null ? '' : JSON.stringify(value)
    if (incoming === last) return
    last = incoming
    const parsed = parse(value)
    if (parsed) scope.value = parsed
    else if (empty(value)) scope.value = { kind: 'true' }
    // An outside change replaces the raw text too, so switching back to the
    // visual editor never restores the previous value.
    text.value = rawText(value)
    if (!parsed && !empty(value)) raw.value = true
  },
)
watch(
  scope,
  (value) => {
    if (raw.value) return
    const next = JSON.stringify(value)
    if (next === JSON.stringify(parse(last) ?? { kind: 'true' })) return
    last = next
    emit('update:modelValue', next)
  },
  { deep: true },
)

function input(event: Event) {
  text.value = (event.target as HTMLTextAreaElement).value
  last = text.value
  const parsed = parse(text.value)
  if (parsed) scope.value = parsed
  emit('update:modelValue', text.value)
}
function showJson() {
  text.value = JSON.stringify(scope.value, null, 2)
  raw.value = true
}
function showVisual() {
  const parsed = parse(text.value)
  if (!parsed && text.value.trim()) return
  scope.value = parsed ?? { kind: 'true' }
  raw.value = false
}
</script>
<template>
  <div class="scope-condition">
    <template v-if="!raw">
      <ScopeEditor
        v-model="scope"
        :fields="fields"
        :disabled="disabled"
        :popup-container="popupContainer"
      />
      <button
        type="button"
        class="toggle"
        aria-label="切换到 JSON"
        :disabled="disabled"
        @click="showJson"
      >
        切换到 JSON
      </button>
    </template>
    <template v-else>
      <textarea
        :aria-label="`${field.label} JSON`"
        :value="text"
        :rows="rows"
        :cols="cols"
        :disabled="disabled"
        :aria-invalid="jsonError || validationError ? 'true' : undefined"
        spellcheck="false"
        @input="input"
      />
      <button
        type="button"
        class="toggle"
        aria-label="切换到可视化"
        :disabled="disabled || (!!text.trim() && !parse(text))"
        @click="showVisual"
      >
        切换到可视化
      </button>
      <div v-if="jsonError" class="error" role="alert">{{ jsonError }}</div>
    </template>
    <div v-if="validationError" class="error" role="alert">{{ validationError }}</div>
  </div>
</template>
<style scoped>
.scope-condition {
  display: grid;
  gap: 6px;
  justify-items: start;
}
.scope-condition textarea {
  font-family: var(--font-mono, monospace);
  max-width: 100%;
}
.toggle {
  border: 0;
  background: none;
  color: rgb(var(--primary-6, 22 93 255));
  cursor: pointer;
  padding: 0;
}
.toggle:disabled {
  color: var(--color-text-4, #c9cdd4);
  cursor: not-allowed;
}
.error {
  color: rgb(var(--danger-6, 245 63 63));
  font-size: 12px;
}
</style>
