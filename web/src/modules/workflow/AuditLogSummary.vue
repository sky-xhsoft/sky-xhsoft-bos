<script setup lang="ts">
import { dateLabel, workflowLabel, type WorkflowLabels, type Detail, type Slot } from './runtime'
defineProps<{
  labels?: WorkflowLabels
  document: Detail['document']
  lastDecision?: Slot
  execution?: Detail['execution']
}>()
</script>
<template>
  <section class="d-readonly-card">
    <h3>日志</h3>
    <div class="d-audit-fields">
      <p>创建人：{{ document.ownerid_label ?? document.ownerid ?? '—' }}</p>
      <p>修改人：{{ document.modifierid_label ?? document.modifierid ?? '—' }}</p>
      <p>审核人：{{ lastDecision?.actorName ?? '—' }}</p>
      <p>审核时间：{{ dateLabel(lastDecision?.modifieddate) }}</p>
      <p>创建时间：{{ dateLabel(document.creationdate) }}</p>
      <p>修改时间：{{ dateLabel(document.modifieddate) }}</p>
      <p>审核状态：{{ workflowLabel(labels, 'au_state', document.au_state) }}</p>
      <p>可用：{{ document.isactive === 'Y' ? '是' : '否' }}</p>
    </div>
    <a-alert v-if="execution" :type="execution.state === 'failed' ? 'warning' : 'info'">
      提交程序：{{ workflowLabel(labels, 'execution', execution.state) }} · {{ execution.message }}
    </a-alert>
  </section>
</template>
<style scoped src="./auditDialog.css"></style>
