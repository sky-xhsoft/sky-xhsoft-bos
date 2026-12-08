<script setup lang="ts">
import type { Ref } from '../../api'
import type { ReferenceRule } from './referenceSelection'
import type { ReferencePreview } from './useReferenceSelection'
defineProps<{
  selected: Record<number, Ref>
  excluded: Record<number, boolean>
  rules: ReferenceRule[]
  removing: number[]
  preview?: ReferencePreview
  selectedCount: number
}>()
const emit = defineEmits<{
  invert: [id: number]
  removeAll: []
  removeSelected: []
  'update:removing': [value: number[]]
}>()
</script>
<template>
  <aside class="reference-results">
    <h3>
      多选结果
      <small>{{ preview ? preview.included + preview.excluded : selectedCount }}</small>
    </h3>
    <div v-if="rules.some((r) => r.filter)" class="reference-condition-summary">
      <div
        v-for="(rule, i) in rules.filter((r) => r.filter)"
        :key="i"
        class="reference-condition-entry"
        :class="{ 'reference-excluded': rule.exclude }"
      >
        <span :title="rule.label">{{ rule.exclude ? '排除条件' : '条件' }}：{{ rule.label }}</span>
        <b>{{ rule.count }} 项</b>
      </div>
    </div>
    <a-checkbox-group
      :model-value="removing"
      direction="vertical"
      class="reference-selected-list"
      @update:model-value="emit('update:removing', $event as number[])"
    >
      <a-checkbox
        v-for="item in Object.values(selected)"
        :key="item.id"
        :value="item.id"
        :class="{ 'reference-excluded': excluded[item.id] }"
      >
        <span class="reference-selected-name" :title="item.label">{{ item.label }}</span>
        <a-button
          size="mini"
          type="text"
          :aria-label="'反转条件' + item.label"
          @click.stop.prevent="emit('invert', item.id)"
        >
          {{ excluded[item.id] ? '排除' : '包含' }}
        </a-button>
      </a-checkbox>
    </a-checkbox-group>
    <div class="reference-remove">
      <a-button size="small" :disabled="!removing.length" @click="emit('removeSelected')">
        移除选中行
      </a-button>
      <a-button size="small" :disabled="!selectedCount && !rules.length" @click="emit('removeAll')">
        移除全部
      </a-button>
    </div>
  </aside>
</template>
