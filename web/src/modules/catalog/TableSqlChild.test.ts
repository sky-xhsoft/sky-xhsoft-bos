/* eslint-disable vue/one-component-per-file -- Minimal UI stubs for component behavior. */
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, type App } from 'vue'
import TableSqlChild from './TableSqlChild.vue'
import { api } from '../../api'
import { ApiError } from '../../api/client'
const mocks = vi.hoisted(() => ({ load: vi.fn() }))
vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('../../components/object/ObjectForm.vue', () => ({
  default: { template: '<div>标准表单</div>' },
}))
vi.mock('../../composables/useOneToOneChild', async () => {
  const { ref } = await import('vue')
  return {
    useOneToOneChild: () => ({
      form: ref({}),
      groups: ref([]),
      logGroups: ref([]),
      dirty: ref(false),
      error: ref(''),
      loading: ref(false),
      finding: ref(false),
      busy: ref(false),
      isNew: ref(false),
      canSave: ref(false),
      found: ref(true),
      viewOnly: ref(false),
      locked: ref(false),
      model: ref({ mask: 'Q' }),
      save: vi.fn(),
      validate: vi.fn(),
      cancel: vi.fn(),
      load: mocks.load,
    }),
  }
})
const base = () => ({
  table: 'demo_visit',
  state: 'missing_columns',
  operation: 'add_columns',
  sql_create: 'ALTER TABLE x\n  ADD COLUMN y text;\n',
  missing_columns: [{ name: 'y', label: '结果' }],
  statement_count: 1,
  security_admin: true,
  can_generate: true,
  can_inspect: true,
  can_execute: true,
  execution_error: '',
  definition_error: '',
  last_execution: null,
  menu_conditions: {
    menu_item: true,
    active: true,
    category_active: true,
    subsystem_active: true,
    query_mask: true,
    creator_group_read: true,
    physical_ready: false,
    published: false,
  },
})
let app: App
let host: HTMLElement
const Button = defineComponent({
  props: { disabled: Boolean },
  setup:
    (props, { slots, attrs }) =>
    () =>
      h('button', { ...attrs, disabled: props.disabled }, slots.default?.()),
})
const Modal = defineComponent({
  props: { visible: Boolean },
  emits: ['ok', 'update:visible'],
  setup:
    (props, { slots, emit }) =>
    () =>
      props.visible
        ? h('div', [
            slots.default?.(),
            h('button', { onClick: () => emit('ok') }, '确认执行'),
            h('button', { onClick: () => emit('update:visible', false) }, '取消'),
          ])
        : null,
})
function mount() {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(TableSqlChild, {
    relation: { table: 'sys_tablesql', label: '表SQL', foreign_key: 'sys_table_id' },
    parent: { table: 'sys_table', id: 3 },
  })
  app.component('AButton', Button)
  app.component('AModal', Modal)
  app.component('AAlert', { template: '<div><slot /></div>' })
  app.component('ASpin', { template: '<div />' })
  app.mount(host)
}
function button(text: string) {
  return [...host.querySelectorAll('button')].find((b) => b.textContent?.includes(text))!
}
beforeEach(() => {
  vi.clearAllMocks()
  mocks.load.mockResolvedValue(undefined)
  vi.mocked(api).mockResolvedValue(base())
})
afterEach(() => {
  app?.unmount()
  host?.remove()
})
it('shows missing columns and menu conditions, and submits exactly the confirmed SQL', async () => {
  mount()
  await vi.waitFor(() => expect(host.textContent).toContain('Y（结果）'))
  expect(host.textContent).toContain('物理列齐全')
  button('执行补列语句').click()
  await vi.waitFor(() => expect(host.querySelector('pre')?.textContent).toBe(base().sql_create))
  button('确认执行').click()
  await vi.waitFor(() =>
    expect(api).toHaveBeenCalledWith('/forms/3/table-sql/execute', 'POST', {
      sql_create: base().sql_create,
    }),
  )
  expect(mocks.load).toHaveBeenCalled()
})
it('generates through the dedicated endpoint and refreshes the standard form', async () => {
  mount()
  await vi.waitFor(() => expect(button('重新生成补列语句')).toBeTruthy())
  button('重新生成补列语句').click()
  await vi.waitFor(() =>
    expect(api).toHaveBeenCalledWith('/forms/3/table-sql/generate', 'POST', { source: 'R' }),
  )
  expect(mocks.load).toHaveBeenCalled()
})
it.each([
  ['table_missing', 'create_table', '生成建表语句'],
  ['ready', 'create_table', '重新生成建表语句'],
  ['stale', 'create_table', '重新生成建表语句'],
  ['failed', 'create_table', '重新生成建表语句'],
  ['stale', 'add_columns', '重新生成补列语句'],
  ['failed', 'add_columns', '重新生成补列语句'],
])('labels the %s action for %s', async (state, operation, label) => {
  vi.mocked(api).mockResolvedValue({ ...base(), state, operation, can_execute: state === 'ready' })
  mount()
  await vi.waitFor(() => expect(button(label)?.textContent?.trim()).toBe(label))
  if (state === 'ready') expect(button('执行建表语句')).toBeTruthy()
})
it('refreshes state and form after execution failure and displays the error', async () => {
  vi.mocked(api)
    .mockResolvedValueOnce(base())
    .mockRejectedValueOnce(new Error('执行失败'))
    .mockResolvedValueOnce({
      ...base(),
      state: 'failed',
      execution_error: '已回滚',
      can_execute: false,
    })
  mount()
  await vi.waitFor(() => expect(button('执行补列语句')).toBeTruthy())
  button('执行补列语句').click()
  await vi.waitFor(() => expect(button('确认执行')).toBeTruthy())
  button('确认执行').click()
  await vi.waitFor(() => expect(host.textContent).toContain('已回滚'))
  expect(host.textContent).toContain('执行失败')
  expect(mocks.load).toHaveBeenCalled()
})
it.each(['table_missing', 'ready', 'in_sync', 'stale', 'unsupported', 'protected'] as const)(
  'renders %s state',
  async (state) => {
    vi.mocked(api).mockResolvedValue({
      ...base(),
      state,
      can_execute: false,
      can_generate: state !== 'protected' && state !== 'unsupported',
      can_inspect: state !== 'protected' && state !== 'unsupported',
    })
    mount()
    await vi.waitFor(() => expect(host.querySelector('.status-label')?.textContent).toBeTruthy())
    expect(button('执行补列语句')).toBeUndefined()
    if (state === 'protected') expect(host.querySelectorAll('button')).toHaveLength(0)
  },
)
it('explains missing execution permission', async () => {
  vi.mocked(api).mockResolvedValue({ ...base(), security_admin: false, can_execute: false })
  mount()
  await vi.waitFor(() => expect(host.textContent).toContain('仅限安全管理员'))
  expect(button('执行补列语句')).toBeUndefined()
})
it('cancel closes confirmation without executing', async () => {
  mount()
  await vi.waitFor(() => expect(button('执行补列语句')).toBeTruthy())
  button('执行补列语句').click()
  await vi.waitFor(() => expect(button('取消')).toBeTruthy())
  button('取消').click()
  await vi.waitFor(() => expect(host.querySelector('pre')).toBeNull())
  expect(vi.mocked(api).mock.calls.some(([, method]) => method === 'POST')).toBe(false)
})
it('disables actions while generation is pending', async () => {
  let finish!: (value: ReturnType<typeof base>) => void
  vi.mocked(api)
    .mockResolvedValueOnce(base())
    .mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve
        }),
    )
  mount()
  await vi.waitFor(() => expect(button('重新生成补列语句')).toBeTruthy())
  button('重新生成补列语句').click()
  await vi.waitFor(() => expect(host.textContent).toContain('正在处理'))
  expect(button('执行补列语句').disabled).toBe(true)
  finish(base())
  await vi.waitFor(() => expect(button('执行补列语句').disabled).toBe(false))
})
it.each([
  { state: 'unsupported', definition_error: '', description: '该表单基于视图或逻辑表' },
  {
    state: 'stale',
    definition_error: '缺少 sys_client_id、sys_org_id',
    description: '缺少 sys_client_id、sys_org_id',
  },
])(
  'shows $state reason and prevents all SQL actions without capabilities',
  async ({ state, definition_error, description }) => {
    vi.mocked(api).mockResolvedValue({
      ...base(),
      state,
      definition_error,
      can_generate: false,
      can_inspect: false,
      can_execute: false,
    })
    mount()
    await vi.waitFor(() => expect(host.textContent).toContain(description))
    expect(host.querySelectorAll('button')).toHaveLength(0)
    expect(api).toHaveBeenCalledTimes(1)
  },
)
it.each([
  { status: 409, reason: '预览已变化', hint: '请重新生成语句后再确认执行。' },
  { status: 422, reason: '缺少租户隔离字段', hint: '缺少租户隔离字段' },
])(
  'displays execution error $status and refreshes state and form',
  async ({ status, reason, hint }) => {
    vi.mocked(api)
      .mockResolvedValueOnce(base())
      .mockRejectedValueOnce(new ApiError(reason, status))
      .mockResolvedValueOnce({ ...base(), state: 'stale', can_execute: false })
    mount()
    await vi.waitFor(() => expect(button('执行补列语句')).toBeTruthy())
    button('执行补列语句').click()
    await vi.waitFor(() => expect(button('确认执行')).toBeTruthy())
    button('确认执行').click()
    await vi.waitFor(() => expect(host.textContent).toContain(hint))
    expect(host.textContent).toContain(reason)
    expect(api).toHaveBeenCalledTimes(3)
    expect(mocks.load).toHaveBeenCalled()
  },
)
it('prompts publication when an inherited directory change is unpublished', async () => {
  vi.mocked(api).mockResolvedValue({
    ...base(),
    state: 'in_sync',
    can_execute: false,
    menu_conditions: { ...base().menu_conditions, physical_ready: true, published: false },
  })
  mount()
  await vi.waitFor(() => expect(host.textContent).toMatch(/已发布\s*：请“重新装载”/))
})

it('saves the sharing flag and locks the control after first publication', async () => {
  const sharing = { cross_tenant_shared: false, can_edit: true }
  vi.mocked(api)
    .mockResolvedValueOnce({ ...base(), sharing })
    .mockResolvedValueOnce({ ...base(), sharing: { cross_tenant_shared: true, can_edit: false } })
  mount()
  const checkbox = () => host.querySelector<HTMLInputElement>('input[type=checkbox]')!
  await vi.waitFor(() => expect(checkbox()?.disabled).toBe(false))
  checkbox().click()
  await vi.waitFor(() => expect(checkbox().checked).toBe(true))
  expect(checkbox().disabled).toBe(true)
  expect(api).toHaveBeenCalledWith('/forms/3/table-sql/sharing', 'POST', {
    cross_tenant_shared: true,
  })
})
