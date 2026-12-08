<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { IconFile } from '@arco-design/web-vue/es/icon'
import {
  fileName,
  isUploadedFile,
  safeFileURL,
  uploadedFileInfo,
  type FileInfo,
} from './fileUpload'
const props = defineProps<{ value: unknown }>()
const url = computed(() => safeFileURL(props.value))
const info = ref<FileInfo>()
watch(
  url,
  async (value) => {
    info.value = undefined
    if (!isUploadedFile(value)) return
    try {
      const result = await uploadedFileInfo(value)
      if (url.value === value) info.value = result
    } catch {
      /* The download endpoint provides the authorized error. */
    }
  },
  { immediate: true },
)
const name = computed(
  () => info.value?.filename || (isUploadedFile(url.value) ? '附件' : fileName(url.value)),
)
</script>
<template>
  <a
    v-if="url"
    class="attachment-link"
    :href="url"
    :title="name"
    :download="isUploadedFile(url) ? '' : undefined"
    target="_blank"
    rel="noopener noreferrer"
  >
    <IconFile aria-hidden="true" />
    <span>{{ name }}</span>
  </a>
  <span v-else>—</span>
</template>
<style scoped>
.attachment-link {
  display: inline-flex;
  align-items: center;
  gap: var(--density-small);
  max-width: 100%;
  min-width: 0;
}
.attachment-link span {
  overflow-wrap: anywhere;
}
</style>
