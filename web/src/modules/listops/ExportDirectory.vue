<script setup lang="ts">
// 导出目录, as the original /html/nds/reports/index.jsp: the user's exported files with
// delete and refresh, newest first, and the space used of the quota.
import { computed, ref, watch } from 'vue'
import { api } from '../../api'
import { fetchExportDirectory, formatSize, formatTime, type Directory } from './exportDirectory'

const visible = defineModel<boolean>('visible', { required: true })
const directory = ref<Directory>({ files: [], quota: 0, used: 0 })
const selected = ref<string[]>([])
const loading = ref(false)
const error = ref('')

const allSelected = computed({
  get: () =>
    !!directory.value.files.length && selected.value.length === directory.value.files.length,
  set: (value: boolean) => {
    selected.value = value ? directory.value.files.map((file) => file.id) : []
  },
})

async function run(work: () => Promise<void>) {
  loading.value = true
  error.value = ''
  try {
    await work()
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}
function refresh() {
  return run(async () => {
    directory.value = await fetchExportDirectory()
    selected.value = selected.value.filter((id) => directory.value.files.some((f) => f.id === id))
  })
}
function remove() {
  if (!selected.value.length) {
    error.value = '请选择要删除的文件'
    return
  }
  return run(async () => {
    await api('/a/exports/delete', 'POST', { ids: selected.value })
    selected.value = []
    directory.value = await fetchExportDirectory()
  })
}
function toggle(id: string, checked: boolean) {
  selected.value = checked ? [...selected.value, id] : selected.value.filter((item) => item !== id)
}
watch(visible, (open) => {
  if (open) {
    selected.value = []
    void refresh()
  }
})
</script>
<template>
  <a-modal
    v-model:visible="visible"
    title="导出目录"
    :footer="false"
    width="760px"
    modal-class="export-directory"
  >
    <a-spin :loading="loading" class="export-directory-body">
      <a-space>
        <a-button :disabled="loading" @click="remove">删除</a-button>
        <a-button :disabled="loading" @click="refresh">刷新</a-button>
      </a-space>
      <p v-if="error" class="export-directory-error" role="alert">{{ error }}</p>
      <table class="export-directory-table">
        <thead>
          <tr>
            <th>
              选择
              <input v-model="allSelected" type="checkbox" aria-label="全选" />
            </th>
            <th>文件名</th>
            <th>说明</th>
            <th>大小</th>
            <th>创建时间</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="file in directory.files" :key="file.id">
            <td>
              <input
                type="checkbox"
                :aria-label="'选择 ' + file.filename"
                :checked="selected.includes(file.id)"
                @change="toggle(file.id, ($event.target as HTMLInputElement).checked)"
              />
            </td>
            <td>
              <a :href="'/api/a/files/' + file.id" :download="file.filename">{{ file.filename }}</a>
            </td>
            <td>{{ file.description }}</td>
            <td>{{ formatSize(file.size) }}</td>
            <td>{{ formatTime(file.created_at) }}</td>
          </tr>
        </tbody>
        <tfoot>
          <tr>
            <td colspan="5">
              全部空间 :{{ formatSize(directory.quota) }}, 已用 :{{ formatSize(directory.used) }},
              剩余 :{{ formatSize(Math.max(directory.quota - directory.used, 0)) }}
            </td>
          </tr>
        </tfoot>
      </table>
    </a-spin>
  </a-modal>
</template>
<style scoped>
.export-directory-body {
  display: block;
}
.export-directory-table {
  width: 100%;
  margin-top: 8px;
  border-collapse: collapse;
  font-size: 13px;
}
.export-directory-table th,
.export-directory-table td {
  padding: 4px 8px;
  border: 1px solid var(--color-border-2);
  text-align: center;
}
.export-directory-table th {
  background: var(--color-fill-2);
  font-weight: normal;
}
.export-directory-table tfoot td {
  text-align: center;
}
.export-directory-error {
  color: rgb(var(--danger-6));
}
</style>
