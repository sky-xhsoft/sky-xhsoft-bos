/* eslint-disable vue/one-component-per-file -- Real form tests stub input and list siblings. */
// Real tab/form/editor with only the leaf input stubbed.
import { afterEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, ref, type App } from 'vue'
import ArcoVue, { Modal } from '@arco-design/web-vue'
import { api, type Field, type Model, type Row, type Tab } from '../../api'
import ObjectChildTabs from './ObjectChildTabs.vue'
import { Message } from '../common/messages'
vi.mock('../../api', async (original) => ({
  ...(await original<typeof import('../../api')>()),
  api: vi.fn(),
}))
vi.mock('../../views/dataSources', () => ({
  dataApi: (...args: Parameters<typeof api>) => api(...args),
}))
vi.mock('../common/messages', () => ({
  Message: { success: vi.fn(), warning: vi.fn() },
}))
vi.mock('@arco-design/web-vue', async (original) => ({
  ...(await original<typeof import('@arco-design/web-vue')>()),
  Modal: { confirm: vi.fn() },
}))
vi.mock('../common/FieldControl.vue', () => ({
  default: defineComponent({
    props: {
      field: { type: Object, required: true },
      modelValue: { type: [String, Number], default: null },
      readonly: Boolean,
    },
    emits: ['update:modelValue'],
    setup(props, { emit }) {
      return () =>
        props.readonly
          ? h('span', { 'data-readonly': props.field.key }, String(props.modelValue ?? ''))
          : h('input', {
              'data-input': props.field.key,
              value: props.modelValue,
              onInput: (e: Event) =>
                emit('update:modelValue', (e.target as HTMLInputElement).value),
            })
    },
  }),
}))
vi.mock('../list/DataTable.vue', () => ({
  __esModule: true,
  default: defineComponent({
    setup(_, { expose }) {
      expose({ hasDirty: () => false })
      return () => h('div', { 'data-list-sibling': true }, '列表型内嵌区块')
    },
  }),
}))
let app: App, host: HTMLElement
let tabs: InstanceType<typeof ObjectChildTabs>
let rows: Row[]
let childModel: Model
const selected = ref('child')
const hostReadonly = ref(false)
const field = (key: string, extra: Partial<Field> = {}): Field => ({
  id: 1,
  key,
  original: key.toUpperCase(),
  label: key,
  type: 'text',
  required: false,
  default: null,
  physical: true,
  mask: '1111111111',
  modifiable: true,
  obtain: 'byPage',
  ...extra,
})
function setup({
  placement = 'I',
  inline = 'N',
  count = 1,
  readonly = false,
  mask = 'AMDQ',
  rowReadonly = false,
  parentWritable = true,
  defaultView = false,
  initializeEmpty = false,
  tableSQL = false,
  listSibling = false,
} = {}) {
  hostReadonly.value = readonly
  rows = Array.from({ length: count }, (_, i) => ({
    id: i + 8,
    parent_id: 3,
    specialty: '对象字段（不在列表投影中）',
    archive: '只读编号',
    hidden: '不可见字段',
    _permissions: { M: !rowReadonly, D: !rowReadonly },
  }))
  childModel = {
    id: 2,
    name: 'child',
    label: '档案',
    mask,
    initialize_empty: initializeEmpty,
    default_layout: 1,
    display: { list: {}, object: { defaultaction: defaultView ? 'VIEW' : 'MODIFY' } },
    layouts: [],
    tabs: [],
    fields: [
      field('parent_id', { type: 'number', reference_name: 'master', required: true }),
      field('specialty', { required: true, mask: '1111001000' }),
      field('archive', { mask: '1110111111', modifiable: false }),
      field('hidden', { mask: '0000000000' }),
    ],
  }
  if (tableSQL) {
    childModel.name = 'sys_tablesql'
    childModel.label = '表SQL'
    childModel.fields = [
      field('sqlaction'),
      field('sql_create'),
      field('sql_drop'),
      field('sql_log'),
    ]
    rows = rows.map((row) => ({
      ...row,
      sql_create: '手改 CREATE',
      sql_drop: '手改 DROP',
      sqlaction: null,
    }))
  }
  const relation: Tab = {
    table: tableSQL ? 'sys_tablesql' : 'child',
    label: tableSQL ? '表SQL' : '档案',
    foreign_key: 'parent_id',
    assoc: '1',
    display_mode: placement,
    inline,
  }
  vi.mocked(api).mockImplementation(async (path, method, values) => {
    if (tableSQL) path = path.replaceAll('sys_tablesql', 'child').replaceAll('sys_table', 'master')
    if (path === '/meta/master') return { tabs: [relation] } as never
    if (path === '/meta/child') return structuredClone(childModel) as never
    if (method === 'POST') {
      if (path.includes('/initialize?')) {
        rows = [{ id: 8, parent_id: 3, specialty: '' }]
        return { id: 8 } as never
      }
      rows = [{ ...(values as Row), id: 8 }]
      return { id: 8 } as never
    }
    if (method === 'PATCH') {
      rows[0] = { ...rows[0]!, ...(values as Row) }
      if (tableSQL && ['R', 'S'].includes(String(rows[0].sqlaction))) {
        rows[0] = {
          ...rows[0],
          sql_create: `CREATE TABLE ${rows[0].sqlaction}`,
          sql_drop: 'DROP TABLE',
          sqlaction: null,
        }
      }
      return { id: 8 } as never
    }
    if (method === 'DELETE') {
      rows = []
      return {} as never
    }
    if (path.includes('screen=1'))
      return {
        model: structuredClone(childModel),
        record: structuredClone(rows[0]),
        parent_key: 'parent_id',
      } as never
    if (path.startsWith('/data/child/')) return structuredClone(rows[0]) as never
    if (path.startsWith('/data/child?'))
      return { total: rows.length, rows: rows.map(({ id }) => ({ id })) } as never
    throw new Error(`unexpected request ${path}`)
  })
  host = document.createElement('div')
  document.body.append(host)
  selected.value = tableSQL ? 'sys_tablesql' : 'child'
  app = createApp(() =>
    h(ObjectChildTabs, {
      ref: (v) => {
        tabs = v as InstanceType<typeof ObjectChildTabs>
      },
      modelValue: selected.value,
      'onUpdate:modelValue': (v) => {
        selected.value = v
      },
      tabs: [
        relation,
        { ...relation, table: 'second', label: '第二档案', assoc: listSibling ? 'n' : '1' },
      ],
      activeSection: placement === 'T' ? 'child' : undefined,
      parent: { table: tableSQL ? 'sys_table' : 'master', id: 3 },
      parentWritable,
      readonly: hostReadonly.value,
    }),
  )
  app.use(ArcoVue)
  app.mount(host)
}
async function ready() {
  await vi.waitFor(() =>
    expect(host.querySelector('.one-to-one-child')?.getAttribute('aria-busy')).toBe('false'),
  )
  await nextTick()
}
function button(name: string) {
  return [...host.querySelectorAll<HTMLButtonElement>('button')].find(
    (el) => el.textContent?.trim() === name,
  )
}
async function input(key: string, value: string) {
  const el = host.querySelector<HTMLInputElement>(`[data-input="${key}"]`)!
  el.value = value
  el.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
}
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.clearAllMocks()
})
it('initializes an MQ companion explicitly, then saves through the existing modify form', async () => {
  setup({ count: 0, mask: 'MQ', initializeEmpty: true })
  await ready()
  button('新建档案')!.click()
  await ready()
  await vi.waitFor(() => expect(host.querySelector('[data-input=specialty]')).not.toBeNull())
  expect(api).toHaveBeenCalledWith('/data/child/initialize?parent_table=master&parent_id=3', 'POST')
  expect(host.querySelector('[data-input=parent_id]')).toBeNull()
  expect(button('删除档案')).toBeUndefined()
  await input('specialty', '仅保存文本')
  button('保存档案')!.click()
  await vi.waitFor(() => expect(rows[0]?.specialty).toBe('仅保存文本'))
  expect(
    vi
      .mocked(api)
      .mock.calls.some(([path, method]) => path.startsWith('/data/child?') && method === 'POST'),
  ).toBe(false)
})
it('does not offer companion initialization when the parent is readonly', async () => {
  setup({ count: 0, mask: 'MQ', initializeEmpty: true, parentWritable: false })
  await ready()
  expect(button('新建档案')).toBeUndefined()
})
it.each(
  ['I', 'T'].flatMap((placement) =>
    ['Y', 'N', 'B', 'NP', 'NS', ''].map((inline) => ({ placement, inline })),
  ),
)(
  'renders the full object form for $placement / $inline, independently of list mode',
  async (options) => {
    setup(options)
    await ready()
    expect(host.querySelector('.list-grid')).toBeNull()
    expect(host.querySelector<HTMLInputElement>('[data-input=specialty]')?.value).toBe(
      '对象字段（不在列表投影中）',
    )
    expect(host.querySelector('[data-readonly=parent_id]')?.textContent).toBe('3')
    expect(host.querySelector('[data-readonly=archive]')?.textContent).toBe('只读编号')
    expect(host.querySelector('[data-field-key=hidden]')).toBeNull()
    expect(api).toHaveBeenCalledWith(
      '/data/child/8?screen=1&parent_table=master&parent_id=3',
      'GET',
      undefined,
      { signal: expect.any(AbortSignal) },
    )
  },
)
it('creates from the empty state with validation and the fixed parent, then shows the saved form', async () => {
  setup({ count: 0 })
  await ready()
  expect(host.textContent).toContain('暂无档案')
  button('新建档案')!.click()
  await vi.waitFor(() => expect(host.querySelector('[data-input=specialty]')).not.toBeNull())
  expect(host.querySelector('[data-input=parent_id]')).toBeNull()
  expect(host.querySelector('[data-readonly=parent_id]')?.textContent).toBe('3')
  expect(await tabs.validateObjects()).toBe(false)
  expect(api).not.toHaveBeenCalledWith(expect.anything(), 'POST', expect.anything())
  await input('specialty', '数学')
  await input('archive', 'NEW')
  expect(await tabs.validateObjects()).toBe(true)
  expect(await tabs.saveObjects()).toBe(true)
  expect(api).toHaveBeenCalledWith('/data/child?parent_table=master&parent_id=3', 'POST', {
    parent_id: 3,
    specialty: '数学',
    archive: 'NEW',
  })
  expect(tabs.hasDirty()).toBe(false)
  expect(host.querySelector('[data-readonly=archive]')?.textContent).toBe('NEW')
  expect(button('新建档案')).toBeUndefined()
})
it('guards switching and keeps the edited form after a failed save', async () => {
  setup()
  await ready()
  await input('specialty', '未保存内容')
  expect(tabs.hasDirty()).toBe(true)
  button('第二档案 (—)')!.click()
  expect(selected.value).toBe('child')
  expect(Message.warning).toHaveBeenCalledWith('请先保存或取消子表修改')
  const implementation = vi.mocked(api).getMockImplementation()!
  vi.mocked(api).mockImplementation(async (...args) => {
    if (args[1] === 'PATCH') throw new Error('服务端拒绝保存')
    return implementation(...args)
  })
  expect(await tabs.saveObjects()).toBe(false)
  expect(host.querySelector<HTMLInputElement>('[data-input=specialty]')?.value).toBe('未保存内容')
  expect(tabs.hasDirty()).toBe(true)
  button('取消修改')!.click()
  await ready()
  expect(tabs.hasDirty()).toBe(false)
})
it.each([{ readonly: true }, { mask: 'Q' }, { rowReadonly: true }, { parentWritable: false }])(
  'honors parent/table/record readonly permissions %j',
  async (options) => {
    setup(options)
    await ready()
    expect(host.querySelector('[data-input=specialty]')).toBeNull()
    expect(button('保存档案')).toBeUndefined()
    expect(button('删除档案')).toBeUndefined()
  },
)
it.each([{ readonly: true }, { mask: 'Q' }, { parentWritable: false }])(
  'does not offer creation without permission %j',
  async (options) => {
    setup({ ...options, count: 0 })
    await ready()
    expect(host.textContent).toContain('暂无档案')
    expect(button('新建档案')).toBeUndefined()
  },
)
it('reports multiple records instead of silently editing the first', async () => {
  setup({ count: 2 })
  await ready()
  expect(host.textContent).toContain('存在多条记录')
  expect(host.querySelector('.object-form')).toBeNull()
  expect(button('新建档案')).toBeUndefined()
  expect(vi.mocked(api).mock.calls.some(([path]) => path.startsWith('/data/child/'))).toBe(false)
})
it('deletes with confirmation and returns to the empty state', async () => {
  setup()
  await ready()
  button('删除档案')!.click()
  expect(Modal.confirm).toHaveBeenCalledOnce()
  expect(rows).toHaveLength(1)
  await vi.mocked(Modal.confirm).mock.calls[0]![0].onOk!()
  await ready()
  expect(api).toHaveBeenCalledWith('/data/child/8?parent_table=master&parent_id=3', 'DELETE')
  expect(host.textContent).toContain('暂无档案')
})

