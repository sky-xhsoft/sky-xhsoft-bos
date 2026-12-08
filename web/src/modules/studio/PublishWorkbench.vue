<script setup lang="ts">
import { computed, inject, onMounted, ref, watch } from 'vue'
import { routeLocationKey, routerKey } from 'vue-router'
import { api } from '../../api'
import { Message } from '../../components/common/messages'
import {
  errorMessage,
  errorStatus,
  formatJsonValue,
  type AppDiffResponse,
  type DiffObjectChange,
  type PreflightResponse,
  type PublishSuccessResponse,
  type StudioAppSummary,
} from './studioTypes'
import './studioCommon.css'

const router = inject(routerKey, null)
const route = inject(routeLocationKey, null)

const initialApp = () => {
  const q = route?.query.app
  return typeof q === 'string' && q.trim() ? q.trim() : 'crm'
}

const selectedApp = ref(initialApp())
const apps = ref<StudioAppSummary[]>([])
const preflight = ref<PreflightResponse | null>(null)
const diff = ref<AppDiffResponse | null>(null)

const loadingPreflight = ref(false)
const loadingDiff = ref(false)
const applyingDDL = ref(false)
const publishing = ref(false)

const preflightError = ref('')
const ddlMessage = ref('')
const diffError = ref('')
const publishError = ref('')
const conflictNotice = ref('')
const publishSuccess = ref<PublishSuccessResponse | null>(null)
const publishComment = ref('')
const expandedKeys = ref<string[]>([])

const appOptions = computed(() => {
  const list = apps.value.map((a) => ({
    value: a.app_key,
    label: `${a.name} (${a.app_key})`,
  }))
  if (selectedApp.value && !list.some((o) => o.value === selectedApp.value)) {
    list.unshift({ value: selectedApp.value, label: selectedApp.value })
  }
  return list
})

const currentStep = computed(() => {
  if (publishSuccess.value) return 3
  if (!preflight.value) return 1
  if (preflight.value.blocking.length > 0 || preflight.value.pending_ddl.length > 0) return 1
  if (diff.value) return 2
  return 1
})

const hasBlockingOrPending = computed(() => {
  if (!preflight.value) return false
  return preflight.value.blocking.length > 0 || preflight.value.pending_ddl.length > 0
})

function objectKey(obj: DiffObjectChange, idx: number): string {
  return `${obj.relation}:${obj.record_id}:${idx}`
}

function changeTypeColor(type: string): string {
  if (type === 'CREATE') return 'green'
  if (type === 'DELETE') return 'red'
  return 'arcoblue'
}

async function loadApps() {
  try {
    const res = await api<{ apps?: StudioAppSummary[] }>('/studio/apps')
    if (Array.isArray(res?.apps)) {
      apps.value = res.apps
    }
  } catch {
    /* App selector keeps current app_key fallback even if app listing fails. */
  }
}

async function loadPreflight() {
  const key = selectedApp.value
  if (!key) return
  loadingPreflight.value = true
  preflightError.value = ''
  try {
    const res = await api<PreflightResponse>(`/studio/apps/${encodeURIComponent(key)}/preflight`)
    if (res && typeof res === 'object' && 'passed' in res) {
      preflight.value = {
        app_key: res.app_key ?? key,
        passed: Array.isArray(res.passed) ? res.passed : [],
        pending_ddl: Array.isArray(res.pending_ddl) ? res.pending_ddl : [],
        blocking: Array.isArray(res.blocking) ? res.blocking : [],
      }
    } else {
      preflight.value = { app_key: key, passed: [], pending_ddl: [], blocking: [] }
    }
  } catch (err) {
    preflightError.value = errorMessage(err, '只读预检失败')
  } finally {
    loadingPreflight.value = false
  }
}

async function loadDiff() {
  const key = selectedApp.value
  if (!key) return
  loadingDiff.value = true
  diffError.value = ''
  try {
    const res = await api<AppDiffResponse>(`/studio/apps/${encodeURIComponent(key)}/diff`)
    if (res && typeof res === 'object' && 'candidate_fingerprint' in res) {
      const objects = Array.isArray(res.objects) ? res.objects : []
      diff.value = { ...res, objects }
      expandedKeys.value = objects.map((obj, idx) => objectKey(obj, idx))
    } else {
      diff.value = null
    }
  } catch (err) {
    diffError.value = errorMessage(err, '加载变更 Diff 失败')
  } finally {
    loadingDiff.value = false
  }
}

async function refreshAll() {
  conflictNotice.value = ''
  publishError.value = ''
  ddlMessage.value = ''
  await Promise.all([loadPreflight(), loadDiff()])
}

