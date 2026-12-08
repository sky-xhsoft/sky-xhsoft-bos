<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { Editor, Toolbar } from '@wangeditor/editor-for-vue'
import { DomEditor } from '@wangeditor/editor'
import type { IDomEditor, IEditorConfig, IToolbarConfig } from '@wangeditor/editor'
import '@wangeditor/editor/dist/css/style.css'
import type { Field } from '../../api'
import { uploadImage } from './imageUpload'
import { richtextURL, sanitizeRichtext } from './richtextSanitize'
const props = defineProps<{ field: Field; modelValue: unknown; disabled?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
const editor = shallowRef<IDomEditor>()
const initialHTML = sanitizeRichtext(props.modelValue)
let lastHTML = ''
let emittedValue = String(props.modelValue ?? '')
let applyingValue = false
const error = ref('')
const imageInput = ref<HTMLInputElement>()
type InsertImage = (url: string, alt: string, href: string) => void
let insertSelected: InsertImage | undefined
async function insertUpload(file: File, insert: InsertImage) {
  try {
    error.value = ''
    const url = await uploadImage(file)
    if (editor.value && !props.disabled) insert(url, file.name, '')
  } catch (e) {
    error.value = (e as Error).message
  }
}
async function selectedImage() {
  const file = imageInput.value?.files?.[0]
  const insert = insertSelected
  if (imageInput.value) imageInput.value.value = ''
  insertSelected = undefined
  if (file && insert) await insertUpload(file, insert)
}
watch(
  () => props.modelValue,
  (v) => {
    if (!editor.value || String(v ?? '') === emittedValue) return
    applyingValue = true
    try {
      editor.value.setHtml(sanitizeRichtext(v))
      DomEditor.normalizeContent(editor.value)
      editor.value.updateView()
      // Both synchronous and deferred normalization callbacks belong to the server reload.
      lastHTML = editor.value.getHtml()
      emittedValue = String(v ?? '')
    } finally {
      applyingValue = false
    }
  },
)
watch(
  () => props.disabled,
  (disabled) => (disabled ? editor.value?.disable() : editor.value?.enable()),
)
const height = computed(() => `${Math.max(300, (props.field.display_rows ?? 6) * 24)}px`)
const toolbar: Partial<IToolbarConfig> = {
  toolbarKeys: [
    'headerSelect',
    'bold',
    'italic',
    'underline',
    'through',
    'color',
    'bgColor',
    '|',
    'bulletedList',
    'numberedList',
    'justifyLeft',
    'justifyCenter',
    'justifyRight',
    'blockquote',
    'insertLink',
    'uploadImage',
    'insertTable',
    'codeBlock',
    '|',
    'undo',
    'redo',
    'fullScreen',
  ],
}
const config: Partial<IEditorConfig> = {
  placeholder: '请输入富文本',
  // This editor loads asynchronously alongside other fields; keep the user's current focus.
  autoFocus: false,
  readOnly: props.disabled,
  hoverbarKeys: { video: { menuKeys: [] } },
  MENU_CONF: {
    uploadImage: {
      customUpload: insertUpload,
      // Native input.click: the bundled Dom7 synthetic click does not open current browsers' picker.
      customBrowseAndUpload(insert: InsertImage) {
        insertSelected = insert
        imageInput.value?.click()
      },
    },
    insertImage: { checkImage: (src: string) => richtextURL(src, true) || '图片地址无效' },
    insertLink: { checkLink: (url: string) => richtextURL(url) || '链接地址无效' },
  },
}
function showError(message: string) {
  error.value = message
}
function paste(instance: IDomEditor, event: ClipboardEvent, callback: (allow: boolean) => void) {
  const html = event.clipboardData?.getData('text/html')
  if (!html) {
    callback(true)
    return
  }
  event.preventDefault()
  instance.dangerouslyInsertHtml(sanitizeRichtext(html))
  callback(false)
}
function changed(instance: IDomEditor) {
  // Initialization, disabled editors and callbacks from disposed instances are not edits.
  if (applyingValue || editor.value !== instance || props.disabled) return
  const html = instance.getHtml()
  if (html === lastHTML) return
  lastHTML = html
  emittedValue = html
  emit('update:modelValue', html)
}
function created(instance: IDomEditor) {
  editor.value = instance
  applyingValue = true
  try {
    // Normalize the trailing paragraph and render list mappings before recording HTML.
    DomEditor.normalizeContent(instance)
    instance.updateView()
    lastHTML = instance.getHtml()
  } finally {
    applyingValue = false
  }
  instance.getEditableContainer().setAttribute('aria-label', props.field.label)
  instance.getEditableContainer().setAttribute('aria-multiline', 'true')
  if (props.disabled) instance.disable()
}
onBeforeUnmount(() => {
  const instance = editor.value
  editor.value = undefined
  instance?.destroy()
})
</script>
<template>
  <div class="richtext-editor">
    <input
      ref="imageInput"
      type="file"
      accept="image/png,image/jpeg,image/gif,image/webp"
      hidden
      aria-label="上传富文本图片"
      @change="selectedImage"
    />
    <Toolbar :editor="editor" :default-config="toolbar" mode="default" />
    <Editor
      :default-html="initialHTML"
      :default-config="config"
      mode="default"
      :style="{ height }"
      @on-created="created"
      @custom-paste="paste"
      @custom-alert="showError"
      @on-change="changed"
    />
    <small v-if="error" class="field-error" role="alert">{{ error }}</small>
  </div>
</template>
<style scoped>
.richtext-editor {
  border: 1px solid var(--color-border-2);
  width: 100%;
  min-width: 0;
  --w-e-textarea-bg-color: var(--color-bg-2);
  --w-e-textarea-color: var(--color-text-1);
  --w-e-toolbar-bg-color: var(--color-bg-2);
  --w-e-toolbar-color: var(--color-text-1);
}
.richtext-editor :deep(.w-e-toolbar) {
  flex-wrap: wrap;
  border-bottom: 1px solid var(--color-border-2);
}
.richtext-editor :deep(.w-e-text-container) {
  overflow-y: auto;
}
.richtext-editor :deep(.w-e-scroll) {
  min-width: 0;
}
.richtext-editor :deep(img) {
  max-width: 100%;
}
.richtext-editor :deep(.w-e-full-screen-container) {
  z-index: 1100;
}
</style>
