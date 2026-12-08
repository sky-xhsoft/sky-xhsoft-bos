import { createApp, nextTick, type Component } from 'vue'
import Arco from '@arco-design/web-vue'
import { afterEach, expect, it, vi } from 'vitest'
import { api, ApiError } from '../../api'
import SystemCommands from './SystemCommands.vue'
import SystemCommandDialog from './SystemCommandDialog.vue'
import type { Command } from './systemCommandTypes'

vi.mock('../../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api')>()),
  api: vi.fn(),
}))

const at = '2026-11-17T14:00:00Z'
const commands: Command[] = [
  {
    id: 2118,
    name: 'EXPORT_SCHEMA',
    label: '导出数据结构',
    status: 'available',
    reason: '已发布快照',
  },
  { id: 1600, name: 'WIKI', label: '帮助', status: 'readonly', reason: '本地帮助' },
  {
    id: 85,
    name: 'RELOAD_SCHEMA',
    label: '重新装载系统结构',
    status: 'available',
    reason: '校验并发布结构草稿',
    last: { at, actor: '管理员', status: 422, parameters: {} },
  },
  {
    id: 87,
    name: 'LOGINUSER_LIST',
    label: '登录用户信息',
    status: 'available',
    reason: '有效会话',
  },
]
const request = vi.mocked(api)
const disposers: (() => void)[] = []
afterEach(() => {
  disposers.splice(0).forEach((dispose) => dispose())
  request.mockReset()
})

function mount(component: Component, props: Record<string, unknown>) {
  const host = document.createElement('div')
  document.body.append(host)
  const app = createApp(component, props).use(Arco)
  app.mount(host)
  disposers.push(() => {
    app.unmount()
    host.remove()
  })
  return host
}
function modal() {
  return document.querySelector('.system-command-modal')!
}
function button(root: ParentNode, name: string) {
  return [...root.querySelectorAll('button')].find((el) => el.textContent?.trim() === name)!
}
async function text(root: ParentNode, contains: string) {
  await vi.waitFor(() => expect(root.textContent).toContain(contains))
}

it('shows loading, retry, an empty catalog and each server-provided status', async () => {
  let reject!: (error: Error) => void
  request.mockReturnValueOnce(new Promise((_, fail) => (reject = fail)))
  const root = mount(SystemCommands, {})
  await text(root, '正在读取系统命令')
  reject(new Error('目录暂不可用'))
  await text(root, '目录暂不可用')
  request.mockResolvedValueOnce({ commands: [] })
  button(root, '刷新').click()
  await text(root, '没有获授权的系统命令')
  request.mockResolvedValueOnce({ commands })
  button(root, '刷新').click()
  await text(root, '仅查看')
  expect(root.querySelector('[data-command="EXPORT_SCHEMA"]')?.textContent).toContain('可用')
  expect(root.querySelector('[data-command="RELOAD_SCHEMA"]')?.textContent).toContain('失败')
  expect(
    [...root.querySelectorAll<HTMLElement>('[data-command]')].map((el) => el.dataset.command),
  ).toEqual(['EXPORT_SCHEMA', 'WIKI', 'RELOAD_SCHEMA', 'LOGINUSER_LIST'])
})

it('loads help, searches titles and content, and shows the source and audit', async () => {
  request.mockImplementation(async (path) =>
    path.endsWith('/audit')
      ? [{ at, actor: '管理员', status: 200, parameters: {} }]
      : {
          source: '随新系统发布',
          topics: [
            { id: 'test', title: '在线用户', steps: ['最近活动'] },
            { id: 'draft', title: '结构发布', steps: ['保存草稿'] },
          ],
        },
  )
  mount(SystemCommandDialog, { command: commands[1] })
  await vi.waitFor(() => expect(modal()?.textContent).toContain('随新系统发布'))
  const field = modal().querySelector<HTMLInputElement>('input')!
  field.value = '草稿'
  field.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  expect(modal().textContent).toContain('结构发布')
  expect(modal().textContent).not.toContain('在线用户')
  expect(modal().querySelector('.command-audit')?.textContent).toContain('管理员')
  field.value = '无此主题'
  field.dispatchEvent(new Event('input', { bubbles: true }))
  await text(modal(), '没有匹配的帮助主题')
})

it('keeps export failures actionable and displays the audit retry separately', async () => {
  request.mockRejectedValueOnce(new Error('审计暂不可读'))
  const close = vi.fn()
  mount(SystemCommandDialog, { command: commands[0], onClose: close })
  await vi.waitFor(() => expect(modal()?.textContent).toContain('审计暂不可读'))
  request.mockRejectedValueOnce(new ApiError('没有可导出的匹配表', 404)).mockResolvedValueOnce([])
  button(modal(), '下载已发布元数据快照').click()
  await text(modal(), '没有可导出的匹配表')
  await text(modal(), '暂无执行记录')
  button(modal(), '关闭').click()
  expect(close).toHaveBeenCalledOnce()
})

it('shows session details, confirms revocation and refreshes the empty list', async () => {
  request.mockImplementation(async (path, _method, data) => {
    if (path.endsWith('/audit')) return []
    if (data && (data as { user_id?: number }).user_id) return { revoked: 2 }
    return {
      page: 1,
      more: false,
      rows: request.mock.calls.some(([, , body]) => (body as { user_id?: number })?.user_id)
        ? []
        : [
            {
              id: 12,
              username: 'contact',
              name: '联系人',
              sessions: 2,
              last_active: at,
              expires: at,
              ip: '192.0.2.10',
              terminal: 'Browser',
              can_revoke: true,
            },
          ],
    }
  })
  mount(SystemCommandDialog, {
    command: {
      id: 87,
      name: 'LOGINUSER_LIST',
      label: '登录用户信息',
      status: 'available',
      reason: '',
    },
  })
  await vi.waitFor(() => expect(modal()?.textContent).toContain('192.0.2.10'))
  button(modal(), '强制下线').click()
  await text(modal(), '该用户需要重新登录')
  expect(request).not.toHaveBeenCalledWith(
    '/b/commands/LOGINUSER_LIST',
    'POST',
    expect.objectContaining({ user_id: 12 }),
  )
  button(modal(), '确认强制下线').click()
  await text(modal(), '已撤销 contact 的 2 个会话')
  await text(modal(), '没有符合条件的在线用户')
  expect(request).toHaveBeenCalledWith('/b/commands/LOGINUSER_LIST', 'POST', {
    user_id: 12,
    confirmed: true,
  })
})
