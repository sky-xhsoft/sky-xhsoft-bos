<script setup lang="ts">
import { workflowLabel, type WorkflowLabels, type Slot } from './runtime'
defineProps<{ slots: Slot[]; labels?: WorkflowLabels; includeAssignment?: boolean }>()
</script>
<template>
  <div class="d-scroll">
    <a-table
      :data="slots"
      :pagination="false"
      :columns="[
        { title: '审核人', dataIndex: 'originalName' },
        { title: '代办人', dataIndex: 'assigneeName' },
        { title: '实际操作者', dataIndex: 'actorName' },
        { title: '状态', slotName: 'state' },
        { title: '意见', dataIndex: 'comments' },
        ...(includeAssignment ? [{ title: '指派记录', dataIndex: 'assign_note' }] : []),
      ]"
    >
      <template #state="{ record }">{{ workflowLabel(labels, 'au_state', record.state) }}</template>
    </a-table>
  </div>
</template>
<style scoped src="./auditDialog.css"></style>