function handleAppChange(val: string) {
  selectedApp.value = val
  publishSuccess.value = null
  publishComment.value = ''
  if (router && route?.path === '/studio/publish') {
    void router.replace({ path: '/studio/publish', query: { app: val } })
  }
  void refreshAll()
}

async function applyDDL() {
  if (applyingDDL.value || !selectedApp.value) return
  applyingDDL.value = true
  preflightError.value = ''
  ddlMessage.value = ''
  try {
    const tables = preflight.value?.pending_ddl.map((item) => item.table) ?? []
    const res = await api<PreflightResponse>(
      `/studio/apps/${encodeURIComponent(selectedApp.value)}/apply-ddl`,
      'POST',
      {
        expected_revision: diff.value?.draft_revision ?? 0,
        tables,
      },
    )
    if (res && typeof res === 'object' && 'passed' in res) {
      preflight.value = {
        app_key: res.app_key ?? selectedApp.value,
        passed: Array.isArray(res.passed) ? res.passed : [],
        pending_ddl: Array.isArray(res.pending_ddl) ? res.pending_ddl : [],
        blocking: Array.isArray(res.blocking) ? res.blocking : [],
        executed_statements: res.executed_statements,
      }
      ddlMessage.value = `DDL 执行完成（共 ${res.executed_statements ?? 0} 条语句），已自动触发预检复核`
    }
    await Promise.all([loadPreflight(), loadDiff()])
    Message.success('建表 DDL 执行并复检完成')
  } catch (err) {
    preflightError.value = errorMessage(err, '执行建表 DDL 失败')
  } finally {
    applyingDDL.value = false
  }
}

async function refreshLatestDiff() {
  conflictNotice.value = ''
  publishError.value = ''
  await Promise.all([loadDiff(), loadPreflight()])
  Message.info('已刷新最新草稿 Diff 与指纹')
}

async function publishApp() {
  if (publishing.value || !selectedApp.value) return
  publishing.value = true
  publishError.value = ''
  conflictNotice.value = ''
  publishSuccess.value = null
  try {
    const result = await api<PublishSuccessResponse>(
      `/studio/apps/${encodeURIComponent(selectedApp.value)}/publish`,
      'POST',
      {
        expected_revision: diff.value?.draft_revision ?? 0,
        candidate_fingerprint: diff.value?.candidate_fingerprint ?? '',
        comment: publishComment.value.trim(),
      },
    )
    publishSuccess.value = result
    publishComment.value = ''
    Message.success(`应用 ${selectedApp.value} 已发布至 v${result.published_version}`)
    window.dispatchEvent(new Event('xhsky-meta-published'))
    await Promise.all([loadPreflight(), loadDiff()])
  } catch (err) {
    if (errorStatus(err) === 409) {
      const msg = errorMessage(err)
      conflictNotice.value =
        msg && msg !== '请求失败'
          ? msg
          : '应用草稿已被其他修改更新（HTTP 409 乐观锁冲突），请刷新最新 Diff 后重新确认发布。'
    } else {
      publishError.value = errorMessage(err, '发布失败')
    }
  } finally {
    publishing.value = false
  }
}

watch(
  () => route?.query.app,
  (next) => {
    if (typeof next === 'string' && next.trim() && next.trim() !== selectedApp.value) {
      selectedApp.value = next.trim()
      publishSuccess.value = null
      void refreshAll()
    }
  },
)

onMounted(() => {
  void loadApps()
  void refreshAll()
})
</script>

