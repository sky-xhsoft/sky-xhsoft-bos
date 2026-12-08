<script setup lang="ts">
import AuditDecisionToolbar from './AuditDecisionToolbar.vue'
import AuditDocumentSummary from './AuditDocumentSummary.vue'
import AuditSlotTable from './AuditSlotTable.vue'
import AuditComments from './AuditComments.vue'
import AuditLogSummary from './AuditLogSummary.vue'
import { confirmDiscard } from '../../components/common/discard'
import { submitConfirmed } from '../system/options'
import { computed, onMounted, ref } from 'vue'
import { api, type Model, type FieldGroup } from '../../api'
import ObjectForm from '../../components/object/ObjectForm.vue'
import ObjectChildTabs from '../../components/object/ObjectChildTabs.vue'
import { useRecordTabs } from '../../composables/useRecordTabs'
import { actionClient, dateLabel, workflowLabel, type Detail } from './runtime'
const props = defineProps<{ phaseId?: number; documentId?: number; table?: string }>()
const emit = defineEmits<{ close: []; changed: [] }>()
const detail = ref<Detail>()
const model = ref<Model>()
const recordTabs = useRecordTabs(model, () =>
  detail.value ? Number(detail.value.document.id) : undefined,
)
const childTab = ref('')
const readonlyForm = ref<Record<string, unknown>>({})
const titleField = computed(() => {
  const m = model.value
  return m?.fields.find((field) => field.key === (m.dk || m.ak) && field.mask[6] === '1')
})
const headerField = computed(() =>
  detail.value?.table === 'au_process_tpl' ? titleField.value : undefined,
)
const workflowKeys = ['id', 'status', 'au_state', 'au_pi_id', 'round_no', 'execution_id', 'version']
const extraGroups = computed<FieldGroup[]>(() => {
  const hidden = [...workflowKeys, ...Object.values(model.value?.workflow_roles ?? {})]
  if (headerField.value) hidden.push(headerField.value.key)
  const fields =
    model.value?.fields.filter(
      (f) => f.mask[2] === '1' && (f.physical || f.reference) && !hidden.includes(f.key),
    ) ?? []
  return fields.length ? [{ key: 'details', title: '单据字段', fields }] : []
})
const documentTitle = computed(() => {
  const doc = detail.value?.document
  if (!doc) return ''
  const key = titleField.value?.key
  return String((key && doc[key]) ?? doc.id ?? '')
})
const summary = computed(
  () =>
    detail.value && {
      ...detail.value,
      document: { ...detail.value.document, ...detail.value.lifecycle },
    },
)
const comments = ref('')
const note = ref('')
const error = ref('')
const message = ref('')
const busy = ref(false)
function close() {
  if (!busy.value) confirmDiscard(!!(comments.value || note.value), () => emit('close'))
}
const history = ref(false)
const act = actionClient()
const lastDecision = computed(
  () =>
    detail.value?.phases
      .flatMap((p) => p.slots)
      .filter((s) => s.state === 'A' || s.state === 'R')
      .sort((a, b) => Date.parse(b.modifieddate ?? '') - Date.parse(a.modifieddate ?? ''))[0],
)
const phase = computed(() => detail.value?.phases.find((p) => p.id === detail.value?.phaseId))
async function load() {
  if (!props.phaseId && (!props.table || !props.documentId)) throw Error('请选择单据表和记录')
  const path = props.phaseId
    ? `/d/phases/${props.phaseId}`
    : `/d/documents/${props.table}/${props.documentId}`
  detail.value = await api<Detail>(path)
  readonlyForm.value = { ...detail.value.document }
  if (detail.value.table !== 'au_process_tpl') {
    // The record with its reference labels (创建人 / 申请人 …); the projected document otherwise.
    try {
      readonlyForm.value = await api<Record<string, unknown>>(
        `/data/${detail.value.table}/${detail.value.document.id}`,
      )
    } catch {
      /* An approver may read the document only through the workflow. */
    }
  }
  try {
    model.value = await api<Model>(`/meta/${detail.value.table}`)
    if (!model.value.tabs.some((t) => t.table === childTab.value))
      childTab.value = model.value.tabs[0]?.table ?? ''
  } catch {
    model.value = undefined
  }
}
async function decide(action: 'accept' | 'reject') {
  if (!submitConfirmed('确认提交审批意见？')) return
  if (!phase.value || busy.value) return
  busy.value = true
  error.value = ''
  try {
    const result = await act({
      action,
      phaseId: phase.value.id,
      version: phase.value.version,
      comments: comments.value,
    })
    message.value = result.message
    comments.value = ''
    await load()
    emit('changed')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function retry() {
  const d = detail.value
  if (!d?.version || busy.value) return
  busy.value = true
  error.value = ''
  try {
    const result = await act({
      action: 'retry',
      table: d.table,
      id: Number(d.document.id),
      version: d.version,
    })
    message.value = result.message
    await load()
    emit('changed')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function addComment() {
  if (!detail.value || busy.value) return
  busy.value = true
  error.value = ''
  try {
    await act({
      action: 'comment',
      table: detail.value.table,
      id: Number(detail.value.document.id),
      version: 0,
      comments: note.value,
    })
    note.value = ''
    await load()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function refresh() {
  try {
    await load()
    error.value = ''
  } catch (e) {
    error.value = (e as Error).message
  }
}
onMounted(refresh)
</script>
<template>
  <a-modal
    :visible="true"
    :title="(model?.label || '单据') + ' - 审核'"
    width="1280px"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    :footer="false"
    :mask-closable="false"
    :closable="!busy"
    modal-class="d-audit-modal record-modal"
    @cancel="close"
  >
    <a-alert v-if="error" type="error" class="d-alert">
      {{ error }}
      <a-button type="text" @click="refresh">刷新审批状态</a-button>
    </a-alert>
    <a-alert
      v-if="message"
      :type="detail?.execution?.state === 'failed' ? 'warning' : 'success'"
      class="d-alert"
    >
      {{ message }}
    </a-alert>
    <div v-if="detail" class="record-content audit-layout">
      <div class="audit-main">
        <AuditDocumentSummary
          :detail="summary!"
          :header-field="headerField"
          :document-title="documentTitle"
          :phase="phase"
        />
        <ObjectForm
          v-if="extraGroups.length"
          v-model="readonlyForm"
          :groups="extraGroups"
          readonly
          :is-new="false"
          :dirty="false"
        />
        <ObjectChildTabs
          v-if="recordTabs.length"
          v-model="childTab"
          :tabs="recordTabs"
          :parent="{ table: detail.table, id: Number(detail.document.id) }"
          readonly
        />
      </div>
      <aside class="audit-side">
        <section class="d-readonly-card audit-decision">
          <h3>审核决定</h3>
          <AuditDecisionToolbar
            v-model:comments="comments"
            :can-decide="!!detail?.canDecide"
            :busy="busy"
            @accept="decide('accept')"
            @reject="decide('reject')"
            @close="close"
            @toggle-history="history = !history"
          />
        </section>
        <section class="d-readonly-card">
          <h3>本阶段审核人</h3>
          <AuditSlotTable :labels="detail.labels" :slots="phase?.slots ?? []" />
        </section>
        <section v-if="history" class="d-readonly-card" data-testid="workflow-history">
          <h3>工作流记录</h3>
          <div v-if="!detail.phases.length">无匹配审批流程，直接调用提交程序。</div>
          <article v-for="p in detail.phases" :key="p.id" class="d-phase-history">
            <h4>
              第 {{ p.round }} 轮 · {{ p.name }}
              <a-tag>{{ workflowLabel(detail.labels, 'au_state', p.state) }}</a-tag>
            </h4>
            <p>{{ dateLabel(p.createdAt) }} · 截止 {{ dateLabel(p.deadline) }}</p>
            <AuditSlotTable :labels="detail.labels" :slots="p.slots" include-assignment />
          </article>
        </section>
        <AuditComments
          v-model:note="note"
          :comments="detail.comments"
          :busy="busy"
          @add="addComment"
        />
        <a-button
          v-if="detail.execution?.state === 'failed' && detail.actions.includes('S')"
          :loading="busy"
          @click="retry"
        >
          重试提交程序
        </a-button>
        <AuditLogSummary
          :document="summary!.document"
          :labels="detail.labels"
          :last-decision="lastDecision"
          :execution="detail.execution"
        />
      </aside>
    </div>
  </a-modal>
</template>
<style scoped src="./auditDialog.css"></style>
