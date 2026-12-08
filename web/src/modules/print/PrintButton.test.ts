import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import { api } from '../../api'
import PrintButton from './PrintButton.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
let app: App | undefined
let host: HTMLDivElement | undefined
afterEach(() => {
  app?.unmount()
  host?.remove()
  document.body.innerHTML = ''
  vi.mocked(api).mockReset()
})
async function settle() {
  for (let i = 0; i < 6; i++) {
    await Promise.resolve()
    await nextTick()
  }
}
function button(label: string) {
  return [...document.querySelectorAll('button')].find((b) => b.textContent?.trim() === label)!
}
it('uses explicit selection, remembers only via user action, and discards stale previews', async () => {
  const ids = ref([10])
  vi.mocked(api).mockImplementation(async (path) =>
    path.includes('/parameters?')
      ? { parameters: [] }
      : {
          templates: [
            { reference: 't7', name: '样例', type: 'O', fileurl: '/api/bc/reports/7/file' },
          ],
          preferred: 't7',
          default: 't7',
          notice: 'RE_REPORT',
        },
  )
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() => h(PrintButton, { table: 'sys_table', ids: ids.value, mode: 'O' }))
  app.use(ArcoVue)
  app.mount(host)
  await settle()
  button('打印').click()
  await settle()
  const select = document.querySelector('select')!
  expect(select.value).toBe('t7')
  vi.mocked(api).mockResolvedValue({
    html: '<html><body>安全</body></html>',
    rows: 1,
    template: 't7',
    warnings: [],
  })
  button('生成预览').click()
  await settle()
  expect(api).toHaveBeenLastCalledWith('/bc/print/sys_table/preview', 'POST', {
    ids: ['10'],
    mode: 'O',
    template: 't7',
    format: 'htm',
    parameters: {},
    direct: false,
  })
  const frame = document.querySelector('iframe')!
  expect(frame.getAttribute('sandbox')).toBe('allow-same-origin allow-modals')
  expect(frame.srcdoc).toContain('安全')
  button('保存打印偏好').click()
  await settle()
  expect(api).toHaveBeenLastCalledWith('/bc/print/sys_table/preference', 'PUT', {
    template: 't7',
    format: 'htm',
  })
  ids.value = [11]
  await settle()
  expect(document.querySelector('iframe')).toBeNull()
})
it('disables empty selections and unsaved records', async () => {
  host = document.createElement('div')
  document.body.append(host)
  const dirty = ref(true)
  const ids = ref([10])
  app = createApp(() =>
    h(PrintButton, { table: 'sys_table', ids: ids.value, mode: 'L', dirty: dirty.value }),
  )
  app.use(ArcoVue)
  app.mount(host)
  await settle()
  expect(button('打印').disabled).toBe(true)
  dirty.value = false
  ids.value = []
  await settle()
  expect(button('打印').disabled).toBe(true)
  expect(api).not.toHaveBeenCalled()
})
it('submits the applied list query when no rows are selected', async () => {
  const query = ref({ filter: { no: 'T0001' }, sort: 'no', direction: 'desc' })
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.includes('/parameters?')) return { parameters: [] }
    if (path.endsWith('/preview')) return { html: '<p>联系人甲</p>', rows: 1 }
    return {
      templates: [{ reference: 'ba179403', type: 'L', name: '联系人名单打印', fileurl: 'file' }],
      default: 'ba179403',
    }
  })
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(PrintButton, { table: 'demo_contact', ids: [], mode: 'L', query: query.value }),
  )
  app.use(ArcoVue)
  app.mount(host)
  await settle()
  expect(button('打印').disabled).toBe(false)
  expect(api).not.toHaveBeenCalled()
  button('打印').click()
  await settle()
  expect(document.querySelector('select')?.value).toBe('ba179403')
  button('生成预览').click()
  await settle()
  expect(api).toHaveBeenLastCalledWith('/bc/print/demo_contact/preview', 'POST', {
    ids: [],
    mode: 'L',
    template: 'ba179403',
    format: 'htm',
    parameters: {},
    direct: false,
    query: query.value,
  })
  expect(document.querySelector('iframe')?.srcdoc).toContain('联系人甲')
  query.value = { ...query.value, filter: { no: 'T0002' } }
  await settle()
  expect(document.querySelector('iframe')).toBeNull()
})
it('loads declared parameters, preserves dynamic defaults, and gates direct preview', async () => {
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.includes('/parameters?'))
      return {
        parameters: [
          { name: 'heading', kind: 'string', default: null },
          { name: 'factor', kind: 'number', default: 1 },
          { name: 'show', kind: 'boolean', default: true },
        ],
      }
    if (path.endsWith('/preview'))
      return { html: '<p>预览</p>', rows: 1, template: 't8', warnings: [] }
    return {
      templates: [{ reference: 't8', name: '参数', type: 'O', fileurl: 'file', allow_fg: true }],
      default: 't8',
      preferred: '',
      notice: '',
    }
  })
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() => h(PrintButton, { table: 'sys_table', ids: [10], mode: 'O' }))
  app.use(ArcoVue)
  app.mount(host)
  await settle()
  button('打印').click()
  await settle()
  button('直接预览').click()
  await settle()
  expect(api).toHaveBeenLastCalledWith('/bc/print/sys_table/preview', 'POST', {
    ids: ['10'],
    mode: 'O',
    template: 't8',
    format: 'htm',
    parameters: { factor: '1', show: true },
    direct: true,
  })
  const input = document.querySelector<HTMLInputElement>('#bc-param-heading')!
  input.value = '<新标题>'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  input.dispatchEvent(new Event('change', { bubbles: true }))
  await settle()
  expect(document.querySelector('iframe')).toBeNull()
  button('生成预览').click()
  await settle()
  expect(api).toHaveBeenLastCalledWith('/bc/print/sys_table/preview', 'POST', {
    ids: ['10'],
    mode: 'O',
    template: 't8',
    format: 'htm',
    parameters: { heading: '<新标题>', factor: '1', show: true },
    direct: false,
  })
})

it('无当前模式的模板、读取失败时隐藏打印，表/权限变化重取且丢弃旧结果', async () => {
  const table = ref('old')
  let resolveOld!: (value: unknown) => void
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.includes('/old/'))
      return new Promise((resolve) => {
        resolveOld = resolve
      })
    return { templates: [{ reference: 't2', type: 'L' }] }
  })
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() => h(PrintButton, { table: table.value, ids: [10], mode: 'O' })).use(ArcoVue)
  app.mount(host)
  expect(button('打印')).toBeUndefined()
  table.value = 'new'
  await settle()
  resolveOld({ templates: [{ reference: 't1', type: 'O' }] })
  await settle()
  expect(button('打印')).toBeUndefined()
  vi.mocked(api).mockResolvedValue({ templates: [{ reference: 't3', type: 'O' }] })
  window.dispatchEvent(new Event('xhsky-policy-changed'))
  await settle()
  expect(button('打印')).toBeDefined()
  vi.mocked(api).mockRejectedValue(new Error('失败'))
  window.dispatchEvent(new Event('xhsky-policy-changed'))
  await settle()
  expect(button('打印')).toBeUndefined()
})
