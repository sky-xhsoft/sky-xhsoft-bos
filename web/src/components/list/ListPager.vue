<script setup lang="ts">
// Page navigation for the list: page range, first/previous/next/last, and rows per page.
// It sits in the row under the query toolbar (页码切换 moved there from the footer).
import { IconLeft, IconRight, IconToLeft, IconToRight } from '@arco-design/web-vue/es/icon'
defineProps<{
  start: number
  rowCount: number
  total: number
  size: number
  label?: string
  tree?: boolean
}>()
const emit = defineEmits<{
  scroll: [kind: 'begin' | 'prev' | 'next' | 'end']
  size: [value: number]
}>()
</script>
<template>
  <div class="list-pager">
    <div :class="tree ? 'tree-range' : 'page-navigation'">
      <span class="page-range" data-testid="page-range" :title="label">
        第 {{ total ? start + 1 : 0 }}–{{ start + rowCount }} 条，共 {{ total }} 条
      </span>
      <div v-if="!tree" class="paging-controls">
        <a-button
          size="small"
          aria-label="首页"
          :disabled="start <= 0"
          @click="emit('scroll', 'begin')"
        >
          <IconToLeft aria-hidden="true" />
        </a-button>
        <a-button
          size="small"
          aria-label="上页"
          :disabled="start <= 0"
          @click="emit('scroll', 'prev')"
        >
          <IconLeft aria-hidden="true" />
        </a-button>
        <a-button
          size="small"
          aria-label="下页"
          :disabled="start + rowCount >= total"
          @click="emit('scroll', 'next')"
        >
          <IconRight aria-hidden="true" />
        </a-button>
        <a-button
          size="small"
          aria-label="末页"
          :disabled="start + rowCount >= total"
          @click="emit('scroll', 'end')"
        >
          <IconToRight aria-hidden="true" />
        </a-button>
        <!-- Original range_select: a plain select of 10 20 30 50 100 rows per page. -->
        <select
          class="page-size-select"
          aria-label="每页行数"
          :value="size"
          @change="emit('size', Number(($event.target as HTMLSelectElement).value))"
        >
          <option v-for="n in [10, 20, 30, 50, 100]" :key="n" :value="n">{{ n }}</option>
        </select>
        <span>行/页</span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.page-size-select {
  width: 48px;
  height: var(--density-control);
  border: 1px solid var(--color-border-2, #e5e6eb);
  border-radius: 2px;
  background: var(--color-bg-2, #fff);
  color: var(--color-text-1);
  font-size: var(--density-font);
}
.page-navigation,
.tree-range,
.paging-controls {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--density-small);
  min-width: 0;
  max-width: 100%;
}
.page-range {
  white-space: nowrap;
}
.tree-range {
  margin-left: auto;
}
.paging-controls {
  flex-wrap: nowrap;
}
@media (max-width: 700px) {
  .page-navigation {
    justify-content: flex-start;
  }
}

.list-pager {
  display: flex;
  justify-content: flex-start;
  padding: 4px 0;
  min-width: 0;
}
</style>
