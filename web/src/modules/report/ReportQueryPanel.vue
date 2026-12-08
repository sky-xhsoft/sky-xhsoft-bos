<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { IconFullscreen, IconFullscreenExit, IconStar } from '@arco-design/web-vue/es/icon'
import { api } from '../../api'
import { Message } from '../../components/common/messages'
import DefinitionEditor from './DefinitionEditor.vue'
import ReportQueryField from './ReportQueryField.vue'
import ReportPivot from './ReportPivot.vue'
import {
  deleteReportFile,
  getReportHistory,
  getReportQuery,
  initialConditions,
  pendingReport,
  quickExport,
  reportFileURL,
  submitReport,
  type ReportHistory,
  type ReportHistoryItem,
  type ReportQuery,
} from './reportQuery'

const props = defineProps<{ id: number; menuKey?: string; boundTemplate?: boolean }>()
const query = ref<ReportQuery>()
const conditions = ref<Record<string, unknown>>({})
const history = ref<ReportHistory>()
const loading = ref(false)
const busy = ref(false)
const refreshing = ref(false)
const error = ref('')
const defining = ref(false)
const preview = ref<ReportHistoryItem>()
const maximized = ref(false)
watch(preview, () => (maximized.value = false))
const deleting = ref<ReportHistoryItem>()
const choosingDimensions = ref(false)
const selectedDimensions = ref<number[]>([])
const axisLabel: Record<string, string> = { V: '行', H: '列', P: '页' }
const canRun = computed(() => query.value?.runtime_status === 'ready')
const stats = computed(() => history.value?.statistics)
const dateFormatter = new Intl.DateTimeFormat('zh-CN', {
  dateStyle: 'short',
  timeStyle: 'medium',
  hour12: false,
})
let generation = 0
let timer: ReturnType<typeof setTimeout> | undefined

function message(error: unknown) {
  return (error as Error).message
}

async function load(template?: number) {
  const current = ++generation
  clearTimeout(timer)
  loading.value = true
  busy.value = false
  error.value = ''
  history.value = undefined
  preview.value = undefined
  choosingDimensions.value = false
  try {
    const data = await getReportQuery(props.id, template)
    if (current !== generation) return
    query.value = data
    conditions.value = initialConditions(data.conditions)
    await refresh()
  } catch (e) {
    if (current === generation) error.value = message(e)
  } finally {
    if (current === generation) loading.value = false
  }
}

async function refresh(quiet = false) {
  if (!query.value) return
  const current = generation
  clearTimeout(timer)
  if (!quiet) refreshing.value = true
  try {
    const data = await getReportHistory(query.value.id)
    if (current !== generation) return
    const completed = history.value?.items.some(
      (item) =>
        pendingReport(item) &&
        data.items.some((row) => row.run_id === item.run_id && !pendingReport(row)),
    )
    history.value = data
    if (completed) window.dispatchEvent(new Event('xhsky-notifications-changed'))
  } catch (e) {
    if (!quiet && current === generation) error.value = message(e)
  } finally {
    if (current === generation) {
      refreshing.value = false
      if (history.value?.items.some(pendingReport)) timer = setTimeout(() => refresh(true), 1000)
    }
  }
}

watch(
  () => props.id,
  () => load(props.boundTemplate ? props.id : undefined),
  { immediate: true },
)
onBeforeUnmount(() => {
  generation++
  clearTimeout(timer)
})

function startCube() {
  if (!query.value || !canRun.value || busy.value) return
  if (query.value.dimension_limit > 0) {
    selectedDimensions.value = [...query.value.preferred_dimensions]
    choosingDimensions.value = true
    return
  }
  void run()
}

async function run(quick = false, dimensionIds?: number[]) {
  if (!query.value || !canRun.value || busy.value) return
  const current = generation
  const { id, revision } = query.value
  const input = {
    revision,
    conditions: conditions.value,
    ...(dimensionIds && { dimension_ids: dimensionIds }),
  }
  busy.value = true
  error.value = ''
  try {
    if (quick) {
      await quickExport(id, input)
      if (current === generation) await refresh()
    } else {
      await submitReport(id, input)
      if (current !== generation) return
      if (dimensionIds) query.value.preferred_dimensions = [...dimensionIds]
      choosingDimensions.value = false
      Message.success('已提交多维数据表任务')
      await refresh()
    }
  } catch (e) {
    if (current === generation) {
      choosingDimensions.value = false
      error.value = message(e)
    }
  } finally {
    if (current === generation) busy.value = false
  }
}

