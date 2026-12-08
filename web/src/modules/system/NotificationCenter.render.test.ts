import { createApp, defineComponent, h, nextTick, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../../api'
import NotificationCenter from './NotificationCenter.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('@arco-design/web-vue', async (original) => ({
  ...(await original<typeof import('@arco-design/web-vue')>()),
  Notification: { info: vi.fn(), clear: vi.fn() },
}))
vi.mock('../workflow/AuditDialog.vue', () => ({
  __esModule: true,
  default: defineComponent({
    props: {
      phaseId: { type: Number, default: undefined },
      table: { type: String, default: undefined },
      documentId: { type: Number, default: undefined },
    },
    setup: (props) => () => h('output', { class: 'audit-target' }, JSON.stringify(props)),
  }),
}))

const item = (category: 'approval' | 'workflow' | 'job') => ({
  key: `${category}:1`,
  category,
  title: `${category}标题`,
  summary: `${category}摘要`,
  actor: '管理员',
  time: new Date().toISOString(),
  unread: true,
  tone: 'success',
  ...(category === 'approval' ? { phase_id: 7 } : {}),
  ...(category === 'workflow' ? { table: 't_document', document_id: 8 } : {}),
})
const sources = [
  { key: 'approval', title: '待我审批', empty_text: '没有待您审批的单据' },
  { key: 'workflow', title: '工作流通知', empty_text: '暂无工作流通知' },
  { key: 'job', title: '后台任务', empty_text: '暂无后台任务消息' },
]
const feed = () => ({
  sources,
  approval: [item('approval')],
  workflow: [item('workflow')],
  job: [item('job')],
  unread: { approval: 1, workflow: 1, job: 1 },
})
const empty = () => ({
  sources,
  approval: [],
  workflow: [],
  job: [],
  unread: { approval: 0, workflow: 0, job: 0 },
})
let app: App | undefined
let host: HTMLDivElement | undefined
beforeEach(() => {
  vi.mocked(api).mockImplementation(async (path) =>
    path === '/me/notifications/read' ? {} : feed(),
  )
})
afterEach(() => {
  app?.unmount()
  host?.remove()
  app = undefined
  vi.restoreAllMocks()
  vi.resetAllMocks()
})
async function mount() {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(NotificationCenter).use(Arco)
  app.mount(host)
  await nextTick()
}
function button(label: string, root: ParentNode = document) {
  const found = [...root.querySelectorAll<HTMLButtonElement>('button')].find(
    (node) => node.textContent?.trim() === label,
  )
  expect(found, label).toBeDefined()
  return found!
}
async function openPanel() {
  document.querySelector<HTMLButtonElement>('.notification-bell')!.click()
  await vi.waitFor(() => expect(document.querySelector('.notification-panel')).not.toBeNull())
}
async function tab(title: string, root: Element) {
  const found = [...root.querySelectorAll<HTMLElement>('.arco-tabs-tab')].find((node) =>
    node.textContent?.includes(title),
  )
  expect(found).toBeDefined()
  found!.click()
  await nextTick()
}

