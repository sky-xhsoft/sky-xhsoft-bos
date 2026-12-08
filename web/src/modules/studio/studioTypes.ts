import { ApiError } from '../../api'

export interface StudioAppSummary {
  id: number
  app_key: string
  name: string
  app_type: string
  owner_id?: number | null
  table_prefix: string
  draft_revision: number
  is_published: boolean
  table_count: number
}

export interface ChecklistStep {
  step: number
  key: string
  title: string
  done: boolean
  count: number
}

export interface ChecklistResponse {
  app_key: string
  draft_revision: number
  is_published: boolean
  steps: ChecklistStep[]
}

export interface StudioFormSummary {
  id: number
  name: string
  aliasname: string
  is_virtual: boolean
  isactive: boolean
  column_count: number
}

export interface CreateFormPayload {
  source_mode: string
  name: string
  aliasname: string
  is_tree: boolean
  is_virtual: boolean
}

export interface PermissionGrant {
  group_id: number
  sys_directory_id: number
  directory_name: string
  permission: number
  sqlfilter: unknown
  fkfilters: unknown
  filterdesc: string
  relation_policy: unknown
}

export interface PermissionSimulateResult {
  table: string
  group_id: number
  use_draft: boolean
  menu_visible: boolean
  permission: number
  capabilities: {
    read: boolean
    write: boolean
    submit: boolean
    audit: boolean
    export: boolean
  }
  sqlfilter: unknown
  filterdesc: string
}

export interface PreflightMissingColumn {
  name: string
  label: string
}

export interface PreflightPendingDDL {
  table: string
  ddl_sql: string
  missing_columns?: PreflightMissingColumn[]
}

export interface PreflightBlockingItem {
  table: string
  reason: string
}

export interface PreflightResponse {
  app_key: string
  passed: string[]
  pending_ddl: PreflightPendingDDL[]
  blocking: PreflightBlockingItem[]
  executed_statements?: number
}

export interface DiffFieldChange {
  column?: string
  attr: string
  before: unknown
  after: unknown
}

export interface DiffObjectChange {
  relation: string
  table: string
  record_id: number
  change_type: 'CREATE' | 'UPDATE' | 'DELETE' | string
  fields: DiffFieldChange[]
}

export interface AppDiffResponse {
  app_key: string
  subsystem_id: number
  base_version: number
  draft_revision: number
  candidate_fingerprint: string
  objects: DiffObjectChange[]
}

export interface PublishSuccessResponse {
  published_version: number
  published_at: string
}

export interface PackagePermissionEntry {
  group_key: string
  directory_key?: string
  sys_directory_id: number
  permission: number
  sqlfilter?: unknown
  fkfilters?: unknown
  filterdesc?: string
  relation_policy?: unknown
}

export interface PackageExportPayload {
  format: string
  app_key: string
  revision: number
  metadata: Record<string, unknown>
  permissions: PackagePermissionEntry[]
}

export interface PackagePreviewResponse {
  app_key: string
  conflicts: Array<Record<string, unknown>>
  group_mappings_required: string[]
}

export interface PackageImportResponse {
  imported_draft_permissions: number
  next_step: string
}

export interface FormValidateResponse {
  valid: boolean
  blocking: string[]
  warnings: string[]
}

export interface DebugFieldLoadResponse {
  table?: string
  column?: string
  parameterized_sql: string
  params: unknown[]
  matched_count: number
}

export interface TestHookResponse {
  table: string
  hook_stage: string
  rolled_back: boolean
  trace: string[]
}

export interface EnableWorkflowResponse {
  table: string
  added_columns: number
  roles: string[]
}

export interface WorkflowSimNode {
  id: number
  name: string
  orderno: number
  skipped: boolean
}

export interface WorkflowSimulateResponse {
  matched_process: string
  nodes: WorkflowSimNode[]
  skipped_reasons: string[]
}

export interface ExtensionsCatalogResponse {
  ui_effects: string[]
  jobs: string[]
  frontend_views: string[]
  approved_sps: string[]
}

