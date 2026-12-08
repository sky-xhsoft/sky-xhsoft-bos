import { createApp, nextTick, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../../api'
import AuditDialog from './AuditDialog.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('../system/options', () => ({ submitConfirmed: () => true }))
vi.mock('../../components/object/ObjectForm.vue', () => ({ default: { render: () => null } }))
vi.mock('../../components/object/ObjectChildTabs.vue', () => ({ default: { render: () => null } }))

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (error: Error) => void
  const promise = new Promise<T>((yes, no) => {
    resolve = yes
    reject = no
  })
  return { promise, resolve, reject }
}
const detail = {
  table: 'demo_quote',
  document: { id: 1, status: 3 },
  phaseId: 2,
  phases: [{ id: 2, version: 1, slots: [] }],
  comments: [],
  canDecide: true,
}
let app: App | undefined
let host: HTMLDivElement | undefined
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.resetAllMocks()
})

function mountDialog(props: {
  table?: string
  documentId?: number
  phaseId?: number
  onClose?: () => void
}) {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(AuditDialog, props).use(Arco)
  app.mount(host)
}

async function mount() {
  const action = deferred<{ message: string }>()
  const refresh = deferred<typeof detail>()
  let reads = 0
  vi.mocked(api).mockImplementation(async (path) => {
    if (path === '/d/actions') return action.promise
    if (path === '/d/documents/demo_quote/1') return ++reads === 1 ? detail : refresh.promise
    if (path === '/meta/demo_quote') return { fields: [], tabs: [] }
    throw Error(path)
  })
  const closed = vi.fn()
  mountDialog({ table: 'demo_quote', documentId: 1, onClose: closed })
  const button = (label: string) =>
    [...document.querySelectorAll<HTMLButtonElement>('.d-audit-toolbar button')].find(
      (b) => b.textContent?.trim() === label,
    )!
  await vi.waitFor(() => expect(button('批准(A)')?.disabled).toBe(false))
  return { action, refresh, closed, button }
}

it('disables closing through the decision and refreshed detail, then closes once ready', async () => {
  const { action, refresh, closed, button } = await mount()
  button('批准(A)').click()
  await nextTick()
  expect(button('关闭').disabled).toBe(true)
  button('关闭').click()
  expect(closed).not.toHaveBeenCalled()
  action.resolve({ message: '审批已通过' })
  await vi.waitFor(() =>
    expect(
      vi.mocked(api).mock.calls.filter(([path]) => path === '/d/documents/demo_quote/1'),
    ).toHaveLength(2),
  )
  expect(button('关闭').disabled).toBe(true)
  refresh.resolve({ ...detail, document: { id: 1, status: 2 }, canDecide: false })
  await vi.waitFor(() => expect(button('关闭').disabled).toBe(false))
  button('关闭').click()
  expect(closed).toHaveBeenCalledTimes(1)
})

it('releases closing after a failed decision while retaining the error', async () => {
  const { action, closed, button } = await mount()
  button('批准(A)').click()
  await nextTick()
  expect(button('关闭').disabled).toBe(true)
  action.reject(Error('审批请求失败'))
  await vi.waitFor(() => expect(button('关闭').disabled).toBe(false))
  expect(document.querySelector('.d-audit-modal')?.textContent).toContain('审批请求失败')
  button('关闭').click()
  expect(closed).toHaveBeenCalledTimes(1)
})

it('retains failed decision text and reuses its idempotency key with the original phase version', async () => {
  const { action, button } = await mount()
  const input = document.querySelector<HTMLInputElement>('[aria-label="审批批复"]')!
  input.value = '原审批意见'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  button('批准(A)').click()
  await nextTick()
  action.reject(Error('网络失败'))
  await vi.waitFor(() => expect(button('关闭').disabled).toBe(false))
  expect(input.value).toBe('原审批意见')
  button('批准(A)').click()
  await vi.waitFor(() =>
    expect(vi.mocked(api).mock.calls.filter(([p]) => p === '/d/actions')).toHaveLength(2),
  )
  const calls = vi.mocked(api).mock.calls.filter(([p]) => p === '/d/actions')
  expect(calls[0]![2]).toEqual({ action: 'accept', phaseId: 2, version: 1, comments: '原审批意见' })
  expect(calls[1]).toEqual(calls[0])
})

it('reports a missing document target without fetching an implicit demo table', async () => {
  mountDialog({ documentId: 1 })
  await vi.waitFor(() =>
    expect(document.querySelector('.d-audit-modal')?.textContent).toContain('请选择单据表和记录'),
  )
  expect(api).not.toHaveBeenCalled()
})

it('loads a phase without a table prop and resolves its actual document', async () => {
  vi.mocked(api).mockImplementation(async (path) => {
    if (path === '/d/phases/2') return detail
    if (path === '/data/demo_quote/1') return detail.document
    if (path === '/meta/demo_quote') return { fields: [], tabs: [] }
    throw Error(path)
  })
  mountDialog({ phaseId: 2 })
  await vi.waitFor(() => expect(api).toHaveBeenCalledWith('/meta/demo_quote'))
  expect(api).toHaveBeenCalledWith('/d/phases/2')
  expect(api).toHaveBeenCalledWith('/data/demo_quote/1')
  expect(vi.mocked(api).mock.calls.some(([path]) => path.includes('d_demo'))).toBe(false)
})
