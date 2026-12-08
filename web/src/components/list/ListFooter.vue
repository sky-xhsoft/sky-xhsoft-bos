<script setup lang="ts">
import { computed } from 'vue'
import EditModeToggle from './EditModeToggle.vue'
import type { LegendGroup } from './optionStyles'
import { IconRefresh } from '@arco-design/web-vue/es/icon'
const props = defineProps<{
  filterSummary: string
  legends: LegendGroup[]
  editing: boolean
  canEdit: boolean
  compact?: boolean
}>()
const filtered = computed(() => !!props.filterSummary && props.filterSummary !== '无（全部记录）')
const emit = defineEmits<{
  clear: []
  toggleEditing: []
  refresh: []
}>()
</script>
<template>
  <div :class="['list-footer', 'table-footer', { 'list-footer-compact': compact }]">
    <div class="footer-summary">
      <EditModeToggle
        v-if="canEdit && !compact"
        :editing="editing"
        @toggle="emit('toggleEditing')"
      />
      <span v-if="canEdit && !compact" class="footer-divider" aria-hidden="true"></span>
      <a-button type="text" size="small" aria-label="刷新" title="刷新" @click="emit('refresh')">
        <template #icon><IconRefresh aria-hidden="true" /></template>
      </a-button>
      <div :class="['current-filter', { 'filter-active': filtered }]" data-testid="current-filter">
        <template v-if="filtered">
          <span class="filter-summary" :title="filterSummary">{{ filterSummary }}</span>
          <a-button type="text" size="small" @click="emit('clear')">清除过滤</a-button>
        </template>
        <span v-else>全部记录</span>
      </div>
    </div>
    <div v-if="legends.length" class="legend list-legend" aria-label="图例">
      <span class="list-legend-title">图例</span>
      <span
        v-for="group in legends"
        :key="group.key"
        class="list-legend-group"
        :data-field="group.key"
      >
        <strong class="list-legend-field">{{ group.label }}：</strong>
        <span
          v-for="item in group.items"
          :key="item.value"
          :class="['list-legend-item', 'list-tone-' + item.tone]"
        >
          <i class="list-style-dot" aria-hidden="true"></i>
          {{ item.label }}
        </span>
      </span>
    </div>
  </div>
</template>
