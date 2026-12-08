import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, type App, reactive } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import ObjectLogs from './ObjectLogs.vue'

const { api } = vi.hoisted(() => ({ api: vi.fn() }))
vi.mock('../../views/dataSources', () => ({ dataApi: api }))
let app: App
let host: HTMLDivElement
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.clearAllMocks()
})
async function mount(request: unknown, options: { total?: number; props?: object } = {}) {
  api.mockResolvedValue({
    rows: [{ id: 1, action: 'M', actor: '管理员', time: '2026-11-15', request }],
    total: options.total ?? 1,
  })
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(ObjectLogs, {
      groups: [],
      isNew: false,
      table: 'demo_contact',
      id: 1,
      active: true,
      modelValue: {},
      ...options.props,
    }),
  ).use(ArcoVue)
  app.mount(host)
  await new Promise((resolve) => setTimeout(resolve, 0))
  await nextTick()
}
it('expands request with original method/path, formats JSON, and collapses long bodies', async () => {
  const body = { name: '甲', notes: '<b>文本</b>', items: Array.from({ length: 16 }, (_, i) => i) }
  await mount({ method: 'PATCH', path: '/api/data/demo_contact/1', body, truncated: true })
  expect(host.querySelector('pre')).toBeNull()
  host.querySelector<HTMLButtonElement>('.arco-table-expand-btn')!.click()
  await nextTick()
  expect(host.querySelector('.request-location')!.textContent).toContain(
    'PATCH /api/data/demo_contact/1',
  )
  expect(host.textContent).toContain('已截断')
  expect(host.querySelector('pre')!.textContent!.split('\n')).toHaveLength(12)
  const expand = host.querySelector<HTMLButtonElement>('button[aria-label="展开"]')!
  expand.click()
  await nextTick()
  expect(host.querySelector('pre')!.textContent).toBe(JSON.stringify(body, null, 2))
  expect(host.querySelector('pre b')).toBeNull()
  host.querySelector<HTMLButtonElement>('.arco-table-expand-btn')!.click()
  await nextTick()
  expect(host.querySelector('pre')).toBeNull()
})
it('shows the legacy empty state only after expanding a row', async () => {
  await mount(null)
  expect(host.textContent).not.toContain('无请求记录')
  host.querySelector<HTMLButtonElement>('.arco-table-expand-btn')!.click()
  await nextTick()
  expect(host.textContent).toContain('无请求记录')
})
it('formats delete query parameters when no JSON body was submitted', async () => {
  await mount({ method: 'DELETE', path: '/api/data/demo_contact/1', query: { parent_id: '2' } })
  host.querySelector<HTMLButtonElement>('.arco-table-expand-btn')!.click()
  await nextTick()
  expect(host.querySelector('pre')!.textContent).toBe('{\n  "parent_id": "2"\n}')
})

it('keeps history on page errors, resets for a new record and ignores its older response', async () => {
  const props = reactive({ id: 1 })
  await mount(null, { total: 21, props })
  expect(api).toHaveBeenCalledWith('/data/demo_contact/1/logs?page=1', 'GET', undefined, {
    signal: expect.any(AbortSignal),
  })
  let resolveOld!: (value: unknown) => void
  api.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        resolveOld = resolve
      }),
  )
  const second = [...host.querySelectorAll<HTMLElement>('.arco-pagination-item')].find(
    (el) => el.textContent?.trim() === '2',
  )!
  second.click()
  await nextTick()
  expect(api).toHaveBeenCalledWith('/data/demo_contact/1/logs?page=2', 'GET', undefined, {
    signal: expect.any(AbortSignal),
  })
  api.mockRejectedValueOnce(new Error('新记录日志读取失败'))
  props.id = 2
  await nextTick()
  await nextTick()
  expect(api).toHaveBeenCalledWith('/data/demo_contact/2/logs?page=1', 'GET', undefined, {
    signal: expect.any(AbortSignal),
  })
  expect(host.textContent).toContain('新记录日志读取失败')
  resolveOld({
    rows: [{ id: 99, actor: '迟到旧数据', action: 'A', time: '2026-01-01' }],
    total: 30,
  })
  await nextTick()
  expect(host.textContent).not.toContain('迟到旧数据')
  expect(host.textContent).toContain('暂无操作日志')
})
it('retains current rows when a later page fails', async () => {
  await mount(null, { total: 21 })
  api.mockRejectedValueOnce(new Error('翻页失败'))
  ;[...host.querySelectorAll<HTMLElement>('.arco-pagination-item')]
    .find((el) => el.textContent?.trim() === '2')!
    .click()
  await nextTick()
  await nextTick()
  expect(host.textContent).toContain('翻页失败')
  expect(host.textContent).toContain('管理员')
})