export interface SysColumnRow {
  id: number
  sys_table_id?: number
  dbname: string
  name?: string
  description: string
  coltype: string
  mask: string
  orderno: number
  nullable: string
  modifiable: string
  obtainmanner: string
  defaultvalue?: string
  isak?: string
  isdk?: string
  isactive: string
  displaytype?: string
  displayrows?: number
  displaycols?: number
  displaywidth?: number
  sys_limitvalue_group_id?: number | null
  ref_column_id?: number | null
  filter?: string
  sequencename?: string
  regexpression?: string
  errmsg?: string
  summethod?: string
  props?: string
  cascade_filter_expr?: string
  auto_fill_mapping?: Record<string, string> | string | null
}

export interface SysLimitValueRow {
  id: number
  sys_limitvalue_group_id?: number
  value: string
  description: string
  orderno: number
  cssclass?: string
  color_token?: string
  row_tint?: string
  is_terminal_lock?: string
  isactive: string
}

export type HookStage = 'init' | 'before_save' | 'ac' | 'am' | 'bd' | 'submit' | 'after_unsubmit'

export interface TableHookRow {
  id: number
  sys_table_id: number
  hook_stage: HookStage
  exec_order: number
  dirty_guard_fields: string[]
  impl_type: 'action_chain' | 'script' | 'extension_handler'
  script_body: string
  handler_key: string
  isactive: string
}

export interface KanbanLayoutRow {
  id: number
  sys_table_id: number
  layout_key: string
  name: string
  orderno: number
  isactive: string
  group_field_id?: number
  title_field_id?: number
  subtitle_field_id?: number
  amount_field_id?: number
  date_field_id?: number
  owner_field_id?: number
  weight_field_id?: number
  default_period: '' | 'month' | 'last' | 'quarter' | 'year'
}

export interface PermissionBitOption {
  value: 1 | 3 | 5 | 9 | 17
  label: string
  short: string
}

export const PERMISSION_BIT_OPTIONS: PermissionBitOption[] = [
  { value: 1, label: '读 (1)', short: '读' },
  { value: 3, label: '写 (3)', short: '写' },
  { value: 5, label: '提交 (5)', short: '提交' },
  { value: 9, label: '反提交 (9)', short: '反提交' },
  { value: 17, label: '导出 (17)', short: '导出' },
]

export function hasPermissionBit(permission: number, required: 1 | 3 | 5 | 9 | 17): boolean {
  return permission > 0 && (permission & required) === required
}

export function togglePermissionBit(
  current: number,
  target: 1 | 3 | 5 | 9 | 17,
  checked: boolean,
): number {
  if (checked) {
    return current | target | 1
  }
  if (target === 1) {
    return 0
  }
  const clearMask = target & ~1
  return current & ~clearMask
}

export interface MaskSceneMeta {
  index: number
  code: string
  label: string
  hint: string
}

export const MASK_SCENES: MaskSceneMeta[] = [
  { index: 0, code: 'MASK1', label: '新增可见', hint: 'visible(field, true)' },
  { index: 1, code: 'MASK2', label: '新增可写', hint: 'editable(field, true)' },
  { index: 2, code: 'MASK3', label: '对象可见', hint: 'visible(field, false)' },
  { index: 3, code: 'MASK4', label: '修改可写', hint: 'editable(field, false)' },
  { index: 4, code: 'MASK5', label: '主列表列', hint: 'listVisible(field, false)' },
  { index: 5, code: 'MASK6', label: '子表列表', hint: 'listVisible(field, true)' },
  { index: 6, code: 'MASK7', label: '列表打印', hint: '列表打印可见' },
  { index: 7, code: 'MASK8', label: '列表导出', hint: '导出/子表打印可见' },
  { index: 8, code: 'MASK9', label: '对象套打', hint: '单对象套打可见' },
  { index: 9, code: 'MASK10', label: '扩展场景', hint: '保留扩展可见' },
]

