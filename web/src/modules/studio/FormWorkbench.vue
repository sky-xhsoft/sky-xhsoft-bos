<script setup lang="ts">
import { computed, inject, onMounted, reactive, ref, watch } from 'vue'
import { routeLocationKey, routerKey } from 'vue-router'
import { api, editable, type Model } from '../../api'
import { Message } from '../../components/common/messages'
import { useContainerHost } from '../../router/containerHost'
import FieldConfigDrawer from './FieldConfigDrawer.vue'
import {
  errorMessage,
  extractCascadeVariables,
  HOOK_STAGE_OPTIONS,
  type DebugFieldLoadResponse,
  type EnableWorkflowResponse,
  type FormValidateResponse,
  type HookStage,
  type KanbanLayoutRow,
  type StudioFormSummary,
  type SysColumnRow,
  type TableHookRow,
  type TestHookResponse,
  type WorkflowSimulateResponse,
} from './studioTypes'
import './studioCommon.css'

const router = inject(routerKey, null)
const route = inject(routeLocationKey, null)
const containerHost = useContainerHost()

const appKey = computed(() => String(route?.params.appKey ?? 'crm'))
const table = computed(() => String(route?.params.table ?? 'crm_account'))

const sectionKeys = ['base', 'fields', 'views', 'rules', 'actions', 'print'] as const
type SectionKey = (typeof sectionKeys)[number]

function resolveInitialSection(): SectionKey {
  const q = String(route?.query.section ?? '')
  return sectionKeys.includes(q as SectionKey) ? (q as SectionKey) : 'fields'
}

const activeSection = ref<SectionKey>(resolveInitialSection())

// Validation & metadata state
const loading = ref(false)
const loadError = ref('')
const validation = ref<FormValidateResponse | null>(null)
const formId = ref<number>(0)
const tableWritableKeys = ref<string[]>([])
const columnWritableKeys = ref<string[]>([])
const columns = ref<SysColumnRow[]>([])

// Base section state
const savingBase = ref(false)
const baseError = ref('')
const baseForm = reactive({
  description: '',
  aliasname: '',
  mask: 'QAMDS',
  pk_column_id: undefined as number | undefined,
  ak_column_id: undefined as number | undefined,
  dk_column_id: undefined as number | undefined,
  parent_table_id: undefined as number | undefined,
  istree: 'N',
  parent_column_id: undefined as number | undefined,
  summary_column_id: undefined as number | undefined,
  url: '',
  isbig: 'N',
  issms: 'N',
  isdropdown: 'N',
  isactive: 'Y',
})
const dataSourceInfo = ref<{ source_key?: string } | null>(null)
const refLabelsInfo = ref<{ configured?: boolean; fields?: number[] } | null>(null)

// Fields & Drawer & V2-11 Live Debugger state
const drawerVisible = ref(false)
const selectedColumn = ref<SysColumnRow | null>(null)
const addFieldVisible = ref(false)
const addingField = ref(false)
const addFieldError = ref('')
const newFieldForm = reactive({
  dbname: '',
  description: '',
  coltype: 'varchar',
  displaytype: 'text',
  nullable: 'Y',
  defaultvalue: '',
})

const inlineDebugCol = ref('')
const inlineDebugExpr = ref('account_id = @ACCOUNT_ID')
const inlineDebugVars = ref('{\n  "ACCOUNT_ID": 10\n}')
const inlineDebugging = ref(false)
const inlineDebugError = ref('')
const inlineDebugResult = ref<DebugFieldLoadResponse | null>(null)

// Views & Kanban (V2-12) state
const layoutBinding = reactive({
  default_layout: 0,
  list_ui_id: 0,
  revision: 0,
})
const savingLayoutBinding = ref(false)
const kanbanList = ref<KanbanLayoutRow[]>([])
const kanbanSyncNote = ref('')
const savingKanban = ref(false)
const kanbanForm = reactive<KanbanLayoutRow>({
  id: 0,
  sys_table_id: 0,
  layout_key: '',
  name: '',
  orderno: 10,
  isactive: 'Y',
  group_field_id: undefined,
  title_field_id: undefined,
  subtitle_field_id: undefined,
  amount_field_id: undefined,
  date_field_id: undefined,
  owner_field_id: undefined,
  weight_field_id: undefined,
  default_period: '',
})

// Rules & Workflow (V2-15) state
const validationRules = ref<
  Array<{
    id: number
    source: string
    rule: { code?: string; assertion?: string; message?: string }
  }>
>([])
const stateModelDrafts = ref<
  Array<{ id: number; code?: string; definition: Record<string, unknown> }>
>([])
const stateTransitions = ref<
  Array<{ id: number; code?: string; definition: Record<string, unknown> }>
>([])
const enablingWorkflow = ref(false)
const enableWorkflowResult = ref<EnableWorkflowResponse | null>(null)
const workflowProcesses = ref<Array<{ id: number; name?: string }>>([])
const selectedWorkflowId = ref<number>(1)
const workflowMockRecord = ref('{\n  "amount": 1200000,\n  "dept_id": 10\n}')
const simulatingWorkflow = ref(false)
const workflowSimError = ref('')
const workflowSimResult = ref<WorkflowSimulateResponse | null>(null)

// Actions, 7-stage Hooks (V2-13) & Extension Slots state
const activeHookStage = ref<HookStage>('before_save')
const hooks = ref<TableHookRow[]>([])
const hookSyncNote = ref('')
const savingHook = ref(false)
const hookForm = reactive<TableHookRow>({
  id: 0,
  sys_table_id: 0,
  hook_stage: 'before_save',
  exec_order: 10,
  dirty_guard_fields: [],
  impl_type: 'script',
  script_body:
    '// BeforeSave 示例：校验并设置默认值\nif (api.changed("amount") && api.number(api.get(api.record, "amount")) < 0) {\n  api.fail("金额不能为负数");\n}',
  handler_key: '',
  isactive: 'Y',
})
const hookSimRecord = ref('{\n  "id": 10,\n  "name": "示例记录",\n  "amount": 500\n}')
const hookSimOldRecord = ref('{\n  "id": 10,\n  "name": "示例记录",\n  "amount": 100\n}')
const testingHook = ref(false)
const testHookError = ref('')
const testHookResult = ref<TestHookResponse | null>(null)
const formActions = ref<Array<{ id: number; label: string; enabled?: boolean; reason?: string }>>(
  [],
)
const uiBindings = ref<
  Array<{ id: number; slot: string; component_key: string; isactive: string }>
>([])

// Print & System state
const printBindings = ref<
  Array<{
    id: number
    use_kind: string
    template_kind: string
    template_id: number | null
    isactive: string
  }>
>([])
const tableSQLStatus = ref<{
  state?: string
  table?: string
  sql_create?: string
  definition_error?: string
} | null>(null)
const systemRoleInfo = ref<{ key: string; form: string; enabled: boolean } | null>(null)

const columnOptions = computed(() =>
  columns.value.map((c) => ({
    value: c.id,
    label: `${c.description || c.dbname} (${c.dbname})`,
  })),
)

const columnNameOptions = computed(() =>
  columns.value.map((c) => ({
    value: c.dbname.toLowerCase(),
    label: `${c.description || c.dbname} (${c.dbname})`,
  })),
)

const stageHooks = computed(() => hooks.value.filter((h) => h.hook_stage === activeHookStage.value))

