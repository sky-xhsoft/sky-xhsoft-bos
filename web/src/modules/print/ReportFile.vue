<script setup lang="ts">
import { computed, onScopeDispose, ref, watch } from 'vue'
import type { RequestOption } from '@arco-design/web-vue/es/upload'
import { IconFile, IconUpload } from '@arco-design/web-vue/es/icon'
import { api } from '../../api'
import { metadataDraftMessage } from '../../api/metadataDraft'
import { dateTimeText } from '../../components/common/dateTime'
import { useLatestRequest } from '../../composables/useLatestRequest'
import { useExtensionContext } from '../../views/extensionContext'

const props = defineProps<{ id: number; table: string; readonly?: boolean; dirty?: boolean }>()
const { editor, locked } = useExtensionContext()
type FileMetadata = { filename: string; size_bytes: number; modified_at: string }
const file = ref<FileMetadata | null>()
const busy = ref(false)
const error = ref('')
const notice = ref('')
const previewOpen = ref(false)
const preview = ref<string>()
const previewError = ref('')
const metadataReads = useLatestRequest()
const previewReads = useLatestRequest()
let mounted = true
onScopeDispose(() => (mounted = false))

const source = computed(() => {
  if (editor.model.value?.report_role === 'report.definition') return 'templates'
  return 'reports'
})
const path = computed(() => `/bc/${source.value}/${props.id}/file`)
const field = computed(() =>
  editor.model.value?.fields.find((f) => f.key === editor.model.value?.ui?.file_field),
)
const canRead = computed(
  () =>
    editor.current.value?.table === props.table &&
    editor.model.value?.name.toLowerCase() === props.table &&
    field.value?.mask[6] === '1',
)
const canWrite = computed(
  () =>
    !props.readonly &&
    !editor.viewOnly.value &&
    !locked.value &&
    editor.model.value?.mask.includes('M') &&
    field.value?.modifiable,
)
const dirty = computed(() => props.dirty || editor.dirty.value)
const writeDisabled = computed(
  () => busy.value || dirty.value || editor.loading.value || editor.saving.value,
)

async function loadMetadata() {
  const signal = metadataReads.start()
  error.value = ''
  try {
    const result = await api<{ file: FileMetadata | null }>(
      `${path.value}?view=metadata`,
      'GET',
      undefined,
      {
        signal,
      },
    )
    if (!signal.aborted) file.value = result.file
  } catch (e) {
    if (!signal.aborted) {
      file.value = undefined
      error.value = (e as Error).message
    }
  }
}

function closePreview() {
  previewOpen.value = false
  previewReads.cancel()
}

watch([path, canRead], () => {
  file.value = undefined
  notice.value = ''
  error.value = ''
  closePreview()
})
watch(
  [path, canRead, editor.original],
  () => {
    if (canRead.value) void loadMetadata()
    else metadataReads.cancel()
  },
  { immediate: true },
)

async function openPreview() {
  const signal = previewReads.start()
  preview.value = undefined
  previewError.value = ''
  previewOpen.value = true
  try {
    const result = await api<{ content: string }>(`${path.value}?view=preview`, 'GET', undefined, {
      signal,
    })
    if (!signal.aborted) preview.value = result.content
  } catch (e) {
    if (!signal.aborted) previewError.value = (e as Error).message
  }
}

async function writeFile(save: () => Promise<{ warnings: string[] }>, message: string) {
  const record = editor.current.value
  error.value = ''
  notice.value = ''
  busy.value = true
  try {
    const result = await save()
    if (mounted && editor.current.value === record) {
      editor.refresh()
      notice.value = [message, metadataDraftMessage, ...result.warnings].join('。')
    }
    return result
  } catch (e) {
    if (mounted && editor.current.value === record) error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

function sync() {
  void writeFile(() => api(`/bc/reports/${props.id}/sync`, 'POST', {}), '已按主模板更新定义文件')
}

function upload({ fileItem, onSuccess, onError }: RequestOption) {
  const selected = fileItem.file
  const url = path.value
  if (selected) {
    void writeFile(async () => {
      if (selected.size > 1024 * 1024) throw new Error('JRXML 文件不能超过 1 MiB')
      return api(url, 'PUT', { filename: selected.name, content: await selected.text() })
    }, '定义文件已上传').then((result) => {
      if (result) onSuccess(result)
      else onError()
    })
  }
  return {}
}
</script>

<template>
  <div v-if="canRead" class="bc-file">
    <div v-if="file !== undefined" class="bc-file-card">
      <div v-if="file" class="bc-file-info">
        <IconFile aria-hidden="true" />
        <div class="bc-file-details">
          <strong>{{ file.filename }}</strong>
          <span>{{ file.size_bytes }} B · 修改于 {{ dateTimeText(file.modified_at) }}</span>
        </div>
      </div>
      <span v-else>未上传</span>
      <div v-if="file || canWrite" class="bc-file-actions">
        <template v-if="file">
          <a-button size="small" type="text" @click="openPreview">预览</a-button>
          <a :href="`/api${path}`" aria-label="下载定义文件" download>下载</a>
        </template>
        <a-upload
          v-if="canWrite"
          accept=".jrxml"
          :disabled="writeDisabled"
          :show-file-list="false"
          :custom-request="upload"
        >
          <template #upload-button>
            <a-button size="small" :disabled="writeDisabled" :loading="busy">
              <template #icon><IconUpload /></template>
              {{ file ? '替换' : '上传' }}
            </a-button>
          </template>
        </a-upload>
        <a-button
          v-if="
            canWrite &&
            editor.model.value?.report_role === 'print.report' &&
            editor.form.value.master_template_id
          "
          size="small"
          :disabled="writeDisabled"
          @click="sync"
        >
          按主模板更新
        </a-button>
      </div>
    </div>
    <span v-else-if="!error">正在读取附件…</span>
    <span v-if="canWrite && dirty">请先保存记录修改再上传。</span>
    <span v-if="error" role="alert">{{ error }}</span>
    <span v-if="notice" role="status">{{ notice }}</span>
    <a-modal
      :visible="previewOpen"
      :title="file?.filename ?? 'JRXML 预览'"
      width="min(760px, calc(100vw - 32px))"
      :footer="false"
      unmount-on-close
      @cancel="closePreview"
    >
      <pre v-if="preview !== undefined" class="bc-file-source" tabindex="0">{{ preview }}</pre>
      <div v-else-if="previewError" role="alert">{{ previewError }}</div>
      <div v-else>正在读取 JRXML…</div>
    </a-modal>
  </div>
</template>

<style scoped>
.bc-file {
  max-width: 100%;
  min-width: 0;
}
.bc-file-card {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 12px;
  align-items: center;
  padding: 8px 10px;
  border: 1px solid var(--color-border-2);
  border-radius: var(--border-radius-small);
  background: var(--color-fill-1);
}
.bc-file-info,
.bc-file-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
.bc-file-info {
  min-width: 0;
}
.bc-file-info > svg {
  flex: none;
  color: rgb(var(--primary-6));
  font-size: 18px;
}
.bc-file-details {
  display: grid;
  color: var(--color-text-2);
  overflow-wrap: anywhere;
}
.bc-file-details strong {
  color: var(--color-text-1);
}
.bc-file-details span {
  font-size: 12px;
}
.bc-file-actions {
  flex-wrap: wrap;
}
.bc-file-actions a {
  color: rgb(var(--primary-6));
}
.bc-file [role='alert'] {
  color: rgb(var(--danger-6));
}
.bc-file-source {
  margin: 0;
  max-height: 65dvh;
  overflow: auto;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  padding: 12px;
  background: var(--color-fill-1);
}
</style>
