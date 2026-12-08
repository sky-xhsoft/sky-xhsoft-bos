import { afterEach, expect, it, vi } from 'vitest'
import { createApp, nextTick, type App } from 'vue'
import Arco, { Modal } from '@arco-design/web-vue'
import ObjectActions from './ObjectActions.vue'
import RegisteredActionEffect from '../catalog/RegisteredActionEffect.vue'
import { api } from '../../api'
vi.mock('../../api', async (original) => ({ ...(await original<object>()), api: vi.fn() }))
let app: App | undefined
let host: HTMLDivElement | undefined
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.restoreAllMocks()
  vi.mocked(api).mockReset()
})
async function mount(
  table: string,
  record: Record<string, unknown> = {},
  mask = 'M',
  effect?: string,
) {
  host = document.createElement('div')
  document.body.append(host)
  const refresh = vi.fn(),
    open = vi.fn()
  app = createApp(effect ? RegisteredActionEffect : ObjectActions, {
    effect,
    table,
    id: 7,
    record,
    draft: effect === 'jobs.trigger.preview' ? record : undefined,
    mask,
    onRefresh: refresh,
    onOpen: open,
  }).use(Arco)
  app.mount(host)
  await nextTick()
  return { refresh, open }
}
function button(text: string, root: ParentNode = document) {
  return [...root.querySelectorAll<HTMLButtonElement>('button')].find(
    (b) => b.textContent?.trim() === text,
  )!
}
it('草稿表达式、时区回到父命令，保留preview payload且取消脏稿须确认', async () => {
  const confirm = vi.spyOn(Modal, 'confirm').mockReturnValue({ close: vi.fn(), update: vi.fn() })
  vi.mocked(api).mockResolvedValue({ next: ['time'] })
  // The registered action passes the unsaved object draft to the dialog.
  await mount(
    'sys_trigger',
    { cron: '0 0 10 * * ?', timezone: 'UTC', version: 4 },
    'M',
    'jobs.trigger.preview',
  )
  await vi.waitFor(() => expect(document.querySelector('[aria-label="草稿表达式"]')).not.toBeNull())
  const input = document.querySelector<HTMLInputElement>('[aria-label="草稿表达式"]')!
  input.value = 'changed'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  button('预览（不保存、不调度）').click()
  await vi.waitFor(() =>
    expect(api).toHaveBeenCalledWith(
      '/c/jobs/cron/preview',
      'POST',
      { cron: 'changed', timezone: 'UTC', count: 5 },
      expect.objectContaining({ headers: { 'Idempotency-Key': expect.any(String) } }),
    ),
  )
  const modal = input.closest('.arco-modal')!
  await vi.waitFor(() => expect(button('取消', modal).disabled).toBe(false))
  button('取消', modal).click()
  await nextTick()
  expect(confirm).toHaveBeenCalledTimes(1)
  expect(document.querySelector<HTMLInputElement>('[aria-label="草稿表达式"]')!.value).toBe(
    'changed',
  )
})
it('实例参数编辑、外置submit按钮与生成后打开任务仍走父命令', async () => {
  vi.mocked(api).mockImplementation(async (path) => {
    if (path === '/meta/sys_process') return { mask: 'QM' }
    if (path === '/data/sys_process/7') return { id: 7, version: 4 }
    if (path.endsWith('/parameters'))
      return [{ name: 'memo', description: '备注参数', type: 'B', required: true, default: '原值' }]
    if (path === '/meta/sys_pinstance') return { fields: [{ key: 'sys_processqueue_id' }] }
    if (path.startsWith('/references/')) return [{ id: 9, label: '队列' }]
    if (path.endsWith('/instances')) return { instance_id: 12 }
    throw Error(path)
  })
  const { open } = await mount('sys_process', {}, 'M', 'jobs.instance.create')
  await vi.waitFor(() => expect(document.querySelector('.c-instance-modal')).not.toBeNull())
  const modal = document.querySelector('.c-instance-modal')!
  await vi.waitFor(() => expect(modal.querySelector('textarea')).not.toBeNull())
  const input = modal.querySelector<HTMLTextAreaElement>('textarea')!
  input.value = '修改参数'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  const submit = button('创建实例', modal)
  expect(submit.getAttribute('form')).toBe(modal.querySelector('form')!.id)
  submit.click()
  await vi.waitFor(() => expect(modal.textContent).toContain('任务已生成 #12'))
  expect(api).toHaveBeenCalledWith(
    '/c/jobs/processes/7/instances',
    'POST',
    { queue_id: 9, version: 4, record_no: '', params: { memo: '修改参数' } },
    expect.objectContaining({ headers: { 'Idempotency-Key': expect.any(String) } }),
  )
  expect(modal.querySelector('form')!.hasAttribute('inert')).toBe(true)
  button('打开任务', modal).click()
  expect(open).toHaveBeenCalledWith('sys_pinstance', 12)
})
it('unknown运行无修改权时只读，卸载中止轮询请求并清除timer', async () => {
  let signal: AbortSignal | undefined
  vi.mocked(api).mockImplementation(async (path, _method, _body, options) => {
    if (path === '/meta/sys_pinstance') return { mask: 'Q' }
    if (path === '/data/sys_pinstance/7') return { id: 7, version: 1 }
    if (path.endsWith('/runs')) return [{ id: 2, status: 'unknown', message: '核对' }]
    if (path.endsWith('/logs')) return []
    if (path === '/c/jobs/runs/2') {
      signal = (options as RequestInit).signal as AbortSignal
      return { id: 2, status: 'unknown', version: 3, message: '核对', attempt_count: 1 }
    }
    throw Error(path)
  })
  await mount('sys_pinstance', {}, 'Q', 'jobs.instance.history')
  await vi.waitFor(() =>
    expect(document.querySelector('[data-testid=c-run-status]')?.textContent).toContain('unknown'),
  )
  const modal = document.querySelector('.c-run-modal')!
  expect(modal.querySelector('form')).toBeNull()
  expect(button('保存核对结论', modal)).toBeUndefined()
  expect(signal?.aborted).toBe(false)
  app?.unmount()
  app = undefined
  expect(signal?.aborted).toBe(true)
})
it('期初专用动作退役；系统表不再按表名显示按钮，通知提交走已登记动作', async () => {
  await mount('c_begiinning', { version: 1 }, 'AMDQS')
  expect(button('提交期初')).toBeUndefined()
  expect(api).not.toHaveBeenCalled()
  app?.unmount()
  host?.remove()
  await mount('sys_notice2', { version: 1, status: 1 }, 'AMDQSU')
  expect(button('提交')).toBeUndefined()
  app?.unmount()
  host?.remove()
  vi.spyOn(window, 'confirm').mockReturnValue(true)
  vi.mocked(api).mockImplementation(async (path) => {
    if (path === '/meta/sys_notice2') return { mask: 'QS' }
    if (path === '/data/sys_notice2/7') return { id: 7, version: 3, status: 1 }
    if (path === '/c/notices/7/submit') return { message: '已提交' }
    throw Error(path)
  })
  const { refresh } = await mount('sys_notice2', {}, 'Q', 'notice.submit')
  await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(1))
  expect(api).toHaveBeenCalledWith(
    '/c/notices/7/submit',
    'POST',
    { version: 3 },
    expect.objectContaining({ headers: { 'Idempotency-Key': expect.any(String) } }),
  )
})