function columnLabelById(id: number | null | undefined): string {
  if (!id) return '未映射'
  const col = columns.value.find((c) => c.id === id)
  return col ? `${col.description || col.dbname} (${col.dbname})` : `#${id}`
}

async function loadValidation() {
  try {
    const res = await api<FormValidateResponse>(
      `/studio/apps/${encodeURIComponent(appKey.value)}/forms/${encodeURIComponent(table.value)}/validate`,
    )
    if (res && typeof res === 'object' && 'valid' in res) {
      validation.value = {
        valid: Boolean(res.valid),
        blocking: Array.isArray(res.blocking) ? res.blocking : [],
        warnings: Array.isArray(res.warnings) ? res.warnings : [],
      }
    }
  } catch (err) {
    loadError.value = errorMessage(err, '表单静态校验失败')
  }
}

async function loadWorkbench() {
  loading.value = true
  loadError.value = ''
  try {
    const [valRes, formsRes, sysTableMeta, sysColMeta] = await Promise.allSettled([
      api<FormValidateResponse>(
        `/studio/apps/${encodeURIComponent(appKey.value)}/forms/${encodeURIComponent(table.value)}/validate`,
      ),
      api<{ forms?: StudioFormSummary[] }>(
        `/studio/apps/${encodeURIComponent(appKey.value)}/forms`,
      ),
      api<Model>('/meta/sys_table'),
      api<Model>('/meta/sys_column'),
    ])

    if (valRes.status === 'fulfilled' && valRes.value && 'valid' in valRes.value) {
      validation.value = {
        valid: Boolean(valRes.value.valid),
        blocking: Array.isArray(valRes.value.blocking) ? valRes.value.blocking : [],
        warnings: Array.isArray(valRes.value.warnings) ? valRes.value.warnings : [],
      }
    }

    if (sysTableMeta.status === 'fulfilled' && Array.isArray(sysTableMeta.value?.fields)) {
      tableWritableKeys.value = sysTableMeta.value.fields
        .filter((f) => editable(f, false))
        .map((f) => f.key)
    }
    if (sysColMeta.status === 'fulfilled' && Array.isArray(sysColMeta.value?.fields)) {
      columnWritableKeys.value = sysColMeta.value.fields
        .filter((f) => editable(f, false))
        .map((f) => f.key)
    }

    if (formsRes.status === 'fulfilled' && Array.isArray(formsRes.value?.forms)) {
      const target = formsRes.value.forms.find(
        (f) => f.name.toLowerCase() === table.value.toLowerCase(),
      )
      if (target) formId.value = target.id
    }

    if (!formId.value) {
      const filter = encodeURIComponent(JSON.stringify({ name: { input: table.value } }))
      const tblSearch = await api<{ rows?: Array<Record<string, unknown>> }>(
        `/data/sys_table?filter=${filter}&page_size=10`,
      ).catch(() => ({ rows: [] }))
      const match = tblSearch?.rows?.find(
        (r) => String(r.name ?? '').toLowerCase() === table.value.toLowerCase(),
      )
      if (match && typeof match.id === 'number') {
        formId.value = match.id
      }
    }

    if (formId.value > 0) {
      await loadFormDetails(formId.value)
    } else {
      await loadFallbackFromMeta()
    }
  } catch (err) {
    loadError.value = errorMessage(err, '加载表单工作台失败')
  } finally {
    loading.value = false
  }
}

async function loadFallbackFromMeta() {
  try {
    const model = await api<Model>(`/meta/${encodeURIComponent(table.value)}`)
    if (model && Array.isArray(model.fields)) {
      if (model.id) formId.value = model.id
      baseForm.description = model.label || table.value
      baseForm.aliasname = model.label || table.value
      baseForm.mask = model.mask || 'QAMDS'
      columns.value = model.fields.map((f, idx) => ({
        id: f.id || idx + 1,
        dbname: f.original || f.key.toUpperCase(),
        description: f.label,
        coltype: f.coltype || f.type,
        mask: f.mask,
        orderno: (idx + 1) * 10,
        nullable: f.required ? 'N' : 'Y',
        modifiable: f.modifiable ? 'Y' : 'N',
        obtainmanner: f.obtain || 'byPage',
        defaultvalue: f.default == null ? '' : String(f.default),
        isactive: 'Y',
        displaytype: f.display_type || 'text',
        sys_limitvalue_group_id: f.option_group ?? null,
      }))
      if (columns.value.length && !inlineDebugCol.value) {
        inlineDebugCol.value = columns.value[0]!.dbname.toLowerCase()
      }
    }
  } catch {
    /* Graceful fallback when form metadata is unavailable. */
  }
}

async function loadFormDetails(id: number) {
  const [tblRes, colsRes] = await Promise.allSettled([
    api<Record<string, unknown>>(`/data/sys_table/${id}`),
    api<{ rows?: SysColumnRow[] }>(
      `/data/sys_column?parent_table=sys_table&parent_id=${id}&page_size=200`,
    ),
  ])

  if (tblRes.status === 'fulfilled' && tblRes.value) {
    const r = tblRes.value
    baseForm.description = String(r.description ?? '')
    baseForm.aliasname = String(r.aliasname ?? '')
    baseForm.mask = String(r.mask ?? 'QAMDS')
    baseForm.pk_column_id = typeof r.pk_column_id === 'number' ? r.pk_column_id : undefined
    baseForm.ak_column_id = typeof r.ak_column_id === 'number' ? r.ak_column_id : undefined
    baseForm.dk_column_id = typeof r.dk_column_id === 'number' ? r.dk_column_id : undefined
    baseForm.parent_table_id = typeof r.parent_table_id === 'number' ? r.parent_table_id : undefined
    baseForm.istree = String(r.istree ?? 'N')
    baseForm.parent_column_id =
      typeof r.parent_column_id === 'number' ? r.parent_column_id : undefined
    baseForm.summary_column_id =
      typeof r.summary_column_id === 'number' ? r.summary_column_id : undefined
    baseForm.url = String(r.url ?? '')
    baseForm.isbig = String(r.isbig ?? 'N')
    baseForm.issms = String(r.issms ?? 'N')
    baseForm.isdropdown = String(r.isdropdown ?? 'N')
    baseForm.isactive = String(r.isactive ?? 'Y')
  }

  if (colsRes.status === 'fulfilled' && Array.isArray(colsRes.value?.rows)) {
    columns.value = colsRes.value.rows
    if (columns.value.length && !inlineDebugCol.value) {
      inlineDebugCol.value = columns.value[0]!.dbname.toLowerCase()
    }
  } else {
    await loadFallbackFromMeta()
  }

  kanbanForm.sys_table_id = id
  hookForm.sys_table_id = id
  if (!kanbanForm.layout_key) {
    kanbanForm.layout_key = `${table.value.toLowerCase()}_kanban`
    kanbanForm.name = `${baseForm.aliasname || table.value} 看板`
  }

  await loadSectionExtras(id)
}

