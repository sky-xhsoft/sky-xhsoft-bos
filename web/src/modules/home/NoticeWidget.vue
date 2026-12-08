<script setup lang="ts">
// 系统公告 as a home-page module: the newest published, unexpired announcements of the user's client.
import { ref, watch } from 'vue'
import { api } from '../../api'

const props = defineProps<{ widgetKey: string; label?: string }>()

interface Announcement {
  id: number
  title: string
  body: string
  published_at?: string
}

const announcements = ref<Announcement[]>([])
const loading = ref(false)
const error = ref('')

function formatTime(value?: string): string {
  if (!value) return ''
  const d = new Date(value)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}/${pad(d.getMonth() + 1)}/${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    announcements.value = (
      await api<{ announcements: Announcement[] }>(
        `/home/widgets/${encodeURIComponent(props.widgetKey)}/announcements`,
      )
    ).announcements
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}
watch(() => props.widgetKey, load, { immediate: true })
</script>
<template>
  <section class="home-notices" aria-label="系统公告列表">
    <header class="home-widget-head">
      <h2>{{ label }}</h2>
      <span class="home-widget-count">{{ announcements.length }} 条</span>
    </header>
    <div class="home-data">
      <p v-if="error" class="home-widget-error" role="alert">{{ error }}</p>
      <p v-else-if="!loading && !announcements.length" class="home-widget-empty">暂无系统公告</p>
      <ul v-else class="home-notices-list">
        <li v-for="item in announcements" :key="item.id">
          <div class="home-notice-title">
            <span>{{ item.title }}</span>
            <span class="home-widget-meta">{{ formatTime(item.published_at) }}</span>
          </div>
          <p v-if="item.body" class="home-notice-body">{{ item.body }}</p>
        </li>
      </ul>
    </div>
  </section>
</template>
<style scoped>
.home-notices {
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
.home-widget-head {
  display: flex;
  align-items: center;
  gap: 8px;
}
.home-widget-head h2 {
  margin: 0;
  font-size: 16px;
}
.home-widget-count,
.home-widget-meta,
.home-widget-empty {
  font-size: 12px;
  color: var(--color-text-3);
}
.home-widget-error {
  margin: 0;
  color: rgb(var(--danger-6));
  font-size: 13px;
}
.home-data {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 0 10px;
  border: 1px solid var(--color-border-2);
  border-radius: 3px;
  display: flex;
  flex-direction: column;
}
.home-notices-list {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: 13px;
}
.home-notices-list li {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 8px 0;
  border-bottom: 1px solid var(--color-border-1);
}
.home-notice-title {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 12px;
  font-weight: 500;
}
.home-notice-body {
  margin: 0;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  color: var(--color-text-2);
}
</style>
