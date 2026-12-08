<script setup lang="ts">
import { randomKey } from '../../api/randomKey'
import { confirmDiscard } from '../../components/common/discard'
import ActionToolbar from '../../components/common/ActionToolbar.vue'
import { onMounted, onUnmounted, ref, defineAsyncComponent } from 'vue'
import { userOptions, submitConfirmed } from '../system/options'
import { api } from '../../api'
import {
  actionClient,
  dateLabel,
  type Action,
  type ActionResult,
  type InboxRow,
  type Settings,
} from './runtime'
const AuditDialog = defineAsyncComponent(() => import('./AuditDialog.vue'))
// A portal component block (key inbox) renders this component; the title is the
// portal block's title.
const props = withDefaults(defineProps<{ label?: string; rowLimit?: number }>(), {
  label: '',
  rowLimit: 10,
})
const tab = ref('inbox')
const rows = ref<InboxRow[]>([])
const selected = ref<(string | number)[]>([])
const slots = ref<Record<number, number>>({})
const total = ref(0)
const page = ref(1)
const assigned = ref(false)
const comments = ref('')
const target = ref<number>()
const settings = ref<Settings>()
const settingOpen = ref(false)
const settingTarget = ref<number>()
const phase = ref<number>()
const busy = ref(false)
const error = ref('')
const settingError = ref('')
const results = ref<{ phaseId: number; result?: ActionResult; error?: string }[]>([])
const act = actionClient()
let batchPayload = ''
let batchKey = ''
async function refresh() {
  error.value = ''
  try {
    const data = await api<{ rows: InboxRow[]; total: number }>(
      `/d/inbox?page=${page.value}&page_size=${props.rowLimit}&assigned=${assigned.value}`,
    )
    rows.value = data.rows
    total.value = data.total
    if (page.value > Math.max(1, Math.ceil(data.total / props.rowLimit))) {
      page.value = Math.max(1, Math.ceil(data.total / props.rowLimit))
      return refresh()
    }
    selected.value = []
  } catch (e) {
    error.value = (e as Error).message
  }
}
async function batch(action: string) {
  if (busy.value) return
  if (action === 'assign' && !target.value) {
    error.value = '请选择代办人'
    return
  }
  if (!selected.value.length) {
    error.value = '请勾选单据'
    return
  }
  if (!submitConfirmed('确认处理所选审批单据？')) return
  const items: Action[] = rows.value
    .filter((r) => selected.value.includes(r.id))
    .map((r) => ({
      action,
      phaseId: r.id,
      version: r.version,
      comments: comments.value,
      targetId: action === 'assign' ? target.value : undefined,
      slotId: ['assign', 'cancel_assign'].includes(action) ? slots.value[r.id] : undefined,
    }))
  const payload = JSON.stringify(items)
  if (batchPayload !== payload) {
    batchPayload = payload
    batchKey = randomKey()
  }
  busy.value = true
  error.value = ''
  try {
    const out = await api<{ items: typeof results.value }>(
      '/d/actions/batch',
      'POST',
      { items },
      { 'Idempotency-Key': batchKey },
    )
    results.value = out.items
    if (out.items.every((r) => !r.error)) comments.value = ''
    await refresh()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function openSettings() {
  settingError.value = ''
  try {
    settings.value = await api<Settings>('/d/settings')
    settingTarget.value = settings.value.targetId || undefined
    settingOpen.value = true
  } catch (e) {
    error.value = (e as Error).message
  }
}
function closeSettings() {
  if (!busy.value)
    confirmDiscard(settingTarget.value !== (settings.value?.targetId || undefined), () => {
      settingOpen.value = false
    })
}
async function setOut(isOut: boolean) {
  if (!settings.value || busy.value) return
  if (isOut && !settingTarget.value) {
    settingError.value = '请选择代办人'
    return
  }
  busy.value = true
  try {
    await act({
      action: 'settings',
      version: settings.value.version,
      isOut,
      targetId: isOut ? settingTarget.value : undefined,
    })
    settings.value = await api<Settings>('/d/settings')
    settingOpen.value = false
    await refresh()
  } catch (e) {
    settingError.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function switchView() {
  page.value = 1
  await refresh()
}
async function closeAudit() {
  phase.value = undefined
  if (userOptions.values.REFRESH_PORTAL_GRID !== 'N') await refresh()
}
onMounted(async () => {
  await refresh()
  try {
    settings.value = await api<Settings>('/d/settings')
  } catch (e) {
    error.value = (e as Error).message
  }
})
let portalTimer: ReturnType<typeof setTimeout> | undefined
let disposed = false
function schedulePortal() {
  clearTimeout(portalTimer)
  if (disposed || userOptions.values.REFRESH_PORTAL_GRID === 'N') return
  portalTimer = setTimeout(
    async () => {
      if (!document.hidden && !busy.value && !phase.value && selected.value.length === 0)
        await refresh()
      schedulePortal()
    },
    Math.max(1, Number(userOptions.values.REFTIME) || 300) * 1000,
  )
}
onMounted(() => {
  schedulePortal()
  window.addEventListener('xhsky-options-changed', schedulePortal)
})
onUnmounted(() => {
  disposed = true
  clearTimeout(portalTimer)
  window.removeEventListener('xhsky-options-changed', schedulePortal)
})
// The home page's refresh button reloads the pending approvals through this.
defineExpose({ refresh })
</script>
<template>
  <div class="d-home">
    <a-tabs v-model:active-key="tab" @change="refresh">
      <a-tab-pane key="inbox" :title="label + ' ' + total">
        <section class="d-inbox-card">
          <ActionToolbar class="d-inbox-actions">
            <a-button :loading="busy" @click="refresh">刷新待办</a-button>
            <label>
              批复
              <a-input
                v-model="comments"
                :input-attrs="{ 'aria-label': '批复意见' }"
                :max-length="255"
                placeholder="可填写批复意见"
              />
            </label>
            <a-button type="primary" :loading="busy" :disabled="assigned" @click="batch('accept')">
              批准
            </a-button>
            <a-button status="danger" :loading="busy" :disabled="assigned" @click="batch('reject')">
              驳回
            </a-button>
            <label>
              代理人
              <a-select
                v-model="target"
                aria-label="代理人"
                allow-search
                allow-clear
                placeholder="请选择代办人"
                :options="settings?.users.map((u) => ({ value: u.id, label: u.label }))"
              />
            </label>
            <a-button :loading="busy" :disabled="assigned" @click="batch('assign')">转派</a-button>
            <a-button @click="openSettings">设置</a-button>
          </ActionToolbar>
          <a-space class="d-view-switch" wrap>
            <a-checkbox v-model="assigned" @change="switchView">已转派</a-checkbox>
            <a-button v-if="assigned" :loading="busy" @click="batch('cancel_assign')">
              取消指派
            </a-button>
            <a-tag v-if="settings?.isOut" color="orange">外出中</a-tag>
          </a-space>
          <a-alert v-if="error" type="error" class="d-alert">{{ error }}</a-alert>
          <div v-if="results.length" class="d-results" data-testid="batch-results">
            <h3>处理结果</h3>
            <p
              v-for="r in results"
              :key="r.phaseId"
              :class="{ failed: r.error || r.result?.execution === 'failed' }"
            >
              #{{ r.phaseId }} · {{ r.error ?? r.result?.message }}
            </p>
          </div>
          <div class="d-grid-scroll">
            <a-table
              v-model:selected-keys="selected"
              row-key="id"
              :data="rows"
              :pagination="false"
              :row-selection="{ type: 'checkbox', showCheckedAll: true }"
              :columns="[
                { title: '单据编号', slotName: 'name', width: 190 },
                { title: '工作流', dataIndex: 'process', width: 180 },
                { title: '阶段', dataIndex: 'phase', width: 180 },
                { title: '摘要', dataIndex: 'brief', width: 160 },
                { title: '创建时间', slotName: 'created', width: 180 },
                { title: '审核人槽', slotName: 'slots', width: 180 },
              ]"
            >
              <template #name="{ record }">
                <a-button type="text" @click="phase = record.id">{{ record.name }}</a-button>
              </template>
              <template #created="{ record }">{{ dateLabel(record.createdAt) }}</template>
              <template #slots="{ record }">
                <a-select
                  v-if="record.slots.length > 1"
                  v-model="slots[record.id]"
                  placeholder="选择转派的审核人"
                  :options="
                    record.slots.map((s: InboxRow['slots'][number]) => ({
                      value: s.id,
                      label: s.original,
                    }))
                  "
                />
                <span v-else>{{ record.slots[0]?.original }}</span>
              </template>
            </a-table>
          </div>
          <a-pagination
            v-model:current="page"
            :total="total"
            :page-size="rowLimit"
            show-total
            @change="refresh"
          />
        </section>
      </a-tab-pane>
    </a-tabs>
    <AuditDialog
      v-if="phase"
      :phase-id="phase"
      @close="closeAudit"
      @changed="userOptions.values.REFRESH_PORTAL_GRID !== 'N' && refresh()"
    />
    <a-modal
      :visible="settingOpen"
      title="外出设置"
      modal-class="d-setting-modal"
      :footer="true"
      width="var(--density-dialog-small)"
      :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
      :mask-closable="false"
      @cancel="closeSettings"
    >
      <a-alert v-if="settingError" type="error">{{ settingError }}</a-alert>
      <label class="d-out-setting">
        外出时将我的任务自动指派给
        <a-select
          v-model="settingTarget"
          aria-label="外出代理人"
          allow-search
          placeholder="请选择代办人"
          :options="settings?.users.map((u) => ({ value: u.id, label: u.label }))"
        />
      </label>
      <p class="d-setting-note">
        {{ settings?.isOut ? '当前为外出状态。' : '当前未设置外出。' }}已有待办的指派保持不变。
      </p>
      <template #footer>
        <div class="dialog-actions">
          <div class="dialog-secondary">
            <a-button v-if="settings?.isOut" :loading="busy" @click="setOut(false)">
              取消外出
            </a-button>
          </div>
          <a-button @click="closeSettings">关闭</a-button>
          <a-button type="primary" :loading="busy" @click="setOut(true)">置为外出</a-button>
        </div>
      </template>
    </a-modal>
  </div>
</template>
<style scoped>
.d-home {
  min-width: 0;
  height: 100%;
  display: flex;
  flex-direction: column;
}
.d-home :deep(.arco-tabs) {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.d-home :deep(.arco-tabs-content) {
  flex: 1;
  min-height: 0;
  overflow: auto;
}
.d-inbox-card {
  background: var(--color-bg-2);
  border: 1px solid var(--color-border-2);
  border-radius: var(--density-radius);
  padding: var(--density-gap);
}
.d-inbox-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--density-gap);
}
.d-inbox-heading h2 {
  font-size: 18px;
}
.d-inbox-heading small {
  color: var(--color-text-3);
  font-size: 13px;
  font-weight: normal;
}
.d-inbox-actions {
  display: flex;
  gap: var(--density-gap);
  flex-wrap: wrap;
  align-items: end;
}
.d-inbox-actions label {
  display: grid;
  gap: var(--density-gap);
  width: 220px;
}
.d-inbox-actions label:first-child {
  flex: 1;
  min-width: 180px;
}
.d-grid-scroll {
  overflow-x: auto;
  margin: var(--density-gap) 0;
}
.d-grid-scroll :deep(.arco-table) {
  min-width: 1080px;
}
.d-view-switch {
  margin-top: var(--density-gap);
}
.d-alert {
  margin-top: var(--density-gap);
}
.d-results {
  padding: var(--density-gap);
  margin-top: var(--density-gap);
  background: var(--color-fill-1);
  border-radius: 6px;
}
.d-results p {
  overflow-wrap: anywhere;
}
.failed {
  color: rgb(var(--danger-6));
}
.d-out-setting {
  display: grid;
  gap: var(--density-gap);
  padding: var(--density-gap) 0;
}
.d-setting-note {
  color: var(--color-text-3);
}
@media (max-width: 700px) {
  .d-inbox-card {
    padding: var(--density-gap);
  }
  .d-inbox-actions label {
    width: 100%;
    flex-basis: 100%;
  }
  .d-inbox-heading h2 {
    font-size: 16px;
  }
  .d-inbox-card :deep(.arco-pagination) {
    flex-wrap: wrap;
  }
}
</style>
