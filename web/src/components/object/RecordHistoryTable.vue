<script setup lang="ts">
import type { Field } from '../../api'
import type { RecordHistoryRow } from './recordHistory'
import { dateTimeText } from '../common/dateTime'
import JsonControl from '../common/JsonControl.vue'
defineProps<{
  rows: RecordHistoryRow[]
  total: number
  page: number
  error: string
  showTable: boolean
}>()
const emit = defineEmits<{ page: [page: number] }>()
const requestField = { key: 'request', label: '请求原文' } as Field
const actionLabels: Record<string, string> = { A: '新增', M: '修改', D: '删除' }
</script>
<template>
  <a-alert v-if="error" type="error">{{ error }}</a-alert>
  <a-table
    v-if="showTable"
    :data="rows"
    :pagination="false"
    row-key="id"
    :expandable="{ width: 28 }"
    :columns="[
      { title: '时间', dataIndex: 'time', slotName: 'time' },
      { title: '操作人', dataIndex: 'actor' },
      { title: '操作', dataIndex: 'action', slotName: 'action' },
    ]"
  >
    <!-- Local time, yyyy-MM-dd HH:mm:ss, as the other timestamps on the page. -->
    <template #time="{ record }">{{ dateTimeText(record.time) }}</template>
    <template #expand-icon="{ expanded }">
      <span aria-hidden="true">{{ expanded ? '−' : '+' }}</span>
      <span class="request-toggle-label">{{ expanded ? '收起请求原文' : '展开请求原文' }}</span>
    </template>
    <template #action="{ record }">
      {{ actionLabels[record.action] ?? record.action }}
    </template>
    <template #expand-row="{ record }">
      <div class="object-log-request" aria-label="请求原文">
        <template v-if="record.request">
          <div class="request-location">
            <strong>{{ record.request.method }}</strong>
            {{ record.request.path }}
          </div>
          <span v-if="record.request.truncated" class="request-truncated">请求过大，已截断</span>
          <JsonControl
            :field="requestField"
            :model-value="JSON.stringify(record.request.body ?? record.request.query ?? {})"
            readonly
          />
        </template>
        <span v-else>无请求记录</span>
      </div>
    </template>
    <template #empty>暂无操作日志</template>
  </a-table>
  <a-pagination
    v-if="total > 20"
    :current="page"
    :total="total"
    :page-size="20"
    size="small"
    @update:current="emit('page', $event)"
  />
</template>
<style scoped>
.object-log-request {
  min-width: 0;
  max-width: 100%;
}
.request-location {
  overflow-wrap: anywhere;
}
.request-truncated {
  color: var(--color-text-3);
}
.request-toggle-label {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
}
</style>
