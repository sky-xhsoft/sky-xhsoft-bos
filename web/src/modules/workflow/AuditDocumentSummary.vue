<script setup lang="ts">
import type { Field } from '../../api'
import { workflowLabel, type Detail, type Phase } from './runtime'
defineProps<{ detail: Detail; headerField?: Field; documentTitle: string; phase?: Phase }>()
</script>
<template>
  <section class="d-readonly-card">
    <span
      v-if="detail.document.status != null && Number(detail.document.status) !== 1"
      class="d-stamp"
      aria-label="已提交印章"
    >
      {{ workflowLabel(detail.labels, 'status', detail.document.status) }}
    </span>
    <h2>{{ documentTitle }}</h2>
    <div class="d-audit-fields">
      <label v-if="headerField">
        <span>{{ headerField.label }}</span>
        <a-input
          :model-value="documentTitle"
          readonly
          :input-attrs="{ 'aria-label': headerField.label }"
        />
      </label>
      <label>
        <span>单据状态</span>
        <a-input
          :model-value="workflowLabel(detail.labels, 'status', detail.document.status)"
          readonly
        />
      </label>
      <label>
        <span>审核状态</span>
        <a-input
          :model-value="workflowLabel(detail.labels, 'au_state', detail.document.au_state)"
          readonly
        />
      </label>
      <label>
        <span>提交轮次</span>
        <a-input :model-value="String(detail.document.round_no)" readonly />
      </label>
      <label>
        <span>当前阶段</span>
        <a-input :model-value="phase?.name ?? '无审批阶段'" readonly />
      </label>
    </div>
  </section>
</template>
<style scoped src="./auditDialog.css"></style>
