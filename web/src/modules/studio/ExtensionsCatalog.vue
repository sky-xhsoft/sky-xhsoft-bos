<script setup lang="ts">
import { computed, inject, onMounted, ref } from 'vue'
import { routerKey } from 'vue-router'
import { api } from '../../api'
import { errorMessage, type ExtensionsCatalogResponse } from './studioTypes'
import './studioCommon.css'

const router = inject(routerKey, null)

const loading = ref(false)
const loadError = ref('')
const keyword = ref('')
const activeTab = ref<'all' | 'ui_effects' | 'jobs' | 'frontend_views' | 'approved_sps'>('all')

const catalog = ref<ExtensionsCatalogResponse>({
  ui_effects: [],
  jobs: [],
  frontend_views: [],
  approved_sps: [],
})

const standardSlots = [
  { name: 'top-banner', title: '顶部预警条插槽', desc: '列表/对象页顶部预警条与状态提示横幅' },
  { name: 'right-aside', title: '右侧风险卡插槽', desc: '对象详情右侧辅助信息卡与风控诊断区' },
  { name: 'custom-tab', title: '自定义页签插槽', desc: '对象关联子表页签栏扩展组件（切换懒加载）' },
  { name: 'sys_table.url', title: '整页接管插槽', desc: '使用注册页面组件接管表单主视图' },
]

const itemDescriptions: Record<string, string> = {
  notice: '对象与列表说明/通知条渲染契约',
  'object-fields': '对象字段区增强控件插槽',
  'object-details': '对象关联明细区扩展插槽',
  toolbar: '列表与对象工具栏扩展按钮位',
  'top-banner': '列表/对象页顶部预警条插槽',
  'right-aside': '对象右侧风险信息卡插槽',
  'custom-tab': '对象自定义子页签插槽',
  'system.echo': '系统连通性与回声测试任务程序',
  'notice.generate': '站内通知批量生成任务程序',
  'message.dispatch': '消息队列投递分发任务程序',
  'workflow.timeout': '审批节点超时扫描与提醒任务',
  'list.import': '异步列表数据导入任务程序',
  'report.run': '异步统计报表计算与导出任务',
  'page:managed': '受管自定义导航页面壳',
  'page:system-commands': '系统维护指令控制台视图',
  'page:portal': '可编排门户区块视图',
  'crm:home': 'CRM 业务概览首页视图',
  'crm:board': 'CRM 商机推进看板视图',
  'report:funnel': '销售漏斗分析报表视图',
}

function matchesKeyword(key: string): boolean {
  const q = keyword.value.trim().toLowerCase()
  if (!q) return true
  const desc = itemDescriptions[key] ?? ''
  return key.toLowerCase().includes(q) || desc.toLowerCase().includes(q)
}

const categories = computed(() => [
  {
    key: 'ui_effects' as const,
    title: '界面效果 (ui_effects)',
    tagColor: 'arcoblue',
    emptyText: '暂无已登记界面效果',
    items: catalog.value.ui_effects.filter(matchesKeyword),
    rawCount: catalog.value.ui_effects.length,
  },
  {
    key: 'jobs' as const,
    title: '任务程序 (jobs)',
    tagColor: 'green',
    emptyText: '暂无已登记任务程序',
    items: catalog.value.jobs.filter(matchesKeyword),
    rawCount: catalog.value.jobs.length,
  },
  {
    key: 'frontend_views' as const,
    title: '前端扩展视图 (frontend_views)',
    tagColor: 'purple',
    emptyText: '暂无已登记前端视图',
    items: catalog.value.frontend_views.filter(matchesKeyword),
    rawCount: catalog.value.frontend_views.length,
  },
  {
    key: 'approved_sps' as const,
    title: '已批准存储过程 (approved_sps)',
    tagColor: 'orange',
    emptyText: '当前暂无已批准存储过程（采用白名单审批制，禁止自由输入未登记过程）',
    items: catalog.value.approved_sps.filter(matchesKeyword),
    rawCount: catalog.value.approved_sps.length,
  },
])

