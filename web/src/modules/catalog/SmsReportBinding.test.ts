import { createApp, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { api } from '../../api'
import SmsReportBinding from './SmsReportBinding.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
const props = { id: 11 }
function mountBinding(host: HTMLElement) {
  const app = createApp(SmsReportBinding, props)
  app.mount(host)
  return app
}
it('saves the selected queue and recipient policy against the loaded version', async () => {
  const binding = {
    report_or_view_ref: 11,
    sys_process_id: 31,
    queue_id: 22,
    template_ref: 7,
    recipient_policy: 'template',
    isactive: 'Y',
    version: '19',
  }
  const option = (id: number) => ({ id, name: String(id) })
  vi.mocked(api).mockImplementation(async () =>
    structuredClone({
      binding,
      choices: {
        sources: [option(11)],
        processes: [option(31)],
        queues: [option(22), option(23)],
        templates: [option(7)],
      },
    }),
  )
  const host = document.createElement('div')
  const app = mountBinding(host)
  host.querySelector('button')!.click()
  await vi.waitFor(() => expect(host.querySelector('form')).toBeTruthy())
  const selects = host.querySelectorAll('select')
  selects[2].value = '23'
  selects[2].dispatchEvent(new Event('change'))
  selects[3].value = 'admin_group'
  selects[3].dispatchEvent(new Event('change'))
  await nextTick()
  expect(host.querySelectorAll('select')).toHaveLength(4)
  host.querySelector('form')!.dispatchEvent(new Event('submit'))
  await vi.waitFor(() => expect(host.textContent).toContain('发布后生效'))
  expect(api).toHaveBeenCalledWith('/forms/11/sms-report-binding', 'PUT', {
    ...binding,
    queue_id: 23,
    template_ref: 0,
    recipient_policy: 'admin_group',
  })
  app.unmount()
})
it('starts a new binding from the server defaults', async () => {
  const option = (id: number) => ({ id, name: String(id) })
  const defaults = {
    report_or_view_ref: 11,
    sys_process_id: 32,
    queue_id: 23,
    template_ref: 0,
    recipient_policy: 'requester',
    isactive: 'Y',
  }
  vi.mocked(api).mockReset()
  vi.mocked(api).mockImplementation(async () =>
    structuredClone({
      binding: {
        report_or_view_ref: 0,
        sys_process_id: 0,
        queue_id: 0,
        template_ref: 0,
        recipient_policy: '',
        isactive: '',
        version: '',
      },
      defaults,
      choices: {
        sources: [option(11)],
        processes: [option(31), option(32)],
        queues: [option(22), option(23)],
        templates: [],
      },
    }),
  )
  const host = document.createElement('div')
  const app = mountBinding(host)
  host.querySelector('button')!.click()
  await vi.waitFor(() => expect(host.querySelector('form')).toBeTruthy())
  host.querySelector('form')!.dispatchEvent(new Event('submit'))
  await vi.waitFor(() => expect(host.textContent).toContain('发布后生效'))
  expect(api).toHaveBeenCalledWith('/forms/11/sms-report-binding', 'PUT', {
    ...defaults,
    version: '',
  })
  app.unmount()
})
