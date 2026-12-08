<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { api, type DownloadSource, type Row } from '../../api'
import { toolIcon, toolLink } from './tools'

const props = defineProps<{ source: DownloadSource }>()
const tools = ref<Row[]>([])
const loading = ref(false)
const error = ref('')
const total = ref(0)
const page = ref(1)
const brokenIcons = ref(new Set<number>())
const pageSize = 20
let generation = 0
let controller: AbortController | undefined

async function load(nextPage = page.value) {
  const request = ++generation
  controller?.abort()
  controller = new AbortController()
  loading.value = true
  error.value = ''
  tools.value = []
  total.value = 0
  brokenIcons.value = new Set()
  page.value = nextPage
  const query = new URLSearchParams({
    filter: JSON.stringify({ [props.source.active]: 'Y' }),
    page: String(nextPage),
    page_size: String(pageSize),
    sort: props.source.sort,
    direction: 'asc',
  })
  try {
    const result = await api<{ rows: Row[]; total: number }>(
      '/data/' + encodeURIComponent(props.source.table) + '?' + query,
      'GET',
      undefined,
      {
        signal: controller.signal,
      },
    )
    if (request !== generation) return
    tools.value = result.rows
    total.value = result.total
    if (!result.rows.length && nextPage > 1 && result.total > 0) void load(1)
  } catch (e) {
    if (request === generation) error.value = e instanceof Error ? e.message : '工具加载失败'
  } finally {
    if (request === generation) loading.value = false
  }
}
function clear() {
  generation++
  controller?.abort()
  tools.value = []
  total.value = 0
  loading.value = false
}
function changed() {
  void load(1)
}
function expired() {
  clear()
  error.value = '会话已失效，请重新登录'
}
function name(row: Row) {
  const title = row[props.source.title]
  return typeof title === 'string' && title ? title : `工具 #${row.id}`
}
watch(() => props.source, changed)
onMounted(() => {
  changed()
  window.addEventListener('xhsky-policy-changed', changed)
  window.addEventListener('xhsky-session-expired', expired)
})
onUnmounted(() => {
  clear()
  window.removeEventListener('xhsky-policy-changed', changed)
  window.removeEventListener('xhsky-session-expired', expired)
})
</script>

<template>
  <section class="f-download-tools" aria-label="可用下载工具" :aria-busy="loading">
    <div class="f-tools-heading">
      <h2>可用工具</h2>
      <a-button :loading="loading" @click="load(1)">刷新工具</a-button>
    </div>
    <p>链接在新窗口打开。保存配置后点击“刷新工具”更新；仅显示当前有权查看的启用工具。</p>
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <div v-else-if="loading" role="status">正在加载工具…</div>
    <div v-else-if="!tools.length" class="f-tools-empty">暂无可用下载工具</div>
    <ul v-else class="f-tool-grid">
      <li v-for="tool in tools" :key="tool.id" class="f-tool-card">
        <img
          v-if="toolIcon(tool[source.icon]) && !brokenIcons.has(tool.id)"
          :src="toolIcon(tool[source.icon])"
          alt=""
          width="32"
          height="32"
          @error="brokenIcons.add(tool.id)"
        />
        <span v-else class="f-tool-icon" aria-hidden="true">⇩</span>
        <div>
          <a
            v-if="toolLink(tool[source.link])"
            :href="toolLink(tool[source.link])"
            target="_blank"
            rel="noopener noreferrer"
          >
            {{ name(tool) }}
          </a>
          <span v-else>{{ name(tool) }}</span>
          <small>{{ toolLink(tool[source.link]) ? '新窗口打开' : '链接未配置或不可用' }}</small>
        </div>
      </li>
    </ul>
    <nav v-if="total > pageSize" class="f-tools-pagination" aria-label="下载工具分页">
      <a-button :disabled="loading || page <= 1" @click="load(page - 1)">上一页工具</a-button>
      <span>第 {{ page }} / {{ Math.ceil(total / pageSize) }} 页，共 {{ total }} 个工具</span>
      <a-button :disabled="loading || page * pageSize >= total" @click="load(page + 1)">
        下一页工具
      </a-button>
    </nav>
  </section>
</template>

<style scoped>
.f-download-tools {
  margin-top: 24px;
  padding: 20px;
  border: 1px solid var(--color-border-2);
  border-radius: 8px;
  background: var(--color-bg-2);
}
.f-tools-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
h2 {
  margin: 0;
  font-size: 18px;
}
p,
small,
.f-tools-empty {
  color: var(--color-text-3);
}
.f-tool-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr));
  gap: 12px;
  margin: 16px 0;
  padding: 0;
  list-style: none;
}
.f-tool-card {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  padding: 12px;
  border: 1px solid var(--color-border-2);
  border-radius: 6px;
  overflow-wrap: anywhere;
}
.f-tool-card > div {
  min-width: 0;
}
.f-tool-card a {
  color: rgb(var(--primary-6));
}
.f-tool-icon {
  flex-shrink: 0;
  width: 32px;
  text-align: center;
  font-size: 26px;
  color: rgb(var(--primary-6));
}
small {
  display: block;
  margin-top: 4px;
}
.f-tools-pagination {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  font-size: 12px;
  color: var(--color-text-3);
}
</style>
