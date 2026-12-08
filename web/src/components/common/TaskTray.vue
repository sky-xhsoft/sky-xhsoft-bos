<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { IconDown, IconDownload, IconRefresh, IconUp } from '@arco-design/web-vue/es/icon'
import { api, ApiError, hasSession } from '../../api'

export type TaskStatus = 'running' | 'completed' | 'failed'

export interface BackgroundTaskInput {
  id: string | number
  title?: string
  name?: string
  process_name?: string
  label?: string
  kind?: string
  category?: string
  status?: string
  progress?: number
  message?: string
  error?: string
  download_url?: string
  artifact_url?: string
  url?: string
  created_at?: string
  updated_at?: string
  time?: string
}

export interface NormalizedTask {
  id: string
  title: string
  kind: string
  status: TaskStatus
  statusLabel: '运行中' | '已完成' | '失败'
  progress?: number
  message: string
  downloadUrl?: string
  timeText: string
}

type JobsPayload =
  | BackgroundTaskInput[]
  | {
      items?: BackgroundTaskInput[]
      jobs?: BackgroundTaskInput[]
      runs?: BackgroundTaskInput[]
      data?: BackgroundTaskInput[]
    }

const props = withDefaults(
  defineProps<{
    tasks?: readonly BackgroundTaskInput[]
    defaultExpanded?: boolean
  }>(),
  {
    tasks: undefined,
    defaultExpanded: false,
  },
)

const expanded = ref(props.defaultExpanded)
const loading = ref(false)
const remoteTasks = ref<BackgroundTaskInput[]>([])

watch(
  () => props.defaultExpanded,
  (val) => {
    expanded.value = val
  },
)

function normalizeStatus(raw?: string): {
  status: TaskStatus
  label: '运行中' | '已完成' | '失败'
} {
  const s = (raw ?? '').trim().toLowerCase()
  if (
    s === 'completed' ||
    s === 'succeeded' ||
    s === 'success' ||
    s === 'done' ||
    s === 'finished' ||
    s === '已完成'
  ) {
    return { status: 'completed', label: '已完成' }
  }
  if (
    s === 'failed' ||
    s === 'error' ||
    s === 'cancelled' ||
    s === 'canceled' ||
    s === 'timeout' ||
    s === 'unknown' ||
    s === '失败'
  ) {
    return { status: 'failed', label: '失败' }
  }
  return { status: 'running', label: '运行中' }
}

function safeDownloadUrl(raw?: string): string | undefined {
  if (!raw) return undefined
  const trimmed = raw.trim()
  if (!trimmed) return undefined
  if (trimmed.startsWith('/')) return trimmed
  try {
    const parsed = new URL(trimmed)
    if (parsed.protocol === 'http:' || parsed.protocol === 'https:') return trimmed
  } catch {
    return undefined
  }
  return undefined
}