const visibleCategories = computed(() =>
  activeTab.value === 'all'
    ? categories.value
    : categories.value.filter((c) => c.key === activeTab.value),
)

async function loadCatalog() {
  loading.value = true
  loadError.value = ''
  try {
    const res = await api<Partial<ExtensionsCatalogResponse>>('/studio/extensions/catalog')
    catalog.value = {
      ui_effects: Array.isArray(res?.ui_effects) ? res.ui_effects : [],
      jobs: Array.isArray(res?.jobs) ? res.jobs : [],
      frontend_views: Array.isArray(res?.frontend_views) ? res.frontend_views : [],
      approved_sps: Array.isArray(res?.approved_sps) ? res.approved_sps : [],
    }
  } catch (err) {
    loadError.value = errorMessage(err, '加载扩展目录失败')
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void loadCatalog()
})
</script>

<template>
  <section class="studio-page" aria-label="Studio 扩展目录">
    <header class="studio-page-header">
      <div>
        <h1>扩展目录</h1>
        <p>服务端自报的界面效果、后台任务程序、前端扩展视图、已批准存储过程与 4 类标准扩展插槽</p>
      </div>
      <div class="studio-page-actions">
        <a-input-search
          v-model="keyword"
          placeholder="检索扩展键名或说明"
          style="width: 220px"
          allow-clear
        />
        <a-button :loading="loading" @click="loadCatalog">刷新目录</a-button>
        <a-button @click="router?.push('/studio/apps')">返回应用中心</a-button>
      </div>
    </header>

    <a-alert v-if="loadError" type="error">{{ loadError }}</a-alert>

    <section class="studio-panel" aria-label="4 类标准扩展插槽">
      <h2>4 类标准扩展插槽</h2>
      <div class="studio-slot-grid">
        <article v-for="slot in standardSlots" :key="slot.name" class="studio-slot-card">
          <div class="studio-slot-head">
            <code>{{ slot.name }}</code>
            <a-tag size="small" color="arcoblue">{{ slot.title }}</a-tag>
          </div>
          <p class="studio-muted" style="margin: 6px 0 0">{{ slot.desc }}</p>
        </article>
      </div>
    </section>

    <section class="studio-panel" aria-label="自报扩展目录分类">
      <a-tabs v-model:active-key="activeTab">
        <a-tab-pane key="all" title="全部目录" />
        <a-tab-pane
          v-for="cat in categories"
          :key="cat.key"
          :title="`${cat.title} (${cat.rawCount})`"
        />
      </a-tabs>

      <a-spin :loading="loading" style="width: 100%">
        <div class="studio-cat-list">
          <div v-for="cat in visibleCategories" :key="cat.key" class="studio-cat-block">
            <div class="studio-cat-head">
              <h3>{{ cat.title }}</h3>
              <a-tag :color="cat.tagColor" size="small">{{ cat.items.length }} 项</a-tag>
            </div>
            <div v-if="cat.items.length" class="studio-grid-3">
              <a-card v-for="item in cat.items" :key="item" size="small" :bordered="true">
                <template #title>
                  <code>{{ item }}</code>
                </template>
                <template #extra>
                  <a-tag :color="cat.tagColor" size="small">已注册</a-tag>
                </template>
                <p class="studio-muted" style="margin: 0">
                  {{ itemDescriptions[item] ?? '服务端自报可用扩展能力' }}
                </p>
              </a-card>
            </div>
            <a-empty v-else :description="cat.emptyText" />
          </div>
        </div>
      </a-spin>
    </section>
  </section>
</template>

<style scoped>
.studio-slot-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: 10px;
}

.studio-slot-card {
  border: 1px solid #e5eaf1;
  border-radius: 6px;
  padding: 12px;
  background: #fafbfd;
}

.studio-slot-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
}

.studio-cat-list {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.studio-cat-block h3 {
  margin: 0;
  font-size: 14px;
}

.studio-cat-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
}
</style>