export const HOOK_STAGE_OPTIONS: Array<{ value: HookStage; label: string; desc: string }> = [
  { value: 'init', label: 'Init 初始化', desc: '打开新建/复制态前只读执行' },
  { value: 'before_save', label: 'BeforeSave 保存前', desc: '校验与入库前改写非受保护字段' },
  { value: 'ac', label: 'AC 新增后', desc: '新增物理写入后同事务触发' },
  { value: 'am', label: 'AM 修改后', desc: '支持 dirty_guard_fields 字段变更守卫' },
  { value: 'bd', label: 'BD 删除前', desc: '删除前置校验，api.fail() 返回 409' },
  { value: 'submit', label: 'Submit 提交', desc: '单据提交审批或生效前触发' },
  { value: 'after_unsubmit', label: 'After Unsubmit 反提交后', desc: '解除终态锁并执行反提交回调' },
]

export const COLOR_TOKEN_OPTIONS = [
  { value: '', label: '默认无色' },
  { value: 'blue', label: '蓝色 (blue)' },
  { value: 'green', label: '绿色 (green)' },
  { value: 'amber', label: '琥珀 (amber)' },
  { value: 'red', label: '红色 (red)' },
  { value: 'purple', label: '紫色 (purple)' },
  { value: 'gray', label: '灰色 (gray)' },
]

export const COLOR_TOKEN_HEX: Record<string, string> = {
  blue: '#165dff',
  green: '#00b42a',
  amber: '#ff7d00',
  red: '#f53f3f',
  purple: '#722ed1',
  gray: '#86909c',
}

export const SERVER_OWNED_COLUMNS = new Set([
  'id',
  'sys_client_id',
  'sys_org_id',
  'ownerid',
  'modifierid',
  'creationdate',
  'modifieddate',
])

export function isServerOwnedColumn(dbname: string, obtainmanner: string): boolean {
  return (
    SERVER_OWNED_COLUMNS.has(dbname.trim().toLowerCase()) ||
    ['trigger', 'operate', 'sysdate', 'pk'].includes(obtainmanner.trim().toLowerCase())
  )
}

export function normalizeMask(raw: unknown): string {
  const str = String(raw ?? '').trim()
  const chars: string[] = []
  for (let i = 0; i < 10; i++) {
    chars.push(str[i] === '1' ? '1' : '0')
  }
  return chars.join('')
}

export function applyMaskSceneToggle(params: {
  mask: string
  index: number
  checked: boolean
  modifiable: string
  serverOwned: boolean
}): { mask: string; modifiable: string } {
  const chars = normalizeMask(params.mask).split('')
  let modifiable = params.modifiable === 'N' ? 'N' : 'Y'
  chars[params.index] = params.checked ? '1' : '0'
  if (params.index === 0 && !params.checked) {
    chars[1] = '0'
  } else if (params.index === 1 && params.checked) {
    chars[0] = '1'
  } else if (params.index === 2 && !params.checked) {
    chars[3] = '0'
  } else if (params.index === 3 && params.checked) {
    chars[2] = '1'
    modifiable = 'Y'
  }
  if (modifiable === 'N') {
    chars[3] = '0'
  }
  if (params.serverOwned) {
    chars[1] = '0'
    chars[3] = '0'
    modifiable = 'N'
  }
  return { mask: chars.join(''), modifiable }
}

export function extractCascadeVariables(expr: string): string[] {
  const matches = expr.matchAll(/@([A-Za-z_][A-Za-z0-9_]*)/g)
  const seen = new Set<string>()
  for (const match of matches) {
    if (match[1]) seen.add(match[1])
  }
  return [...seen]
}

export function errorStatus(err: unknown): number | undefined {
  if (err instanceof ApiError) return err.status
  if (typeof err === 'object' && err !== null && 'status' in err) {
    const status = (err as { status?: unknown }).status
    if (typeof status === 'number') return status
  }
  return undefined
}

export function errorMessage(err: unknown, fallback = '操作失败'): string {
  if (err instanceof Error && err.message) return err.message
  if (typeof err === 'object' && err !== null && 'message' in err) {
    const msg = (err as { message?: unknown }).message
    if (typeof msg === 'string' && msg) return msg
  }
  return fallback
}

export function formatJsonValue(value: unknown): string {
  if (value === null || value === undefined) return '—'
  if (typeof value === 'string') return value || '""'
  try {
    return JSON.stringify(value)
  } catch {
    return String(value)
  }
}
