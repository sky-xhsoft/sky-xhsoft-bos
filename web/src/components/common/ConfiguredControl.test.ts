import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref, type App, type Component } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import { api, type Field } from '../../api'
import { extensionContext } from '../../views/extensionContext'
import FieldControl from './FieldControl.vue'

vi.mock('../../api', async (original) => ({
  ...(await original<object>()),
  api: vi.fn(),
}))

let app: App
let host: HTMLDivElement
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.mocked(api).mockReset()
  vi.unstubAllGlobals()
})
async function mount(props: Record<string, unknown>, context?: Record<string, unknown>) {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() => h(FieldControl as Component, props)).use(ArcoVue)
  if (context) app.provide(extensionContext as symbol, context)
  app.mount(host)
  for (let i = 0; i < 8; i++) await new Promise((r) => setTimeout(r))
  await nextTick()
}
const base = {
  id: 1,
  original: 'X',
  type: 'text',
  mask: '1111111111',
  modifiable: true,
  required: false,
  obtain: 'byPage',
  default: null,
  physical: true,
} as const

it('target-field follows target_table_path through the configured tables', async () => {
  vi.mocked(api).mockImplementation(async (path: string) => {
    if (path === '/data/au_phase/5') return { au_process_id: 6 }
    if (path === '/data/au_process/6') return { sys_table_id: 7 }
    if (path === '/data/sys_table/7') return { name: 'DOC' }
    if (path === '/meta/doc')
      return {
        name: 'doc',
        fields: [
          { id: 1, key: 'ownerid', label: '创建人', reference_name: 'SYS_USERS', physical: true },
          { id: 2, key: 'name', label: '名称', physical: true },
        ],
      }
    throw new Error(path)
  })
  await mount({
    field: {
      ...base,
      key: 'userlink',
      label: '动态关联用户',
      display_type: 'target-field',
      display_props: {
        target_table_path: ['au_phase_id', 'au_process_id', 'sys_table_id'],
        target_path_tables: ['au_phase', 'au_process', 'sys_table'],
        reference_table: 'sys_users',
        value: 'key',
      },
    } as Field,
    modelValue: 'ownerid',
    referenceRecord: { au_phase_id: 5 },
  })
  expect(vi.mocked(api).mock.calls.map((c) => c[0])).toEqual([
    '/data/au_phase/5',
    '/data/au_process/6',
    '/data/sys_table/7',
    '/meta/doc',
  ])
  expect(host.textContent).toContain('创建人')
})

