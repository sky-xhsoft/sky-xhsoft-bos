<script setup lang="ts">
// A portal list block (门户区块, type 列表): the first rows of the block's data
// configuration in the block's list style. A row opens its object, "更多" opens
// the source list; the portal page performs both.
import type { PortalList } from './portalLayout'
import { computed } from 'vue'

const props = defineProps<{ list: PortalList; rowLimit: number }>()
const emit = defineEmits<{ open: [id: number]; more: [] }>()
const columns = computed(() =>
  props.list.columns.slice(0, Math.max(1, Number(props.list.ui.columncount) || 1)),
)
const lengths = computed(() =>
  String(props.list.ui.columnlengths ?? '')
    .split(',')
    .map(Number),
)
const rows = computed(() =>
  props.rowLimit > 0 ? props.list.rows.slice(0, props.rowLimit) : props.list.rows,
)
function text(row: Record<string, unknown>, key: string, index: number) {
  const value = String(row[key + '__label'] ?? row[key] ?? '')
  const max = lengths.value[index] || lengths.value[0]
  return max > 0 && [...value].length > max ? [...value].slice(0, max).join('') + '…' : value
}
</script>
<template>
  <section class="portal-block-list" :aria-label="list.title || '列表区块'">
    <h2 class="portal-block-title">{{ list.title }}</h2>
    <a-alert v-for="warning in list.warnings" :key="warning" type="warning">
      {{ warning }}
    </a-alert>
    <div class="portal-block-scroll">
      <table class="portal-block-table">
        <thead>
          <tr>
            <th v-for="column in columns" :key="column.key">{{ column.label }}</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in rows" :key="row.id">
            <td
              v-for="(column, index) in columns"
              :key="column.key"
              :title="String(row.values[column.key] ?? '')"
            >
              {{ text(row.values, column.key, index) }}
            </td>
            <td>
              <a-button type="text" size="mini" @click="emit('open', Number(row.id))">
                打开
              </a-button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <a-empty v-if="!rows.length" description="没有符合条件的数据" />
    <div class="portal-block-footer">
      <a-button type="text" size="mini" @click="emit('more')">查看来源列表</a-button>
      <span>共 {{ list.total }} 条</span>
    </div>
  </section>
</template>
<style scoped>
.portal-block-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-height: 0;
  flex: 1;
}
.portal-block-title {
  margin: 0;
  font-size: 16px;
}
.portal-block-scroll {
  overflow: auto;
  min-height: 0;
}
.portal-block-table {
  border-collapse: collapse;
  width: 100%;
}
.portal-block-table th,
.portal-block-table td {
  padding: 4px var(--density-gap);
  border-bottom: 1px solid var(--color-border-1);
  text-align: left;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.portal-block-table th {
  color: var(--color-text-3);
  font-weight: 500;
}
.portal-block-footer {
  display: flex;
  gap: 12px;
  align-items: center;
  color: var(--color-text-3);
  font-size: 12px;
}
</style>
