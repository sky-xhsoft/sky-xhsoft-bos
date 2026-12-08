<script setup lang="ts">
import { randomKey } from '../../api/randomKey'
import { computed, ref, watch, onUnmounted } from 'vue'
import { Modal } from '@arco-design/web-vue'
import { api } from '../../api'
import { useExtensionContext } from '../../views/extensionContext'
import AuditDialog from './AuditDialog.vue'
import { actionClient, type Detail } from './runtime'
const { editor, locked } = useExtensionContext()
const { current, model, form, error, dirty, saving, loading, save, refresh, back } = editor
const actionBusy = ref(false)
const operation = ref<{ id: number; version: number; key: string }>()
const template = computed(() => current.value?.table === 'au_process_tpl')
const templateDetail = ref<Detail>()
const detailPending = ref(!!current.value?.id)
const showAudit = ref(false)
const templateLocked = computed(
  () =>
    template.value &&
    (detailPending.value ||
      Number(form.value.status) === 3 ||
      templateDetail.value?.phases?.some((phase) => phase.state === 'W') === true ||
      templateDetail.value?.execution?.state === 'failed'),
)
watch(
  templateLocked,
  (value) => {
    locked.value = value
  },
  { immediate: true },
)
let detailRequest = 0
onUnmounted(() => {
  detailRequest++
  locked.value = false
})
const retryAction = actionClient()
watch(
  () => [current.value?.table, current.value?.id, form.value.version],
  async () => {
    const request = ++detailRequest
    templateDetail.value = undefined
    detailPending.value = !!current.value?.id
    if (template.value && current.value?.id) {
      try {
        const id = current.value.id
        const detail = await api<Detail>(`/d/documents/au_process_tpl/${id}`)
        if (request === detailRequest && current.value?.id === id && template.value) {
          templateDetail.value = detail
          detailPending.value = false
        }
      } catch (e) {
        if (request !== detailRequest) return
        error.value = (e as Error).message
      }
    }
  },
  { immediate: true },
)
async function closeTemplateAudit() {
  showAudit.value = false
  await refresh()
}
async function retrySubmit() {
  if (!current.value?.id || actionBusy.value) return
  actionBusy.value = true
  try {
    const result = await retryAction({
      action: 'retry',
      table: 'au_process_tpl',
      id: current.value.id,
      version: Number(form.value.version),
    })
    Modal.info({ title: '提交结果', content: result.message })
    await refresh()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    actionBusy.value = false
  }
}
async function generate(kind: 'generate' | 'submit') {
  if (actionBusy.value) return
  actionBusy.value = true
  try {
    if (dirty.value || current.value?.id === null) {
      if (!(await save())) return
    }
    const id = current.value?.id
    if (!id) return
    const version = Number(form.value.version)
    if (!operation.value || operation.value.id !== id || operation.value.version !== version)
      operation.value = { id, version, key: randomKey() }
    const result = await api<{ message: string }>(
      `/d/templates/${id}/${kind}`,
      'POST',
      { version },
      { 'Idempotency-Key': operation.value.key },
    )
    Modal.info({
      title: kind === 'generate' ? '创建工作流' : '提交工作流模板',
      content: result.message,
      okText: '确定',
      onOk: () => {
        operation.value = undefined
        back()
      },
    })
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    actionBusy.value = false
  }
}
async function voidTemplate() {
  if (!current.value?.id) return
  if (dirty.value) {
    error.value = '请先保存或放弃修改后作废'
    return
  }
  actionBusy.value = true
  try {
    await api(`/d/templates/${current.value.id}/void`, 'POST', {
      version: Number(form.value.version),
    })
    refresh()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    actionBusy.value = false
  }
}
</script>
<template>
  <a-space v-if="template" class="workflow-actions" wrap>
    <a-button
      v-if="model?.mask.includes('V') && current?.id && form.isactive === 'Y' && !templateLocked"
      :loading="actionBusy"
      @click="voidTemplate"
    >
      作废
    </a-button>
    <a-button
      v-if="model?.mask.includes('S') && !templateLocked"
      :loading="actionBusy"
      :disabled="saving || loading || form.isactive !== 'Y'"
      @click="generate('submit')"
    >
      提交
    </a-button>
    <a-button
      v-if="model?.mask.includes('M') && model?.mask.includes('S') && !templateLocked"
      type="primary"
      :loading="actionBusy"
      :disabled="saving || loading || form.isactive !== 'Y'"
      @click="generate('generate')"
    >
      创建工作流
    </a-button>
    <a-button
      v-if="templateDetail?.execution?.state === 'failed' && model?.mask.includes('S')"
      :loading="actionBusy"
      @click="retrySubmit"
    >
      重试提交程序
    </a-button>
    <a-button v-if="templateDetail?.phases?.length" @click="showAudit = true">
      查看审批与批注
    </a-button>
  </a-space>
  <AuditDialog
    v-if="showAudit && current?.id"
    table="au_process_tpl"
    :document-id="current.id"
    @close="closeTemplateAudit"
  />
</template>
<style scoped>
.workflow-actions {
  margin: 0 0 var(--density-gap);
}
</style>