function formatTime(raw?: string): string {
  if (!raw) return ''
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return ''
  return date.toLocaleTimeString('zh-CN', {
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
}

function normalizeTask(raw: BackgroundTaskInput): NormalizedTask {
  const { status, label } = normalizeStatus(raw.status)
  const title = raw.title || raw.name || raw.process_name || raw.label || `后台任务 #${raw.id}`
  const kind = raw.kind || raw.category || inferKind(title)
  const progress =
    typeof raw.progress === 'number' && Number.isFinite(raw.progress)
      ? Math.max(0, Math.min(100, Math.round(raw.progress)))
      : undefined
  const message = (raw.error || raw.message || '').trim()
  const downloadUrl = safeDownloadUrl(raw.download_url || raw.artifact_url || raw.url)
  const timeText = formatTime(raw.updated_at || raw.created_at || raw.time)
  return {
    id: String(raw.id),
    title,
    kind,
    status,
    statusLabel: label,
    progress,
    message,
    downloadUrl,
    timeText,
  }
}

function inferKind(title: string): string {
  const lower = title.toLowerCase()
  if (lower.includes('.cus') || lower.includes('报表')) return '报表导出 (.cus)'
  if (lower.includes('导入')) return '批量导入'
  if (lower.includes('导出')) return '数据导出'
  return '后台任务'
}

const normalizedTasks = computed<NormalizedTask[]>(() => {
  const source = remoteTasks.value.length ? remoteTasks.value : (props.tasks ?? [])
  return source.map(normalizeTask)
})

const runningCount = computed(
  () => normalizedTasks.value.filter((task) => task.status === 'running').length,
)

const failedCount = computed(
  () => normalizedTasks.value.filter((task) => task.status === 'failed').length,
)

const summaryText = computed(() => {
  if (runningCount.value > 0) return `${runningCount.value} 运行中`
  if (failedCount.value > 0) return `${failedCount.value} 失败`
  if (normalizedTasks.value.length > 0) return `${normalizedTasks.value.length} 项任务`
  return '无进行中任务'
})

function extractJobs(payload: JobsPayload | null | undefined): BackgroundTaskInput[] {
  if (!payload) return []
  if (Array.isArray(payload)) return payload
  if (Array.isArray(payload.items)) return payload.items
  if (Array.isArray(payload.jobs)) return payload.jobs
  if (Array.isArray(payload.runs)) return payload.runs
  if (Array.isArray(payload.data)) return payload.data
  return []
}

function isIgnorableError(err: unknown): boolean {
  if (err instanceof DOMException && err.name === 'AbortError') return true
  if (err instanceof ApiError) {
    return err.status === 401 || err.status === 403 || err.status === 404
  }
  if (err instanceof TypeError) return true
  return false
}

let activeController: AbortController | undefined

async function refresh() {
  if (loading.value) return
  activeController?.abort()
  const controller = new AbortController()
  activeController = controller
  loading.value = true
  try {
    const data = await api<JobsPayload>('/c/jobs', 'GET', undefined, {
      signal: controller.signal,
    })
    if (!controller.signal.aborted) {
      remoteTasks.value = extractJobs(data)
    }
  } catch (err) {
    if (!isIgnorableError(err)) {
      // Degrade quietly in the tray when the jobs service is unavailable.
    }
  } finally {
    if (activeController === controller) {
      activeController = undefined
    }
    loading.value = false
  }
}

function handleJobsChanged() {
  if (hasSession()) void refresh()
}

onMounted(() => {
  window.addEventListener('xhsky-jobs-changed', handleJobsChanged)
  if (hasSession()) {
    void refresh()
  }
})

onUnmounted(() => {
  window.removeEventListener('xhsky-jobs-changed', handleJobsChanged)
  activeController?.abort()
})
</script>

<template>
  <aside class="task-tray" aria-label="后台任务托盘">
    <section v-if="expanded" class="task-tray-drawer" aria-label="后台任务列表">
      <header class="task-tray-header">
        <div class="task-tray-title-wrap">
          <span
            :class="[
              'task-tray-dot',
              { running: runningCount > 0, failed: runningCount === 0 && failedCount > 0 },
            ]"
            aria-hidden="true"
          ></span>
          <strong class="task-tray-title">后台任务</strong>
          <span class="task-tray-count">{{ summaryText }}</span>
        </div>
        <div class="task-tray-actions">
          <a-button
            type="text"
            size="mini"
            class="task-tray-icon-btn"
            aria-label="刷新任务"
            title="刷新"
            :loading="loading"
            @click="refresh"
          >
            <IconRefresh v-if="!loading" />
          </a-button>
          <a-button
            type="text"
            size="mini"
            class="task-tray-icon-btn"
            aria-label="收起任务托盘"
            title="收起"
            @click="expanded = false"
          >
            <IconDown />
          </a-button>
        </div>
      </header>

      <ul v-if="normalizedTasks.length" class="task-tray-list">
        <li v-for="task in normalizedTasks" :key="task.id" class="task-tray-item">
          <div class="task-tray-item-top">
            <span class="task-tray-item-title" :title="task.title">{{ task.title }}</span>
            <span :class="['task-tray-badge', task.status]">{{ task.statusLabel }}</span>
          </div>
          <div class="task-tray-item-meta">
            <span>{{ task.kind }}</span>
            <span v-if="task.timeText">{{ task.timeText }}</span>
          </div>
          <div
            v-if="task.status === 'running' && task.progress !== undefined"
            class="task-tray-progress"
          >
            <div class="task-tray-progress-track">
              <div class="task-tray-progress-bar" :style="{ width: `${task.progress}%` }"></div>
            </div>
            <span class="task-tray-progress-text">{{ task.progress }}%</span>
          </div>
          <p v-if="task.message" :class="['task-tray-message', task.status]">
            {{ task.message }}
          </p>
          <a
            v-if="task.status === 'completed' && task.downloadUrl"
            :href="task.downloadUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="task-tray-download"
          >
            <IconDownload />
            <span>下载产物</span>
          </a>
        </li>
      </ul>

      <div v-else class="task-tray-empty">
        {{ loading ? '正在同步任务状态…' : '暂无近期后台任务（导出、导入、.cus 报表）' }}
      </div>
    </section>

    <div class="task-tray-pill-wrap">
      <button
        type="button"
        class="task-tray-pill"
        :aria-expanded="expanded"
        aria-label="展开或收起后台任务托盘"
        @click="expanded = !expanded"
      >
        <span
          :class="[
            'task-tray-dot',
            { running: runningCount > 0, failed: runningCount === 0 && failedCount > 0 },
          ]"
          aria-hidden="true"
        ></span>
        <span class="task-tray-pill-label">后台任务</span>
        <span class="task-tray-pill-summary">{{ summaryText }}</span>
        <IconDown v-if="expanded" class="task-tray-chevron" aria-hidden="true" />
        <IconUp v-else class="task-tray-chevron" aria-hidden="true" />
      </button>
      <button
        type="button"
        class="task-tray-pill-refresh"
        aria-label="刷新后台任务"
        title="刷新后台任务"
        :disabled="loading"
        @click="refresh"
      >
        <IconRefresh :spin="loading" aria-hidden="true" />
      </button>
    </div>
  </aside>
