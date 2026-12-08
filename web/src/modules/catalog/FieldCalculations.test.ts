import { createApp, nextTick } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../../api'
import FieldCalculations from './FieldCalculations.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
afterEach(() => vi.resetAllMocks())
function mount(table: string) {
  const host = document.createElement('div')
  const app = createApp(FieldCalculations, { table, id: 23 })
  app.mount(host)
  async function click(label: string) {
    const button = [...host.querySelectorAll('button')].find(
      (b) => b.textContent?.trim() === label,
    )!
    button.click()
    await Promise.resolve()
    await nextTick()
  }
  return { host, app, click }
}
it('keeps the field version and saves edited rollup filters', async () => {
  const definition = {
    mode: 'aggregate',
    timing: 'save',
    source_form: 'items',
    relation: 'parent_id',
    aggregate: 'COUNT',
  }
  vi.mocked(api)
    .mockResolvedValueOnce([{ id: 9, version: '77', definition }])
    .mockResolvedValueOnce({})
    .mockResolvedValueOnce([])
  const { host, click, app } = mount('sys_column')
  await click('字段计算与汇总')
  await click('明细汇总')
  const filter = host.querySelector('input[placeholder]') as HTMLInputElement
  filter.value = 'detail.isactive == "Y"'
  filter.dispatchEvent(new Event('input'))
  await click('保存草稿')
  expect(api).toHaveBeenCalledWith('/fields/23/calculation', 'PUT', {
    id: 9,
    version: '77',
    definition: { ...definition, filter: filter.value },
  })
  app.unmount()
})
it('switches a numeric threshold to a tenant parameter without submitting the old literal', async () => {
  vi.mocked(api)
    .mockResolvedValueOnce([
      { id: 7, version: 'x', code: 'cap', definition: { type: 'N', value: '0' } },
    ])
    .mockRejectedValueOnce(new Error('草稿已更改，请刷新'))
  const { host, click, app } = mount('sys_table')
  await click('字段计算参数')
  await click('cap')
  const checkbox = host.querySelector('input[type=checkbox]') as HTMLInputElement
  checkbox.checked = true
  checkbox.dispatchEvent(new Event('change'))
  await nextTick()
  const name = [...host.querySelectorAll<HTMLInputElement>('input:not([type=checkbox])')].at(-1)!
  name.value = 'order.cap'
  name.dispatchEvent(new Event('input'))
  await click('保存草稿')
  expect(api).toHaveBeenCalledWith('/forms/23/parameters', 'PUT', {
    id: 7,
    version: 'x',
    code: 'cap',
    definition: { type: 'N', tenant_parameter: 'order.cap' },
  })
  expect(host.querySelector('[role=alert]')?.textContent).toContain('刷新')
  app.unmount()
})
it('saves the business-readable flag only when ticked', async () => {
  vi.mocked(api)
    .mockResolvedValueOnce([
      { id: 7, version: 'x', code: 'deal_target', definition: { type: 'N', value: '1' } },
    ])
    .mockResolvedValue({ id: 7 })
  const { host, click, app } = mount('sys_table')
  await click('字段计算参数')
  await click('deal_target')
  const boxes = host.querySelectorAll('input[type=checkbox]')
  const readable = boxes[boxes.length - 1] as HTMLInputElement
  readable.checked = true
  readable.dispatchEvent(new Event('change'))
  await nextTick()
  await click('保存草稿')
  expect(api).toHaveBeenCalledWith('/forms/23/parameters', 'PUT', {
    id: 7,
    version: 'x',
    code: 'deal_target',
    definition: { type: 'N', value: '1', business_readable: true },
  })
  app.unmount()
})

it('keeps the actual field formula editable with its saved version', async () => {
  const definition = { mode: 'formula', timing: 'save', expression: 'amount * 2' }
  vi.mocked(api)
    .mockResolvedValueOnce([{ id: 9, version: '77', definition }])
    .mockResolvedValueOnce({})
    .mockResolvedValueOnce([])
  const { host, click, app } = mount('sys_column')
  await click('字段计算与汇总')
  await click('字段公式')
  const expression = host.querySelector('input[maxlength="2048"]') as HTMLInputElement
  expect(expression.value).toBe('amount * 2')
  expression.value = 'amount * 3'
  expression.dispatchEvent(new Event('input'))
  await click('保存草稿')
  expect(api).toHaveBeenCalledWith('/fields/23/calculation', 'PUT', {
    id: 9,
    version: '77',
    definition: { ...definition, expression: 'amount * 3' },
  })
  app.unmount()
})
