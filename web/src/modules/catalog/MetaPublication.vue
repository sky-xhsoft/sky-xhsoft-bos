<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api, ApiError } from '../../api'
import ActionToolbar from '../../components/common/ActionToolbar.vue'
import CommandConfirmation from './CommandConfirmation.vue'
import PackageManifest from './PackageManifest.vue'
import CommandPager from './CommandPager.vue'
import { commandTime, type MetadataRecord } from './systemCommandTypes'

type Counts = { added: number; changed: number; deleted: number }
type Summary = Record<string, Counts>
interface Version {
  version: number
  published_at: string
  publisher: string
  summary?: Summary | null
}
export interface PublicationStatus {
  current: Version
  count: number
  changes: { kind: string; relation: string; table: string; field?: string; id: string }[]
  summary: Summary
  page: number
  pages: number
  history?: Version[]
}
interface Issue {
  table: string
  field?: string
  reason: string
  record_table?: string
  record_id?: number
}

const emit = defineEmits<{ executed: []; busy: [value: boolean]; jump: [record: MetadataRecord] }>()
const endpoint = '/b/commands/RELOAD_SCHEMA'
const status = ref<PublicationStatus>()
const error = ref('')
const loadError = ref('')
const success = ref('')
const busy = ref(false)
const loading = ref(false)
const confirming = ref(false)
const issues = ref<Issue[]>([])
const issuesPage = ref(1)
const issueSize = 6
const issuePages = computed(() => Math.ceil(issues.value.length / issueSize))
const groups = [
  ['sys_table', '表'],
  ['sys_column', '字段'],
  ['sys_refbytable', '关联'],
  ['sys_action', '动作'],
  ['other', '其他结构'],
] as const

function summarize(summary?: Summary | null) {
  if (!summary) return '发布时未记录变更摘要'
  return (
    groups
      .filter(([key]) => summary[key])
      .map(
        ([key, name]) =>
          `${name} ${summary[key].added + summary[key].changed + summary[key].deleted} 项`,
      )
      .join('，') || '无结构差异'
  )
}

async function load(page = 1) {
  loading.value = true
  loadError.value = ''
  try {
    status.value = await api<PublicationStatus>(`${endpoint}?page=${page}`)
  } catch (e) {
    loadError.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

async function publish() {
  if (busy.value) return
  busy.value = true
  emit('busy', true)
  error.value = ''
  success.value = ''
  issues.value = []
  issuesPage.value = 1
  try {
    const result = await api<{ message: string }>(endpoint, 'POST', { confirmed: true })
    success.value = result.message
    await load()
    window.dispatchEvent(new Event('xhsky-meta-published'))
  } catch (e) {
    error.value = (e as Error).message.split('\n')[0]
    if (e instanceof ApiError && Array.isArray(e.details)) issues.value = e.details as Issue[]
  } finally {
    busy.value = false
    confirming.value = false
    emit('busy', false)
    emit('executed')
  }
}

onMounted(() => load())
</script>

<template>
  <section aria-label="系统结构发布" class="command-section">
    <p v-if="loading && !status" role="status">正在检查待发布的结构修改…</p>
    <a-alert v-if="loadError" type="error" role="alert">{{ loadError }}</a-alert>
    <a-button v-if="loadError" @click="load(status?.page)">重试</a-button>
    <template v-if="status">
      <dl class="command-publication">
        <div>
          <dt>当前发布版本</dt>
          <dd>v{{ status.current.version }}</dd>
        </div>
        <div>
          <dt>发布时间</dt>
          <dd>{{ commandTime(status.current.published_at) }}</dd>
        </div>
        <div>
          <dt>发布人</dt>
          <dd>{{ status.current.publisher }}</dd>
        </div>
      </dl>
      <h3>有 {{ status.count }} 处未发布的结构修改</h3>
      <template v-if="status.count">
        <ul class="command-summary" aria-label="待发布变更摘要">
          <li v-for="[key, label] in groups" :key="key">
            <strong>{{ label }}</strong>
            <span>
              新增 {{ status.summary[key]?.added ?? 0 }} · 修改
              {{ status.summary[key]?.changed ?? 0 }} · 删除 {{ status.summary[key]?.deleted ?? 0 }}
            </span>
          </li>
        </ul>
        <details open>
          <summary>变更明细</summary>
          <ul class="command-entries">
            <li v-for="item in status.changes" :key="`${item.relation}/${item.id}`">
              {{ item.kind }} · {{ item.table }}
              <span v-if="item.field">/ {{ item.field }}</span>
              <small class="command-muted">#{{ item.id }}</small>
            </li>
          </ul>
          <CommandPager
            :page="status.page"
            :pages="status.pages"
            :more="status.page < status.pages"
            :busy="loading || busy"
            @page="load"
          />
        </details>
      </template>
    </template>
    <a-alert v-if="error" type="error" class="validation" role="alert">
      {{ error }}
      <ul v-if="issues.length" class="command-entries" aria-label="结构校验错误">
        <li
          v-for="(issue, i) in issues.slice((issuesPage - 1) * issueSize, issuesPage * issueSize)"
          :key="i"
        >
          <strong>{{ [issue.table, issue.field].filter(Boolean).join(' / ') }}</strong>
          <span>· {{ issue.reason }}</span>
          <a-button
            v-if="issue.record_table && issue.record_id"
            type="text"
            size="small"
            :aria-label="`打开元数据记录 ${issue.record_table} #${issue.record_id}`"
            @click="emit('jump', { table: issue.record_table!, id: issue.record_id! })"
          >
            打开记录 #{{ issue.record_id }}
          </a-button>
        </li>
      </ul>
    </a-alert>
    <CommandPager
      v-if="issues.length"
      :page="issuesPage"
      :pages="issuePages"
      :more="issuesPage < issuePages"
      @page="issuesPage = $event"
    />
    <a-alert v-if="success" type="success" role="status">{{ success }}</a-alert>
    <CommandConfirmation
      v-if="confirming && status"
      :message="`完整校验当前草稿。校验通过后，新版本将供所有用户使用；失败时继续使用 v${status.current.version}。`"
      action="确认重新装载"
      :busy="busy"
      @cancel="confirming = false"
      @confirm="publish"
    />
    <ActionToolbar v-else>
      <a-button
        type="primary"
        :disabled="!status || loading || !!loadError"
        @click="confirming = true"
      >
        校验并重新装载
      </a-button>
    </ActionToolbar>
    <PackageManifest v-if="status" @changed="load()" />
    <details v-if="status">
      <summary>发布历史（{{ status.history?.length ?? 0 }}）</summary>
      <ul v-if="status.history?.length" class="command-entries">
        <li v-for="version in status.history" :key="version.version">
          <strong>v{{ version.version }}</strong>
          · {{ commandTime(version.published_at) }} · {{ version.publisher }}
          <div class="command-muted">{{ summarize(version.summary) }}</div>
        </li>
      </ul>
      <a-empty v-else description="暂无发布历史" />
    </details>
  </section>
</template>
