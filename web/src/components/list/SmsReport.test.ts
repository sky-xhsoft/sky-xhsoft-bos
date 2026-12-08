import { createApp, nextTick } from 'vue'
import Arco from '@arco-design/web-vue'
import { expect, it, vi } from 'vitest'
import { api } from '../../api'
import SmsReport from './SmsReport.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('../common/messages', () => ({ Message: { success: vi.fn() } }))

it('uses the server group list and reuses the request key after a lost reply', async () => {
  const call = vi.mocked(api)
  call
    .mockResolvedValueOnce({ groups: [{ id: 12, name: '接收组甲' }] })
    .mockRejectedValueOnce(new Error('连接中断'))
    .mockResolvedValueOnce({ message: '任务已生成' })
  const app = createApp(SmsReport, { table: 'demo_account', label: '客户' })
  app.use(Arco)
  const host = document.createElement('div')
  document.body.append(host)
  const send = () =>
    [...document.querySelectorAll<HTMLButtonElement>('.arco-modal button')]
      .find((b) => b.textContent?.trim() === '生成任务')!
      .click()
  app.mount(host)
  host.querySelector('button')!.click()
  await vi.waitFor(() => expect(document.querySelector('select')).toBeTruthy())
  const select = document.querySelector('select')!
  select.value = '12'
  select.dispatchEvent(new Event('change'))
  await nextTick()
  send()
  await vi.waitFor(() => expect(document.body.textContent).toContain('连接中断'))
  send()
  await vi.waitFor(() => expect(call).toHaveBeenCalledTimes(3))
  expect(call.mock.calls[0]).toEqual(['/sms-report/demo_account/groups'])
  expect(call.mock.calls[1]).toEqual([
    '/sms-report/demo_account',
    'POST',
    expect.objectContaining({ group_id: 12, lines: 20 }),
    { 'Idempotency-Key': expect.any(String) },
  ])
  expect(call.mock.calls[2]).toEqual(call.mock.calls[1])
  app.unmount()
  host.remove()
})