async function favorite() {
  try {
    // Favorites are keyed by the authorized menu entry that opened the report.
    await api('/favorites', 'POST', { table: props.menuKey })
    window.dispatchEvent(new Event('xhsky-favorites-changed'))
    Message.success('已加入我的收藏夹')
  } catch (e) {
    error.value = message(e)
  }
}

async function remove() {
  if (!query.value || !deleting.value) return
  const current = generation
  busy.value = true
  error.value = ''
  try {
    await deleteReportFile(query.value.id, deleting.value.run_id)
    deleting.value = undefined
    if (current === generation) await refresh()
  } catch (e) {
    if (current === generation) error.value = message(e)
    deleting.value = undefined
  } finally {
    if (current === generation) busy.value = false
  }
}

function saved() {
  defining.value = false
  window.dispatchEvent(new Event('xhsky-policy-changed'))
  void load(query.value?.id)
}

const mib = (n: number) => (n / (1024 * 1024)).toFixed(2) + ' MB'
const fileSize = (n: number) => (n < 1024 ? n + ' B' : (n / 1024).toFixed(2) + ' KB')
const usedSize = (n: number) => (n > 0 && n < 1024 * 1024 ? fileSize(n) : mib(n))
const seconds = (n: number) => (n / 1000).toFixed(2) + ' 秒'
function status(item: ReportHistoryItem) {
  if (pendingReport(item)) return item.status === 'running' ? '正在生成' : '等待执行'
  return item.message || '报表生成失败'
}
</script>

