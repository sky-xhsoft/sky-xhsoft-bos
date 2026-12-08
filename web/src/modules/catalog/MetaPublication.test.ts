import { afterEach, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import Arco, { Button } from '@arco-design/web-vue'
import { ApiError } from '../../api'
import MetaPublication from './MetaPublication.vue'
import MetadataDraftNotice from './MetadataDraftNotice.vue'
import { savedMessage, metadataDraftMessage } from '../../api/metadataDraft'
import type { Model } from '../../api/types'
const request = vi.hoisted(() => vi.fn())
vi.mock('../../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api')>()),
  api: request,
}))
let dispose = () => {}
afterEach(() => {
  dispose()
  document.body.innerHTML = ''
  vi.resetAllMocks()
})
function click(root: HTMLElement, label: string) {
  const button = [...root.querySelectorAll('button')].find((el) => el.textContent?.trim() === label)
  expect(button).toBeTruthy()
  button!.click()
}
async function settle() {
  for (let i = 0; i < 8; i++) await nextTick()
}
it('shows publication details and leaves the old version visible after failed validation', async () => {
  const status = {
    current: { version: 7, published_at: '2026-11-16T08:00:00Z', publisher: '管理员' },
    count: 2,
    summary: { sys_column: { changed: 2, added: 0, deleted: 0 } },
    page: 1,
    pages: 1,
    changes: [
      { kind: '修改', relation: 'sys_column', table: 'DEMO_ACCOUNT', field: 'NAME', id: '1' },
    ],
  }
  request.mockResolvedValueOnce(status).mockRejectedValueOnce(
    new ApiError('结构校验失败，已发布版本保持不变', 422, [
      {
        table: 'DEMO_ACCOUNT',
        field: 'NAME',
        reason: '引用表不存在',
        record_table: 'sys_column',
        record_id: 1,
      },
    ]),
  )
  const root = document.createElement('div')
  document.body.append(root)
  const jump = vi.fn()
  const app = createApp(MetaPublication, { onJump: jump }).use(Arco)
  app.mount(root)
  dispose = () => app.unmount()
  await settle()
  expect(root.textContent).toContain('当前发布版本v7')
  expect(root.textContent).toContain('有 2 处未发布的结构修改')
  click(root, '校验并重新装载')
  await settle()
  expect(request.mock.calls.filter(([, method]) => method === 'POST')).toHaveLength(0)
  click(root, '确认重新装载')
  await settle()
  expect(request).toHaveBeenLastCalledWith('/b/commands/RELOAD_SCHEMA', 'POST', { confirmed: true })
  expect(root.textContent).toContain('引用表不存在')
  expect(root.textContent).toContain('已发布版本保持不变')
  click(root, '打开记录 #1')
  expect(jump).toHaveBeenCalledWith({ table: 'sys_column', id: 1 })
  expect(root.textContent).toContain('当前发布版本v7')
})
it('reloads status only after publication succeeds and notifies the shell', async () => {
  const status = {
    current: { version: 8, published_at: '2026-11-16T08:00:00Z', publisher: '管理员' },
    count: 0,
    summary: {},
    page: 1,
    pages: 1,
    changes: [],
  }
  request
    .mockResolvedValueOnce(status)
    .mockResolvedValueOnce({ message: '校验通过' })
    .mockResolvedValueOnce({ ...status, current: { ...status.current, version: 9 } })
  const listener = vi.fn()
  window.addEventListener('xhsky-meta-published', listener)
  const root = document.createElement('div')
  document.body.append(root)
  const app = createApp(MetaPublication).use(Arco)
  app.mount(root)
  dispose = () => {
    app.unmount()
    window.removeEventListener('xhsky-meta-published', listener)
  }
  await settle()
  click(root, '校验并重新装载')
  await settle()
  expect(request.mock.calls.filter(([, method]) => method === 'POST')).toHaveLength(0)
  click(root, '确认重新装载')
  await settle()
  expect(root.textContent).toContain('当前发布版本v9')
  expect(listener).toHaveBeenCalledOnce()
})
it('reports draft saves only for configuration models', () => {
  expect(savedMessage({ configuration: true } as Model)).toBe(metadataDraftMessage)
  expect(savedMessage({ name: 'demo_contact' } as Model)).toBe('保存成功')
})

it('hides the draft entry when published administrator permission is revoked', async () => {
  request.mockResolvedValueOnce({ 'metadata.publish': true }).mockResolvedValueOnce({ count: 3 })
  const root = document.createElement('div')
  document.body.append(root)
  const app = createApp(MetadataDraftNotice)
  app.component('AButton', Button)
  app.mount(root)
  dispose = () => app.unmount()
  await settle()
  expect(root.textContent).toContain('有 3 处未发布')
  request.mockResolvedValueOnce({ 'metadata.publish': false })
  window.dispatchEvent(new Event('xhsky-policy-changed'))
  await settle()
  expect(root.querySelector('button')).toBeNull()
})
