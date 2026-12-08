<script setup lang="ts">
import { computed, inject, onMounted, reactive, ref } from 'vue'
import { routerKey } from 'vue-router'
import { api } from '../../api'
import { Message } from '../../components/common/messages'
import { useContainerHost } from '../../router/containerHost'
import { errorMessage, type StudioAppSummary } from './studioTypes'
import './studioCommon.css'

const router = inject(routerKey, null)
const containerHost = useContainerHost()

const apps = ref<StudioAppSummary[]>([])
const loading = ref(false)
const loadError = ref('')
const filterType = ref<'all' | 'business' | 'system'>('all')

const createVisible = ref(false)
const creating = ref(false)
const createError = ref('')
const createForm = reactive({
  name: '',
  app_key: '',
  table_prefix: '',
  app_type: 'business' as 'business' | 'system',
})

const filteredApps = computed(() => {
  if (filterType.value === 'all') return apps.value
  return apps.value.filter((item) => item.app_type === filterType.value)
})

async function loadApps() {
  loading.value = true
  loadError.value = ''
  try {
    const result = await api<{ apps?: StudioAppSummary[] }>('/studio/apps')
    apps.value = Array.isArray(result?.apps) ? result.apps : []
  } catch (err) {
    loadError.value = errorMessage(err, '加载应用列表失败')
    apps.value = []
  } finally {
    loading.value = false
  }
}

function openCreateModal() {
  createForm.name = ''
  createForm.app_key = ''
  createForm.table_prefix = ''
  createForm.app_type = 'business'
  createError.value = ''
  createVisible.value = true
}

function syncPrefixFromKey() {
  if (!createForm.table_prefix && createForm.app_key) {
    createForm.table_prefix = `${createForm.app_key.toLowerCase().trim()}_`
  }
}

async function submitCreateApp() {
  if (creating.value) return
  createError.value = ''
  creating.value = true
  try {
    const created = await api<{ app_key: string; name: string }>('/studio/apps', 'POST', {
      name: createForm.name.trim(),
      app_key: createForm.app_key.trim().toLowerCase(),
      table_prefix: createForm.table_prefix.trim().toLowerCase(),
      app_type: createForm.app_type,
    })
    Message.success(`应用「${created.name}」已创建为未发布草稿`)
    createVisible.value = false
    await loadApps()
  } catch (err) {
    createError.value = errorMessage(err, '创建应用失败')
  } finally {
    creating.value = false
  }
}

function openApp(appKey: string) {
  if (router) void router.push(`/studio/apps/${encodeURIComponent(appKey)}`)
}

function openPublish(appKey: string) {
  if (router) void router.push(`/studio/publish?app=${encodeURIComponent(appKey)}`)
}

function openSampleTableDrawer(appKey: string) {
  const table = appKey === 'crm' ? 'crm_account' : 'sys_table'
  void containerHost.open({
    url: `table:${table}`,
    container: 'drawer-wide',
    title: `${appKey} · ${table}`,
    appKey,
  })
}

onMounted(() => {
  void loadApps()
})
</script>