<template>
  <section class="report-query" data-testid="ba-runtime" :aria-busy="loading">
    <a-alert v-if="error" type="error" closable @close="error = ''">{{ error }}</a-alert>
    <a-spin v-if="loading && !query" tip="正在读取报表…" />
    <template v-if="query">
      <div class="query-panel">
        <h2>报表查询条件</h2>
        <form class="query-form" @submit.prevent="startCube">
          <label class="template-picker">
            <span>当前模板</span>
            <select
              :value="query.id"
              :disabled="busy || loading"
              @change="load(Number(($event.target as HTMLSelectElement).value))"
            >
              <option v-for="option in query.templates" :key="option.id" :value="option.id">
                {{ option.name }}
              </option>
            </select>
          </label>
          <div class="template-description">
            <span>说明</span>
            {{ query.description || '—' }}
          </div>
          <a-alert v-for="warning in query.warnings" :key="warning" type="warning">
            {{ warning }}
          </a-alert>
          <a-alert v-if="query.runtime_status === 'empty'" type="warning">
            请先在报表配置中添加度量，再重新装载系统结构。
          </a-alert>
          <fieldset v-if="query.conditions.length" class="query-fields" :disabled="busy || loading">
            <ReportQueryField
              v-for="condition in query.conditions"
              :key="query.id + '-' + condition.key"
              v-model="conditions[condition.key]"
              :condition="condition"
            />
          </fieldset>
        </form>
      </div>

      <div class="query-actions">
        <a-button :disabled="loading || !menuKey" @click="favorite">
          <template #icon><IconStar /></template>
          收藏夹
        </a-button>
        <a-button type="primary" :disabled="busy || loading || !canRun" @click="startCube">
          多维数据表
        </a-button>
        <a-button :disabled="busy || loading || !canRun || !query.can_export" @click="run(true)">
          快速导出
        </a-button>
        <a-button v-if="query.can_modify" :disabled="busy || loading" @click="defining = true">
          修改报表模板
        </a-button>
      </div>

      <section class="query-history" aria-labelledby="report-history-title">
        <h2 id="report-history-title">当前模板的历史查询结果</h2>
        <div class="history-table">
          <table>
            <thead>
              <tr>
                <th scope="col">名称</th>
                <th scope="col">大小</th>
                <th scope="col">创建时间</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!history?.items.length">
                <td colspan="3" class="history-empty">暂无历史查询结果</td>
              </tr>
              <tr v-for="item in history?.items" :key="item.run_id">
                <td v-if="item.name">
                  <div class="file-name">
                    <button
                      v-if="item.pivot"
                      type="button"
                      class="cube-name"
                      @click="preview = item"
                    >
                      {{ item.name }}
                    </button>
                    <a
                      v-else
                      :href="reportFileURL(query.id, item.run_id)"
                      @click.prevent="preview = item"
                    >
                      {{ item.name }}
                    </a>
                    <div class="file-actions">
                      <a
                        v-if="history?.can_download"
                        :href="reportFileURL(query.id, item.run_id, true)"
                        download
                      >
                        下载
                      </a>
                      <a-button type="text" size="mini" status="danger" @click="deleting = item">
                        删除
                      </a-button>
                    </div>
                  </div>
                </td>
                <td v-else>{{ status(item) }} · #{{ item.run_id }}</td>
                <td>
                  {{ item.size_bytes ? fileSize(item.size_bytes) : '—' }}
                </td>
                <td>
                  {{ item.created_at ? dateFormatter.format(new Date(item.created_at)) : '—' }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-if="stats" class="report-statistics">
          最近一次运行时长 {{ seconds(stats.last_ms) }}，检索记录数 {{ stats.last_rows }}；
          累积平均运行时长 {{ seconds(stats.average_ms) }}，平均记录数 {{ stats.average_rows }}
        </div>
        <div class="history-footer">
          <span v-if="history">
            全部空间 {{ mib(history.quota.total_bytes) }}（默认），已用
            {{ usedSize(history.quota.used_bytes) }}，剩余 {{ mib(history.quota.remaining_bytes) }}
          </span>
          <a-button size="small" :loading="refreshing" :disabled="loading" @click="refresh()">
            刷新
          </a-button>
        </div>
      </section>

      <DefinitionEditor v-if="defining" :id="query.id" @close="defining = false" @saved="saved" />
      <a-modal
        v-if="choosingDimensions"
        :visible="true"
        title="选择透视维度"
        :width="480"
        :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
        :ok-loading="busy"
        :ok-button-props="{ disabled: query.dimensions.length > 0 && !selectedDimensions.length }"
        ok-text="生成多维数据表"
        cancel-text="取消"
        @ok="run(false, selectedDimensions)"
        @cancel="choosingDimensions = false"
      >
        <p class="dimension-limit">
          最多选择 {{ query.dimension_limit }} 项，已选 {{ selectedDimensions.length }} 项。
        </p>
        <a-checkbox-group v-model="selectedDimensions" direction="vertical">
          <a-checkbox
            v-for="item in query.dimensions"
            :key="item.id"
            :value="item.id"
            :disabled="
              selectedDimensions.length >= query.dimension_limit &&
              !selectedDimensions.includes(item.id)
            "
          >
            {{ item.description || item.columnlink }}（{{ axisLabel[item.position_] }}）
          </a-checkbox>
        </a-checkbox-group>
      </a-modal>
      <a-modal
        v-if="preview"
        :visible="true"
        :title="preview.name"
        role="dialog"
        aria-modal="true"
        :aria-label="preview.name"
        :width="maximized ? undefined : preview.pivot ? 1380 : 1000"
        :fullscreen="preview.pivot && maximized"
        :modal-class="preview.pivot ? 'pivot-preview-modal' : undefined"
        :modal-style="maximized ? undefined : { maxWidth: 'calc(100vw - 16px)' }"
        :body-style="
          preview.pivot
            ? { padding: '0', display: 'flex', flex: '1', minHeight: '0', maxHeight: 'none' }
            : undefined
        "
        :title-align="preview.pivot ? 'start' : 'center'"
        :footer="false"
        @cancel="preview = undefined"
      >
        <template v-if="preview.pivot" #title>
          <div class="pivot-dialog-title">
            <span :title="preview.name">{{ preview.name }}</span>
            <a-button size="small" type="text" @click="maximized = !maximized">
              <template #icon>
                <IconFullscreenExit v-if="maximized" />
                <IconFullscreen v-else />
              </template>
              {{ maximized ? '还原窗口' : '最大化' }}
            </a-button>
          </div>
        </template>
        <ReportPivot
          v-if="preview.pivot"
          :id="query.id"
          :key="preview.run_id"
          :run="preview.run_id"
        />
        <iframe
          v-else
          class="report-preview"
          :src="reportFileURL(query.id, preview.run_id)"
          title="报表结果预览"
          sandbox=""
        />
      </a-modal>
      <a-modal
        v-if="deleting"
        :visible="true"
        title="删除查询结果"
        :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
        :ok-loading="busy"
        ok-text="删除"
        cancel-text="取消"
        @ok="remove"
        @cancel="deleting = undefined"
      >
        确定删除 {{ deleting.name }}？
      </a-modal>
    </template>
  </section>
</template>

<style scoped>
.pivot-dialog-title {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
  font-size: 14px;
}
.pivot-dialog-title > span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pivot-dialog-title > button {
  flex: none;
}
:global(body .arco-modal.pivot-preview-modal > .arco-modal-header) {
  gap: 8px;
}
:global(body .arco-modal.pivot-preview-modal .arco-modal-close-btn) {
  margin-left: 0;
}
:global(body .arco-modal.pivot-preview-modal.arco-modal-fullscreen) {
  width: 100dvw;
  height: 100dvh;
  max-width: 100dvw;
  max-height: 100dvh;
  margin: 0;
  border-radius: 0;
}
@media (max-width: 720px) {
  :global(body .arco-modal.pivot-preview-modal:not(.arco-modal-fullscreen)) {
    width: calc(100dvw - 12px) !important;
    height: auto;
    max-height: calc(100dvh - 12px);
    border-radius: var(--border-radius-medium);
  }
}
.report-query {
  display: grid;
  gap: 10px;
  min-width: 0;
}
.query-panel h2 {
  margin: 0;
  display: inline-block;
  border: 1px solid var(--color-border-2);
  border-bottom: 0;
  border-radius: 4px 4px 0 0;
  padding: 6px 12px;
  font-size: 14px;
  background: var(--color-fill-1);
}
.query-form,
.query-history {
  border: 1px solid var(--color-border-2);
  border-radius: 0 4px 4px 4px;
  background: var(--color-bg-2);
}
.query-form {
  display: grid;
  gap: 8px;
  padding: 12px;
}
.template-picker,
.template-description {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  font-size: 13px;
}
.template-picker span,
.template-description span {
  min-width: 56px;
  font-weight: 600;
}
.template-picker select {
  max-width: 100%;
  min-width: 0;
  height: 30px;
  padding: 0 8px;
  border: 1px solid var(--color-border-2);
  border-radius: 4px;
  background: var(--color-fill-1);
  color: var(--color-text-1);
  font: inherit;
}
.query-fields {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 250px), 1fr));
  gap: 8px 18px;
  min-width: 0;
  margin: 2px 0 0;
  padding: 0;
  border: 0;
}
.query-actions,
.history-footer,
.file-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
}
.query-history h2 {
  margin: 0;
  background: var(--color-fill-1);
  padding: 8px 12px;
  border-bottom: 1px solid var(--color-border-2);
  font-size: 14px;
}
.history-table table {
  width: 100%;
  table-layout: fixed;
  border-collapse: collapse;
  font-size: 13px;
}
.history-table th,
.history-table td {
  padding: 7px 10px;
  border-bottom: 1px solid var(--color-border-2);
  text-align: left;
  overflow-wrap: anywhere;
}
.history-table th {
  font-weight: 600;
  background: var(--color-fill-1);
}
.history-table th:nth-child(2) {
  width: 80px;
}
.history-table th:nth-child(3) {
  width: 165px;
}
.history-table .history-empty {
  padding: 12px;
  text-align: center;
  color: var(--color-text-3);
}
.file-name {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 12px;
}
.file-actions {
  justify-content: flex-start;
}
.dimension-limit {
  margin: 0 0 12px;
  color: var(--color-text-2);
}
.file-name a {
  color: rgb(var(--primary-6));
}
.report-statistics,
.history-footer {
  padding: 8px 10px;
  font-size: 13px;
  color: var(--color-text-2);
}
.history-footer {
  background: var(--color-fill-1);
}
.cube-name {
  padding: 0;
  text-align: start;
  font: inherit;
  color: rgb(var(--link-6));
  border: 0;
  background: transparent;
  cursor: pointer;
  overflow-wrap: anywhere;
}
.cube-name:hover {
  text-decoration: underline;
}
.report-preview {
  display: block;
  border: 0;
  height: min(60vh, 520px);
  width: 100%;
}
@media (max-width: 600px) {
  .query-actions {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .history-table th:nth-child(2) {
    width: 62px;
  }
  .history-table :is(th, td):nth-child(2) {
    padding-inline: 6px;
    white-space: nowrap;
  }
  .history-table th:nth-child(3) {
    width: 88px;
  }
}
</style>
