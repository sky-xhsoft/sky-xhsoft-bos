<script setup lang="ts">
import { computed, ref } from 'vue'
import { useTagFit } from './useTagFit'
const props = defineProps<{
  items: { label: string; excluded?: boolean }[]
  placeholder?: string
  condition?: string
  disabled?: boolean
  label: string
}>()
const emit = defineEmits<{ open: []; clear: [] }>()
const host = ref<HTMLElement>()
const labels = computed(() =>
  props.items.map((item) => (item.excluded ? '排除 · ' : '') + item.label),
)
const count = useTagFit(host, labels, 28)
</script>
<template>
  <div
    ref="host"
    class="selection-tags"
    role="combobox"
    aria-haspopup="dialog"
    :aria-label="label"
    :aria-expanded="false"
    :aria-disabled="disabled"
    :tabindex="disabled ? -1 : 0"
    :title="[condition, ...labels].filter(Boolean).join('；')"
    @click="!disabled && emit('open')"
    @keydown.enter.prevent="!disabled && emit('open')"
    @keydown.space.prevent="!disabled && emit('open')"
    @keydown.delete.prevent="!disabled && emit('clear')"
    @keydown.backspace.prevent="!disabled && emit('clear')"
  >
    <span v-if="condition" class="selection-condition">条件：{{ condition }}</span>
    <template v-else>
      <span
        v-for="(item, i) in items.slice(0, count)"
        :key="i"
        class="selection-tag"
        :class="{ 'reference-excluded': item.excluded }"
      >
        {{ item.excluded ? '排除 · ' : '' }}{{ item.label }}
      </span>
      <span v-if="items.length > count" class="selection-count" :title="labels.join('；')">
        +{{ items.length - count }}
      </span>
      <span v-if="!items.length" class="selection-placeholder">{{ placeholder || '请选择' }}</span>
    </template>
    <button
      v-if="(items.length || condition) && !disabled"
      class="selection-clear"
      type="button"
      :aria-label="'清空' + label"
      @click.stop="emit('clear')"
    >
      ×
    </button>
  </div>
</template>
