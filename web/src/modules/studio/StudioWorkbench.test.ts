import Arco from '@arco-design/web-vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick, type App as VueApp } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { api, ApiError, editable, listVisible, visible, type Field } from '../../api'
import { containerHostKey, createContainerScheduler } from '../../router/containerHost'
import AppOverview from './AppOverview.vue'
import ExtensionsCatalog from './ExtensionsCatalog.vue'
import FormWorkbench from './FormWorkbench.vue'
import PublishWorkbench from './PublishWorkbench.vue'
import { applyMaskSceneToggle, hasPermissionBit, togglePermissionBit } from './studioTypes'

vi.mock('../../api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../api')>()
  return {
    ...actual,
    api: vi.fn(),
  }
})

vi.mock('../../components/common/messages', () => ({
  Message: {
    info: vi.fn(),
    success: vi.fn(),
    warning: vi.fn(),
    error: vi.fn(),
  },
}))

const mockedApi = vi.mocked(api)
let mountedApp: VueApp | undefined

function installDomStubs() {
  vi.stubGlobal(
    'matchMedia',
    vi.fn(() => ({
      matches: false,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    })),
  )
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
}

async function settle(ticks = 12) {
  for (let i = 0; i < ticks; i++) {
    await nextTick()
    await Promise.resolve()
  }
}

function makeStudioRouter(initialPath: string) {
  const Dummy = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/studio/apps', name: 'studio-apps', component: Dummy },
      { path: '/studio/apps/:appKey', name: 'studio-app-overview', component: AppOverview },
      {
        path: '/studio/apps/:appKey/forms/:table',
        name: 'studio-form-workbench',
        component: FormWorkbench,
      },
      { path: '/studio/publish', name: 'studio-publish', component: PublishWorkbench },
      { path: '/studio/extensions', name: 'studio-extensions', component: ExtensionsCatalog },
    ],
  })
  return { router, initialPath }
}

async function mountWithRouter(
  component: object,
  initialPath: string,
): Promise<{ root: HTMLElement; router: ReturnType<typeof makeStudioRouter>['router'] }> {
  installDomStubs()
  const { router } = makeStudioRouter(initialPath)
  await router.push(initialPath)
  await router.isReady()
  const root = document.createElement('div')
  document.body.append(root)
  const scheduler = createContainerScheduler({ defaultAppKey: () => 'crm' })
  mountedApp = createApp(component)
  mountedApp.use(Arco).use(router).provide(containerHostKey, scheduler).mount(root)
  await settle()
  return { root, router }
}

function findButton(container: ParentNode, text: string, exact = false): HTMLButtonElement {
  const btn = [...container.querySelectorAll('button')].find((el) =>
    exact ? el.textContent?.trim() === text : el.textContent?.includes(text),
  )
  expect(btn, `Expected button ${exact ? 'matching' : 'containing'} "${text}"`).toBeTruthy()
  return btn!
}

function setTextInput(input: HTMLInputElement | HTMLTextAreaElement, value: string) {
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  input.dispatchEvent(new Event('change', { bubbles: true }))
}

afterEach(() => {
  mountedApp?.unmount()
  mountedApp = undefined
  document.body.innerHTML = ''
  vi.clearAllMocks()
  vi.unstubAllGlobals()
})

