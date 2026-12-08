<script setup lang="ts">
// DisplaySetting image (原系统 OBJ_IMAGE): upload (button, drop or paste) or type an address.
// The value is the uploaded file's site address or an http(s) URL, saved with the form.
import { computed, ref } from 'vue'
import type { Field } from '../../api'
import { safeImageURL } from './imageURL'
import { previewImage } from './imagePreview'
import { firstImageFile, uploadImage } from './imageUpload'

const props = defineProps<{ field: Field; modelValue: unknown; disabled?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: unknown] }>()
const source = computed(() => safeImageURL(String(props.modelValue ?? '')))
const uploading = ref(false)
const progress = ref(0)
const error = ref('')
const dragging = ref(false)
const fileInput = ref<HTMLInputElement>()
const blocked = computed(() => props.disabled || uploading.value)

async function upload(file?: File) {
  if (!file || blocked.value) return
  error.value = ''
  uploading.value = true
  progress.value = 0
  try {
    emit('update:modelValue', await uploadImage(file, (p) => (progress.value = p)))
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    uploading.value = false
  }
}
function picked(e: Event) {
  const input = e.target as HTMLInputElement
  void upload(input.files?.[0])
  input.value = ''
}
function dropped(e: DragEvent) {
  dragging.value = false
  void upload(firstImageFile(e.dataTransfer))
}
function pasted(e: ClipboardEvent) {
  const file = firstImageFile(e.clipboardData)
  if (!file) return // plain text goes into the address box
  e.preventDefault()
  void upload(file)
}
function clear() {
  error.value = ''
  emit('update:modelValue', '')
}
</script>
<template>
  <div
    class="image-field"
    :class="{ 'image-field-dragging': dragging }"
    @dragover.prevent="dragging = !blocked"
    @dragleave="dragging = false"
    @drop.prevent="dropped"
    @paste="pasted"
  >
    <!-- First: a click on the field's <label> focuses the address box, not a button. -->
    <a-input
      :input-attrs="{ 'aria-label': field.label }"
      :model-value="modelValue as string | undefined"
      :disabled="blocked"
      :max-length="field.max_length"
      placeholder="图片地址（http/https），或在下方上传"
      allow-clear
      @update:model-value="emit('update:modelValue', $event)"
    />
    <div class="image-field-row">
      <button
        v-if="source"
        type="button"
        class="image-thumb"
        :aria-label="'查看大图 ' + field.label"
        @click="previewImage(source, field.label)"
      >
        <img class="field-image" :src="source" :alt="field.label" />
      </button>
      <div v-else class="image-field-empty">{{ disabled ? '无图片' : '拖放或粘贴图片到此处' }}</div>
      <div v-if="!disabled" class="image-field-actions">
        <a-button
          size="small"
          :aria-label="'上传图片 ' + field.label"
          :loading="uploading"
          :disabled="blocked"
          @click="fileInput?.click()"
        >
          {{ uploading ? `上传中 ${progress}%` : '上传图片' }}
        </a-button>
        <a-button
          v-if="modelValue"
          size="small"
          :aria-label="'清除 ' + field.label"
          :disabled="blocked"
          @click="clear"
        >
          清除
        </a-button>
        <input
          ref="fileInput"
          type="file"
          hidden
          accept="image/png,image/jpeg,image/gif,image/webp"
          :aria-label="'选择图片 ' + field.label"
          @change="picked"
        />
      </div>
    </div>
    <small v-if="error" class="field-error" role="alert">{{ error }}</small>
  </div>
</template>
