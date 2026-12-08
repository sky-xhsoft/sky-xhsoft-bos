<script setup lang="ts">
// 导出目录 as a home-page module: the newest exports with a download link and the quota.
// Deleting and selecting files stay in the full directory, opened by 查看全部.
import { computed, onMounted, ref } from 'vue'
import ExportDirectory from './ExportDirectory.vue'
import { fetchExportDirectory, formatSize, formatTime, type Directory } from './exportDirectory'

const props = withDefaults(defineProps<{ label?: string; rowLimit?: number }>(), {
  label: '导出目录',
  rowLimit: 5,
})
const directory = ref<Directory>({ files: [], quota: 0, used: 0 })
const loading = ref(false)
const error = ref('')
const full = ref(false)
const recent = computed(() => directory.value.files.slice(0, props.rowLimit))

async function refresh() {
  loading.value = true
  error.value = ''
  try {
    directory.value = await fetchExportDirectory()
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}
onMounted(refresh)
// A portal page reloads this component block through this.
defineExpose({ refresh })
</script>
<template>
  <section class="export-card" aria-label="导出目录">
    <header class="export-card-head">
      <h2>{{ label }}</h2>
      <span class="export-card-count">{{ directory.files.length }} 个文件</span>
      <span class="export-card-spacer" />
      <a-button size="small" :disabled="loading" @click="refresh">刷新</a-button>
      <a-button size="small" type="primary" @click="full = true">查看全部</a-button>
    </header>
    <p v-if="error" class="export-card-error" role="alert">{{ error }}</p>
    <a-spin :loading="loading" class="export-card-body">
      <p v-if="!recent.length" class="export-card-empty">还没有导出文件</p>
      <ul v-else class="export-card-list">
        <li v-for="file in recent" :key="file.id">
          <a :href="'/api/a/files/' + file.id" :download="file.filename">{{ file.filename }}</a>
          <span class="export-card-meta">{{ formatSize(file.size) }}</span>
          <span class="export-card-meta">{{ formatTime(file.created_at) }}</span>
        </li>
      </ul>
    </a-spin>
    <p class="export-card-quota">
      全部空间 {{ formatSize(directory.quota) }}，已用 {{ formatSize(directory.used) }}，剩余
      {{ formatSize(Math.max(directory.quota - directory.used, 0)) }}
    </p>
    <ExportDirectory v-model:visible="full" />
  </section>
</template>
<style scoped>
.export-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  height: 100%;
  min-height: 0;
  padding: var(--density-gap);
  border: 1px solid var(--color-border-2);
  border-radius: var(--density-radius);
  background: var(--color-bg-2);
}
.export-card-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.export-card-head h2 {
  margin: 0;
  font-size: 16px;
}
.export-card-count {
  font-size: 12px;
  color: var(--color-text-3);
}
.export-card-spacer {
  flex: 1;
}
.export-card-body {
  display: flex;
  flex: 1;
  min-height: 0;
  flex-direction: column;
  overflow: auto;
  padding: 0 10px;
  border: 1px solid var(--color-border-2);
  border-radius: 3px;
}
.export-card-list {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: 13px;
}
.export-card-list li {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 12px;
  padding: 6px 0;
  border-bottom: 1px solid var(--color-border-1);
}
.export-card-list a {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.export-card-meta {
  font-size: 12px;
  color: var(--color-text-3);
}
.export-card-empty,
.export-card-quota {
  margin: 0;
  font-size: 12px;
  color: var(--color-text-3);
}
.export-card-quota {
  margin-top: 6px;
}
.export-card-error {
  margin: 0;
  color: rgb(var(--danger-6));
  font-size: 13px;
}
</style>