describe('PublishWorkbench.vue (V2-02, V2-03, V2-10)', () => {
  it('renders preflight DDL & blocking items, applies DDL with auto recheck, displays diff, and handles 409 conflict refresh', async () => {
    let ddlApplied = false
    let publishAttempts = 0

    mockedApi.mockImplementation(async (path: string, method = 'GET', body?: unknown) => {
      if (path === '/studio/apps') {
        return {
          apps: [
            {
              id: 1000001,
              app_key: 'crm',
              name: '客户关系',
              app_type: 'business',
              table_prefix: 'crm_',
              draft_revision: 3,
              is_published: true,
              table_count: 2,
            },
            {
              id: 1000002,
              app_key: 'pm',
              name: '项目管理',
              app_type: 'business',
              table_prefix: 'pm_',
              draft_revision: 5,
              is_published: false,
              table_count: 1,
            },
          ],
        }
      }
      if (path === '/studio/apps/pm/preflight') {
        if (!ddlApplied) {
          return {
            app_key: 'pm',
            passed: ['pm_stage'],
            pending_ddl: [
              {
                table: 'pm_project',
                ddl_sql: 'CREATE TABLE "public"."pm_project" (\n  id BIGINT PRIMARY KEY\n);',
                missing_columns: [{ name: 'id', label: '主键' }],
              },
            ],
            blocking: [{ table: 'pm_legacy', reason: '缺少主显示字段 (dk_column_id)' }],
          }
        }
        return {
          app_key: 'pm',
          passed: ['pm_stage', 'pm_project'],
          pending_ddl: [],
          blocking: [],
        }
      }
      if (path === '/studio/apps/pm/apply-ddl' && method === 'POST') {
        ddlApplied = true
        return {
          app_key: 'pm',
          passed: ['pm_stage', 'pm_project'],
          pending_ddl: [],
          blocking: [],
          executed_statements: 1,
        }
      }
      if (path === '/studio/apps/pm/diff') {
        const rev = publishAttempts > 0 ? 6 : 5
        const fp = publishAttempts > 0 ? 'sha256:fresh-fingerprint-6' : 'sha256:stale-fingerprint-5'
        return {
          app_key: 'pm',
          subsystem_id: 1000002,
          base_version: 12,
          draft_revision: rev,
          candidate_fingerprint: fp,
          objects: [
            {
              relation: 'sys_column',
              table: 'PM_PROJECT.NAME',
              record_id: 2001,
              change_type: 'UPDATE',
              fields: [{ attr: 'description', before: '名称', after: '项目名称' }],
            },
          ],
        }
      }
      if (path === '/studio/apps/pm/publish' && method === 'POST') {
        publishAttempts++
        const payload = body as {
          expected_revision: number
          candidate_fingerprint: string
          comment: string
        }
        if (payload.expected_revision === 5) {
          throw new ApiError('应用草稿已被其他修改更新，请刷新最新变更后再发布', 409)
        }
        return {
          published_version: 13,
          published_at: '2026-12-08T12:00:00Z',
        }
      }
      return {}
    })

    const { root } = await mountWithRouter(PublishWorkbench, '/studio/publish?app=pm')

    // 1. Preflight view: passed, dark PostgreSQL DDL <pre>, and blocking
    expect(root.textContent).toContain('pm_stage')
    const ddlPre = root.querySelector('pre.studio-code-pre')
    expect(ddlPre?.textContent).toContain('CREATE TABLE "public"."pm_project"')
    expect(root.textContent).toContain('缺少主显示字段 (dk_column_id)')

    // 2. Apply DDL and verify automatic recheck
    findButton(root, '执行建表 DDL').click()
    await settle()

    expect(mockedApi).toHaveBeenCalledWith(
      '/studio/apps/pm/apply-ddl',
      'POST',
      expect.objectContaining({
        expected_revision: 5,
        tables: ['pm_project'],
      }),
    )
    const preflightCalls = mockedApi.mock.calls.filter(
      ([p, m]) => p === '/studio/apps/pm/preflight' && (m ?? 'GET') === 'GET',
    )
    expect(preflightCalls.length).toBeGreaterThanOrEqual(2)
    expect(root.textContent).toContain('pm_project')

    // 3. Diff metadata & collapsible before -> after table
    expect(root.textContent).toContain('v12')
    expect(root.textContent).toContain('r5')
    expect(root.textContent).toContain('sha256:stale-fingerprint-5')
    expect(root.textContent).toContain('PM_PROJECT.NAME')
    expect(root.textContent).toContain('项目名称')

    // 4. Publish with stale revision triggers 409 conflict alert + "刷新最新 Diff"
    const commentBox = root.querySelector<HTMLTextAreaElement>('textarea')!
    setTextInput(commentBox, '发布 pm 应用 v1')
    await nextTick()

    findButton(root, '确认发布').click()
    await settle()

    expect(mockedApi).toHaveBeenCalledWith('/studio/apps/pm/publish', 'POST', {
      expected_revision: 5,
      candidate_fingerprint: 'sha256:stale-fingerprint-5',
      comment: '发布 pm 应用 v1',
    })
    const conflictAlert = root.querySelector('.studio-conflict-alert')
    expect(conflictAlert?.textContent).toContain('409')
    expect(conflictAlert?.textContent).toContain('刷新最新 Diff')

    // 5. Click "刷新最新 Diff" inside conflict alert -> fetches latest diff & succeeds on retry
    findButton(conflictAlert!, '刷新最新 Diff').click()
    await settle()

    expect(root.textContent).toContain('r6')
    expect(root.textContent).toContain('sha256:fresh-fingerprint-6')
    expect(root.querySelector('.studio-conflict-alert')).toBeNull()

    findButton(root, '确认发布').click()
    await settle()

    expect(mockedApi).toHaveBeenCalledWith('/studio/apps/pm/publish', 'POST', {
      expected_revision: 6,
      candidate_fingerprint: 'sha256:fresh-fingerprint-6',
      comment: '发布 pm 应用 v1',
    })
    expect(root.textContent).toContain('v13')
  })
})