<template>
  <section class="studio-page" aria-label="Studio 应用中心">
    <header class="studio-page-header">
      <div>
        <h1>应用中心</h1>
        <p>统一管理应用草稿隔离边界、表模型与 6 步上线清单</p>
      </div>
      <div class="studio-page-actions">
        <a-radio-group v-model="filterType" type="button" size="small">
          <a-radio value="all">全部 ({{ apps.length }})</a-radio>
          <a-radio value="business">业务应用</a-radio>
          <a-radio value="system">平台内置</a-radio>
        </a-radio-group>
        <a-button :loading="loading" @click="loadApps">刷新应用</a-button>
        <a-button @click="router?.push('/studio/publish')">前往变更与发布</a-button>
        <a-button type="primary" @click="openCreateModal">新建应用</a-button>
      </div>
    </header>

    <a-alert v-if="loadError" type="error" class="studio-notice">{{ loadError }}</a-alert>

    <a-spin :loading="loading" style="width: 100%">
      <div v-if="filteredApps.length" class="studio-app-grid">
        <article v-for="item in filteredApps" :key="item.app_key" class="studio-card">
          <div class="studio-card-head">
            <div>
              <h2>{{ item.name }}</h2>
              <code>{{ item.app_key }}</code>
              <a-tag size="small" style="margin-left: 6px">
                {{ item.app_type === 'system' ? '平台内置' : '业务应用' }}
              </a-tag>
            </div>
            <a-tag :color="item.is_published ? 'green' : 'orange'">
              {{ item.is_published ? '已发布' : '未发布草稿' }}
            </a-tag>
          </div>
          <dl class="studio-card-meta">
            <div>
              <dt>表前缀</dt>
              <dd>{{ item.table_prefix || '—' }}</dd>
            </div>
            <div>
              <dt>修订号</dt>
              <dd>r{{ item.draft_revision }}</dd>
            </div>
            <div>
              <dt>表单数</dt>
              <dd>{{ item.table_count }}</dd>
            </div>
          </dl>
          <div class="studio-card-actions">
            <a-button type="primary" size="small" @click="openApp(item.app_key)">
              进入应用概览
            </a-button>
            <a-button size="small" @click="openPublish(item.app_key)">变更发布</a-button>
            <a-button size="small" @click="openSampleTableDrawer(item.app_key)">
              宽抽屉试看
            </a-button>
          </div>
        </article>
      </div>
      <section v-else-if="!loading" class="studio-panel">
        <a-empty description="暂无应用数据" />
      </section>
    </a-spin>

    <a-modal
      v-model:visible="createVisible"
      title="新建应用"
      :mask-closable="false"
      :ok-loading="creating"
      unmount-on-close
      @ok="submitCreateApp"
    >
      <a-alert v-if="createError" type="error" style="margin-bottom: 12px">
        {{ createError }}
      </a-alert>
      <form class="studio-form" @submit.prevent="submitCreateApp">
        <div class="studio-field">
          <label class="studio-field-label required">应用名称</label>
          <a-input v-model="createForm.name" placeholder="例如：项目管理" />
        </div>
        <div class="studio-field">
          <label class="studio-field-label required">应用英文标识 (app_key)</label>
          <a-input
            v-model="createForm.app_key"
            placeholder="小写字母开头，例如：pm"
            @blur="syncPrefixFromKey"
          />
        </div>
        <div class="studio-field">
          <label class="studio-field-label">表命名前缀 (table_prefix)</label>
          <a-input v-model="createForm.table_prefix" placeholder="例如：pm_" />
        </div>
        <div class="studio-field">
          <label class="studio-field-label">应用类型</label>
          <a-select v-model="createForm.app_type">
            <a-option value="business">业务应用 (business)</a-option>
            <a-option value="system">平台内置 (system)</a-option>
          </a-select>
        </div>
      </form>
      <a-typography-text type="secondary" style="display: block; margin-top: 10px">
        新建应用默认为未发布草稿（is_published = N），仅在 Studio
        可见，完成建表并发布后才会出现在业务端。
      </a-typography-text>
    </a-modal>
  </section>
</template>

<style scoped>
.studio-app-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(290px, 1fr));
  gap: 12px;
}
.studio-card {
  background: #ffffff;
  border: 1px solid var(--border, #e5eaf1);
  border-radius: 6px;
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.studio-card-head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 8px;
}
.studio-card-head h2 {
  font-size: 15px;
  margin: 0 0 4px;
}
.studio-card-head code {
  font-size: 11px;
  color: #5b6e89;
  background: #f3f6fb;
  padding: 2px 6px;
  border-radius: 4px;
}
.studio-card-meta {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 8px;
  margin: 0;
  padding: 8px 0;
  border-top: 1px solid #f0f3f8;
  border-bottom: 1px solid #f0f3f8;
}
.studio-card-meta dt {
  font-size: 11px;
  color: #8491a5;
}
.studio-card-meta dd {
  margin: 2px 0 0;
  font-size: 13px;
  font-weight: 600;
}
.studio-card-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
</style>
