<script setup lang="ts">
import { computed, inject, onMounted, reactive, ref, watch } from 'vue'
import { routeLocationKey, routerKey } from 'vue-router'
import { api } from '../../api'
import { Message } from '../../components/common/messages'
import { useContainerHost } from '../../router/containerHost'
import {
  errorMessage,
  formatJsonValue,
  hasPermissionBit,
  PERMISSION_BIT_OPTIONS,
  togglePermissionBit,
  type ChecklistResponse,
  type ChecklistStep,
  type CreateFormPayload,
  type PackageExportPayload,
  type PackageImportResponse,
  type PackagePreviewResponse,
  type PermissionGrant,
  type PermissionSimulateResult,
  type StudioFormSummary,
} from './studioTypes'
import './studioCommon.css'

interface SimpleOption {
  id: number
  name: string
}

const router = inject(routerKey, null)
const route = inject(routeLocationKey, null)
const containerHost = useContainerHost()

const appKey = computed(() => String(route?.params.appKey ?? 'crm'))
const activeTab = ref<'forms' | 'permissions' | 'packages'>('forms')

const loadingOverview = ref(false)
const overviewError = ref('')
const checklist = ref<ChecklistResponse | null>(null)
const forms = ref<StudioFormSummary[]>([])

// Create Form modal state
const createFormVisible = ref(false)
const creatingForm = ref(false)
const createFormError = ref('')
const createFormState = reactive<CreateFormPayload>({
  source_mode: 'blank',
  name: '',
  aliasname: '',
  is_tree: false,
  is_virtual: false,
})

// Permissions draft state
const loadingPerms = ref(false)
const savingPerms = ref(false)
const permsError = ref('')
const grants = ref<PermissionGrant[]>([])
const selectedGroupId = ref<number>(1)
const groupOptions = ref<SimpleOption[]>([])
const directoryOptions = ref<SimpleOption[]>([])
const newGrantDirId = ref<number | undefined>(undefined)
const newGrantPerm = ref<number>(1)

// Permission simulator drawer state
const simVisible = ref(false)
const simulating = ref(false)
const simError = ref('')
const simForm = reactive({
  group_id: 1,
  table: '',
  use_draft: true,
})
const simResult = ref<PermissionSimulateResult | null>(null)

// Package export / import draft state
const exportingPkg = ref(false)
const exportError = ref('')
const exportedPackage = ref<PackageExportPayload | null>(null)

const importModalVisible = ref(false)
const packageJsonText = ref('')
const pkgPlaceholder = '{"format":"sky-xhsoft-bos.pkg.v2","app_key":"crm","permissions":[]}'
const previewingImport = ref(false)
const importingDraft = ref(false)
const importError = ref('')
const importPreview = ref<PackagePreviewResponse | null>(null)
const groupMappings = ref<Record<string, number>>({})
const importResult = ref<PackageImportResponse | null>(null)

const completedSteps = computed(
  () => checklist.value?.steps.filter((step) => step.done).length ?? 0,
)
const totalSteps = computed(() => checklist.value?.steps.length || 6)
const progressPercent = computed(() =>
  totalSteps.value > 0 ? Math.round((completedSteps.value / totalSteps.value) * 100) / 100 : 0,
)

const availableGroupChoices = computed(() => {
  const map = new Map<number, string>()
  for (const g of groupOptions.value) {
    map.set(g.id, `${g.name} (#${g.id})`)
  }
  for (const item of grants.value) {
    if (!map.has(item.group_id)) {
      map.set(item.group_id, `权限组 #${item.group_id}`)
    }
  }
  if (!map.has(selectedGroupId.value) && selectedGroupId.value > 0) {
    map.set(selectedGroupId.value, `权限组 #${selectedGroupId.value}`)
  }
  return [...map.entries()].map(([value, label]) => ({ value, label }))
})

const filteredGrants = computed(() =>
  grants.value.filter((g) => g.group_id === selectedGroupId.value),
)

const formTableOptions = computed(() =>
  forms.value.map((f) => ({
    value: f.name.toLowerCase(),
    label: `${f.aliasname} (${f.name})`,
  })),
)

