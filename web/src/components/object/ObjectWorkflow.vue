<script setup lang="ts">
// Original AU_PROCESS on an ordinary table (a table with STATUS and the workflow state
// columns): 提交 (ObjectSubmit) starts the audit; here 审批记录 shows the rounds and
// opinions, and 取消提交 runs <TABLE>UNSUBMIT and returns an approved record to draft.
import { actionClient, postDocumentCommand } from '../../modules/workflow/runtime'
import { computed, defineAsyncComponent, ref } from 'vue'
import { Modal } from '@arco-design/web-vue'
import type { Model } from '../../api'
import { Message } from '../common/messages'
const AuditDialog = defineAsyncComponent(() => import('../../modules/workflow/AuditDialog.vue'))
const props = defineProps<{
  model: Model
  table: string
  id: number
  form: Record<string, unknown>
}>()
const emit = defineEmits<{ refresh: [] }>()
const workflow = computed(() => !props.model.submit_capability && !!props.model.workflow_roles)
const busy = ref(false)
const history = ref(false)
const act = actionClient()
const value = (role: string) => props.form[props.model.workflow_roles?.[role] || role]
function unsubmit(withdraw = false) {
  Modal.confirm({
    title: withdraw ? '撤回审批' : '取消提交',
    content: withdraw
      ? '撤回当前待审批单据？'
      : '取消提交后单据回到未提交状态，审批记录保留，确定吗？',
    onOk: async () => {
      busy.value = true
      try {
        const result = withdraw
          ? await act({
              action: 'withdraw',
              table: props.table,
              id: props.id,
              version: Number(props.form._version),
            })
          : await postDocumentCommand(
              `/data/${props.table}/${props.id}/unsubmit`,
              !!props.model.workflow_roles,
              props.form._version,
            )
        Message.success(result.message || '已取消提交')
        emit('refresh')
      } catch (e) {
        Message.error((e as Error).message)
      } finally {
        busy.value = false
      }
    },
  })
}
function closeHistory() {
  history.value = false
  emit('refresh')
}
</script>
<template>
  <template v-if="workflow">
    <a-button
      v-if="Number(value('status')) === 2 && /[PU]/.test(model.mask)"
      :loading="busy"
      @click="unsubmit()"
    >
      取消提交
    </a-button>
    <a-button v-if="Number(value('round_no')) > 0" @click="history = true">审批记录</a-button>
    <a-button
      v-if="model.workflow_roles && Number(value('status')) === 3 && /[PU]/.test(model.mask)"
      :loading="busy"
      @click="unsubmit(true)"
    >
      撤回审批
    </a-button>
    <AuditDialog
      v-if="history"
      :table="table"
      :document-id="id"
      @close="closeHistory"
      @changed="emit('refresh')"
    />
  </template>
</template>
