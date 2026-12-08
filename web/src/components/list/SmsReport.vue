<script setup lang="ts">
// 短信报表 (original CreateSMSReport): save the list's current query as a job that records
// the report as a local SMS (no gateway). Report name variables: $Y $M $D $H $m.
import { ref } from 'vue'
import { api } from '../../api'
import { randomKey } from '../../api/randomKey'
import type { LoadedListContext } from '../../modules/listops/context'
import { Message } from '../common/messages'
const props = defineProps<{ table: string; label: string; context?: LoadedListContext }>()
const open = ref(false)
const busy = ref(false)
const error = ref('')
const reportName = ref('')
const lines = ref(20)
const recordNo = ref('')
const groups = ref<{ id: number; name: string }[]>([])
const group = ref(0)
let requestKey = ''
let lastInput = ''
async function show() {
  group.value = 0
  groups.value = []
  lastInput = ''
  reportName.value = props.label + '$D'
  lines.value = 20
  recordNo.value = ''
  error.value = ''
  open.value = true
  try {
    groups.value = (
      await api<{ groups: { id: number; name: string }[] }>(`/sms-report/${props.table}/groups`)
    ).groups
  } catch (e) {
    error.value = (e as Error).message
  }
}
async function create() {
  busy.value = true
  error.value = ''
  try {
    const query = props.context?.appliedQuery
    const input = {
      filter: JSON.stringify(query?.filter ?? {}),
      sort: query?.sort || undefined,
      direction: query?.direction || undefined,
      lines: lines.value,
      reportname: reportName.value,
      recordno: recordNo.value,
      group_id: group.value || undefined,
    }
    const encoded = JSON.stringify(input)
    if (lastInput !== encoded) {
      requestKey = randomKey()
      lastInput = encoded
    }
    const result = await api<{ message: string }>(`/sms-report/${props.table}`, 'POST', input, {
      'Idempotency-Key': requestKey,
    })
    Message.success(result.message || '任务已生成')
    open.value = false
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <a-button @click="show">短信报表</a-button>
  <a-modal
    role="dialog"
    aria-modal="true"
    :visible="open"
    title="短信报表"
    width="min(480px, calc(100vw - 24px))"
    ok-text="生成任务"
    cancel-text="取消"
    :ok-loading="busy"
    @ok="create"
    @cancel="open = false"
  >
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <p class="sms-report-note">
      按当前查询条件生成定时任务，结果记录为本地短信（不经短信网关发出）。
    </p>
    <label class="sms-report-field">
      报表名称
      <a-input v-model="reportName" :max-length="80" :input-attrs="{ 'aria-label': '报表名称' }" />
    </label>
    <label v-if="groups.length" class="sms-report-field">
      接收组
      <select v-model="group">
        <option :value="0">仅本人</option>
        <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
      </select>
    </label>
    <small class="sms-report-hint">可用变量：$Y 年、$M 月、$D 日、$H 时、$m 分</small>
    <label class="sms-report-field">
      行数
      <a-input-number v-model="lines" :min="1" :max="200" :input-attrs="{ 'aria-label': '行数' }" />
    </label>
    <label class="sms-report-field">
      记录号
      <a-input v-model="recordNo" :max-length="80" :input-attrs="{ 'aria-label': '记录号' }" />
    </label>
  </a-modal>
</template>
<style scoped>
.sms-report-field {
  display: grid;
  grid-template-columns: 80px minmax(0, 1fr);
  align-items: center;
  margin-top: 10px;
}
.sms-report-hint {
  display: block;
  margin-left: 80px;
  color: var(--color-text-3);
}
.sms-report-note {
  margin: 0 0 6px;
  color: var(--color-text-2);
}
</style>