describe('消息中心的两处条目调用方', () => {
  it.each([
    ['approval', '待我审批', { phaseId: 7 }],
    ['workflow', '工作流通知', { table: 't_document', documentId: 8 }],
  ] as const)(
    '打开%s时以原key标读并向审批窗口传入原目标，标读失败也能打开',
    async (category, title, target) => {
      await mount()
      await openPanel()
      const panel = document.querySelector('.notification-panel')!
      await tab(title, panel)
      vi.mocked(api).mockRejectedValueOnce(new Error('标读失败'))
      button(`${category}标题${category}摘要管理员 · 刚刚`, panel).click()
      await vi.waitFor(() => expect(document.querySelector('.audit-target')).not.toBeNull())
      expect(api).toHaveBeenCalledWith('/me/notifications/read', 'POST', {
        keys: [`${category}:1`],
      })
      expect(JSON.parse(document.querySelector('.audit-target')!.textContent!)).toMatchObject(
        target,
      )
    },
  )

  it('任务条目只标读并更新未读样式，全量列表仍走相同处理并支持全部标读', async () => {
    await mount()
    await openPanel()
    const panel = document.querySelector('.notification-panel')!
    await tab('后台任务', panel)
    const job = button('job标题job摘要管理员 · 刚刚', panel)
    expect(job.classList.contains('unread')).toBe(true)
    job.click()
    await vi.waitFor(() => expect(job.classList.contains('unread')).toBe(false))
    expect(api).toHaveBeenCalledWith('/me/notifications/read', 'POST', { keys: ['job:1'] })
    expect(document.querySelector('.audit-target')).toBeNull()
    button('查看全部 →', panel).click()
    await vi.waitFor(() => expect(document.querySelector('.notification-modal')).not.toBeNull())
    expect(api).toHaveBeenCalledWith('/me/notifications?limit=200')
    const modal = document.querySelector('.notification-modal')!
    await vi.waitFor(() => expect(modal.querySelector('.notification-list-full')).not.toBeNull())
    const fullJob = button('job标题job摘要管理员 · 刚刚', modal)
    fullJob.click()
    await vi.waitFor(() => expect(fullJob.classList.contains('unread')).toBe(false))
    vi.mocked(api).mockImplementation(async (path) =>
      path === '/me/notifications/read' ? {} : empty(),
    )
    button('全部标为已读', modal).click()
    await vi.waitFor(() => expect(modal.querySelector('.notification-list')).toBeNull())
    expect(api).toHaveBeenCalledWith('/me/notifications/read', 'POST', { all: true })
    expect(modal.textContent).toContain('暂无后台任务消息')
  })

  it('首次加载时显示加载/错误提示，来源标签只取自响应', async () => {
    let reject!: (error: Error) => void
    vi.mocked(api).mockImplementation(
      () =>
        new Promise((_, no) => {
          reject = no
        }),
    )
    await mount()
    await openPanel()
    const panel = document.querySelector('.notification-panel')!
    expect(panel.textContent).toContain('加载中…')
    reject(Error('加载失败'))
    await vi.waitFor(() => expect(panel.textContent).toContain('加载失败'))
    expect(panel.textContent).not.toContain('没有启用的通知来源')
    expect(panel.textContent).not.toContain('没有待您审批的单据')
    button('查看全部 →', panel).click()
    await vi.waitFor(() => expect(document.querySelector('.notification-modal')).not.toBeNull())
    const modal = document.querySelector('.notification-modal')!
    expect(modal.textContent).not.toContain('加载中…')
    reject(Error('全量加载失败'))
    await nextTick()
  })

  it('已有条目在刷新等待和失败时保留，不被加载或错误态替换', async () => {
    await mount()
    await vi.waitFor(() => expect(api).toHaveBeenCalledTimes(1))
    let reject!: (error: Error) => void
    vi.mocked(api).mockImplementation(
      () =>
        new Promise((_, no) => {
          reject = no
        }),
    )
    await openPanel()
    const panel = document.querySelector('.notification-panel')!
    expect(panel.querySelector('.notification-item')?.textContent).toContain('approval标题')
    expect(panel.querySelector('.notification-empty')).toBeNull()
    vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 90000)
    reject(Error('刷新失败'))
    await vi.waitFor(() => expect(panel.textContent).toContain('刷新失败'))
    expect(panel.querySelector('.notification-meta')?.textContent).toContain('1 分钟前')
    expect(panel.querySelector('.notification-item')?.textContent).toContain('approval标题')
  })
})

it('uses the labels and order of the published sources and hides disabled providers', async () => {
  vi.mocked(api).mockResolvedValue({
    ...empty(),
    sources: [
      { key: 'job', title: '任务回执' },
      { key: 'workflow', title: '表单提醒' },
    ],
  })
  await mount()
  await openPanel()
  const titles = Array.from(document.querySelectorAll('.notification-panel .arco-tabs-tab')).map(
    (el) => el.textContent?.trim(),
  )
  expect(titles).toEqual(['任务回执', '表单提醒'])
})