it('keeps the empty state when a policy read for the deleted record finishes late', async () => {
  setup()
  await ready()
  const ordinary = vi.mocked(api).getMockImplementation()!
  let rejectPolicy!: (error: Error) => void
  const policyRead = new Promise<never>((_, reject) => (rejectPolicy = reject))
  vi.mocked(api).mockImplementation((path, ...args) =>
    path === '/data/child/8' ? policyRead : ordinary(path, ...args),
  )
  window.dispatchEvent(new Event('xhsky-policy-changed'))
  await vi.waitFor(() =>
    expect(api).toHaveBeenCalledWith('/data/child/8', 'GET', undefined, {
      signal: expect.any(AbortSignal),
    }),
  )
  button('删除档案')!.click()
  await vi.mocked(Modal.confirm).mock.calls[0]![0].onOk!()
  await ready()
  rejectPolicy(new Error('记录不存在'))
  await policyRead.catch(() => {})
  await nextTick()
  expect(host.textContent).toContain('暂无档案')
  expect(host.textContent).not.toContain('记录不存在')
  expect(button('新建档案')).toBeDefined()
  vi.mocked(api).mockClear()
  window.dispatchEvent(new Event('xhsky-policy-changed'))
  await nextTick()
  expect(api).not.toHaveBeenCalled()
})

