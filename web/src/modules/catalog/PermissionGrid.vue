<script setup lang="ts">
import { bits, permissionState, type Grant } from './usePermissionDraft'

const props = defineProps<{
  rows: Grant[]
  changed: Set<number>
  editing?: number
  summary: (row: Grant) => string
  scoped: (row: Grant) => boolean
}>()
const emit = defineEmits<{
  toggle: [rows: Grant[], mask: number, checked: boolean]
  range: [row: Grant]
}>()
function state(rows: Grant[], mask: number) {
  return permissionState(rows, mask)
}
function change(rows: Grant[], mask: number, event: Event) {
  emit('toggle', rows, mask, (event.target as HTMLInputElement).checked)
}
</script>
<template>
  <div class="b-pgrid">
    <table>
      <thead>
        <tr>
          <th class="b-pgrid-name">
            <input
              type="checkbox"
              aria-label="全选当前列表"
              v-bind="state(props.rows, 31)"
              @change="change(props.rows, 31, $event)"
            />
            表 / 目录（全选当前列表）
          </th>
          <th v-for="item in bits" :key="item.bit">
            <input
              type="checkbox"
              :aria-label="'全部 ' + item.label"
              v-bind="state(props.rows, item.bit)"
              @change="change(props.rows, item.bit, $event)"
            />
            {{ item.label }}
          </th>
          <th>范围过滤</th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="row in rows"
          :key="row.directory_id"
          :class="{
            modified: changed.has(row.directory_id),
            editing: editing === row.directory_id,
          }"
        >
          <td class="b-pgrid-name">
            <input
              type="checkbox"
              :aria-label="row.label + ' 行全选'"
              v-bind="state([row], 31)"
              @change="change([row], 31, $event)"
            />
            {{ row.label }}
            <span class="b-pgrid-table">{{ row.table }}</span>
          </td>
          <td v-for="item in bits" :key="item.bit">
            <input
              type="checkbox"
              :aria-label="row.label + ' ' + item.label"
              v-bind="state([row], item.bit)"
              @change="change([row], item.bit, $event)"
            />
          </td>
          <td class="b-pgrid-range">
            <span v-if="row.permission === 0" class="b-pgrid-muted">未授权</span>
            <template v-else>
              <span :class="scoped(row) ? 'b-pgrid-tag' : 'b-pgrid-muted'">{{ summary(row) }}</span>
              <a-button type="text" size="mini" @click="emit('range', row)">
                {{ scoped(row) ? '编辑' : '设置' }}
              </a-button>
            </template>
          </td>
        </tr>
        <tr v-if="!rows.length"><td colspan="7">暂无目录权限</td></tr>
      </tbody>
    </table>
  </div>
</template>
<style scoped>
.b-pgrid {
  overflow: auto;
}
table {
  width: 100%;
  min-width: 720px;
  border-collapse: collapse;
}
th,
td {
  border: 1px solid var(--color-border-2);
  padding: var(--density-small);
  height: var(--density-row);
  text-align: center;
}
th {
  background: var(--color-fill-2);
  font-weight: 500;
}
.b-pgrid-name {
  text-align: left;
  width: 38%;
}
.b-pgrid-table {
  color: var(--color-text-3);
  margin-left: 6px;
  font-size: 12px;
}
tr.modified {
  background: rgb(var(--orange-1));
  box-shadow: inset 3px 0 0 rgb(var(--orange-6));
}
tr.editing {
  background: var(--color-primary-light-1);
}
.b-pgrid-range {
  text-align: left;
}
.b-pgrid-muted {
  color: var(--color-text-3);
  margin-right: 6px;
}
.b-pgrid-tag {
  background: var(--color-primary-light-1);
  color: rgb(var(--primary-6));
  padding: 0 6px;
  margin-right: 6px;
}
input {
  accent-color: rgb(var(--primary-6));
  cursor: pointer;
  vertical-align: middle;
}
</style>
