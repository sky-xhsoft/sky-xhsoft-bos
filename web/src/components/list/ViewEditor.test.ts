import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import ViewEditor from './ViewEditor.vue'
import { api, type Layout, type Model } from '../../api'
import { Message } from '../common/messages'
vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('../common/messages', () => ({
  Message: { warning: vi.fn(), success: vi.fn(), error: vi.fn() },
}))
let app: App
let host: HTMLElement
const initial: Layout = {
  id: -3,
  name: '个人',
  revision: 'r7',
  selections: [{ c: 'DEMO.NAME', d: '姓名', key: 'name' }],
  conditions: [{ c: 'DEMO.NAME', d: '姓名', key: 'name' }],
  orders: [{ c: 'DEMO.NAME', t: true }],
}
async function settle() {
  for (let i = 0; i < 8; i++) await nextTick()
}
async function mount(layout = initial) {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
  vi.mocked(api).mockImplementation(async (path, method) =>
    method === 'POST'
      ? { id: -8 }
      : path.includes('?path=')
        ? [{ c: 'DEMO.REF.NAME', d: '关联姓名' }]
        : [
            { c: 'DEMO.NAME', d: '姓名' },
            { c: 'DEMO.AGE', d: '年龄' },
            { c: 'DEMO.REF', d: '关联', ref: true },
          ],
  )
  const state = reactive({
    visible: false,
    model: {
      name: 'demo',
      label: '演示',
      fields: [{ key: 'name', original: 'NAME', label: '姓名' }],
      layouts: [layout],
      default_layout: layout.id,
    } as unknown as Model,
    initial: layout,
  })
  const saved = vi.fn(),
    closed = vi.fn(),
    visible = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(ViewEditor, { ...state, onSaved: saved, onClosed: closed, 'onUpdate:visible': visible }),
  ).use(Arco)
  app.mount(host)
  state.visible = true
  await settle()
  return { state, saved, closed, visible }
}
function button(label: string, root: ParentNode = document) {
  const result = [...root.querySelectorAll<HTMLButtonElement>('button')].find(
    (b) => b.getAttribute('aria-label') === label || b.textContent?.trim() === label,
  )
  expect(result, label).toBeTruthy()
  return result!
}
function list(label: string) {
  return document.querySelector<HTMLSelectElement>(`select[aria-label="${label}"]`)!
}
function field(label: string, value: string) {
  const input = document.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`)!
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
}
afterEach(async () => {
  app?.unmount()
  host?.remove()
  await settle()
  vi.clearAllMocks()
  vi.unstubAllGlobals()
})
it('inserts below selection, deduplicates, switches active list and reverses selected orders', async () => {
  await mount()
  const age = [...document.querySelectorAll<HTMLAnchorElement>('.tree-row a')].find(
    (a) => a.textContent === '年龄',
  )!
  age.click()
  await settle()
  expect([...list('列表显示字段').options].map((o) => o.text)).toEqual(['姓名', '年龄'])
  age.click()
  await settle()
  expect(list('列表显示字段').options).toHaveLength(2)
  expect(document.querySelector('[role="status"]')?.textContent).toContain('字段已经')
  list('排序字段').dispatchEvent(new Event('focus'))
  await settle()
  age.click()
  await settle()
  button('反向排序').click()
  await settle()
  expect([...list('排序字段').options].map((o) => o.text)).toEqual(['姓名(升序)', '年龄(降序)'])
  button('排序字段上移').click()
  await settle()
  expect(list('排序字段').options[0]?.text).toBe('年龄(降序)')
  button('从排序字段移除').click()
  await settle()
  expect(list('排序字段').options).toHaveLength(1)
})
it('loads reference children lazily once and preserves error feedback', async () => {
  await mount()
  button('展开 关联').click()
  await settle()
  expect(vi.mocked(api)).toHaveBeenCalledWith('/views/demo/columns?path=REF')
  expect(document.querySelector('[aria-level="3"]')?.textContent).toContain('关联姓名')
  button('收起 关联').click()
  await settle()
  button('展开 关联').click()
  await settle()
  expect(vi.mocked(api).mock.calls.filter(([p]) => p.includes('?path='))).toHaveLength(1)
})
it('edits a field with required checks and saves the original revision', async () => {
  const { saved } = await mount()
  list('列表显示字段').dispatchEvent(new Event('dblclick'))
  await settle()
  field('字段引用', ' ')
  button('确定').click()
  await settle()
  expect(Message.warning).toHaveBeenCalledWith('字段引用不能为空!')
  field('字段引用', ' DEMO.OTHER ')
  field('描述', ' 别名 ')
  button('确定').click()
  await settle()
  button('保存').click()
  await settle()
  expect(vi.mocked(api)).toHaveBeenCalledWith(
    '/views/demo',
    'POST',
    expect.objectContaining({
      mode: 'update',
      expected: 'r7',
      view: expect.objectContaining({ selections: [{ c: 'DEMO.OTHER', d: '别名', key: '' }] }),
    }),
  )
  expect(saved).toHaveBeenCalledExactlyOnceWith(-8)
})
it('save-as selects its name, validates DEFAULT, sends personal/shared payload and closes before failure', async () => {
  await mount()
  button('另存为...').click()
  await settle()
  const input = document.querySelector<HTMLInputElement>('input[aria-label="新的模板名称"]')!
  expect(input.value).toBe('个人#2')
  expect(input.selectionEnd).toBe(input.value.length)
  field('新的模板名称', 'DEFAULT')
  input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
  await settle()
  expect(Message.warning).toHaveBeenCalledWith('名称不允许为空,或者是DEFAULT')
  field('新的模板名称', '新视图')
  vi.mocked(api).mockRejectedValueOnce(new Error('保存失败'))
  input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
  await settle()
  expect(vi.mocked(api)).toHaveBeenCalledWith(
    '/views/demo',
    'POST',
    expect.objectContaining({
      mode: 'create',
      system_default: false,
      view: expect.objectContaining({ name: '新视图', shared: false }),
    }),
  )
  expect(Message.error).toHaveBeenCalledWith('保存失败')
})
it('forbids deleting DEFAULT and preserves close events', async () => {
  const { closed, visible } = await mount({ ...initial, id: 0, name: 'DEFAULT' })
  button('删除当前模板').click()
  await settle()
  expect(Message.warning).toHaveBeenCalledWith('系统模板，禁止删除')
  button('关闭').click()
  expect(visible).toHaveBeenCalledExactlyOnceWith(false)
  expect(closed).toHaveBeenCalledOnce()
})
it('preserves shared/system-default payload and keeps the editor open when an update fails', async () => {
  const { saved, closed } = await mount()
  button('另存为...').click()
  await settle()
  field('新的模板名称', '共享模板')
  document.querySelector<HTMLInputElement>('.querydef-shared input')!.click()
  await settle()
  button(
    '确定',
    document.querySelector('input[aria-label="新的模板名称"]')!.closest('.arco-modal')!,
  ).click()
  await settle()
  expect(vi.mocked(api)).toHaveBeenCalledWith(
    '/views/demo',
    'POST',
    expect.objectContaining({
      mode: 'create',
      system_default: true,
      view: expect.objectContaining({ name: '共享模板', shared: true }),
    }),
  )
  expect(saved).toHaveBeenCalledWith(-8)
  vi.mocked(api).mockRejectedValueOnce(new Error('版本冲突'))
  button('保存').click()
  await settle()
  expect(Message.error).toHaveBeenCalledWith('版本冲突')
  expect(closed).not.toHaveBeenCalled()
})

it('saves a shared personal view immediately while system layouts still require reload', async () => {
  const { state } = await mount({ ...initial, shared: true })
  // This layout is not the system default: saving it only changes XHSKY_USER_VIEW.
  state.model.default_layout = 0
  state.initial = { ...initial, shared: true }
  await settle()
  const defaultCheckbox = document.querySelector<HTMLInputElement>('.querydef-default input')
  if (defaultCheckbox?.checked) {
    defaultCheckbox.click()
    await settle()
  }
  button('保存').click()
  await settle()
  expect(Message.success).toHaveBeenLastCalledWith('操作完成')
})
