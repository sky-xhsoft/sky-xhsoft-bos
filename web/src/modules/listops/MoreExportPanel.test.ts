import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, type App } from 'vue'
import { api, type Model } from '../../api'
import MoreExportPanel from './MoreExportPanel.vue'
import { useMoreActions } from './useMoreActions'
import type { ListContext } from './context'

vi.mock('../../api', () => ({ api: vi.fn() }))
const fields = [
  { key: 'name', label: '名称', export: true },
  { key: 'code', label: '编码', export: true },
  { key: 'qty', label: '数量', export: true },
  { key: 'id', label: '主键', export: false, export_blocked: '主键不导出' },
  {
    key: 'regular',
    label: '普通列表列',
    export: true,
    child_export_blocked: '明细列表未显示（字段 MASK 第 6 位未开启）',
  },
  { key: 'secret', label: '保密字段', export: false, export_blocked: '无读取权限' },
]
const model = {
  name: 'test',
  fields: fields.map((f) => ({ ...f, mask: '1111111111' })),
  default_layout: 1,
  layouts: [
    { id: 1, name: '默认', selections: [{ key: 'qty' }] },
    {
      id: 2,
      name: '自选',
      selections: ['code', 'id', 'regular', 'name', 'secret'].map((key) => ({ key })),
    },
    { id: 3, name: '空布局', selections: [{ key: 'id' }] },
  ],
} as unknown as Model
let app: App
let state: ReturnType<typeof useMoreActions>
let host: HTMLElement
const directory = vi.fn()
const preview = {
  rows: [1, 2, 3].map((i) => ({ name: 'N' + i, code: '000' + i, qty: String(i) })),
  total: 22,
}
const preset = {
  id: 'old',
  name: '旧方案',
  columns: ['secret', 'regular', 'name', 'qty'],
  format: 'txt',
  separator: 'TAB',
}
async function mount(qlcId = 2, child = true) {
  vi.mocked(api).mockImplementation(async (path, method, body) => {
    if (path.endsWith('/capabilities')) return { export: true, schema: { fields } }
    if (path.endsWith('/exports/preview')) return preview
    if (path.endsWith('/export-presets'))
      return method === 'POST' ? { ...(body as object), id: 'new' } : { presets: [preset] }
    if (method === 'DELETE') return {}
    if (path.endsWith('/exports')) return { id: 'f', filename: 'test.txt' }
    throw Error(path)
  })
  const context: ListContext = {
    table: 'test',
    qlcId,
    page: 8,
    pageSize: 20,
    rows: [{ id: '100' }],
    selectedIds: ['100'],
    appliedQuery: { filter: {}, sort: 'code,name', direction: 'desc,asc' },
    exportFilter: { name: { quick: 'test' } },
    parent: child ? { table: 'parent', id: '1' } : undefined,
    hasUnsavedChanges: false,
  }
  app = createApp({
    setup() {
      state = useMoreActions(
        { model, context, total: 100, save: async () => true, discard: async () => {} },
        vi.fn(),
      )
      return () =>
        state.action.value === 'export'
          ? h(MoreExportPanel, { state: state.exportState, onOpenDirectory: directory })
          : null
    },
  })
  host = document.createElement('div')
  app.mount(host)
  await nextTick()
  await state.open('export')
  await nextTick()
}
afterEach(() => {
  app.unmount()
  vi.clearAllMocks()
})
const headers = () => [...host.querySelectorAll('th')].map((el) => el.textContent)
function button(label: string) {
  const el = [...host.querySelectorAll('button')].find((n) =>
    n.textContent?.trim().startsWith(label),
  )
  if (!el) throw Error('缺少按钮 ' + label)
  return el
}
it('用已应用查询的前三行实时预览；开关保留位置、拖动排序、搜索添加和恢复当前布局', async () => {
  await mount()
  expect(state.exportState.summary).toContain('名称 包含 test')
  expect(state.exportState.summary).toContain('code desc、name asc')
  expect(vi.mocked(api).mock.calls.find(([p]) => p.endsWith('/preview'))?.[2]).toEqual({
    query: {
      filter: { name: { quick: 'test' } },
      sort: 'code,name',
      direction: 'desc,asc',
      scope: 'result',
      parent: { table: 'parent', id: '1' },
    },
  })
  expect(headers()).toEqual(['编码', '名称'])
  expect(host.querySelector('.blocked')?.textContent).toContain('明细列表未显示')
  state.exportState.add('regular')
  expect(state.exportState.displayed).not.toContain('regular')
  expect(host.querySelectorAll('tbody tr')).toHaveLength(3)
  expect(host.textContent).toContain('共 22 行')
  expect(host.querySelector('.blocked')?.textContent).toMatch(/主键.*id.*主键不导出.*无读取权限/)
  const rows = () => [...host.querySelectorAll('li')]
  const toggle = () =>
    host.querySelector<HTMLButtonElement>('[role=switch][aria-label=编码]')!.click()
  toggle()
  await nextTick()
  expect(rows()[0]!.textContent).toContain('已关闭')
  expect(rows()[1]!.querySelector('b')?.textContent).toBe('1')
  expect(headers()).toEqual(['名称'])
  toggle()
  await nextTick()
  rows()[0]!.querySelector('.handle')!.dispatchEvent(new Event('dragstart'))
  rows()[1]!.dispatchEvent(new Event('drop'))
  await nextTick()
  expect(headers()).toEqual(['名称', '编码'])
  expect(host.querySelector('tbody tr')?.textContent).toBe('N10001')
  button('+ 添加字段').click()
  await nextTick()
  expect(host.querySelector('.choices')?.textContent).not.toContain('普通列表列')
  const search = host.querySelector<HTMLInputElement>('[aria-label=搜索导出字段]')!
  search.value = 'QT'
  search.dispatchEvent(new Event('input'))
  await nextTick()
  expect(host.querySelectorAll('.choices button')).toHaveLength(1)
  button('数量').click()
  await nextTick()
  expect(headers()).toEqual(['名称', '编码', '数量'])
  button('恢复为列表字段').click()
  await nextTick()
  expect(headers()).toEqual(['编码', '名称'])
  expect(vi.mocked(api).mock.calls.filter(([p]) => p.endsWith('/preview'))).toHaveLength(1)
  button('查看导出目录').click()
  expect(directory).toHaveBeenCalled()
})
it('新旧方案按仍有权限的字段应用；保存关闭位置和文本分隔符，正式导出仅提交开启列', async () => {
  await mount()
  const s = state.exportState
  expect(host.querySelector<HTMLInputElement>('#export-separator')?.disabled).toBe(true)
  s.applyPreset('old')
  await nextTick()
  expect(headers()).toEqual(['名称', '数量'])
  expect(s.separator).toBe('TAB')
  const sep = host.querySelector<HTMLSelectElement>('#export-separator')!
  expect(sep.value).toBe('custom')
  sep.value = 'tab'
  sep.dispatchEvent(new Event('change'))
  expect(s.separator).toBe('\t')
  sep.value = 'custom'
  sep.dispatchEvent(new Event('change'))
  await nextTick()
  expect(s.canSubmit).toBe(false)
  const input = host.querySelector<HTMLInputElement>('[aria-label=自定义分隔符]')!
  input.value = '\\t'
  input.dispatchEvent(new Event('input'))
  s.toggle('name')
  expect(await s.savePreset('数量')).toBe(true)
  expect(api).toHaveBeenCalledWith('/a/lists/test/export-presets', 'POST', {
    name: '数量',
    parent: { table: 'parent', id: '1' },
    columns: ['qty'],
    field_order: ['name', 'qty'],
    format: 'txt',
    separator: '\\t',
  })
  s.applyPreset('')
  s.applyPreset('new')
  expect(s.displayed).toEqual(['name', 'qty'])
  expect(s.disabled).toEqual(['name'])
  await state.exportFile()
  expect(api).toHaveBeenCalledWith(
    '/a/lists/test/exports',
    'POST',
    expect.objectContaining({
      format: 'txt',
      columns: ['qty'],
      separator: '\\t',
      query: expect.objectContaining({ scope: 'result', filter: { name: { quick: 'test' } } }),
    }),
  )
  await s.deletePreset()
  expect(s.presetId).toBe('')
  expect(s.columns).toEqual(['code', 'name'])
})
it('布局只有不可导出列时保持空选，允许从其他字段添加', async () => {
  await mount(3)
  expect(state.exportState.canSubmit).toBe(false)
  expect(headers()).toEqual([])
  state.exportState.add('id')
  expect(state.exportState.canSubmit).toBe(false)
  state.exportState.add('qty')
  expect(state.exportState.canSubmit).toBe(true)
})

it('普通列表可开启仅明细禁止投影的列，旧方案仍按普通列表权限应用', async () => {
  await mount(2, false)
  expect(headers()).toEqual(['编码', '普通列表列', '名称'])
  state.exportState.applyPreset('old')
  await nextTick()
  expect(headers()).toEqual(['普通列表列', '名称', '数量'])
})