it('respects the default VIEW action and offers entry into editing only with permission', async () => {
  setup({ defaultView: true })
  await ready()
  expect(host.querySelector('[data-input=specialty]')).toBeNull()
  button('进入编辑')!.click()
  await nextTick()
  expect(host.querySelector('[data-input=specialty]')).not.toBeNull()
})

it('keeps the inline form dirty while switching to a list sibling, and allows switching after parent save', async () => {
  setup({ placement: 'I', inline: 'N', listSibling: true })
  await ready()
  await input('specialty', '内嵌联合保存')
  button('第二档案 (—)')!.click()
  await nextTick()
  expect(selected.value).toBe('child')
  expect(host.querySelector('[data-list-sibling]')).toBeNull()
  expect(tabs.hasListDirty()).toBe(false)
  expect(await tabs.validateObjects()).toBe(true)
  expect(await tabs.saveObjects()).toBe(true)
  button('第二档案 (—)')!.click()
  await vi.waitFor(() => expect(host.querySelector('[data-list-sibling]')).not.toBeNull())
  expect(host.querySelector('.one-to-one-child')).toBeNull()
  button('档案 (—)')!.click()
  await ready()
  expect(host.querySelector<HTMLInputElement>('[data-input=specialty]')?.value).toBe('内嵌联合保存')
})

it('reacts to parent readonly changes without dropping the existing one-to-one draft', async () => {
  setup()
  await ready()
  await input('specialty', '撤权前草稿')
  hostReadonly.value = true
  await nextTick()
  expect(button('保存档案')).toBeUndefined()
  expect(button('删除档案')).toBeUndefined()
  expect(host.querySelector('[data-readonly=specialty]')?.textContent).toBe('撤权前草稿')
  expect(tabs.hasDirty()).toBe(true)
  expect(await tabs.validateObjects()).toBe(false)
  expect(await tabs.saveObjects()).toBe(false)
  expect(vi.mocked(api).mock.calls.some(([, method]) => method === 'PATCH')).toBe(false)
  hostReadonly.value = false
  await nextTick()
  expect(host.querySelector<HTMLInputElement>('[data-input=specialty]')?.value).toBe('撤权前草稿')
})
