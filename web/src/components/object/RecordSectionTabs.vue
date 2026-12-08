<script setup lang="ts">
import type { Tab } from '../../api'
import { sectionKeydown } from '../../composables/useRecordSections'
defineProps<{
  active: string
  tabs: Tab[]
  counts: Record<string, number>
  persisted: boolean
  disabled: boolean
}>()
const emit = defineEmits<{ select: [key: string] }>()
</script>
<template>
  <nav class="object-sections" role="tablist" aria-label="对象页签" @keydown="sectionKeydown">
    <button
      class="arco-tabs-tab"
      role="tab"
      :aria-selected="active === 'fields'"
      :tabindex="active === 'fields' ? 0 : -1"
      :disabled="disabled"
      @click="emit('select', 'fields')"
    >
      对象信息
    </button>
    <button
      v-for="child in tabs"
      :key="child.table"
      class="arco-tabs-tab"
      role="tab"
      :aria-selected="active === child.table"
      :tabindex="active === child.table ? 0 : -1"
      :disabled="!persisted || disabled"
      @click="emit('select', child.table)"
    >
      {{ child.label }} ({{ counts[child.table] ?? '—' }})
    </button>
    <button
      class="arco-tabs-tab"
      role="tab"
      :aria-selected="active === 'logs'"
      :tabindex="active === 'logs' ? 0 : -1"
      :disabled="disabled"
      @click="emit('select', 'logs')"
    >
      操作日志
    </button>
  </nav>
</template>