</template>

<style scoped>
.task-tray {
  position: fixed;
  right: 16px;
  bottom: 16px;
  z-index: 1050;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 8px;
}

.task-tray-drawer {
  width: min(360px, calc(100vw - 24px));
  background: var(--color-bg-popup, #fff);
  border: 1px solid var(--color-border-2, #e5e6eb);
  border-radius: 8px;
  box-shadow: 0 10px 28px rgb(0 0 0 / 14%);
  overflow: hidden;
  color: var(--color-text-1, #1d2129);
}

.task-tray-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--color-border-2, #e5e6eb);
  background: var(--color-fill-1, #f7f8fa);
}

.task-tray-title-wrap {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.task-tray-title {
  font-size: 13px;
  font-weight: 600;
}

.task-tray-count {
  color: var(--color-text-3, #86909c);
  font-size: 12px;
}

.task-tray-actions {
  display: flex;
  align-items: center;
  gap: 2px;
}

.task-tray-icon-btn {
  padding: 0 4px;
}

.task-tray-list {
  max-height: 300px;
  margin: 0;
  padding: 6px 0;
  overflow-y: auto;
  list-style: none;
}

.task-tray-item {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--color-border-1, #f2f3f5);
}

.task-tray-item:last-child {
  border-bottom: 0;
}

.task-tray-item-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.task-tray-item-title {
  font-size: 12px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.task-tray-badge {
  flex: none;
  padding: 1px 6px;
  border-radius: 3px;
  font-size: 11px;
  line-height: 16px;
  font-weight: 500;
}

.task-tray-badge.running {
  background: var(--color-primary-light-1, #e8f3ff);
  color: rgb(var(--primary-6, 22 93 255));
}

.task-tray-badge.completed {
  background: var(--color-success-light-1, #e8ffea);
  color: rgb(var(--success-6, 0 180 42));
}

.task-tray-badge.failed {
  background: var(--color-danger-light-1, #ffece8);
  color: rgb(var(--danger-6, 245 63 63));
}

.task-tray-item-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  color: var(--color-text-3, #86909c);
  font-size: 11px;
}

.task-tray-progress {
  display: flex;
  align-items: center;
  gap: 8px;
}

.task-tray-progress-track {
  flex: 1;
  height: 4px;
  border-radius: 2px;
  background: var(--color-fill-3, #e5e6eb);
  overflow: hidden;
}

.task-tray-progress-bar {
  height: 100%;
  background: rgb(var(--primary-6, 22 93 255));
  transition: width 0.2s ease;
}

.task-tray-progress-text {
  color: var(--color-text-2, #4e5969);
  font-size: 11px;
}

.task-tray-message {
  margin: 0;
  font-size: 11px;
  line-height: 1.4;
  color: var(--color-text-2, #4e5969);
}

.task-tray-message.failed {
  color: rgb(var(--danger-6, 245 63 63));
}

.task-tray-download {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  align-self: flex-start;
  color: rgb(var(--primary-6, 22 93 255));
  font-size: 12px;
}

.task-tray-empty {
  padding: 20px 12px;
  text-align: center;
  color: var(--color-text-3, #86909c);
  font-size: 12px;
}

.task-tray-pill-wrap {
  display: inline-flex;
  align-items: center;
  background: var(--color-bg-popup, #fff);
  border: 1px solid var(--color-border-2, #e5e6eb);
  border-radius: 999px;
  box-shadow: 0 4px 14px rgb(0 0 0 / 10%);
  overflow: hidden;
}

.task-tray-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 10px 0 12px;
  border: 0;
  background: transparent;
  color: var(--color-text-1, #1d2129);
  font-size: 12px;
  cursor: pointer;
}

.task-tray-pill:hover {
  background: var(--color-fill-1, #f7f8fa);
}

.task-tray-pill-label {
  font-weight: 600;
}

.task-tray-pill-summary {
  color: var(--color-text-2, #4e5969);
}

.task-tray-chevron {
  color: var(--color-text-3, #86909c);
  font-size: 12px;
}

.task-tray-pill-refresh {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 30px;
  border: 0;
  border-left: 1px solid var(--color-border-2, #e5e6eb);
  background: transparent;
  color: var(--color-text-2, #4e5969);
  cursor: pointer;
}

.task-tray-pill-refresh:hover:not(:disabled) {
  background: var(--color-fill-1, #f7f8fa);
  color: rgb(var(--primary-6, 22 93 255));
}

.task-tray-pill-refresh:disabled {
  opacity: 0.6;
  cursor: default;
}

.task-tray-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--color-text-4, #c9cdd4);
}

.task-tray-dot.running {
  background: rgb(var(--primary-6, 22 93 255));
  box-shadow: 0 0 0 3px rgb(var(--primary-6, 22 93 255) / 18%);
}

.task-tray-dot.failed {
  background: rgb(var(--danger-6, 245 63 63));
}
</style>