it('scope-condition resolves published labels, option values, references and JSON editing', async () => {
  vi.stubGlobal(
    'matchMedia',
    vi.fn(() => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() })),
  )
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
  vi.mocked(api).mockImplementation(async (path: string) => {
    if (path === '/data/sys_table/10010') return { name: 'DOC' }
    if (path === '/meta/doc')
      return {
        name: 'doc',
        fields: [
          { id: 1, key: 'stage_id', label: '阶段', type: 'text', option_group: 88, physical: true },
          {
            id: 2,
            key: 'owner_id',
            label: '负责人',
            type: 'number',
            reference: 10085,
            reference_name: 'sys_users',
            physical: true,
          },
        ],
      }
    if (path.startsWith('/data/sys_limitvalue'))
      return {
        rows: [
          { value: '5', description: '初步沟通', isactive: 'Y' },
          { value: '6', description: '方案确认', isactive: 'Y' },
        ],
        total: 2,
      }
    if (path.startsWith('/references/10085?q=U7')) return [{ id: 7, label: '用户 七', ak: 'U7' }]
    throw new Error(path)
  })
  const update = vi.fn()
  await mount({
    field: {
      ...base,
      key: 'filter',
      label: '显示条件',
      display_type: 'scope-condition',
      display_props: {
        target_table_path: ['sys_table_id'],
        target_path_tables: ['sys_table'],
      },
    } as Field,
    modelValue: '{"kind":"predicate","field":"stage_id","op":"in","values":["5","6"]}',
    referenceRecord: { sys_table_id: 10010 },
    'onUpdate:modelValue': update,
  })
  await vi.waitFor(() => expect(host.querySelector('select[aria-label="范围字段"]')).not.toBeNull())
  const field = host.querySelector<HTMLSelectElement>('select[aria-label="范围字段"]')!
  expect(field.value).toBe('stage_id')
  const values = host.querySelector<HTMLSelectElement>('select[aria-label="条件值"]')!
  expect(values.multiple).toBe(true)
  expect(values.textContent).toContain('初步沟通')
  expect(values.textContent).toContain('方案确认')
  expect([...values.selectedOptions].map((option) => option.value)).toEqual(['5', '6'])
  field.value = 'owner_id'
  field.dispatchEvent(new Event('change'))
  await nextTick()
  const operator = host.querySelector<HTMLSelectElement>('select[aria-label="比较方式"]')!
  operator.value = 'eq'
  operator.dispatchEvent(new Event('change'))
  await nextTick()
  const reference = host.querySelector<HTMLInputElement>('input[aria-label="负责人"]')!
  reference.value = 'U7'
  reference.dispatchEvent(new Event('input'))
  await new Promise((resolve) => setTimeout(resolve, 300))
  await nextTick()
  host
    .querySelector<HTMLElement>('[role="option"]')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
  await nextTick()
  expect(update).toHaveBeenLastCalledWith(
    '{"kind":"predicate","field":"owner_id","op":"eq","values":[7]}',
  )
  host.querySelector<HTMLButtonElement>('button[aria-label="切换到 JSON"]')!.click()
  await nextTick()
  const json = host.querySelector<HTMLTextAreaElement>('textarea[aria-label="显示条件 JSON"]')!
  expect(json.value).toContain('"kind": "predicate"')
  json.value = '{bad'
  json.dispatchEvent(new Event('input'))
  await nextTick()
  expect(update).toHaveBeenLastCalledWith('{bad')
  expect(host.textContent).toContain('不是有效的 JSON')
  const tree = {
    kind: 'and',
    terms: [{ kind: 'or', terms: [{ kind: 'not', terms: [{ kind: 'false' }] }] }],
  }
  json.value = JSON.stringify(tree)
  json.dispatchEvent(new Event('input'))
  await nextTick()
  host.querySelector<HTMLButtonElement>('button[aria-label="切换到可视化"]')!.click()
  await nextTick()
  const kinds = [...host.querySelectorAll<HTMLSelectElement>('select[aria-label="条件组合"]')]
  expect(kinds.map((select) => select.value)).toEqual(['and', 'or', 'not', 'false'])
  kinds[3]!.value = 'true'
  kinds[3]!.dispatchEvent(new Event('change'))
  await nextTick()
  tree.terms[0]!.terms[0]!.terms[0]!.kind = 'true'
  expect(update).toHaveBeenLastCalledWith(JSON.stringify(tree))
})