async function loadOverview() {
  const key = appKey.value
  loadingOverview.value = true
  overviewError.value = ''
  try {
    const [chkRes, formsRes] = await Promise.all([
      api<ChecklistResponse>(`/studio/apps/${encodeURIComponent(key)}/checklist`),
      api<{ forms?: StudioFormSummary[] }>(`/studio/apps/${encodeURIComponent(key)}/forms`),
    ])
    if (chkRes && typeof chkRes === 'object' && Array.isArray(chkRes.steps)) {
      checklist.value = chkRes
    } else {
      checklist.value = { app_key: key, draft_revision: 1, is_published: false, steps: [] }
    }
    forms.value = Array.isArray(formsRes?.forms) ? [...formsRes.forms] : []
    if (forms.value.length && !simForm.table) {
      simForm.table = forms.value[0]!.name.toLowerCase()
    }
  } catch (err) {
    overviewError.value = errorMessage(err, '加载应用概览数据失败')
  } finally {
    loadingOverview.value = false
  }
}

async function loadPermissions() {
  const key = appKey.value
  loadingPerms.value = true
  permsError.value = ''
  try {
    const res = await api<{ grants?: PermissionGrant[] }>(
      `/studio/apps/${encodeURIComponent(key)}/permissions`,
    )
    grants.value = Array.isArray(res?.grants) ? res.grants : []
    if (
      grants.value.length &&
      !grants.value.some((item) => item.group_id === selectedGroupId.value)
    ) {
      selectedGroupId.value = grants.value[0]!.group_id
      simForm.group_id = selectedGroupId.value
    }
  } catch (err) {
    permsError.value = errorMessage(err, '加载授权草稿失败')
  } finally {
    loadingPerms.value = false
  }
}

async function loadOptionalCatalogLookups() {
  const [groupsRes, dirsRes] = await Promise.allSettled([
    api<{ rows?: Array<{ id: number; name?: string; description?: string }> }>(
      '/data/sys_groups?page_size=200',
    ),
    api<{ rows?: Array<{ id: number; name?: string; description?: string }> }>(
      '/data/sys_directory?page_size=200',
    ),
  ])
  if (groupsRes.status === 'fulfilled' && Array.isArray(groupsRes.value?.rows)) {
    groupOptions.value = groupsRes.value.rows.map((r) => ({
      id: r.id,
      name: r.description || r.name || `组#${r.id}`,
    }))
  }
  if (dirsRes.status === 'fulfilled' && Array.isArray(dirsRes.value?.rows)) {
    directoryOptions.value = dirsRes.value.rows.map((r) => ({
      id: r.id,
      name: r.description || r.name || `目录#${r.id}`,
    }))
  }
}

function handleTabChange(key: string | number) {
  const next = String(key) as 'forms' | 'permissions' | 'packages'
  activeTab.value = next
  if (next === 'permissions') {
    void loadPermissions()
  }
}

function jumpFromStep(step: ChecklistStep) {
  const firstTable = forms.value[0]?.name
  switch (step.key) {
    case 'forms':
      activeTab.value = 'forms'
      if (!firstTable) openCreateFormModal()
      break
    case 'fields':
      if (firstTable) {
        void router?.push(
          `/studio/apps/${encodeURIComponent(appKey.value)}/forms/${encodeURIComponent(firstTable)}?section=fields`,
        )
      } else {
        activeTab.value = 'forms'
      }
      break
    case 'layouts':
      if (firstTable) {
        void router?.push(
          `/studio/apps/${encodeURIComponent(appKey.value)}/forms/${encodeURIComponent(firstTable)}?section=views`,
        )
      } else {
        activeTab.value = 'forms'
      }
      break
    case 'menus':
      if (firstTable) {
        void router?.push(
          `/studio/apps/${encodeURIComponent(appKey.value)}/forms/${encodeURIComponent(firstTable)}?section=print`,
        )
      } else {
        activeTab.value = 'forms'
      }
      break
    case 'permissions':
      activeTab.value = 'permissions'
      void loadPermissions()
      break
    case 'publish':
      void router?.push(`/studio/publish?app=${encodeURIComponent(appKey.value)}`)
      break
    default:
      activeTab.value = 'forms'
  }
}

function openForm(tableName: string) {
  void router?.push(
    `/studio/apps/${encodeURIComponent(appKey.value)}/forms/${encodeURIComponent(tableName)}`,
  )
}

function previewFormDrawer(tableName: string) {
  void containerHost.open({
    url: `table:${tableName.toLowerCase()}`,
    container: 'drawer-wide',
    title: `${appKey.value} · ${tableName}`,
    appKey: appKey.value,
  })
}

function openCreateFormModal() {
  createFormState.source_mode = 'blank'
  createFormState.name = ''
  createFormState.aliasname = ''
  createFormState.is_tree = false
  createFormState.is_virtual = false
  createFormError.value = ''
  createFormVisible.value = true
}

