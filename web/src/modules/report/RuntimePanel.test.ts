import Arco from '@arco-design/web-vue'
import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, type App } from 'vue'
import { ApiError } from '../../api'
import { getDefinition, type DefinitionView } from './definition'
import { exportReport, runReport } from './runtime'
import RuntimePanel from './RuntimePanel.vue'

vi.mock('./definition', async (original) => ({
  ...(await original<object>()),
  getDefinition: vi.fn(),
}))
vi.mock('./runtime', async (original) => ({
  ...(await original<object>()),
  exportReport: vi.fn(),
  runReport: vi.fn(),
}))

const view: DefinitionView = {
  name: '统计表',
  revision: 3,
  source_table: 'test',
  fields: [],
  dimensions: [],
  facts: [],
  warnings: [],
  runtime_status: 'ready',
  can_export: true,
}
let host: HTMLDivElement
let app: App

function mount(fromEditor = false) {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() => h(RuntimePanel, { id: 1, fromEditor })).use(Arco)
  app.mount(host)
}
function button(label: string) {
  const control = [...host.querySelectorAll('button')].find((b) => b.textContent?.trim() === label)
  expect(control).toBeDefined()
  return control!
}
afterEach(() => {
  app.unmount()
  host.remove()
  vi.resetAllMocks()
})

it('guides an editor to publish a draft before opening the run view', async () => {
  vi.mocked(getDefinition).mockRejectedValue(new ApiError('记录不存在或不在允许范围内', 403))
  mount(true)
  await vi.waitFor(() => expect(host.textContent).toContain('重新装载系统结构后生效'))
  expect(getDefinition).toHaveBeenCalledWith(1, false, true)
  expect(host.textContent).toContain('记录不存在或不在允许范围内')
})

it('shows how to complete an empty report definition', async () => {
  vi.mocked(getDefinition).mockResolvedValue({ ...view, runtime_status: 'empty' })
  mount()
  await vi.waitFor(() => expect(host.textContent).toContain('在报表配置中添加度量'))
  expect(button('运行查询').disabled).toBe(true)
  expect(button('导出CSV').disabled).toBe(true)
})

it('keeps the generated result visible after export', async () => {
  vi.mocked(getDefinition).mockResolvedValue(view)
  vi.mocked(runReport).mockResolvedValue({
    name: view.name,
    revision: view.revision,
    source_rows: 1,
    columns: [{ key: 'f0', label: '周金额', axis: 'F' }],
    rows: [{ f0: '4' }],
  })
  mount()
  await vi.waitFor(() => expect(button('运行查询').disabled).toBe(false))
  button('运行查询').click()
  await vi.waitFor(() => expect(host.querySelector('[data-testid=ba-result]')).not.toBeNull())
  button('导出CSV').click()
  await vi.waitFor(() => expect(button('导出CSV').disabled).toBe(false))
  expect(exportReport).toHaveBeenCalledWith(
    1,
    false,
    { revision: 3, filters: [], parameters: {} },
    'csv',
    'pivot',
  )
  expect(host.querySelector('[data-testid=ba-result]')?.textContent).toContain('4')
})