describe('AppOverview.vue (V2-07, V2-04, V2-05, V2-10)', () => {
  it('renders 6-step dynamic checklist, navigates to form workbench on click, creates a new form, and handles permissions & package draft import', async () => {
    const formsList = [
      {
        id: 1000010,
        name: 'pm_project',
        aliasname: '项目台账',
        is_virtual: false,
        isactive: true,
        column_count: 9,
      },
    ]

    mockedApi.mockImplementation(async (path: string, method = 'GET', body?: unknown) => {
      if (path === '/studio/apps/pm/checklist') {
        return {
          app_key: 'pm',
          draft_revision: formsList.length > 1 ? 2 : 1,
          is_published: false,
          steps: [
            { step: 1, key: 'forms', title: '创建业务表单', done: true, count: formsList.length },
            { step: 2, key: 'fields', title: '完善字段与控件', done: true, count: 9 },
            { step: 3, key: 'layouts', title: '配置列表与双栏布局', done: true, count: 1 },
            { step: 4, key: 'menus', title: '挂载导航菜单与默认首页', done: false, count: 0 },
            { step: 5, key: 'permissions', title: '配置角色授权草稿', done: false, count: 0 },
            { step: 6, key: 'publish', title: '预检建表并发布上线', done: false, count: 1 },
          ],
        }
      }
      if (path === '/studio/apps/pm/forms' && method === 'GET') {
        return { forms: [...formsList] }
      }
      if (path === '/studio/apps/pm/forms' && method === 'POST') {
        const payload = body as { name: string; aliasname: string; is_virtual: boolean }
        formsList.push({
          id: 1000011,
          name: payload.name,
          aliasname: payload.aliasname,
          is_virtual: payload.is_virtual,
          isactive: true,
          column_count: 9,
        })
        return {
          id: 1000011,
          name: payload.name,
          aliasname: payload.aliasname,
          columns_created: 9,
        }
      }
      if (path === '/studio/apps/pm/permissions' && method === 'GET') {
        return {
          app_key: 'pm',
          grants: [
            {
              group_id: 1,
              sys_directory_id: 2001,
              directory_name: '项目台账列表',
              permission: 1,
              sqlfilter: { kind: 'true' },
              fkfilters: [],
              filterdesc: '',
              relation_policy: null,
            },
          ],
        }
      }
      if (path === '/studio/apps/pm/permissions' && method === 'PUT') {
        return { saved: 1 }
      }
      if (path === '/studio/apps/pm/simulate-permission' && method === 'POST') {
        return {
          table: 'pm_project',
          group_id: 1,
          use_draft: true,
          menu_visible: true,
          permission: 3,
          capabilities: {
            read: true,
            write: true,
            submit: false,
            audit: false,
            export: false,
          },
          sqlfilter: { kind: 'true' },
          filterdesc: '全量可见',
        }
      }
      if (path === '/studio/apps/pm/export-package') {
        return {
          format: 'sky-xhsoft-bos.pkg.v2',
          app_key: 'pm',
          revision: 2,
          metadata: {},
          permissions: [
            {
              group_key: 'PM_ADMIN',
              sys_directory_id: 2001,
              permission: 3,
            },
          ],
        }
      }
      if (path === '/studio/packages/preview-import' && method === 'POST') {
        return {
          app_key: 'pm',
          conflicts: [],
          group_mappings_required: ['PM_ADMIN'],
        }
      }
      if (path === '/studio/packages/import-draft' && method === 'POST') {
        return {
          imported_draft_permissions: 1,
          next_step: 'preflight',
        }
      }
      if (path.startsWith('/data/sys_groups')) {
        return { rows: [{ id: 1, name: '管理员组' }] }
      }
      if (path.startsWith('/data/sys_directory')) {
        return { rows: [{ id: 2001, description: '项目台账列表' }] }
      }
      return {}
    })

    const { root, router } = await mountWithRouter(AppOverview, '/studio/apps/pm')
    const pushSpy = vi.spyOn(router, 'push')

    // 1. Verify 6-step checklist rendered with status
    const stepItems = root.querySelectorAll('.studio-step-item')
    expect(stepItems).toHaveLength(6)
    expect(root.textContent).toContain('创建业务表单')
    expect(root.textContent).toContain('预检建表并发布上线')
    expect(root.textContent).toContain('已完成 3 / 6 步')

    // 2. Clicking a form navigates to /studio/apps/pm/forms/pm_project
    findButton(root, 'pm_project').click()
    await settle()
    expect(pushSpy).toHaveBeenCalledWith('/studio/apps/pm/forms/pm_project')

    // 3. Create new form modal -> POST /studio/apps/pm/forms
    findButton(root, '新建表单').click()
    await settle()
    const modal = document.body.querySelector('.arco-modal')!
    expect(modal).toBeTruthy()
    const inputs = modal.querySelectorAll<HTMLInputElement>('input[type="text"], input:not([type])')
    const nameInput = [...inputs].find((i) => i.placeholder.includes('crm_contract'))!
    const aliasInput = [...inputs].find((i) => i.placeholder.includes('合同台账'))!
    setTextInput(nameInput, 'pm_task')
    setTextInput(aliasInput, '项目任务')
    await nextTick()

    findButton(modal, '确定').click()
    await settle()

    expect(mockedApi).toHaveBeenCalledWith('/studio/apps/pm/forms', 'POST', {
      source_mode: 'blank',
      name: 'pm_task',
      aliasname: '项目任务',
      is_tree: false,
      is_virtual: false,
    })
    expect(root.textContent).toContain('pm_task')

    // 4. Switch to 授权草稿与模拟器 tab -> toggle Write(3) & save PUT /permissions
    const permTab = [...root.querySelectorAll('.arco-tabs-tab')].find((el) =>
      el.textContent?.includes('授权草稿与模拟器'),
    ) as HTMLElement
    permTab.click()
    await settle()

    const checkboxes = [...root.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')]
    const writeCheckbox = checkboxes[1]!
    writeCheckbox.click()
    await settle()

    findButton(root, '保存授权草稿').click()
    await settle()

    expect(mockedApi).toHaveBeenCalledWith(
      '/studio/apps/pm/permissions',
      'PUT',
      expect.objectContaining({
        group_id: 1,
        grants: expect.arrayContaining([
          expect.objectContaining({
            sys_directory_id: 2001,
            permission: 3,
          }),
        ]),
      }),
    )

    // 5. Open simulator drawer and simulate
    findButton(root, '有效权限模拟器').click()
    await settle()
    const drawer = document.body.querySelector('.arco-drawer')!
    findButton(drawer, '执行权限模拟').click()
    await settle()

    expect(mockedApi).toHaveBeenCalledWith('/studio/apps/pm/simulate-permission', 'POST', {
      group_id: 1,
      table: 'pm_project',
      use_draft: true,
    })
    expect(drawer.textContent).toContain('菜单可见')

    // 6. Switch to 配置包导出/导入草稿 tab -> verify explicit DDL/publish disclaimer and import flow
    const pkgTab = [...root.querySelectorAll('.arco-tabs-tab')].find((el) =>
      el.textContent?.includes('配置包导出/导入草稿'),
    ) as HTMLElement
    pkgTab.click()
    await settle()

    expect(root.textContent).toContain('绝不会执行建表 DDL 或自动发布上线')

    findButton(root, '打开导入草稿向导').click()
    await settle()
    const importModal = [...document.body.querySelectorAll('.arco-modal')].pop()!
    const pkgTextarea = importModal.querySelector('textarea')!
    setTextInput(
      pkgTextarea,
      JSON.stringify({
        format: 'sky-xhsoft-bos.pkg.v2',
        app_key: 'pm',
        permissions: [{ group_key: 'PM_ADMIN', sys_directory_id: 2001, permission: 3 }],
      }),
    )
    await nextTick()

    findButton(importModal, '1. 预检导入冲突与组映射').click()
    await settle()
    expect(importModal.textContent).toContain('PM_ADMIN')

    findButton(importModal, '2. 确认导入草稿').click()
    await settle()
    expect(mockedApi).toHaveBeenCalledWith(
      '/studio/packages/import-draft',
      'POST',
      expect.objectContaining({
        app_key: 'pm',
        group_mappings: { PM_ADMIN: 1 },
      }),
    )
  })
})

describe('FormWorkbench.vue, ExtensionsCatalog.vue & Mask/Permission helpers', () => {
  it('loads form validation badge, enables workflow 6 columns, simulates DAG, debugs @var cascade, and tests hook savepoint', async () => {
    mockedApi.mockImplementation(async (path: string, method = 'GET') => {
      if (path === '/studio/apps/crm/forms/crm_opportunity/validate') {
        return { valid: true, blocking: [], warnings: [] }
      }
      if (path === '/studio/apps/crm/forms') {
        return {
          forms: [
            {
              id: 5001,
              name: 'crm_opportunity',
              aliasname: '商机',
              is_virtual: false,
              isactive: true,
              column_count: 1,
            },
          ],
        }
      }
      if (path === '/data/sys_table/5001') {
        return {
          id: 5001,
          name: 'CRM_OPPORTUNITY',
          description: '商机',
          aliasname: '商机',
          mask: 'QAMDS',
        }
      }
      if (path.startsWith('/data/sys_column?parent_table=sys_table')) {
        return {
          rows: [
            {
              id: 6001,
              dbname: 'STAGE',
              description: '阶段',
              coltype: 'varchar',
              mask: '1111111000',
              orderno: 10,
              nullable: 'N',
              modifiable: 'Y',
              obtainmanner: 'byPage',
              isactive: 'Y',
              sys_limitvalue_group_id: 7001,
              cascade_filter_expr: 'account_id = @ACCOUNT_ID',
            },
          ],
        }
      }
      if (path.startsWith('/data/sys_limitvalue?')) {
        return {
          rows: [
            {
              id: 8001,
              sys_limitvalue_group_id: 7001,
              value: 'WON',
              description: '赢单',
              orderno: 10,
              color_token: 'green',
              row_tint: 'soft-green',
              is_terminal_lock: 'Y',
              isactive: 'Y',
            },
          ],
        }
      }
      if (path === '/data/sys_column/6001' && method === 'PATCH') {
        return { id: 6001 }
      }
      if (path === '/studio/apps/crm/debug-field-load' && method === 'POST') {
        return {
          table: 'crm_opportunity',
          column: 'stage',
          parameterized_sql: 'account_id = $1',
          params: [10],
          matched_count: 1,
        }
      }
      if (path === '/studio/apps/crm/forms/crm_opportunity/enable-workflow' && method === 'POST') {
        return {
          table: 'crm_opportunity',
          added_columns: 6,
          roles: [
            'status',
            'au_state',
            'au_pi_id',
            'round_no',
            'execution_id',
            'version',
            'isactive',
          ],
        }
      }
      if (path === '/studio/apps/crm/workflows/1/simulate' && method === 'POST') {
        return {
          matched_process: '高额商机审批',
          nodes: [{ id: 101, name: '总监会签', orderno: 10, skipped: false }],
          skipped_reasons: [],
        }
      }
      if (path === '/studio/apps/crm/test-hook' && method === 'POST') {
        return {
          table: 'crm_opportunity',
          hook_stage: 'before_save',
          rolled_back: true,
          trace: ['SAVEPOINT v2_hook_sim', 'ROLLBACK TO SAVEPOINT'],
        }
      }
      return {}
    })

    const { root } = await mountWithRouter(FormWorkbench, '/studio/apps/crm/forms/crm_opportunity')

    expect(root.querySelector('[data-testid="form-validation-badge"]')?.textContent).toContain(
      '通过',
    )

    // Open Field Drawer (V2-09 inline sys_limitvalue & 10-bit mask)
    findButton(root, '配置', true).click()
    await settle()
    const fieldDrawer = document.body.querySelector('.arco-drawer')!
    expect(fieldDrawer).toBeTruthy()
    expect(fieldDrawer.textContent).toContain('10 位 MASK 场景矩阵')
    expect(fieldDrawer.textContent).toContain('绿色 (green)')
    const drawerInputValues = [...fieldDrawer.querySelectorAll('input')].map((el) => el.value)
    expect(drawerInputValues).toContain('WON')
    expect(drawerInputValues).toContain('赢单')
    expect(drawerInputValues).toContain('soft-green')
    findButton(fieldDrawer, '保存字段草稿').click()
    await settle()
    expect(mockedApi).toHaveBeenCalledWith(
      '/data/sys_column/6001',
      'PATCH',
      expect.objectContaining({
        description: '阶段',
        mask: '1111111000',
        nullable: 'N',
        modifiable: 'Y',
      }),
    )

    // V2-11 inline debugger
    findButton(root, '执行加载调试').click()
    await settle()
    expect(root.textContent).toContain('account_id = $1')

    // Rules & Workflow tab: V2-15 enable-workflow + simulate
    const rulesTab = [...root.querySelectorAll('.arco-tabs-tab')].find((el) =>
      el.textContent?.includes('4. 规则与状态流转'),
    ) as HTMLElement
    rulesTab.click()
    await settle()

    findButton(root, '一键启用审批补齐 6 列').click()
    await settle()
    expect(root.textContent).toContain('au_pi_id')

    findButton(root, '仿真试跑工作流').click()
    await settle()
    expect(root.textContent).toContain('高额商机审批')
    expect(root.textContent).toContain('总监会签')

    // Hooks tab: V2-13 savepoint rollback simulator
    const hooksTab = [...root.querySelectorAll('.arco-tabs-tab')].find((el) =>
      el.textContent?.includes('5. 动作、钩子与扩展插槽'),
    ) as HTMLElement
    hooksTab.click()
    await settle()

    findButton(root, '保存点回滚试跑').click()
    await settle()
    expect(root.textContent).toContain('SAVEPOINT v2_hook_sim')
  })

  it('displays blocking validation badge when form validation fails', async () => {
    mockedApi.mockImplementation(async (path: string) => {
      if (path === '/studio/apps/crm/forms/crm_broken/validate') {
        return {
          valid: false,
          blocking: ['缺少主显示字段 (dk_column_id)'],
          warnings: [],
        }
      }
      return {}
    })

    const { root } = await mountWithRouter(FormWorkbench, '/studio/apps/crm/forms/crm_broken')

    expect(root.querySelector('[data-testid="form-validation-badge"]')?.textContent).toContain(
      '阻塞',
    )
    expect(root.textContent).toContain('缺少主显示字段 (dk_column_id)')
  })

  it('renders categorized extension cards from GET /studio/extensions/catalog', async () => {
    mockedApi.mockImplementation(async (path: string) => {
      if (path === '/studio/extensions/catalog') {
        return {
          ui_effects: ['notice', 'top-banner', 'right-aside', 'custom-tab'],
          jobs: ['system.echo', 'workflow.timeout'],
          frontend_views: ['crm:board', 'report:funnel'],
          approved_sps: ['sp_sync_account'],
        }
      }
      return {}
    })

    const { root } = await mountWithRouter(ExtensionsCatalog, '/studio/extensions')

    expect(root.textContent).toContain('ui_effects')
    expect(root.textContent).toContain('jobs')
    expect(root.textContent).toContain('frontend_views')
    expect(root.textContent).toContain('approved_sps')
    expect(root.textContent).toContain('system.echo')
    expect(root.textContent).toContain('crm:board')
    expect(root.textContent).toContain('sp_sync_account')
  })

  it('aligns 10-bit mask helpers with web/src/api/form.ts and enforces valid permission bitmasks', () => {
    const toggled = applyMaskSceneToggle({
      mask: '0000000000',
      index: 1, // create editable -> auto sets create visible [0]
      checked: true,
      modifiable: 'Y',
      serverOwned: false,
    })
    expect(toggled.mask).toBe('1100000000')

    const field: Field = {
      id: 1,
      key: 'stage',
      original: 'STAGE',
      label: '阶段',
      type: 'text',
      mask: toggled.mask,
      required: true,
      modifiable: true,
      obtain: 'byPage',
      default: null,
      physical: true,
    }
    expect(visible(field, true)).toBe(true)
    expect(editable(field, true)).toBe(true)
    expect(visible(field, false)).toBe(false)
    expect(listVisible(field, false)).toBe(false)

    // Permission bitmask: setting Write(3) on 0 yields 3; setting Submit(5) adds bit 4 -> 7; clearing Read(1) resets to 0
    let perm = togglePermissionBit(0, 3, true)
    expect(perm).toBe(3)
    expect(hasPermissionBit(perm, 1)).toBe(true)
    expect(hasPermissionBit(perm, 3)).toBe(true)
    perm = togglePermissionBit(perm, 5, true)
    expect(perm).toBe(7)
    expect(hasPermissionBit(perm, 5)).toBe(true)
    perm = togglePermissionBit(perm, 1, false)
    expect(perm).toBe(0)
  })
})