it('uses the open object model for a condition targeting that same table', async () => {
  const field = {
    ...base,
    key: 'filter',
    label: '过滤条件',
    display_type: 'scope-condition',
    display_rows: 2,
    display_width: 42,
    display_props: { target_table_path: ['id'], target_path_tables: ['sys_table'] },
  }
  const model = ref({
    id: 10010,
    name: 'sys_table',
    fields: [{ ...base, key: 'name', label: '表名' }],
  })
  const current = ref({ table: 'sys_table', id: 10010 })
  await mount(
    {
      field,
      referenceRecord: { id: 10010 },
      modelValue: '{"kind":"predicate","field":"name","op":"eq","values":["A"]}',
    },
    { editor: { model, current } },
  )
  await vi.waitFor(() =>
    expect(host.querySelector('[aria-label="范围字段"]')?.textContent).toContain('表名'),
  )
  expect(api).not.toHaveBeenCalled()
  host.querySelector<HTMLButtonElement>('[aria-label="切换到 JSON"]')!.click()
  await nextTick()
  expect(host.querySelector('textarea')?.rows).toBe(2)
  expect(host.querySelector('textarea')?.cols).toBe(42)
  app.unmount()
  host.remove()
  // Another record names another table: its model is read as before.
  vi.mocked(api).mockImplementation(async (path: string) => {
    if (path === '/data/sys_table/10009') return { name: 'SYS_SYSCOMMAND' }
    if (path === '/meta/sys_syscommand')
      return {
        name: 'sys_syscommand',
        fields: [{ ...base, key: 'name', label: '名称', physical: true }],
      }
    throw new Error(path)
  })
  await mount(
    {
      field,
      referenceRecord: { id: 10009 },
      modelValue: '{"kind":"predicate","field":"name","op":"eq","values":["A"]}',
    },
    { editor: { model, current } },
  )
  await vi.waitFor(() =>
    expect(host.querySelector('[aria-label="范围字段"]')?.textContent).toContain('名称'),
  )
  expect(vi.mocked(api).mock.calls.map((c) => c[0])).toEqual([
    '/data/sys_table/10009',
    '/meta/sys_syscommand',
  ])
})

it('typed-value chooses the control from the type field', async () => {
  const field = {
    ...base,
    key: 'value',
    label: '当前值',
    display_type: 'typed-value',
    display_props: { type_field: 'valuetype', types: { B: 'boolean', D: 'date' } },
  } as Field
  await mount({ field, modelValue: 'true', referenceRecord: { valuetype: 'B' } })
  expect(host.querySelector('.arco-select')).not.toBeNull()
  expect(host.textContent).toContain('是 / true')
  app.unmount()
  host.remove()
  await mount({ field, modelValue: 'abc', referenceRecord: { valuetype: 'S' } })
  expect(host.querySelector<HTMLInputElement>('input[aria-label="当前值"]')!.value).toBe('abc')
})

it('line-list edits one item per line and stores the configured JSON', async () => {
  const update = vi.fn()
  await mount({
    field: {
      ...base,
      key: 'recipients',
      label: '接收人',
      display_type: 'line-list',
      display_props: { item_key: 'addresses' },
    } as Field,
    modelValue: '{"addresses":["local:a"]}',
    'onUpdate:modelValue': update,
  })
  const textarea = host.querySelector<HTMLTextAreaElement>('textarea[aria-label="接收人"]')!
  expect(textarea.value).toBe('local:a')
  textarea.value = 'local:a\nlocal:b'
  textarea.dispatchEvent(new Event('input'))
  expect(update).toHaveBeenCalledWith('{"addresses":["local:a","local:b"]}')
})

it('formats read-only numbers with DISPLAY_PROPS.format', async () => {
  await mount({
    field: {
      ...base,
      key: 'amount',
      label: '金额',
      type: 'number',
      display_props: { format: { symbol: '¥ ', decimals: 2, thousands: true } },
    } as Field,
    modelValue: 1234567.5,
    readonly: true,
  })
  expect(host.textContent).toContain('¥ 1,234,567.5')
})

it('opening an empty condition or a historical text filter leaves its stored value untouched', async () => {
  const props = {
    field: {
      ...base,
      key: 'filter',
      label: '过滤条件',
      display_type: 'scope-condition',
      display_props: { legacy_filter: true },
    },
    'onUpdate:modelValue': vi.fn(),
  }
  await mount({ ...props, modelValue: null })
  expect(host.querySelector<HTMLSelectElement>('[aria-label="条件组合"]')?.value).toBe('true')
  expect(props['onUpdate:modelValue']).not.toHaveBeenCalled()
  app.unmount()
  host.remove()
  await mount({ ...props, modelValue: "DOC.ISACTIVE='Y'" })
  expect(host.querySelector('textarea')?.value).toBe("DOC.ISACTIVE='Y'")
  expect(host.querySelector('[aria-label="条件组合"]')).toBeNull()
  expect(props['onUpdate:modelValue']).not.toHaveBeenCalled()
})