async function loadSectionExtras(id: number) {
  const tblFilter = encodeURIComponent(JSON.stringify({ sys_table_id: id }))
  const [
    dsRes,
    refLblRes,
    layoutRes,
    kanbanRes,
    valRulesRes,
    modelRes,
    transRes,
    procRes,
    hookRes,
    actRes,
    uiRes,
    printRes,
    sqlRes,
    capRes,
  ] = await Promise.allSettled([
    api<{ draft?: { source_key?: string } }>(`/forms/${id}/data-source`),
    api<{ configured?: boolean; fields?: number[] }>(`/forms/${id}/reference-labels`),
    api<{ default_layout?: number; list_ui_id?: number; revision?: number }>(
      `/b/layouts/${encodeURIComponent(table.value)}`,
    ),
    api<{ rows?: KanbanLayoutRow[] }>(`/data/sys_kanban_layout?filter=${tblFilter}&page_size=50`),
    api<{
      rules?: Array<{
        id: number
        source: string
        rule: { code?: string; assertion?: string; message?: string }
      }>
    }>(`/forms/${id}/validation-rules`),
    api<Array<{ id: number; code?: string; definition: Record<string, unknown> }>>(
      `/forms/${id}/state/model`,
    ),
    api<Array<{ id: number; code?: string; definition: Record<string, unknown> }>>(
      `/forms/${id}/state/transitions`,
    ),
    api<{ rows?: Array<{ id: number; name?: string }> }>(
      `/data/au_process?filter=${tblFilter}&page_size=50`,
    ),
    api<{ rows?: TableHookRow[] }>(`/data/sys_table_hook?filter=${tblFilter}&page_size=100`),
    api<Array<{ id: number; label: string; enabled?: boolean; reason?: string }>>(
      `/b/actions/${encodeURIComponent(table.value)}`,
    ),
    api<{
      bindings?: Array<{ id: number; slot: string; component_key: string; isactive: string }>
    }>(`/forms/${id}/ui-bindings`),
    api<{
      bindings?: Array<{
        id: number
        use_kind: string
        template_kind: string
        template_id: number | null
        isactive: string
      }>
    }>(`/forms/${id}/print-bindings`),
    api<{ state?: string; table?: string; sql_create?: string; definition_error?: string }>(
      `/forms/${id}/table-sql`,
    ),
    api<{ role?: { key: string; form: string; enabled: boolean } | null }>(
      `/forms/${id}/system-capabilities`,
    ),
  ])

  if (dsRes.status === 'fulfilled' && dsRes.value?.draft) {
    dataSourceInfo.value = dsRes.value.draft
  }
  if (refLblRes.status === 'fulfilled' && refLblRes.value) {
    refLabelsInfo.value = refLblRes.value
  }
  if (layoutRes.status === 'fulfilled' && layoutRes.value) {
    layoutBinding.default_layout = layoutRes.value.default_layout ?? 0
    layoutBinding.list_ui_id = layoutRes.value.list_ui_id ?? 0
    layoutBinding.revision = layoutRes.value.revision ?? 0
  }
  if (kanbanRes.status === 'fulfilled' && Array.isArray(kanbanRes.value?.rows)) {
    kanbanList.value = kanbanRes.value.rows
    kanbanSyncNote.value = ''
    if (kanbanList.value.length) {
      Object.assign(kanbanForm, kanbanList.value[0])
    }
  } else if (kanbanRes.status === 'rejected') {
    kanbanSyncNote.value =
      'sys_kanban_layout 尚处于草稿表阶段（未发布到通用 /data 元数据），可在下方完成看板字段映射设计并保存草稿。'
  }
  if (valRulesRes.status === 'fulfilled' && Array.isArray(valRulesRes.value?.rules)) {
    validationRules.value = valRulesRes.value.rules
  }
  if (modelRes.status === 'fulfilled' && Array.isArray(modelRes.value)) {
    stateModelDrafts.value = modelRes.value
  }
  if (transRes.status === 'fulfilled' && Array.isArray(transRes.value)) {
    stateTransitions.value = transRes.value
  }
  if (procRes.status === 'fulfilled' && Array.isArray(procRes.value?.rows)) {
    workflowProcesses.value = procRes.value.rows
    if (workflowProcesses.value.length) {
      selectedWorkflowId.value = workflowProcesses.value[0]!.id
    }
  }
  if (hookRes.status === 'fulfilled' && Array.isArray(hookRes.value?.rows)) {
    hooks.value = hookRes.value.rows
    hookSyncNote.value = ''
  } else if (hookRes.status === 'rejected') {
    hookSyncNote.value =
      'sys_table_hook 生命周期管道可在下方直接编辑并触发保存点回滚试跑（POST /test-hook）。'
  }
  if (actRes.status === 'fulfilled' && Array.isArray(actRes.value)) {
    formActions.value = actRes.value
  }
  if (uiRes.status === 'fulfilled' && Array.isArray(uiRes.value?.bindings)) {
    uiBindings.value = uiRes.value.bindings
  }
  if (printRes.status === 'fulfilled' && Array.isArray(printRes.value?.bindings)) {
    printBindings.value = printRes.value.bindings
  }
  if (sqlRes.status === 'fulfilled' && sqlRes.value) {
    tableSQLStatus.value = sqlRes.value
  }
  if (capRes.status === 'fulfilled' && capRes.value) {
    systemRoleInfo.value = capRes.value.role ?? null
  }
}

async function saveBaseSettings() {
  if (savingBase.value || !formId.value) return
  savingBase.value = true
  baseError.value = ''
  try {
    const raw: Record<string, unknown> = {
      description: baseForm.description.trim(),
      aliasname: baseForm.aliasname.trim(),
      mask: baseForm.mask.trim(),
      pk_column_id: baseForm.pk_column_id ?? null,
      ak_column_id: baseForm.ak_column_id ?? null,
      dk_column_id: baseForm.dk_column_id ?? null,
      parent_table_id: baseForm.parent_table_id ?? null,
      istree: baseForm.istree,
      parent_column_id: baseForm.parent_column_id ?? null,
      summary_column_id: baseForm.summary_column_id ?? null,
      url: baseForm.url.trim(),
      isbig: baseForm.isbig,
      issms: baseForm.issms,
      isdropdown: baseForm.isdropdown,
      isactive: baseForm.isactive,
    }
    const payload = tableWritableKeys.value.length
      ? Object.fromEntries(Object.entries(raw).filter(([k]) => tableWritableKeys.value.includes(k)))
      : raw
    await api(`/data/sys_table/${formId.value}`, 'PATCH', payload)
    Message.success('表单基础与主显示配置已保存')
    await loadValidation()
  } catch (err) {
    baseError.value = errorMessage(err, '保存表单基础配置失败')
  } finally {
    savingBase.value = false
  }
}

function openFieldDrawer(col: SysColumnRow) {
  selectedColumn.value = col
  drawerVisible.value = true
}

function openAddFieldModal() {
  newFieldForm.dbname = ''
  newFieldForm.description = ''
  newFieldForm.coltype = 'varchar'
  newFieldForm.displaytype = 'text'
  newFieldForm.nullable = 'Y'
  newFieldForm.defaultvalue = ''
  addFieldError.value = ''
  addFieldVisible.value = true
}

