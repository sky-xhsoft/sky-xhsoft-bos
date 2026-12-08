import Arco from '@arco-design/web-vue'
import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h } from 'vue'
import type { Field } from '../../api'
import ReportQueryPanel from './ReportQueryPanel.vue'
import {
  dateBounds,
  dateCondition,
  getReportHistory,
  getReportQuery,
  submitReport,
  type ReportHistory,
  type ReportQuery,
} from './reportQuery'

vi.mock('./reportQuery', async (original) => ({
  ...(await original<object>()),
  getReportQuery: vi.fn(),
  getReportHistory: vi.fn(),
  submitReport: vi.fn(),
}))

const base: ReportQuery = {
  id: 1,
  name: '报表甲',
  description: '客户成交额查询',
  revision: 5,
  templates: [
    { id: 1, name: '报表甲' },
    { id: 2, name: '报表乙' },
  ],
  conditions: [
    {
      key: 'classname',
      field: { key: 'classname', label: '团队', type: 'text' } as Field,
      required: true,
      default: { input: 'G7A' },
    },
  ],
  can_modify: false,
  can_export: false,
  runtime_status: 'ready',
  warnings: [],
  dimensions: [],
  dimension_limit: 0,
  preferred_dimensions: [],
}
const empty: ReportHistory = {
  items: [],
  can_download: false,
  statistics: { last_ms: 0, last_rows: 0, average_ms: 0, average_rows: 0 },
  quota: { total_bytes: 209715200, used_bytes: 0, remaining_bytes: 209715200, source: 'default' },
}

const host = document.createElement('div')
let app: ReturnType<typeof createApp> | undefined
function button(name: string) {
  return [...host.querySelectorAll('button')].find((b) => b.textContent?.trim() === name)
}
afterEach(() => {
  app?.unmount()
  app = undefined
  host.remove()
  vi.resetAllMocks()
})

it('switches templates, submits the selected defaults and shows the resulting history', async () => {
  vi.mocked(getReportQuery)
    .mockResolvedValueOnce(base)
    .mockResolvedValueOnce({ ...base, id: 2, description: '带筛选的客户成交额' })
  vi.mocked(getReportHistory)
    .mockResolvedValueOnce(empty)
    .mockResolvedValueOnce(empty)
    .mockResolvedValueOnce({
      ...empty,
      items: [
        {
          name: '报表乙.html',
          status: 'succeeded',
          run_id: '99',
          size_bytes: 1024,
          created_at: '2026-11-18T12:00:00Z',
          pivot: false,
        },
      ],
    })
  vi.mocked(submitReport).mockResolvedValue({ run_id: '99', status: 'queued' })
  document.body.append(host)
  app = createApp(() => h(ReportQueryPanel, { id: 1 })).use(Arco)
  app.mount(host)
  await vi.waitFor(() => expect(host.textContent).toContain('客户成交额查询'))
  await vi.waitFor(() => expect(button('多维数据表')?.disabled).toBe(false))
  expect(button('快速导出')?.disabled).toBe(true)
  expect(button('修改报表模板')).toBeUndefined()
  expect(button('添加过滤')).toBeUndefined()
  const select = host.querySelector('select')!
  select.value = '2'
  select.dispatchEvent(new Event('change'))
  await vi.waitFor(() => expect(host.textContent).toContain('带筛选的客户成交额'))
  await vi.waitFor(() => expect(button('多维数据表')?.disabled).toBe(false))
  expect(getReportQuery).toHaveBeenLastCalledWith(1, 2)
  expect(host.querySelector<HTMLInputElement>('input[aria-label="团队"]')?.value).toBe('G7A')
  button('多维数据表')!.click()
  await vi.waitFor(() => expect(host.querySelector('a')?.textContent).toBe('报表乙.html'))
  expect(host.querySelector('a')?.getAttribute('href')).toBe('/api/e/report-query/2/history/99')
  expect(host.querySelector('a[download]')).toBeNull()
  expect(submitReport).toHaveBeenCalledWith(2, {
    revision: 5,
    conditions: { classname: { input: 'G7A' } },
  })
})

it('uses the original compact date ranges and open bounds', () => {
  expect(dateCondition('2026-11-10', '2026-11-18')).toEqual({ input: '20261110~20261118' })
  expect(dateBounds(dateCondition('2026-11-10', ''))).toEqual(['20261110', ''])
  expect(dateBounds(dateCondition('', '2026-11-18'))).toEqual(['', '20261118'])
  expect(dateBounds({ input: '=2026-11-18' })).toEqual(['20261118', '20261118'])
  expect(dateCondition('', '')).toBeNull()
})

it('asks for dimensions before submitting a limited template', async () => {
  vi.mocked(getReportQuery).mockResolvedValue({
    ...base,
    dimensions: [
      { id: 11, description: '联系人', position_: 'V' },
      { id: 12, description: '产品', position_: 'H' },
    ],
    dimension_limit: 1,
    preferred_dimensions: [11],
  })
  vi.mocked(getReportHistory).mockResolvedValue(empty)
  vi.mocked(submitReport).mockResolvedValue({ run_id: '99', status: 'queued' })
  document.body.append(host)
  app = createApp(() => h(ReportQueryPanel, { id: 1 })).use(Arco)
  app.mount(host)
  await vi.waitFor(() => expect(button('多维数据表')?.disabled).toBe(false))
  button('多维数据表')!.click()
  await vi.waitFor(() => expect(document.body.textContent).toContain('最多选择 1 项，已选 1 项'))
  expect(submitReport).not.toHaveBeenCalled()
  const confirm = [...document.body.querySelectorAll('button')].find(
    (item) => item.textContent?.trim() === '生成多维数据表',
  )
  expect(confirm).toBeDefined()
  confirm!.click()
  await vi.waitFor(() =>
    expect(submitReport).toHaveBeenCalledWith(1, {
      revision: 5,
      conditions: { classname: { input: 'G7A' } },
      dimension_ids: [11],
    }),
  )
})

it('requests the configured report template on entry through a managed binding', async () => {
  vi.mocked(getReportQuery).mockResolvedValue(base)
  vi.mocked(getReportHistory).mockResolvedValue(empty)
  document.body.append(host)
  app = createApp(() => h(ReportQueryPanel, { id: 1, boundTemplate: true })).use(Arco)
  app.mount(host)
  await vi.waitFor(() => expect(getReportQuery).toHaveBeenCalledWith(1, 1))
})