<template>
  <section class="studio-page" aria-label="Studio 变更与发布工作台">
    <header class="studio-page-header">
      <div>
        <div class="studio-breadcrumb">
          <a href="/studio/apps" @click.prevent="router?.push('/studio/apps')">应用中心</a>
          <span>/</span>
          <a
            :href="`/studio/apps/${encodeURIComponent(selectedApp)}`"
            @click.prevent="router?.push(`/studio/apps/${encodeURIComponent(selectedApp)}`)"
          >
            {{ selectedApp }}
          </a>
          <span>/</span>
          <span>变更与发布</span>
        </div>
        <h1>变更与发布</h1>
        <p>单应用切片只读预检、PostgreSQL 建表 DDL 复检、字段级 Diff 审阅与 409 乐观锁发布台</p>
      </div>
      <div class="studio-page-actions">
        <a-select
          :model-value="selectedApp"
          aria-label="选择目标应用"
          style="width: 220px"
          :options="appOptions"
          @change="(val) => handleAppChange(String(val))"
        />
        <a-button :loading="loadingPreflight || loadingDiff" @click="refreshAll">
          刷新全流程
        </a-button>
        <a-button @click="router?.push(`/studio/apps/${encodeURIComponent(selectedApp)}`)">
          返回应用概览
        </a-button>
      </div>
    </header>

    <section class="studio-panel">
      <a-steps :current="currentStep" size="small">
        <a-step title="1. 只读预检 & DDL" description="验证物理表与约束" />
        <a-step title="2. 字段级变更 Diff" description="审阅候选切片差异" />
        <a-step title="3. 确认发布" description="校验指纹与修订号上线" />
      </a-steps>
    </section>

    <!-- Step 1: Preflight & DDL -->
    <section class="studio-panel" aria-label="只读预检与建表 DDL">
      <div class="studio-toolbar">
        <div>
          <h2>1. 只读预检 & DDL（{{ selectedApp }}）</h2>
          <span class="studio-muted">只读扫描当前应用全部物理表与元数据完整性，零脏写</span>
        </div>
        <div class="studio-page-actions">
          <a-button :loading="loadingPreflight" @click="loadPreflight">重新预检</a-button>
          <a-button
            v-if="preflight && preflight.pending_ddl.length > 0"
            type="primary"
            :loading="applyingDDL"
            @click="applyDDL"
          >
            执行建表 DDL
          </a-button>
          <a-button v-else :loading="applyingDDL" :disabled="!preflight" @click="applyDDL">
            执行建表 DDL
          </a-button>
        </div>
      </div>

      <a-alert v-if="preflightError" type="error" style="margin-bottom: 12px">
        {{ preflightError }}
      </a-alert>
      <a-alert v-if="ddlMessage" type="success" style="margin-bottom: 12px">
        {{ ddlMessage }}
      </a-alert>

      <a-spin :loading="loadingPreflight" style="width: 100%">
        <template v-if="preflight">
          <div class="studio-preflight-summary">
            <a-tag color="green">通过 ({{ preflight.passed.length }})</a-tag>
            <a-tag :color="preflight.pending_ddl.length ? 'orange' : 'gray'">
              待执行 DDL ({{ preflight.pending_ddl.length }})
            </a-tag>
            <a-tag :color="preflight.blocking.length ? 'red' : 'gray'">
              阻塞 ({{ preflight.blocking.length }})
            </a-tag>
          </div>

          <div v-if="preflight.blocking.length" class="studio-section-block">
            <h3>阻塞项</h3>
            <a-alert
              v-for="item in preflight.blocking"
              :key="item.table + item.reason"
              type="error"
              style="margin-bottom: 8px"
            >
              <strong>{{ item.table }}</strong>
              ：{{ item.reason }}
            </a-alert>
          </div>

          <div v-if="preflight.pending_ddl.length" class="studio-section-block">
            <h3>待执行 PostgreSQL DDL</h3>
            <div v-for="ddl in preflight.pending_ddl" :key="ddl.table" class="studio-ddl-card">
              <div class="studio-ddl-head">
                <strong>{{ ddl.table }}</strong>
                <a-tag v-if="ddl.missing_columns?.length" color="orange" size="small">
                  涉及 {{ ddl.missing_columns.length }} 列
                </a-tag>
              </div>
              <pre class="studio-code-pre">{{ ddl.ddl_sql }}</pre>
            </div>
          </div>

          <div v-if="preflight.passed.length" class="studio-section-block">
            <h3>预检通过表单</h3>
            <a-space wrap>
              <a-tag v-for="tbl in preflight.passed" :key="tbl" color="green">{{ tbl }}</a-tag>
            </a-space>
          </div>

          <a-empty
            v-if="
              !preflight.passed.length &&
              !preflight.pending_ddl.length &&
              !preflight.blocking.length
            "
            description="当前应用暂无物理表单预检结果"
          />
        </template>
      </a-spin>
    </section>

    <!-- Step 2: Field-level Diff -->
    <section class="studio-panel" aria-label="字段级变更 Diff">
      <div class="studio-toolbar">
        <div>
          <h2>2. 字段级变更 Diff</h2>
          <span class="studio-muted">对比已发布基线快照与当前应用候选切片（含授权草稿指纹）</span>
        </div>
        <a-button :loading="loadingDiff" @click="loadDiff">刷新最新 Diff</a-button>
      </div>

      <a-alert v-if="diffError" type="error" style="margin-bottom: 12px">{{ diffError }}</a-alert>

      <a-spin :loading="loadingDiff" style="width: 100%">
        <template v-if="diff">
          <dl class="studio-kv-grid">
            <div class="studio-kv-item">
              <dt>已发布基线版本</dt>
              <dd>v{{ diff.base_version }}</dd>
            </div>
            <div class="studio-kv-item">
              <dt>草稿修订号</dt>
              <dd>r{{ diff.draft_revision }}</dd>
            </div>
            <div class="studio-kv-item">
              <dt>候选指纹 (candidate_fingerprint)</dt>
              <dd>
                <code>{{ diff.candidate_fingerprint || '—' }}</code>
              </dd>
            </div>
          </dl>

          <a-collapse v-if="diff.objects.length" v-model:active-key="expandedKeys">
            <a-collapse-item
              v-for="(obj, idx) in diff.objects"
              :key="objectKey(obj, idx)"
              :header="`${obj.relation} · ${obj.table || '#' + obj.record_id} (#${obj.record_id})`"
            >
              <template #extra>
                <a-space size="small">
                  <a-tag :color="changeTypeColor(obj.change_type)">{{ obj.change_type }}</a-tag>
                  <span class="studio-muted">{{ obj.fields?.length ?? 0 }} 项变更</span>
                </a-space>
              </template>
              <a-table
                v-if="obj.fields?.length"
                :data="obj.fields"
                :pagination="false"
                size="small"
                row-key="attr"
                :columns="[
                  { title: '列/属性', dataIndex: 'attr', slotName: 'attr', width: 220 },
                  { title: '变更前 (Before)', dataIndex: 'before', slotName: 'before' },
                  { title: '变更后 (After)', dataIndex: 'after', slotName: 'after' },
                ]"
              >
                <template #attr="{ record }">
                  <code>{{ record.column ? `${record.column}.${record.attr}` : record.attr }}</code>
                </template>
                <template #before="{ record }">
                  <span class="diff-val-before">{{ formatJsonValue(record.before) }}</span>
                </template>
                <template #after="{ record }">
                  <span class="diff-val-after">{{ formatJsonValue(record.after) }}</span>
                </template>
              </a-table>
              <p v-else class="studio-muted" style="margin: 0">
                {{ obj.change_type === 'CREATE' ? '新增对象记录' : '整条记录删除' }}
              </p>
            </a-collapse-item>
          </a-collapse>
          <a-empty v-else description="当前应用草稿与已发布基线之间暂无字段级变更" />
        </template>
      </a-spin>
    </section>

    <!-- Step 3: Publish with 409 Optimistic Lock Handling -->
    <section class="studio-panel" aria-label="确认发布">
      <h2>3. 确认发布（单应用独立发布）</h2>

      <a-alert
        v-if="conflictNotice"
        type="warning"
        class="studio-conflict-alert"
        style="margin-bottom: 12px"
      >
        <div class="studio-conflict-row">
          <div>
            <strong>发布并发冲突（HTTP 409）</strong>
            <div>{{ conflictNotice }}</div>
          </div>
          <a-button type="primary" status="warning" size="small" @click="refreshLatestDiff">
            刷新最新 Diff
          </a-button>
        </div>
      </a-alert>

      <a-alert v-if="publishError" type="error" style="margin-bottom: 12px">
        {{ publishError }}
      </a-alert>

      <a-alert v-if="publishSuccess" type="success" style="margin-bottom: 12px">
        应用
        <strong>{{ selectedApp }}</strong>
        已成功发布为版本
        <strong>v{{ publishSuccess.published_version }}</strong>
        （{{ publishSuccess.published_at }}）。
      </a-alert>

      <a-alert v-if="hasBlockingOrPending" type="warning" style="margin-bottom: 12px">
        当前存在未完成的 DDL 或预检阻塞项，建议先在步骤 1 处理后再发布。
      </a-alert>

      <form class="studio-form" @submit.prevent="publishApp">
        <div class="studio-field">
          <label class="studio-field-label">发布说明 (comment)</label>
          <a-textarea
            v-model="publishComment"
            :max-length="500"
            placeholder="填写本次发布变更摘要（例如：初始化客户应用表单与权限草稿）"
          />
        </div>
        <div class="studio-page-actions">
          <a-button
            type="primary"
            :loading="publishing"
            :disabled="!diff || hasBlockingOrPending"
            @click="publishApp"
          >
            确认发布
          </a-button>
          <span v-if="diff" class="studio-muted">
            将携带 expected_revision={{ diff.draft_revision }} 与指纹
            <code>{{ diff.candidate_fingerprint }}</code>
          </span>
        </div>
      </form>
    </section>
  </section>
</template>

<style scoped>
.studio-preflight-summary {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 12px;
}

.studio-section-block {
  margin-top: 14px;
}

.studio-ddl-card {
  border: 1px solid #e5eaf1;
  border-radius: 6px;
  padding: 12px;
  margin-bottom: 10px;
  background: #fafbfd;
}

.studio-ddl-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.diff-val-before {
  color: #cb2634;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
}

.diff-val-after {
  color: #009a29;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
}

.studio-conflict-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
}
</style>
