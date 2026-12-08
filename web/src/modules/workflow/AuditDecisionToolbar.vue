<script setup lang="ts">
defineProps<{ canDecide: boolean; busy: boolean }>()
const comments = defineModel<string>('comments', { required: true })
const emit = defineEmits<{ accept: []; reject: []; close: []; toggleHistory: [] }>()
</script>
<template>
  <div class="d-audit-toolbar">
    <a-button type="primary" :disabled="!canDecide" :loading="busy" @click="emit('accept')">
      批准(A)
    </a-button>
    <a-button status="danger" :disabled="!canDecide" :loading="busy" @click="emit('reject')">
      驳回(R)
    </a-button>
    <a-button :disabled="busy" @click="emit('close')">关闭</a-button>
    <a-button @click="emit('toggleHistory')">查看工作流</a-button>
    <label class="d-reply">
      批复
      <a-input
        v-model="comments"
        :input-attrs="{ 'aria-label': '审批批复' }"
        :max-length="255"
        :disabled="!canDecide"
        placeholder="可填写批复意见"
      />
    </label>
  </div>
</template>
<style scoped src="./auditDialog.css"></style>
