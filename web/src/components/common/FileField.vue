<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { IconFile, IconUpload, IconLink } from '@arco-design/web-vue/es/icon'
import type { Field } from '../../api'
import {
  fileName,
  fileSize,
  fileType,
  isUploadedFile,
  safeFileURL,
  uploadAttachment,
  uploadedFileInfo,
  type FileInfo,
} from './fileUpload'
const props = defineProps<{ field: Field; modelValue: unknown; disabled?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: unknown] }>()
const uploading = ref(false)
const progress = ref(0)
const error = ref('')
const dragging = ref(false)
const external = ref(false)
const fileInput = ref<HTMLInputElement>()
const info = ref<FileInfo>()
const blocked = computed(() => props.disabled || uploading.value)
const url = computed(() => safeFileURL(props.modelValue))
const name = computed(
  () => info.value?.filename || (isUploadedFile(url.value) ? '附件' : fileName(url.value)),
)
watch(
  url,
  async (value) => {
    info.value = undefined
    if (value && !isUploadedFile(value)) external.value = true
    if (!isUploadedFile(value)) return
    try {
      const result = await uploadedFileInfo(value)
      if (url.value === value) info.value = result
    } catch {
      /* Keep the card and allow replacing an expired file. */
    }
  },
  { immediate: true },
)
async function upload(file?: File) {
  if (!file || blocked.value) return
  error.value = ''
  uploading.value = true
  progress.value = 0
  try {
    const result = await uploadAttachment(file, (value) => (progress.value = value))
    info.value = result
    external.value = false
    emit('update:modelValue', result.url)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    uploading.value = false
  }
}
function picked(event: Event) {
  const input = event.target as HTMLInputElement
  void upload(input.files?.[0])
  input.value = ''
}
function drop(event: DragEvent) {
  dragging.value = false
  void upload(event.dataTransfer?.files[0])
}
function clear() {
  error.value = ''
  info.value = undefined
  emit('update:modelValue', '')
}
</script>
<template>
  <div
    class="file-field"
    :class="{ 'file-dragging': dragging }"
    :aria-busy="uploading"
    @dragover.prevent="dragging = !blocked"
    @dragleave="dragging = false"
    @drop.prevent="drop"
  >
    <div v-if="url" class="file-card">
      <div class="file-type" aria-hidden="true">
        <IconFile />
        <span>{{ fileType(name, info?.content_type) }}</span>
      </div>
      <div class="file-details">
        <span class="file-name" :title="name">{{ name }}</span>
        <small>
          {{ info ? fileSize(info.size) : isUploadedFile(url) ? '已上传附件' : '外部链接' }}
        </small>
      </div>
      <div class="file-actions">
        <a
          :href="uploading ? undefined : url"
          :aria-disabled="uploading"
          :download="isUploadedFile(url) ? '' : undefined"
          target="_blank"
          rel="noopener noreferrer"
        >
          {{ isUploadedFile(url) ? '下载' : '打开' }}
        </a>
        <template v-if="!disabled">
          <a-button
            size="small"
            :disabled="blocked"
            :aria-label="'替换附件 ' + field.label"
            @click="fileInput?.click()"
          >
            替换
          </a-button>
          <a-button
            size="small"
            :disabled="blocked"
            :aria-label="'清除 ' + field.label"
            @click="clear"
          >
            清除
          </a-button>
        </template>
      </div>
    </div>
    <div v-else class="file-empty">
      <a-button
        size="small"
        :disabled="blocked"
        :aria-label="'上传附件 ' + field.label"
        @click="fileInput?.click()"
      >
        <template #icon><IconUpload /></template>
        上传附件
      </a-button>
      <small>{{ disabled ? '无附件' : '或拖放文件到此处，最大 20MB' }}</small>
    </div>
    <div v-if="uploading" class="file-progress" role="status" aria-live="polite">
      <span>上传中 {{ progress }}%</span>
      <a-progress :percent="progress / 100" :show-text="false" size="small" />
    </div>
    <template v-if="!disabled">
      <a-button
        class="file-link-toggle"
        type="text"
        size="small"
        :disabled="blocked"
        :aria-expanded="external"
        @click="external = !external"
      >
        <template #icon><IconLink /></template>
        {{ external ? '收起外部链接' : '填写外部链接' }}
      </a-button>
      <a-input
        v-if="external"
        :input-attrs="{ 'aria-label': field.label }"
        :model-value="String(modelValue ?? '')"
        :disabled="blocked"
        :max-length="field.max_length"
        placeholder="https://example.com/manual.pdf"
        allow-clear
        @update:model-value="emit('update:modelValue', $event)"
      />
      <input
        ref="fileInput"
        type="file"
        hidden
        :disabled="blocked"
        accept=".pdf,.doc,.docx,.xls,.xlsx,.ppt,.pptx,.txt,.csv,.zip,.png,.jpg,.jpeg,.gif,.webp"
        :aria-label="'选择附件 ' + field.label"
        @change="picked"
      />
    </template>
    <small v-if="error" class="field-error" role="alert">{{ error }}</small>
  </div>
</template>
<style scoped>
.file-field {
  display: flex;
  flex-direction: column;
  gap: var(--density-small);
  width: 100%;
  max-width: 420px;
  min-width: 0;
  border-radius: var(--border-radius-small);
}
.file-card,
.file-empty {
  display: flex;
  align-items: center;
  gap: var(--density-gap);
  padding: var(--density-gap);
  border: 1px solid var(--color-border-2);
  border-radius: var(--border-radius-small);
  background: var(--color-fill-1);
  min-width: 0;
}
.file-card {
  flex-wrap: wrap;
}
.file-empty {
  flex-wrap: wrap;
  border-style: dashed;
}
.file-dragging .file-card,
.file-dragging .file-empty {
  border-color: rgb(var(--primary-6));
  background: var(--color-primary-light-1);
}
.file-type {
  display: flex;
  flex-direction: column;
  align-items: center;
  color: rgb(var(--primary-6));
  font-size: 10px;
  flex-shrink: 0;
}
.file-type svg {
  width: 24px;
  height: 24px;
}
.file-details {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
  gap: 2px;
}
.file-name {
  overflow-wrap: anywhere;
  font-weight: 500;
  color: var(--color-text-1);
}
small {
  color: var(--color-text-3);
}
.file-actions {
  display: flex;
  align-items: center;
  flex-basis: 100%;
  gap: var(--density-small);
}
.file-actions a {
  margin-right: auto;
}
.file-link-toggle {
  align-self: flex-start;
}
.file-progress {
  font-size: 12px;
  color: rgb(var(--primary-6));
}
</style>
