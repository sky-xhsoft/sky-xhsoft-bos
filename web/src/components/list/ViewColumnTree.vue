<script setup lang="ts">
import type { ViewColumn } from '../../api'
import type { ViewColumnNode } from '../../composables/useViewColumnTree'
import { WELCOME } from '../../composables/useViewDefinition'
defineProps<{
  rows: { node: ViewColumnNode; depth: number }[]
  expanded: boolean
  error: string
  tableLabel: string
}>()
const emit = defineEmits<{
  toggle: [node: ViewColumnNode]
  select: [column: ViewColumn]
  'update:expanded': [value: boolean]
}>()
</script>
<template>
  <div class="querydef-tree-pane">
    可用字段:
    <div class="querydef-tree" role="tree" aria-label="可用字段">
      <div class="tree-node" role="treeitem" :aria-expanded="expanded">
        <button type="button" class="tree-toggle" @click="emit('update:expanded', !expanded)">
          {{ expanded ? '−' : '+' }}
        </button>
        <span class="tree-table">{{ tableLabel }}</span>
      </div>
      <a-alert v-if="error" type="error">{{ error }}</a-alert>
      <template v-if="expanded">
        <div
          v-for="row in rows"
          :key="row.node.c"
          class="tree-row"
          role="treeitem"
          :aria-level="row.depth + 2"
          :aria-expanded="row.node.ref ? !!row.node.open : undefined"
          :style="{ paddingLeft: 16 * (row.depth + 1) + 'px' }"
        >
          <button
            v-if="row.node.ref"
            type="button"
            class="tree-toggle"
            :aria-label="(row.node.open ? '收起 ' : '展开 ') + row.node.d"
            @click="emit('toggle', row.node)"
          >
            {{ row.node.open ? '−' : '+' }}
          </button>
          <span v-else class="tree-leaf" />
          <a href="#" @click.prevent="emit('select', row.node)">{{ row.node.d }}</a>
          <span v-if="row.node.loading">加载中...</span>
        </div>
      </template>
    </div>
    <div class="querydef-tip">{{ WELCOME }}</div>
  </div>
</template>
<style scoped>
.querydef-tree {
  height: 340px;
  overflow: auto;
  border: 1px solid var(--color-border-2);
  border-radius: var(--density-radius);
  padding: 4px;
  margin-top: 4px;
}
.tree-row,
.tree-node {
  white-space: nowrap;
  line-height: 20px;
}
.tree-toggle {
  width: 16px;
  height: 16px;
  padding: 0;
  margin-right: 2px;
  border: 1px solid var(--color-border-3);
  background: var(--color-bg-2);
  font-size: 11px;
  line-height: 14px;
  cursor: pointer;
}
.tree-leaf {
  display: inline-block;
  width: 18px;
}
.tree-table {
  font-weight: 600;
}
.querydef-tip {
  margin-top: 6px;
  padding: 6px;
  background: rgb(var(--warning-1));
  border: 1px solid rgb(var(--warning-3));
  font-size: 12px;
}
</style>
