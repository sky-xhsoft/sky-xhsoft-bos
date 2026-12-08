import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, type App } from 'vue'
import ArcoVue, { Modal } from '@arco-design/web-vue'
import { api, type Model } from '../../api'
import { Message } from '../common/messages'
import ObjectSubmit from './ObjectSubmit.vue'
vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('../common/messages', () => ({ Message: { success: vi.fn(), error: vi.fn() } }))
vi.mock('@arco-design/web-vue', async (original) => ({
  ...(await original<typeof import('@arco-design/web-vue')>()),
  Modal: { confirm: vi.fn() },
}))
let app: App, host: HTMLElement
async function mount(overrides = {}) {
  const refresh = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(ObjectSubmit, {
      model: { mask: 'S', fields: [{ key: 'status', physical: true }] } as Model,
      table: 'master',
      id: 1,
      status: 1,
      dirty: true,
      onRefresh: refresh,
      ...overrides,
    }),
  ).use(ArcoVue)
  app.mount(host)
  await nextTick()
  return refresh
}
async function confirm() {
  host.querySelector<HTMLButtonElement>('button')!.click()
  expect(api).not.toHaveBeenCalled()
  await vi.mocked(Modal.confirm).mock.calls[0]![0].onOk!()
  await nextTick()
}
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.resetAllMocks()
})
it.each([false, undefined])(
  'blocks submission when saving returns %s and releases busy',
  async (result) => {
    const save = vi.fn().mockResolvedValue(result)
    const refresh = await mount({ save })
    await confirm()
    expect(save).toHaveBeenCalledOnce()
    expect(api).not.toHaveBeenCalled()
    expect(refresh).not.toHaveBeenCalled()
    expect(host.querySelector('button')!.className).not.toContain('arco-btn-loading')
  },
)
it('saves before submission and refreshes only after success', async () => {
  const order: string[] = []
  const save = vi.fn(async () => {
    order.push('save')
    return true
  })
  vi.mocked(api).mockImplementation(async () => {
    order.push('submit')
    return { message: '已提交' } as never
  })
  const refresh = await mount({ save })
  await confirm()
  expect(order).toEqual(['save', 'submit'])
  expect(api).toHaveBeenCalledWith('/data/master/1/submit', 'POST')
  expect(refresh).toHaveBeenCalledOnce()
  expect(Message.success).toHaveBeenCalledWith('已提交')
})
it.each(['save', 'submit'])('keeps the dialog open and reports %s failure', async (stage) => {
  const save =
    stage === 'save'
      ? vi.fn().mockRejectedValue(new Error('保存失败'))
      : vi.fn().mockResolvedValue(true)
  vi.mocked(api).mockRejectedValue(new Error('提交失败'))
  const refresh = await mount({ save })
  await confirm()
  expect(Message.error).toHaveBeenCalledWith(stage === 'save' ? '保存失败' : '提交失败')
  expect(refresh).not.toHaveBeenCalled()
  if (stage === 'save') expect(api).not.toHaveBeenCalled()
})
it.each([
  {
    table: 'au_process_tpl',
    model: {
      submit_capability: 'workflow.template.submit',
      mask: 'S',
      fields: [{ key: 'status', physical: true }],
    },
  },
  { status: 2 },
  { model: { mask: 'MQ', fields: [{ key: 'status', physical: true }] } },
  { model: { mask: 'S', fields: [{ key: 'status', physical: false }] } },
])('hides submit for its existing domain/permission/status rule %j', async (props) => {
  await mount(props)
  expect(host.querySelector('button')).toBeNull()
})
it('does not save an unchanged record', async () => {
  const save = vi.fn()
  vi.mocked(api).mockResolvedValue({ message: '' })
  await mount({ dirty: false, save })
  await confirm()
  expect(save).not.toHaveBeenCalled()
  expect(Message.success).toHaveBeenCalledWith('提交成功')
})
