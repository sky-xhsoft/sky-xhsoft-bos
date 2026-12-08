<script setup lang="ts">
import { defineAsyncComponent, ref, watch } from 'vue'
import type { Field } from '../../api'
import { loadRichtextSanitizer } from './richtextDisplay'
const RichtextEditor = defineAsyncComponent(() =>
  import('./RichtextEditor.vue').then((m) => m.default),
)
const props = defineProps<{
  field: Field
  modelValue: unknown
  readonly?: boolean
  disabled?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
const html = ref('')
const ready = ref(false)
const error = ref('')
watch(
  () => props.modelValue,
  async (value, _, onCleanup) => {
    let cancelled = false
    onCleanup(() => {
      cancelled = true
    })
    // Hide previous content while the sanitizer loads or the value changes.
    html.value = ''
    try {
      const sanitize = await loadRichtextSanitizer()
      if (!cancelled) {
        html.value = sanitize(value)
        ready.value = true
        error.value = ''
      }
    } catch {
      if (!cancelled) error.value = '富文本加载失败，请刷新重试'
    }
  },
  { immediate: true },
)
</script>
<template>
  <div class="richtext-control">
    <!-- html is always the output of the lazy DOMPurify allowlist, including historical data. -->
    <!-- eslint-disable-next-line vue/no-v-html -- html仅来自DOMPurify白名单清洗 -->
    <div v-if="readonly" class="richtext-preview" :aria-label="field.label" v-html="html || '—'" />
    <RichtextEditor
      v-else-if="ready"
      :field="field"
      :model-value="modelValue"
      :disabled="disabled"
      @update:model-value="emit('update:modelValue', $event)"
    />
    <span v-else role="status">正在加载富文本…</span>
    <small v-if="error" class="field-error" role="alert">{{ error }}</small>
  </div>
</template>
<style scoped>
.richtext-control,
.richtext-preview {
  width: 100%;
  min-width: 0;
  overflow-wrap: anywhere;
}
.richtext-preview {
  line-height: 1.6;
  overflow-x: auto;
}
.richtext-preview :deep(img) {
  max-width: 100%;
  height: auto;
}
.richtext-preview :deep(p) {
  margin: 0 0 0.5em;
}
.richtext-preview :deep(table) {
  border-collapse: collapse;
  max-width: 100%;
}
.richtext-preview :deep(td),
.richtext-preview :deep(th) {
  border: 1px solid var(--color-border-2);
  padding: 4px;
}
.richtext-preview :deep(pre) {
  white-space: pre-wrap;
  background: var(--color-fill-1);
  padding: 8px;
}
.richtext-preview :deep(blockquote) {
  border-left: 3px solid var(--color-border-2);
  margin-left: 0;
  padding-left: 12px;
  color: var(--color-text-2);
}
</style>