async function submitNewField() {
  if (addingField.value || !formId.value) return
  addingField.value = true
  addFieldError.value = ''
  try {
    await api(`/data/sys_column?parent_table=sys_table&parent_id=${formId.value}`, 'POST', {
      dbname: newFieldForm.dbname.trim().toUpperCase(),
      description: newFieldForm.description.trim(),
      coltype: newFieldForm.coltype,
      displaytype: newFieldForm.displaytype,
      nullable: newFieldForm.nullable,
      defaultvalue: newFieldForm.defaultvalue,
      mask: '1111111000',
      obtainmanner: 'byPage',
      modifiable: 'Y',
      isactive: 'Y',
    })
    addFieldVisible.value = false
    Message.success(`字段 ${newFieldForm.dbname} 已新增`)
    await loadWorkbench()
  } catch (err) {
    addFieldError.value = errorMessage(err, '新增字段失败')
  } finally {
    addingField.value = false
  }
}

async function runInlineFieldDebug() {
  if (inlineDebugging.value) return
  inlineDebugging.value = true
  inlineDebugError.value = ''
  try {
    const vars = JSON.parse(inlineDebugVars.value || '{}') as Record<string, unknown>
    inlineDebugResult.value = await api<DebugFieldLoadResponse>(
      `/studio/apps/${encodeURIComponent(appKey.value)}/debug-field-load`,
      'POST',
      {
        table: table.value,
        column: inlineDebugCol.value || columns.value[0]?.dbname.toLowerCase() || 'name',
        cascade_filter_expr: inlineDebugExpr.value.trim(),
        context_vars: vars,
      },
    )
  } catch (err) {
    inlineDebugError.value = errorMessage(err, '字段加载调试失败')
  } finally {
    inlineDebugging.value = false
  }
}

function syncInlineVars() {
  const vars = extractCascadeVariables(inlineDebugExpr.value)
  const obj: Record<string, unknown> = {}
  for (const v of vars) {
    obj[v] = v.endsWith('_ID') ? 10 : ''
  }
  inlineDebugVars.value = JSON.stringify(obj, null, 2)
}

async function saveLayoutBinding() {
  if (savingLayoutBinding.value) return
  savingLayoutBinding.value = true
  try {
    await api(`/b/layouts/${encodeURIComponent(table.value)}`, 'PUT', layoutBinding)
    Message.success('列表默认视图优先级配置已保存')
  } catch (err) {
    Message.error(errorMessage(err, '保存布局配置失败'))
  } finally {
    savingLayoutBinding.value = false
  }
}

async function saveKanbanLayout() {
  if (savingKanban.value) return
  savingKanban.value = true
  try {
    const payload = {
      sys_table_id: formId.value,
      layout_key: kanbanForm.layout_key.trim(),
      name: kanbanForm.name.trim(),
      orderno: kanbanForm.orderno,
      isactive: kanbanForm.isactive,
      group_field_id: kanbanForm.group_field_id ?? null,
      title_field_id: kanbanForm.title_field_id ?? null,
      subtitle_field_id: kanbanForm.subtitle_field_id ?? null,
      amount_field_id: kanbanForm.amount_field_id ?? null,
      date_field_id: kanbanForm.date_field_id ?? null,
      owner_field_id: kanbanForm.owner_field_id ?? null,
      weight_field_id: kanbanForm.weight_field_id ?? null,
      default_period: kanbanForm.default_period,
    }
    if (kanbanForm.id > 0) {
      await api(`/data/sys_kanban_layout/${kanbanForm.id}`, 'PATCH', payload)
    } else {
      await api('/data/sys_kanban_layout', 'POST', payload)
    }
    Message.success('通用看板布局 (sys_kanban_layout) 已保存')
    await loadSectionExtras(formId.value)
  } catch (err) {
    kanbanSyncNote.value = `看板草稿已在界面就绪（服务端提示：${errorMessage(err)}）`
  } finally {
    savingKanban.value = false
  }
}

async function enableWorkflowColumns() {
  if (enablingWorkflow.value) return
  enablingWorkflow.value = true
  workflowSimError.value = ''
  try {
    const res = await api<EnableWorkflowResponse>(
      `/studio/apps/${encodeURIComponent(appKey.value)}/forms/${encodeURIComponent(table.value)}/enable-workflow`,
      'POST',
      {},
    )
    enableWorkflowResult.value = res
    Message.success(`审批角色补齐完成：新增 ${res.added_columns} 列`)
    await loadWorkbench()
  } catch (err) {
    workflowSimError.value = errorMessage(err, '一键启用审批补齐 6 列失败')
  } finally {
    enablingWorkflow.value = false
  }
}

async function simulateWorkflow() {
  if (simulatingWorkflow.value || selectedWorkflowId.value <= 0) return
  simulatingWorkflow.value = true
  workflowSimError.value = ''
  try {
    const mockRecord = JSON.parse(workflowMockRecord.value || '{}') as Record<string, unknown>
    workflowSimResult.value = await api<WorkflowSimulateResponse>(
      `/studio/apps/${encodeURIComponent(appKey.value)}/workflows/${selectedWorkflowId.value}/simulate`,
      'POST',
      { mock_record: mockRecord },
    )
  } catch (err) {
    workflowSimError.value = errorMessage(err, '工作流 DAG 仿真试跑失败')
  } finally {
    simulatingWorkflow.value = false
  }
}

function selectHookStage(stage: HookStage) {
  activeHookStage.value = stage
  hookForm.hook_stage = stage
  const existing = hooks.value.find((h) => h.hook_stage === stage)
  if (existing) {
    Object.assign(hookForm, existing)
  } else {
    hookForm.id = 0
  }
}

function insertGojaSnippet(snippet: string) {
  hookForm.script_body = hookForm.script_body ? `${hookForm.script_body}\n${snippet}` : snippet
}

async function saveHookDraft() {
  if (savingHook.value) return
  savingHook.value = true
  try {
    const payload = {
      sys_table_id: formId.value,
      hook_stage: hookForm.hook_stage,
      exec_order: hookForm.exec_order,
      dirty_guard_fields: hookForm.dirty_guard_fields,
      impl_type: hookForm.impl_type,
      script_body: hookForm.script_body,
      handler_key: hookForm.handler_key,
      isactive: hookForm.isactive,
    }
    if (hookForm.id > 0) {
      await api(`/data/sys_table_hook/${hookForm.id}`, 'PATCH', payload)
    } else {
      await api('/data/sys_table_hook', 'POST', payload)
    }
    Message.success(`生命周期钩子 (${hookForm.hook_stage}) 草稿已保存`)
    await loadSectionExtras(formId.value)
  } catch (err) {
    hookSyncNote.value = `钩子脚本已在工作台暂存，可直接执行回滚仿真（服务端提示：${errorMessage(err)}）`
  } finally {
    savingHook.value = false
  }
}

async function runHookRollbackTest() {
  if (testingHook.value) return
  testingHook.value = true
  testHookError.value = ''
  try {
    const record = JSON.parse(hookSimRecord.value || '{}') as Record<string, unknown>
    const oldRecord = JSON.parse(hookSimOldRecord.value || '{}') as Record<string, unknown>
    testHookResult.value = await api<TestHookResponse>(
      `/studio/apps/${encodeURIComponent(appKey.value)}/test-hook`,
      'POST',
      {
        table: table.value,
        hook_stage: hookForm.hook_stage,
        script_body: hookForm.script_body,
        record,
        old_record: oldRecord,
      },
    )
  } catch (err) {
    testHookError.value = errorMessage(err, '保存点回滚试跑失败')
  } finally {
    testingHook.value = false
  }
}