it.each([
  ['Y', false],
  ['N', true],
] as const)(
  '消息作废与取消作废共用 message.void，按已保存状态 %s 提交',
  async (isactive, active) => {
    vi.mocked(api).mockImplementation(async (path) => {
      if (path === '/meta/sys_message') return { mask: 'QV' }
      if (path === '/data/sys_message/7') return { id: 7, version: 5, isactive }
      if (path === '/c/messages/7/active') return {}
      throw Error(path)
    })
    const { refresh } = await mount('sys_message', {}, 'Q', 'message.void')
    await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(1))
    expect(api).toHaveBeenCalledWith(
      '/c/messages/7/active',
      'POST',
      { version: 5, active },
      expect.objectContaining({ headers: { 'Idempotency-Key': expect.any(String) } }),
    )
  },
)

it('参数生效规则与队列运行状态由已登记动作打开', async () => {
  vi.mocked(api).mockImplementation(async (path) => {
    if (path === '/meta/sys_v_param') return { mask: 'Q' }
    if (path === '/data/sys_v_param/7') return { id: 7 }
    if (path === '/c/parameters/7/effective?table=sys_v_param')
      return { saved_value: '1', apply_mode: 'immediate', effective_value: '1' }
    throw Error(path)
  })
  await mount('sys_v_param', {}, 'Q', 'param.effective')
  await vi.waitFor(() => expect(document.body.textContent).toContain('生效方式：immediate'))
})

it.each([
  [true, 'stop'],
  [false, 'start'],
] as const)('队列字段动作读取已保存状态 %s，并提交相应操作和版本', async (enabled, operation) => {
  vi.mocked(api).mockImplementation(async (path) => {
    if (path === '/meta/sys_processqueue') return { mask: 'QM' }
    if (path === '/data/sys_processqueue/7') return { enabled, version: 11 }
    if (path === `/c/jobs/queues/7/${operation}`) return {}
    throw Error(path)
  })
  const { refresh } = await mount('sys_processqueue', {}, 'M', 'jobs.queue.control')
  await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(1))
  expect(api).toHaveBeenCalledWith(
    `/c/jobs/queues/7/${operation}`,
    'POST',
    { version: 11 },
    expect.objectContaining({ headers: { 'Idempotency-Key': expect.any(String) } }),
  )
})