function onSourceModeChange(mode: unknown) {
  const m = String(mode)
  createFormState.source_mode = m
  if (m === 'virtual') {
    createFormState.is_virtual = true
  }
}

async function submitCreateForm() {
  if (creatingForm.value) return
  createFormError.value = ''
  creatingForm.value = true
  try {
    const payload: CreateFormPayload = {
      source_mode: createFormState.source_mode,
      name: createFormState.name.trim().toLowerCase(),
      aliasname: createFormState.aliasname.trim(),
      is_tree: createFormState.is_tree,
      is_virtual: createFormState.is_virtual,
    }
    const created = await api<{ name: string; columns_created: number }>(
      `/studio/apps/${encodeURIComponent(appKey.value)}/forms`,
      'POST',
      payload,
    )
    Message.success(
      `表单「${created.name}」创建成功，已生成 ${created.columns_created ?? 9} 个标准字段`,
    )
    createFormVisible.value = false
    await loadOverview()
  } catch (err) {
    createFormError.value = errorMessage(err, '创建表单失败')
  } finally {
    creatingForm.value = false
  }
}

function updateGrantBit(grant: PermissionGrant, bit: 1 | 3 | 5 | 9 | 17, checked: boolean) {
  grant.permission = togglePermissionBit(grant.permission, bit, checked)
}

function addGrantRow() {
  if (!newGrantDirId.value || newGrantDirId.value <= 0) {
    permsError.value = '请输入有效的目录 ID (sys_directory_id)'
    return
  }
  const existing = grants.value.find(
    (g) => g.group_id === selectedGroupId.value && g.sys_directory_id === newGrantDirId.value,
  )
  if (existing) {
    existing.permission = newGrantPerm.value
    permsError.value = ''
    return
  }
  const dirLabel =
    directoryOptions.value.find((d) => d.id === newGrantDirId.value)?.name ??
    `目录 #${newGrantDirId.value}`
  grants.value.push({
    group_id: selectedGroupId.value,
    sys_directory_id: newGrantDirId.value,
    directory_name: dirLabel,
    permission: newGrantPerm.value,
    sqlfilter: { kind: 'true' },
    fkfilters: [],
    filterdesc: '',
    relation_policy: null,
  })
  newGrantDirId.value = undefined
  permsError.value = ''
}

async function savePermissionsDraft() {
  if (savingPerms.value || selectedGroupId.value <= 0) return
  savingPerms.value = true
  permsError.value = ''
  try {
    const groupGrants = filteredGrants.value.map((g) => ({
      sys_directory_id: g.sys_directory_id,
      permission: g.permission,
      sqlfilter: g.sqlfilter ?? { kind: 'true' },
      fkfilters: Array.isArray(g.fkfilters) ? g.fkfilters : [],
      filterdesc: g.filterdesc ?? '',
      relation_policy: g.relation_policy ?? null,
    }))
    await api(`/studio/apps/${encodeURIComponent(appKey.value)}/permissions`, 'PUT', {
      group_id: selectedGroupId.value,
      grants: groupGrants,
    })
    Message.success(`权限组 #${selectedGroupId.value} 授权草稿已保存（发布后生效）`)
    await Promise.all([loadPermissions(), loadOverview()])
  } catch (err) {
    permsError.value = errorMessage(err, '保存授权草稿失败')
  } finally {
    savingPerms.value = false
  }
}

function openPermissionSimulator() {
  simForm.group_id = selectedGroupId.value
  if (!simForm.table && forms.value.length) {
    simForm.table = forms.value[0]!.name.toLowerCase()
  }
  simError.value = ''
  simVisible.value = true
}

async function runPermissionSimulation() {
  if (simulating.value) return
  simulating.value = true
  simError.value = ''
  try {
    simResult.value = await api<PermissionSimulateResult>(
      `/studio/apps/${encodeURIComponent(appKey.value)}/simulate-permission`,
      'POST',
      {
        group_id: simForm.group_id,
        table: simForm.table.trim().toLowerCase(),
        use_draft: simForm.use_draft,
      },
    )
  } catch (err) {
    simError.value = errorMessage(err, '模拟有效权限失败')
  } finally {
    simulating.value = false
  }
}

