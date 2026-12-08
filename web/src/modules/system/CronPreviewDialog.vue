<script setup lang="ts">
import { preventSelectLabelActivation } from './interaction'
defineProps<{ visible: boolean; preview?: Record<string, unknown>; busy: boolean; error: string }>()
const previewDraft = defineModel<string>('draft', { required: true })
const previewZone = defineModel<string>('zone', { required: true })
const emit = defineEmits<{ preview: []; cancel: [] }>()
</script>
<template>
  <a-modal
    :visible="visible"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    title="定时表达式检查"
    width="var(--density-dialog-medium)"
    @cancel="emit('cancel')"
  >
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <label @click="preventSelectLabelActivation">
      草稿表达式
      <a-input v-model="previewDraft" :input-attrs="{ 'aria-label': '草稿表达式' }" />
    </label>
    <label @click="preventSelectLabelActivation">
      时区
      <a-input v-model="previewZone" :input-attrs="{ 'aria-label': '预览时区' }" />
    </label>

    <pre v-if="preview">{{ JSON.stringify(preview, null, 2) }}</pre>
    <template #footer>
      <div class="dialog-actions">
        <a-button :disabled="busy" @click="emit('cancel')">取消</a-button>
        <a-button type="primary" :loading="busy" @click="emit('preview')">
          预览（不保存、不调度）
        </a-button>
      </div>
    </template>
  </a-modal>
</template>
<style scoped src="./jobDialogs.css"></style>