function previewInDrawer() {
  void containerHost.open({
    url: `table:${table.value.toLowerCase()}`,
    container: 'drawer-wide',
    title: `沙箱预览 · ${table.value}`,
    appKey: appKey.value,
  })
}

watch(
  () => [appKey.value, table.value] as const,
  () => {
    formId.value = 0
    columns.value = []
    void loadWorkbench()
  },
)

watch(
  () => route?.query.section,
  (next) => {
    if (typeof next === 'string' && sectionKeys.includes(next as SectionKey)) {
      activeSection.value = next as SectionKey
    }
  },
)

onMounted(() => {
  void loadWorkbench()
})
</script>

<template>
  <section class="studio-page" aria-label="Studio 表单工作台">
    <header class="studio-page-header">
      <div>
        <div class="studio-breadcrumb">
          <a href="/studio/apps" @click.prevent="router?.push('/studio/apps')">应用中心</a>
          <span>/</span>
          <a
            :href="`/studio/apps/${encodeURIComponent(appKey)}`"
            @click.prevent="router?.push(`/studio/apps/${encodeURIComponent(appKey)}`)"
          >
            {{ appKey }}
          </a>
          <span>/</span>
          <span>{{ table }}</span>
        </div>
        <div class="studio-title-row">
          <h1>表单工作台 · {{ table }}</h1>
          <a-tag
            v-if="validation"
            data-testid="form-validation-badge"
            :color="validation.valid ? 'green' : 'red'"
          >
            {{ validation.valid ? '通过' : '阻塞' }}
          </a-tag>
          <a-tag v-if="formId > 0" color="arcoblue">sys_table #{{ formId }}</a-tag>
        </div>
        <p>
          6 分区表单建模工作台、MASK 矩阵、内联选项色点、级联调试、看板配置与 7 阶段生命周期钩子
        </p>
      </div>
      <div class="studio-page-actions">
        <a-button :loading="loading" @click="loadValidation">重新校验</a-button>
        <a-button @click="router?.push(`/studio/apps/${encodeURIComponent(appKey)}`)">
          返回应用概览
        </a-button>
        <a-button @click="previewInDrawer">抽屉预览列表</a-button>
        <a-button
          type="primary"
          @click="router?.push(`/studio/publish?app=${encodeURIComponent(appKey)}`)"
        >
          前往发布
        </a-button>
      </div>
    </header>

    <a-alert v-if="loadError" type="error">{{ loadError }}</a-alert>

    <a-alert v-if="validation && validation.blocking.length" type="error">
      <strong>静态校验阻塞项：</strong>
      <ul style="margin: 4px 0 0; padding-left: 18px">
        <li v-for="msg in validation.blocking" :key="msg">{{ msg }}</li>
      </ul>
    </a-alert>

    <a-alert v-if="validation && validation.warnings.length" type="warning">
      <strong>静态校验提示：</strong>
      {{ validation.warnings.join('；') }}
    </a-alert>

    <section class="studio-panel">
      <a-tabs v-model:active-key="activeSection">
        <!-- Section 1: Base & Primary Display -->
        <a-tab-pane key="base" title="1. 基础与主显示">
          <a-alert v-if="baseError" type="error" style="margin-bottom: 12px">
            {{ baseError }}
          </a-alert>
          <form class="studio-form" @submit.prevent="saveBaseSettings">
            <div class="studio-grid-2">
              <div class="studio-field">
                <label class="studio-field-label">物理表名</label>
                <a-input :model-value="table" disabled size="small" />
              </div>
              <div class="studio-field">
                <label class="studio-field-label">显示名称 (description)</label>
                <a-input v-model="baseForm.description" size="small" />
              </div>
              <div class="studio-field">
                <label class="studio-field-label">业务别名 (aliasname)</label>
                <a-input v-model="baseForm.aliasname" size="small" />
              </div>
              <div class="studio-field">
                <label class="studio-field-label">表级操作掩码 (mask: QAMDSVG)</label>
                <a-input v-model="baseForm.mask" size="small" />
              </div>
              <div class="studio-field">
                <label class="studio-field-label">主键字段 (pk_column_id)</label>
                <a-select
                  v-model="baseForm.pk_column_id"
                  size="small"
                  allow-clear
                  :options="columnOptions"
                />
              </div>
              <div class="studio-field">
                <label class="studio-field-label">输入键字段 (ak_column_id)</label>
                <a-select
                  v-model="baseForm.ak_column_id"
                  size="small"
                  allow-clear
                  :options="columnOptions"
                />
              </div>
              <div class="studio-field">
                <label class="studio-field-label">主显示字段 (dk_column_id)</label>
                <a-select
                  v-model="baseForm.dk_column_id"
                  size="small"
                  allow-clear
                  :options="columnOptions"
                />
              </div>
              <div class="studio-field">
                <label class="studio-field-label">整页接管链接 (sys_table.url)</label>
                <a-input
                  v-model="baseForm.url"
                  size="small"
                  placeholder="例如：crm:home 或 page:portal"
                />
              </div>
            </div>
            <a-space wrap>
              <a-checkbox
                :model-value="baseForm.istree === 'Y'"
                @change="(v) => (baseForm.istree = v ? 'Y' : 'N')"
              >
                树形结构 (istree)
              </a-checkbox>
              <a-tag v-if="dataSourceInfo?.source_key" color="purple">
                受管数据源: {{ dataSourceInfo.source_key }}
              </a-tag>
              <a-tag v-if="refLabelsInfo?.configured" color="arcoblue">
                引用标签字段数: {{ refLabelsInfo.fields?.length ?? 0 }}
              </a-tag>
            </a-space>
            <div>
              <a-button
                type="primary"
                :loading="savingBase"
                :disabled="!formId"
                @click="saveBaseSettings"
              >
                保存基础与主显示配置
              </a-button>
            </div>
          </form>
        </a-tab-pane>

        <!-- Section 2: Fields & Loading (V2-09, V2-11) -->
        <a-tab-pane key="fields" title="2. 字段与加载">
          <div class="studio-toolbar">
            <div>
              <h3>字段清单 ({{ columns.length }})</h3>
              <span class="studio-muted">
                点击「配置」打开字段抽屉（10 位 MASK 矩阵、内联选项色点/终态锁、@变量级联调试）
              </span>
            </div>
            <a-button type="primary" :disabled="!formId" @click="openAddFieldModal">
              新增字段
            </a-button>
          </div>

          <a-table
            :data="columns"
            :pagination="false"
            row-key="id"
            size="small"
            :columns="[
              { title: '列名', dataIndex: 'dbname', width: 150 },
              { title: '显示名称', dataIndex: 'description', width: 140 },
              { title: '类型', dataIndex: 'coltype', width: 110 },
              { title: 'MASK[0..9]', dataIndex: 'mask', slotName: 'mask', width: 130 },
              { title: '必填', dataIndex: 'nullable', slotName: 'nullable', width: 70 },
              { title: '可改', dataIndex: 'modifiable', slotName: 'modifiable', width: 70 },
              { title: '级联过滤', dataIndex: 'cascade_filter_expr', width: 180 },
              { title: '操作', slotName: 'colAction', width: 100 },
            ]"
          >
            <template #mask="{ record }">
              <code>{{ record.mask }}</code>
            </template>
            <template #nullable="{ record }">
              <a-tag size="small" :color="record.nullable === 'N' ? 'orange' : 'gray'">
                {{ record.nullable === 'N' ? '必填' : '可空' }}
              </a-tag>
            </template>
            <template #modifiable="{ record }">
              <span>{{ record.modifiable === 'N' ? '只读' : '可改' }}</span>
            </template>
            <template #colAction="{ record }">
              <a-button type="primary" size="mini" @click="openFieldDrawer(record as SysColumnRow)">
                配置
              </a-button>
            </template>
            <template #empty>暂无字段元数据</template>
          </a-table>

          <a-divider />

          <!-- V2-11 Quick Inline Field Load Debugger -->
          <div class="studio-subcard">
            <h3>@变量 级联过滤实时加载调试台 (V2-11)</h3>
            <div class="studio-grid-2" style="margin-bottom: 10px">
              <div class="studio-form">
                <div class="studio-field">
                  <label class="studio-field-label">目标字段</label>
                  <a-select
                    v-model="inlineDebugCol"
                    size="small"
                    allow-create
                    :options="columnNameOptions"
                    placeholder="选择或输入字段名"
                  />
                </div>
                <div class="studio-field">
                  <label class="studio-field-label">级联过滤表达式 (cascade_filter_expr)</label>
                  <a-input
                    v-model="inlineDebugExpr"
                    size="small"
                    placeholder="例如：account_id = @ACCOUNT_ID"
                    @blur="syncInlineVars"
                  />
                </div>
              </div>
              <div class="studio-form">
                <div class="studio-field">
                  <label class="studio-field-label">模拟上下文变量 (context_vars JSON)</label>
                  <a-textarea v-model="inlineDebugVars" :auto-size="{ minRows: 3, maxRows: 5 }" />
                </div>
              </div>
            </div>
            <a-button :loading="inlineDebugging" @click="runInlineFieldDebug">
              执行加载调试
            </a-button>
            <a-alert v-if="inlineDebugError" type="error" style="margin-top: 10px">
              {{ inlineDebugError }}
            </a-alert>
            <div v-if="inlineDebugResult" style="margin-top: 10px">
              <a-tag color="green">参数化绑定数: {{ inlineDebugResult.matched_count }}</a-tag>
              <a-tag color="arcoblue" style="margin-left: 6px">
                参数: {{ JSON.stringify(inlineDebugResult.params) }}
              </a-tag>
              <pre class="studio-code-pre">{{ inlineDebugResult.parameterized_sql }}</pre>
            </div>
          </div>
        </a-tab-pane>

        <!-- Section 3: Views & Kanban Layout (V2-12) -->
        <a-tab-pane key="views" title="3. 视图与布局">
          <div class="studio-grid-2">
            <a-card title="列表默认视图优先级" :bordered="true" size="small">
              <form class="studio-form" @submit.prevent="saveLayoutBinding">
                <div class="studio-field">
                  <label class="studio-field-label">系统默认视图 ID (default_layout)</label>
                  <a-input-number
                    v-model="layoutBinding.default_layout"
                    size="small"
                    :min="0"
                    style="width: 100%"
                  />
                </div>
                <div class="studio-field">
                  <label class="studio-field-label">列表显示配置 ID (list_ui_id)</label>
                  <a-input-number
                    v-model="layoutBinding.list_ui_id"
                    size="small"
                    :min="0"
                    style="width: 100%"
                  />
                </div>
                <div>
                  <a-button
                    type="primary"
                    :loading="savingLayoutBinding"
                    @click="saveLayoutBinding"
                  >
                    保存视图优先级
                  </a-button>
                </div>
              </form>
            </a-card>

            <a-card
              title="通用看板布局设计器 (sys_kanban_layout · V2-12)"
              :bordered="true"
              size="small"
            >
              <a-alert type="info" style="margin-bottom: 10px">
                配置
                <code>sys_kanban_layout</code>
                （与已退役的
                <code>sys_view_layout</code>
                彻底隔离），发布后业务端自动启用「列表 | 看板」切换。
              </a-alert>
              <a-alert v-if="kanbanSyncNote" type="warning" style="margin-bottom: 10px">
                {{ kanbanSyncNote }}
              </a-alert>
              <form class="studio-form" @submit.prevent="saveKanbanLayout">
                <div class="studio-grid-2">
                  <div class="studio-field">
                    <label class="studio-field-label required">看板唯一键 (layout_key)</label>
                    <a-input v-model="kanbanForm.layout_key" size="small" />
                  </div>
                  <div class="studio-field">
                    <label class="studio-field-label required">看板名称 (name)</label>
                    <a-input v-model="kanbanForm.name" size="small" />
                  </div>
                  <div class="studio-field">
                    <label class="studio-field-label required">分列状态字段 (group_field_id)</label>
                    <a-select
                      v-model="kanbanForm.group_field_id"
                      size="small"
                      :options="columnOptions"
                      allow-clear
                    />
                  </div>
                  <div class="studio-field">
                    <label class="studio-field-label required">
                      卡片主标题字段 (title_field_id)
                    </label>
                    <a-select
                      v-model="kanbanForm.title_field_id"
                      size="small"
                      :options="columnOptions"
                      allow-clear
                    />
                  </div>
                  <div class="studio-field">
                    <label class="studio-field-label">卡片副标题 (subtitle_field_id)</label>
                    <a-select
                      v-model="kanbanForm.subtitle_field_id"
                      size="small"
                      :options="columnOptions"
                      allow-clear
                    />
                  </div>
                  <div class="studio-field">
                    <label class="studio-field-label">金额汇总字段 (amount_field_id)</label>
                    <a-select
                      v-model="kanbanForm.amount_field_id"
                      size="small"
                      :options="columnOptions"
                      allow-clear
                    />
                  </div>
                  <div class="studio-field">
                    <label class="studio-field-label">日期字段 (date_field_id)</label>
                    <a-select
                      v-model="kanbanForm.date_field_id"
                      size="small"
                      :options="columnOptions"
                      allow-clear
                    />
                  </div>
                  <div class="studio-field">
                    <label class="studio-field-label">负责人字段 (owner_field_id)</label>
                    <a-select
                      v-model="kanbanForm.owner_field_id"
                      size="small"
                      :options="columnOptions"
                      allow-clear
                    />
                  </div>
                  <div class="studio-field">
                    <label class="studio-field-label">默认期间 (default_period)</label>
                    <a-select v-model="kanbanForm.default_period" size="small">
                      <a-option value="">不限</a-option>
                      <a-option value="month">本月 (month)</a-option>
                      <a-option value="last">上月 (last)</a-option>
                      <a-option value="quarter">本季 (quarter)</a-option>
                      <a-option value="year">本年 (year)</a-option>
                    </a-select>
                  </div>
                </div>

                <div class="kanban-preview-card">
                  <div class="studio-muted">
                    看板卡片预览 ({{ kanbanForm.layout_key || '未命名' }})
                  </div>
                  <strong>标题: {{ columnLabelById(kanbanForm.title_field_id) }}</strong>
                  <div>分列依据: {{ columnLabelById(kanbanForm.group_field_id) }}</div>
                  <div>
                    副标题: {{ columnLabelById(kanbanForm.subtitle_field_id) }} · 金额:
                    {{ columnLabelById(kanbanForm.amount_field_id) }}
                  </div>
                </div>

                <div>
                  <a-button type="primary" :loading="savingKanban" @click="saveKanbanLayout">
                    保存看板布局配置
                  </a-button>
                </div>
              </form>
            </a-card>
          </div>
        </a-tab-pane>

        <!-- Section 4: Rules & State Workflow (V2-15) -->
        <a-tab-pane key="rules" title="4. 规则与状态流转">
          <div class="studio-toolbar">
            <div>
              <h3>审批工作流 7 角色与 DAG 仿真 (V2-15)</h3>
              <span class="studio-muted">
                标准表已包含 isactive，点击一键补齐剩余 6 个物理审批列（status / au_state / au_pi_id
                / round_no / execution_id / version）
              </span>
            </div>
            <a-button type="primary" :loading="enablingWorkflow" @click="enableWorkflowColumns">
              一键启用审批补齐 6 列
            </a-button>
          </div>

          <a-alert v-if="enableWorkflowResult" type="success" style="margin-bottom: 12px">
            表
            <strong>{{ enableWorkflowResult.table }}</strong>
            已幂等补齐
            <strong>{{ enableWorkflowResult.added_columns }}</strong>
            个审批列，完整 7 角色：
            <code>{{ enableWorkflowResult.roles.join(', ') }}</code>
          </a-alert>

          <a-alert v-if="workflowSimError" type="error" style="margin-bottom: 12px">
            {{ workflowSimError }}
          </a-alert>

          <div class="studio-grid-2">
            <a-card title="DAG 工作流只读仿真试跑" :bordered="true" size="small">
              <form class="studio-form" @submit.prevent="simulateWorkflow">
                <div class="studio-field">
                  <label class="studio-field-label">审批流程 ID (au_process.id)</label>
                  <a-space>
                    <a-select
                      v-if="workflowProcesses.length"
                      v-model="selectedWorkflowId"
                      size="small"
                      style="width: 200px"
                      :options="
                        workflowProcesses.map((p) => ({
                          value: p.id,
                          label: `${p.name || '流程'} (#${p.id})`,
                        }))
                      "
                    />
                    <a-input-number
                      v-model="selectedWorkflowId"
                      size="small"
                      :min="1"
                      style="width: 130px"
                    />
                  </a-space>
                </div>
                <div class="studio-field">
                  <label class="studio-field-label">模拟单据 JSON (mock_record)</label>
                  <a-textarea
                    v-model="workflowMockRecord"
                    :auto-size="{ minRows: 3, maxRows: 6 }"
                  />
                </div>
                <div>
                  <a-button type="primary" :loading="simulatingWorkflow" @click="simulateWorkflow">
                    仿真试跑工作流
                  </a-button>
                </div>
              </form>

              <div v-if="workflowSimResult" style="margin-top: 12px">
                <a-tag color="green">命中流程: {{ workflowSimResult.matched_process }}</a-tag>
                <div class="dag-node-flow">
                  <div
                    v-for="node in workflowSimResult.nodes"
                    :key="node.id"
                    class="dag-node-card"
                    :class="{ skipped: node.skipped }"
                  >
                    <strong>#{{ node.orderno }} {{ node.name }}</strong>
                    <a-tag size="small" :color="node.skipped ? 'orange' : 'green'">
                      {{ node.skipped ? '跳过' : '执行' }}
                    </a-tag>
                  </div>
                </div>
                <p v-if="workflowSimResult.skipped_reasons.length" class="studio-muted">
                  跳过原因：{{ workflowSimResult.skipped_reasons.join('；') }}
                </p>
              </div>
            </a-card>

            <a-card title="校验规则与状态机摘要" :bordered="true" size="small">
              <p class="studio-muted">
                校验规则 ({{ validationRules.length }}) · 状态模型 ({{ stateModelDrafts.length }}) ·
                流转边 ({{ stateTransitions.length }})
              </p>
              <a-list size="small" :bordered="true">
                <a-list-item v-for="r in validationRules" :key="r.id">
                  <code>{{ r.rule.code || r.source }}</code>
                  — {{ r.rule.message || r.rule.assertion }}
                </a-list-item>
                <a-list-item v-if="!validationRules.length">暂无已配置保存校验规则</a-list-item>
              </a-list>
            </a-card>
          </div>
        </a-tab-pane>

        <!-- Section 5: Actions, 7-Stage Hooks & Extension Slots (V2-13) -->
        <a-tab-pane key="actions" title="5. 动作、钩子与扩展插槽">
          <h3>7 阶段生命周期脚本钩子管线 (V2-13)</h3>
          <a-alert v-if="hookSyncNote" type="info" style="margin-bottom: 10px">
            {{ hookSyncNote }}
          </a-alert>

          <div class="hook-stage-strip">
            <button
              v-for="st in HOOK_STAGE_OPTIONS"
              :key="st.value"
              type="button"
              class="hook-stage-pill"
              :class="{ active: activeHookStage === st.value }"
              @click="selectHookStage(st.value)"
            >
              <strong>{{ st.label }}</strong>
              <small>{{ st.desc }}</small>
            </button>
          </div>

          <div class="studio-grid-2" style="margin-top: 12px">
            <a-card :title="`钩子配置 · ${activeHookStage}`" :bordered="true" size="small">
              <p v-if="stageHooks.length" class="studio-muted">
                当前阶段已有 {{ stageHooks.length }} 个已保存钩子
              </p>
              <form class="studio-form" @submit.prevent="saveHookDraft">
                <div class="studio-grid-2">
                  <div class="studio-field">
                    <label class="studio-field-label">执行顺序 (exec_order)</label>
                    <a-input-number
                      v-model="hookForm.exec_order"
                      size="small"
                      :min="1"
                      style="width: 100%"
                    />
                  </div>
                  <div class="studio-field">
                    <label class="studio-field-label">实现类型 (impl_type)</label>
                    <a-select v-model="hookForm.impl_type" size="small">
                      <a-option value="script">goja 平台脚本 (script)</a-option>
                      <a-option value="action_chain">动作链编译 (action_chain)</a-option>
                      <a-option value="extension_handler">扩展处理器 (extension_handler)</a-option>
                    </a-select>
                  </div>
                </div>

                <div class="studio-field">
                  <label class="studio-field-label">变更守卫字段 (dirty_guard_fields)</label>
                  <a-select
                    v-model="hookForm.dirty_guard_fields"
                    size="small"
                    multiple
                    allow-create
                    :options="columnNameOptions"
                    placeholder="仅当这些字段变化时触发（空表示不限）"
                  />
                </div>

                <div class="studio-field">
                  <label class="studio-field-label">goja 平台脚本 (script_body)</label>
                  <div style="margin-bottom: 4px">
                    <a-space wrap size="mini">
                      <a-button
                        size="mini"
                        @click="insertGojaSnippet('api.setField(&quot;status&quot;, 1);')"
                      >
                        + api.setField
                      </a-button>
                      <a-button
                        size="mini"
                        @click="
                          insertGojaSnippet('if (api.changed(&quot;amount&quot;)) { /* ... */ }')
                        "
                      >
                        + api.changed
                      </a-button>
                      <a-button
                        size="mini"
                        @click="insertGojaSnippet('api.fail(&quot;校验不通过&quot;);')"
                      >
                        + api.fail
                      </a-button>
                      <a-button
                        size="mini"
                        @click="insertGojaSnippet('const actor = api.actor();')"
                      >
                        + api.actor
                      </a-button>
                    </a-space>
                  </div>
                  <a-textarea
                    v-model="hookForm.script_body"
                    :auto-size="{ minRows: 5, maxRows: 10 }"
                  />
                </div>

                <div>
                  <a-button type="primary" :loading="savingHook" @click="saveHookDraft">
                    保存钩子草稿
                  </a-button>
                </div>
              </form>
            </a-card>

            <a-card title="保存点回滚仿真器 (SAVEPOINT · V2-13)" :bordered="true" size="small">
              <form class="studio-form" @submit.prevent="runHookRollbackTest">
                <div class="studio-field">
                  <label class="studio-field-label">当前记录 JSON (record)</label>
                  <a-textarea v-model="hookSimRecord" :auto-size="{ minRows: 3, maxRows: 5 }" />
                </div>
                <div class="studio-field">
                  <label class="studio-field-label">变更前快照 JSON (old_record)</label>
                  <a-textarea v-model="hookSimOldRecord" :auto-size="{ minRows: 3, maxRows: 5 }" />
                </div>
                <div>
                  <a-button type="primary" :loading="testingHook" @click="runHookRollbackTest">
                    保存点回滚试跑
                  </a-button>
                </div>
              </form>

              <a-alert v-if="testHookError" type="error" style="margin-top: 10px">
                {{ testHookError }}
              </a-alert>
              <div v-if="testHookResult" style="margin-top: 12px">
                <a-tag :color="testHookResult.rolled_back ? 'green' : 'orange'">
                  {{ testHookResult.rolled_back ? '已强制回滚 (SAVEPOINT)' : '未回滚' }}
                </a-tag>
                <pre class="studio-code-pre">{{ testHookResult.trace.join('\n') }}</pre>
              </div>

              <a-divider />
              <h4>表单动作 ({{ formActions.length }}) & UI 扩展插槽 ({{ uiBindings.length }})</h4>
              <a-space wrap>
                <a-tag v-for="act in formActions" :key="act.id" size="small">{{ act.label }}</a-tag>
                <a-tag v-for="ui in uiBindings" :key="ui.id" size="small" color="purple">
                  {{ ui.slot }}: {{ ui.component_key }}
                </a-tag>
              </a-space>
            </a-card>
          </div>
        </a-tab-pane>

        <!-- Section 6: Print & System Settings -->
        <a-tab-pane key="print" title="6. 打印与系统设置">
          <div class="studio-grid-2">
            <a-card
              :title="`打印绑定与模板 (${printBindings.length})`"
              :bordered="true"
              size="small"
            >
              <a-list size="small" :bordered="true">
                <a-list-item v-for="b in printBindings" :key="b.id">
                  {{ b.use_kind }} · {{ b.template_kind }} #{{ b.template_id ?? '自动' }}
                  <a-tag size="small" :color="b.isactive === 'Y' ? 'green' : 'gray'">
                    {{ b.isactive === 'Y' ? '启用' : '停用' }}
                  </a-tag>
                </a-list-item>
                <a-list-item v-if="!printBindings.length">暂无专属打印模板绑定</a-list-item>
              </a-list>
            </a-card>

            <a-card title="系统角色与单表 DDL 状态" :bordered="true" size="small">
              <dl class="studio-kv-grid">
                <div class="studio-kv-item">
                  <dt>受保护角色</dt>
                  <dd>
                    {{
                      systemRoleInfo
                        ? `${systemRoleInfo.key} (${systemRoleInfo.form})`
                        : '普通业务表单'
                    }}
                  </dd>
                </div>
                <div class="studio-kv-item">
                  <dt>Table SQL 状态</dt>
                  <dd>
                    <a-tag color="arcoblue">{{ tableSQLStatus?.state || '未检查' }}</a-tag>
                  </dd>
                </div>
                <div class="studio-kv-item">
                  <dt>短信/大数据标识</dt>
                  <dd>
                    海量: {{ baseForm.isbig }} · 短信: {{ baseForm.issms }} · 启用:
                    {{ baseForm.isactive }}
                  </dd>
                </div>
              </dl>
            </a-card>
          </div>
        </a-tab-pane>
      </a-tabs>
    </section>

    <!-- Add Field Modal -->
    <a-modal
      v-model:visible="addFieldVisible"
      title="新增字段"
      :mask-closable="false"
      :ok-loading="addingField"
      unmount-on-close
      @ok="submitNewField"
    >
      <a-alert v-if="addFieldError" type="error" style="margin-bottom: 10px">
        {{ addFieldError }}
      </a-alert>
      <form class="studio-form" @submit.prevent="submitNewField">
        <div class="studio-field">
          <label class="studio-field-label required">列名 (dbname)</label>
          <a-input v-model="newFieldForm.dbname" size="small" placeholder="例如：AMOUNT 或 STAGE" />
        </div>
        <div class="studio-field">
          <label class="studio-field-label required">显示名称 (description)</label>
          <a-input v-model="newFieldForm.description" size="small" placeholder="例如：合同金额" />
        </div>
        <div class="studio-field">
          <label class="studio-field-label">字段类型 (coltype)</label>
          <a-select v-model="newFieldForm.coltype" size="small">
            <a-option value="varchar">文本 (varchar)</a-option>
            <a-option value="number">数字 (number)</a-option>
            <a-option value="date">日期 (date)</a-option>
          </a-select>
        </div>
        <div class="studio-field">
          <label class="studio-field-label">缺省值 (defaultvalue)</label>
          <a-input v-model="newFieldForm.defaultvalue" size="small" />
        </div>
        <a-checkbox
          :model-value="newFieldForm.nullable === 'N'"
          @change="(v) => (newFieldForm.nullable = v ? 'N' : 'Y')"
        >
          必填 (nullable='N')
        </a-checkbox>
      </form>
    </a-modal>

    <FieldConfigDrawer
      v-model:visible="drawerVisible"
      :app-key="appKey"
      :table="table"
      :form-id="formId"
      :column="selectedColumn"
      :all-columns="columns"
      :writable-field-keys="columnWritableKeys"
      @saved="loadWorkbench"
    />
  </section>
</template>

<style scoped>
.studio-subcard {
  border: 1px solid #e5eaf1;
  border-radius: 6px;
  padding: 14px;
  background: #fafbfd;
}

.kanban-preview-card {
  border: 1px dashed #b9c8df;
  border-radius: 6px;
  padding: 10px 12px;
  background: #f5f8fd;
  font-size: 12px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.dag-node-flow {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 10px;
}

.dag-node-card {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  border: 1px solid #cde9d6;
  background: #f6fcf8;
  border-radius: 6px;
  font-size: 12px;
}

.dag-node-card.skipped {
  border-color: #f9d8b5;
  background: #fff9f2;
}

.hook-stage-strip {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 8px;
}

.hook-stage-pill {
  text-align: left;
  border: 1px solid #e5eaf1;
  background: #fafbfd;
  border-radius: 6px;
  padding: 8px 10px;
  cursor: pointer;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.hook-stage-pill strong {
  font-size: 12px;
  color: #1f2d3d;
}

.hook-stage-pill small {
  font-size: 11px;
  color: #6b7b93;
}

.hook-stage-pill.active {
  border-color: #2766d8;
  background: #edf3ff;
}

.hook-stage-pill.active strong {
  color: #2766d8;
}
</style>