async function exportPackage() {
  if (exportingPkg.value) return
  exportingPkg.value = true
  exportError.value = ''
  try {
    const pkg = await api<PackageExportPayload>(
      `/studio/apps/${encodeURIComponent(appKey.value)}/export-package`,
    )
    exportedPackage.value = pkg
    if (typeof URL.createObjectURL === 'function') {
      const blob = new Blob([JSON.stringify(pkg, null, 2)], { type: 'application/json' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `${pkg.app_key}-r${pkg.revision}.pkg.json`
      a.click()
      setTimeout(() => URL.revokeObjectURL(url), 1000)
    }
    Message.success(`已导出配置包 ${pkg.app_key}-r${pkg.revision}.pkg.json`)
  } catch (err) {
    exportError.value = errorMessage(err, '导出配置包失败')
  } finally {
    exportingPkg.value = false
  }
}

function openImportModal() {
  importError.value = ''
  importPreview.value = null
  importResult.value = null
  groupMappings.value = {}
  importModalVisible.value = true
}

async function handlePackageFileSelect(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) return
  try {
    packageJsonText.value = await file.text()
    importError.value = ''
  } catch (err) {
    importError.value = errorMessage(err, '读取配置文件失败')
  }
  input.value = ''
}

function parsePackagePayload(): PackageExportPayload {
  const parsed = JSON.parse(packageJsonText.value || '{}') as PackageExportPayload
  if (!parsed || typeof parsed !== 'object' || !parsed.app_key) {
    throw new Error('配置包 JSON 缺少 app_key 字段')
  }
  return parsed
}

async function previewPackageImport() {
  if (previewingImport.value) return
  importError.value = ''
  importResult.value = null
  previewingImport.value = true
  try {
    const parsed = parsePackagePayload()
    const preview = await api<PackagePreviewResponse>('/studio/packages/preview-import', 'POST', {
      app_key: parsed.app_key,
      permissions: parsed.permissions ?? [],
    })
    importPreview.value = preview
    const nextMappings: Record<string, number> = {}
    for (const key of preview.group_mappings_required ?? []) {
      nextMappings[key] = groupMappings.value[key] ?? selectedGroupId.value ?? 1
    }
    groupMappings.value = nextMappings
  } catch (err) {
    importError.value = errorMessage(err, '预检导入包失败')
  } finally {
    previewingImport.value = false
  }
}

async function confirmImportDraft() {
  if (importingDraft.value) return
  importError.value = ''
  importingDraft.value = true
  try {
    const parsed = parsePackagePayload()
    const res = await api<PackageImportResponse>('/studio/packages/import-draft', 'POST', {
      app_key: appKey.value || parsed.app_key,
      group_mappings: groupMappings.value,
      permissions: parsed.permissions ?? [],
    })
    importResult.value = res
    Message.success(`已写入 ${res.imported_draft_permissions} 条授权草稿（未执行 DDL 与发布）`)
    await Promise.all([loadOverview(), loadPermissions()])
  } catch (err) {
    importError.value = errorMessage(err, '导入草稿失败')
  } finally {
    importingDraft.value = false
  }
}

function goToPublishFromImport() {
  importModalVisible.value = false
  void router?.push(`/studio/publish?app=${encodeURIComponent(appKey.value)}`)
}

watch(
  () => appKey.value,
  () => {
    void loadOverview()
    if (activeTab.value === 'permissions') {
      void loadPermissions()
    }
  },
)

onMounted(() => {
  void loadOverview()
  void loadPermissions()
  void loadOptionalCatalogLookups()
})
</script>

<template>
  <section class="studio-page" aria-label="Studio 应用概览">
    <header class="studio-page-header">
      <div>
        <div class="studio-breadcrumb">
          <a href="/studio/apps" @click.prevent="router?.push('/studio/apps')">应用中心</a>
          <span>/</span>
          <span>{{ appKey }}</span>
        </div>
        <div class="studio-title-row">
          <h1>应用概览 · {{ appKey }}</h1>
          <a-tag v-if="checklist" color="arcoblue">r{{ checklist.draft_revision }}</a-tag>
          <a-tag v-if="checklist" :color="checklist.is_published ? 'green' : 'orange'">
            {{ checklist.is_published ? '已发布' : '未发布草稿' }}
          </a-tag>
        </div>
        <p>6 步动态上线清单、表单建模入口、授权草稿模拟器与配置包导入导出</p>
      </div>
      <div class="studio-page-actions">
        <a-button @click="router?.push('/studio/apps')">返回应用中心</a-button>
        <a-button :loading="loadingOverview" @click="loadOverview">刷新状态</a-button>
        <a-button
          type="primary"
          @click="router?.push(`/studio/publish?app=${encodeURIComponent(appKey)}`)"
        >
          前往发布
        </a-button>
      </div>
    </header>

    <a-alert v-if="overviewError" type="error">{{ overviewError }}</a-alert>

    <!-- 6-Step Dynamic Checklist -->
    <section class="studio-panel" aria-label="6 步上线清单">
      <div class="studio-toolbar">
        <div>
          <h2>6 步上线清单</h2>
          <span class="studio-muted">
            已完成 {{ completedSteps }} / {{ totalSteps }} 步（由服务端实时推导草稿状态）
          </span>
        </div>
        <a-progress :percent="progressPercent" style="width: 220px" size="small" />
      </div>

      <a-spin :loading="loadingOverview" style="width: 100%">
        <div v-if="checklist?.steps.length" class="studio-steps-grid">
          <div
            v-for="item in checklist.steps"
            :key="item.step"
            class="studio-step-item"
            :class="{ 'is-done': item.done }"
          >
            <span class="step-index">{{ item.step }}</span>
            <div class="step-body">
              <div class="step-top">
                <strong>{{ item.title }}</strong>
                <a-tag size="small" :color="item.done ? 'green' : 'orange'">
                  {{ item.done ? '已完成' : '待配置' }}
                </a-tag>
              </div>
              <div class="step-meta">
                <small>数量/修订: {{ item.count }}</small>
                <a-button type="text" size="mini" @click="jumpFromStep(item)">前往处理</a-button>
              </div>
            </div>
          </div>
        </div>
        <a-empty v-else-if="!loadingOverview" description="暂无清单步骤数据" />
      </a-spin>
    </section>

    <!-- Main Workbench Tabs -->
    <section class="studio-panel">
      <a-tabs :active-key="activeTab" @change="handleTabChange">
        <!-- Tab 1: Overview & Forms -->
        <a-tab-pane key="forms" title="概览与表单">
          <div class="studio-toolbar">
            <div>
              <h3>应用表单列表 ({{ forms.length }})</h3>
              <span class="studio-muted">点击表单名称进入 6 分区表单工作台</span>
            </div>
            <a-button type="primary" @click="openCreateFormModal">新建表单</a-button>
          </div>

          <a-table
            :data="forms"
            :pagination="false"
            row-key="name"
            size="small"
            :columns="[
              { title: '物理表名', dataIndex: 'name', slotName: 'name', width: 200 },
              { title: '显示名称', dataIndex: 'aliasname', width: 180 },
              { title: '类型', dataIndex: 'is_virtual', slotName: 'is_virtual', width: 120 },
              { title: '状态', dataIndex: 'isactive', slotName: 'isactive', width: 90 },
              { title: '字段数', dataIndex: 'column_count', width: 90 },
              { title: '操作', slotName: 'actions', width: 220 },
            ]"
          >
            <template #name="{ record }">
              <a-button type="text" size="small" @click="openForm(record.name)">
                {{ record.name }}
              </a-button>
            </template>
            <template #is_virtual="{ record }">
              <a-tag size="small" :color="record.is_virtual ? 'purple' : 'arcoblue'">
                {{ record.is_virtual ? '虚拟来源' : '物理表' }}
              </a-tag>
            </template>
            <template #isactive="{ record }">
              <a-tag size="small" :color="record.isactive ? 'green' : 'gray'">
                {{ record.isactive ? '启用' : '停用' }}
              </a-tag>
            </template>
            <template #actions="{ record }">
              <a-space size="mini">
                <a-button type="primary" size="mini" @click="openForm(record.name)">
                  进入工作台
                </a-button>
                <a-button size="mini" @click="previewFormDrawer(record.name)">抽屉预览</a-button>
              </a-space>
            </template>
            <template #empty>当前应用尚未创建表单，点击右上角「新建表单」开始建模</template>
          </a-table>
        </a-tab-pane>

        <!-- Tab 2: Permission Drafts & Simulator -->
        <a-tab-pane key="permissions" title="授权草稿与模拟器">
          <a-alert type="info" style="margin-bottom: 12px">
            当前编辑直接写入授权草稿表（
            <code>sys_groupperm_draft</code>
            ），不会即时改变业务端已发布权限；需在「变更与发布」发布后生效。
          </a-alert>

          <div class="studio-toolbar">
            <a-space wrap>
              <span>权限组:</span>
              <a-select
                v-model="selectedGroupId"
                aria-label="选择权限组"
                style="width: 200px"
                :options="availableGroupChoices"
              />
              <a-input-number
                v-model="selectedGroupId"
                aria-label="权限组 ID"
                :min="1"
                style="width: 110px"
              />
              <a-button :loading="loadingPerms" @click="loadPermissions">刷新草稿</a-button>
            </a-space>
            <a-space wrap>
              <a-button @click="openPermissionSimulator">有效权限模拟器</a-button>
              <a-button type="primary" :loading="savingPerms" @click="savePermissionsDraft">
                保存授权草稿
              </a-button>
            </a-space>
          </div>

          <a-alert v-if="permsError" type="error" style="margin-bottom: 12px">
            {{ permsError }}
          </a-alert>

          <div class="studio-add-grant">
            <a-input-number
              v-model="newGrantDirId"
              placeholder="新增目录 ID (sys_directory_id)"
              :min="1"
              style="width: 220px"
            />
            <a-select v-model="newGrantPerm" style="width: 150px">
              <a-option :value="1">读 (1)</a-option>
              <a-option :value="3">读写 (3)</a-option>
              <a-option :value="5">读+提交 (5)</a-option>
              <a-option :value="9">读+反提交 (9)</a-option>
              <a-option :value="17">读+导出 (17)</a-option>
              <a-option :value="31">全权限 (31)</a-option>
            </a-select>
            <a-button size="small" @click="addGrantRow">添加目录授权行</a-button>
          </div>

          <a-table
            :data="filteredGrants"
            :pagination="false"
            row-key="sys_directory_id"
            size="small"
            :columns="[
              { title: '目录 ID', dataIndex: 'sys_directory_id', width: 95 },
              { title: '目录名称', dataIndex: 'directory_name', width: 160 },
              { title: '权限位组合', slotName: 'bits', width: 390 },
              { title: '位掩码值', dataIndex: 'permission', width: 90 },
              { title: '范围描述 (filterdesc)', slotName: 'filterdesc' },
            ]"
          >
            <template #bits="{ record }">
              <a-space wrap size="small">
                <a-checkbox
                  v-for="bit in PERMISSION_BIT_OPTIONS"
                  :key="bit.value"
                  :model-value="hasPermissionBit(record.permission, bit.value)"
                  @change="
                    (checked) =>
                      updateGrantBit(record as PermissionGrant, bit.value, Boolean(checked))
                  "
                >
                  {{ bit.label }}
                </a-checkbox>
              </a-space>
            </template>
            <template #filterdesc="{ record }">
              <a-input
                v-model="(record as PermissionGrant).filterdesc"
                size="small"
                placeholder="例如：仅本部门数据"
              />
            </template>
            <template #empty>该权限组暂无本应用目录授权草稿</template>
          </a-table>
        </a-tab-pane>

        <!-- Tab 3: Package Export / Import Draft -->
        <a-tab-pane key="packages" title="配置包导出/导入草稿">
          <div class="studio-grid-2">
            <a-card title="导出应用配置包 (.pkg.json)" :bordered="true">
              <p class="studio-muted">
                按应用隔离边界导出元数据候选切片、授权草稿与行级范围稳定键（格式：
                <code>sky-xhsoft-bos.pkg.v2</code>
                ）。
              </p>
              <a-alert v-if="exportError" type="error" style="margin-bottom: 10px">
                {{ exportError }}
              </a-alert>
              <a-button type="primary" :loading="exportingPkg" @click="exportPackage">
                导出 .pkg.json
              </a-button>
              <div v-if="exportedPackage" style="margin-top: 12px">
                <a-tag color="green">
                  {{ exportedPackage.format }} · r{{ exportedPackage.revision }} ·
                  {{ exportedPackage.permissions.length }} 条权限草稿
                </a-tag>
                <pre class="studio-code-pre" style="max-height: 220px">{{
                  JSON.stringify(exportedPackage, null, 2)
                }}</pre>
              </div>
            </a-card>

            <a-card title="跨环境配置包导入草稿" :bordered="true">
              <a-alert type="warning" style="margin-bottom: 12px">
                导入配置包
                <strong>仅写入元数据与权限草稿</strong>
                ，
                <strong>绝不会执行建表 DDL 或自动发布上线</strong>
                ；导入完成后请前往「变更与发布」执行只读预检与建表。
              </a-alert>
              <a-button type="primary" @click="openImportModal">打开导入草稿向导</a-button>
            </a-card>
          </div>
        </a-tab-pane>
      </a-tabs>
    </section>

    <!-- Create Form Modal -->
    <a-modal
      v-model:visible="createFormVisible"
      title="新建表单"
      :mask-closable="false"
      :ok-loading="creatingForm"
      unmount-on-close
      @ok="submitCreateForm"
    >
      <a-alert v-if="createFormError" type="error" style="margin-bottom: 12px">
        {{ createFormError }}
      </a-alert>
      <form class="studio-form" @submit.prevent="submitCreateForm">
        <div class="studio-field">
          <label class="studio-field-label">表单来源模式 (source_mode)</label>
          <a-select
            :model-value="createFormState.source_mode"
            aria-label="表单来源模式"
            @change="onSourceModeChange"
          >
            <a-option value="blank">空白新建 (blank)</a-option>
            <a-option value="copy">复制已有表单 (copy)</a-option>
            <a-option value="map_existing">映射已有物理表 (map_existing)</a-option>
            <a-option value="virtual">虚拟数据源 (virtual)</a-option>
          </a-select>
        </div>
        <div class="studio-field">
          <label class="studio-field-label required">物理表名 (name)</label>
          <a-input
            v-model="createFormState.name"
            placeholder="小写字母开头，业务应用须带表前缀，例如 crm_contract"
          />
        </div>
        <div class="studio-field">
          <label class="studio-field-label required">显示名称 (aliasname)</label>
          <a-input v-model="createFormState.aliasname" placeholder="例如：合同台账" />
        </div>
        <a-space size="large">
          <div class="studio-field">
            <label class="studio-field-label">树形结构 (is_tree)</label>
            <a-switch v-model="createFormState.is_tree" />
          </div>
          <div class="studio-field">
            <label class="studio-field-label">虚拟表 (is_virtual)</label>
            <a-switch v-model="createFormState.is_virtual" />
          </div>
        </a-space>
      </form>
      <span class="studio-muted" style="display: block; margin-top: 10px">
        提交后自动生成 9
        个标准列（id、sys_client_id、sys_org_id、name、ownerid、modifierid、creationdate、modifieddate、isactive）并递增修订号。
      </span>
    </a-modal>

    <!-- Effective Permission Simulator Drawer -->
    <a-drawer
      v-model:visible="simVisible"
      title="有效权限模拟器"
      :width="520"
      :footer="false"
      unmount-on-close
    >
      <form class="studio-form" @submit.prevent="runPermissionSimulation">
        <div class="studio-field">
          <label class="studio-field-label required">权限组 ID (group_id)</label>
          <a-input-number v-model="simForm.group_id" :min="1" style="width: 100%" />
        </div>
        <div class="studio-field">
          <label class="studio-field-label required">目标表单 (table)</label>
          <a-select
            v-model="simForm.table"
            allow-create
            allow-search
            placeholder="选择或输入物理表名，例如 crm_account"
            :options="formTableOptions"
          />
        </div>
        <div class="studio-field">
          <label class="studio-field-label">模拟模式 (use_draft)</label>
          <a-space>
            <a-switch v-model="simForm.use_draft" />
            <span class="studio-muted">
              {{
                simForm.use_draft ? '草稿态 (sys_groupperm_draft)' : '已发布运行态 (b_groupperm)'
              }}
            </span>
          </a-space>
        </div>
        <div>
          <a-button type="primary" :loading="simulating" @click="runPermissionSimulation">
            执行权限模拟
          </a-button>
        </div>
      </form>

      <a-alert v-if="simError" type="error" style="margin-top: 12px">{{ simError }}</a-alert>

      <div v-if="simResult" style="margin-top: 16px">
        <dl class="studio-kv-grid">
          <div class="studio-kv-item">
            <dt>目标表</dt>
            <dd>{{ simResult.table }}</dd>
          </div>
          <div class="studio-kv-item">
            <dt>权限组</dt>
            <dd>#{{ simResult.group_id }}</dd>
          </div>
          <div class="studio-kv-item">
            <dt>菜单可见性</dt>
            <dd>
              <a-tag :color="simResult.menu_visible ? 'green' : 'red'">
                {{ simResult.menu_visible ? '菜单可见' : '菜单隐藏' }}
              </a-tag>
            </dd>
          </div>
          <div class="studio-kv-item">
            <dt>总权限掩码</dt>
            <dd>{{ simResult.permission }}</dd>
          </div>
        </dl>

        <h4 style="margin: 12px 0 8px">操作能力矩阵</h4>
        <a-space wrap>
          <a-tag :color="simResult.capabilities.read ? 'green' : 'gray'">
            读 (Read): {{ simResult.capabilities.read ? '允许' : '禁止' }}
          </a-tag>
          <a-tag :color="simResult.capabilities.write ? 'green' : 'gray'">
            写 (Write): {{ simResult.capabilities.write ? '允许' : '禁止' }}
          </a-tag>
          <a-tag :color="simResult.capabilities.submit ? 'green' : 'gray'">
            提交 (Submit): {{ simResult.capabilities.submit ? '允许' : '禁止' }}
          </a-tag>
          <a-tag :color="simResult.capabilities.audit ? 'green' : 'gray'">
            反提交 (Audit): {{ simResult.capabilities.audit ? '允许' : '禁止' }}
          </a-tag>
          <a-tag :color="simResult.capabilities.export ? 'green' : 'gray'">
            导出 (Export): {{ simResult.capabilities.export ? '允许' : '禁止' }}
          </a-tag>
        </a-space>

        <h4 style="margin: 12px 0 6px">行级范围过滤 (sqlfilter)</h4>
        <p class="studio-muted" style="margin: 0 0 6px">
          描述：{{ simResult.filterdesc || '不限' }}
        </p>
        <pre class="studio-code-pre">{{ formatJsonValue(simResult.sqlfilter) }}</pre>
      </div>
    </a-drawer>

    <!-- Package Import Draft Modal -->
    <a-modal
      v-model:visible="importModalVisible"
      title="导入配置包到草稿"
      :width="640"
      :mask-closable="false"
      :footer="false"
      unmount-on-close
    >
      <a-alert type="warning" style="margin-bottom: 12px">
        重要提示：本向导仅将配置与授权映射写入草稿表，
        <strong>绝不执行建表 DDL，也绝不自动发布上线</strong>
        。
      </a-alert>

      <a-alert v-if="importError" type="error" style="margin-bottom: 12px">
        {{ importError }}
      </a-alert>

      <form class="studio-form" @submit.prevent="previewPackageImport">
        <div class="studio-field">
          <label class="studio-field-label">选择 .pkg.json 文件或直接粘贴 JSON</label>
          <input
            type="file"
            accept=".json,.pkg.json,application/json"
            @change="handlePackageFileSelect"
          />
        </div>
        <div class="studio-field">
          <label class="studio-field-label">配置包 JSON 内容</label>
          <a-textarea
            v-model="packageJsonText"
            :auto-size="{ minRows: 5, maxRows: 10 }"
            :placeholder="pkgPlaceholder"
          />
        </div>
        <a-space>
          <a-button :loading="previewingImport" @click="previewPackageImport">
            1. 预检导入冲突与组映射
          </a-button>
        </a-space>
      </form>

      <div v-if="importPreview" style="margin-top: 14px">
        <a-divider />
        <h4>2. 权限组映射 ({{ importPreview.app_key }})</h4>
        <p class="studio-muted" style="margin-bottom: 8px">
          冲突数：{{ importPreview.conflicts.length }}；需映射权限组：{{
            importPreview.group_mappings_required.length
          }}
        </p>
        <div
          v-for="groupKey in importPreview.group_mappings_required"
          :key="groupKey"
          class="studio-mapping-row"
        >
          <span>
            来源权限组
            <code>{{ groupKey }}</code>
            → 目标组 ID
          </span>
          <a-input-number v-model="groupMappings[groupKey]" :min="1" style="width: 150px" />
        </div>
        <div style="margin-top: 12px">
          <a-button type="primary" :loading="importingDraft" @click="confirmImportDraft">
            2. 确认导入草稿（不建表不发布）
          </a-button>
        </div>
      </div>

      <a-alert v-if="importResult" type="success" style="margin-top: 14px">
        已导入
        <strong>{{ importResult.imported_draft_permissions }}</strong>
        条权限草稿，下一步：
        <a-button type="text" size="small" @click="goToPublishFromImport">
          前往预检与发布 ({{ importResult.next_step }})
        </a-button>
      </a-alert>
    </a-modal>
  </section>
</template>

<style scoped>
.studio-steps-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 10px;
}

.studio-step-item {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 12px;
  border: 1px solid #eaedf3;
  border-radius: 6px;
  background: #fafbfd;
}

.studio-step-item.is-done {
  border-color: #cde9d6;
  background: #f6fcf8;
}

.step-index {
  width: 24px;
  height: 24px;
  flex-shrink: 0;
  border-radius: 50%;
  background: #edf3ff;
  color: #2766d8;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-weight: 700;
  font-size: 12px;
}

.studio-step-item.is-done .step-index {
  background: #e3f7e8;
  color: #009a29;
}

.step-body {
  flex: 1;
  min-width: 0;
}

.step-top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 6px;
}

.step-top strong {
  font-size: 13px;
}

.step-meta {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-top: 6px;
}

.step-meta small {
  font-size: 11px;
  color: #7d8a9d;
}

.studio-add-grant {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 12px;
}

.studio-mapping-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  padding: 6px 0;
}
</style>
