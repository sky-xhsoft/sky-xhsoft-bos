import { createApp, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { api } from '../../api'
import NotificationSources from './NotificationSources.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))

it('edits the source draft with its version and keeps other unsaved settings', async () => {
  const source = {
    id: 1,
    version: '7',
    source_key: 'job',
    provider_key: 'job',
    category_key: 'job',
    label: '后台任务',
    order_no: 30,
    template_ref: 5,
    isactive: 'Y',
  }
  const template = {
    id: 5,
    version: '8',
    template_key: 'feed.job',
    kind: 'feed',
    subject: '{title}',
    body: '{summary}',
    channel: 'local-recording',
    recipient: '',
    events: {},
    isactive: 'Y',
  }
  const settings = { sources: [source], templates: [template], events: { succeeded: 'job' } }
  vi.mocked(api).mockImplementation(async (url, method) => {
    if (url === '/b/capabilities') return { 'metadata.publish': true }
    if (method === 'PUT') return { id: 1 }
    return structuredClone(settings)
  })
  const root = document.createElement('div')
  const app = createApp(NotificationSources)
  app.mount(root)
  try {
    await vi.waitFor(() => expect(root.textContent).toContain('通知来源'))
    root.querySelector('button')!.click()
    await vi.waitFor(() => expect(root.querySelector('input')).not.toBeNull())
    const input = (label: string) =>
      [...root.querySelectorAll('label')]
        .find((el) => el.textContent?.trim() === label)!
        .querySelector('input')!
    const title = input('主题')
    title.value = '未保存的模板'
    title.dispatchEvent(new Event('input'))
    const label = input('显示名称')
    label.value = '任务回执'
    label.dispatchEvent(new Event('input'))
    await nextTick()
    const button = [...root.querySelectorAll('button')].find((el) => el.textContent === '保存来源')!
    button.click()
    await vi.waitFor(() => expect(root.textContent).toContain('发布系统结构后生效'))
    expect(api).toHaveBeenCalledWith(
      '/b/notification-settings/sources',
      'PUT',
      expect.objectContaining({ id: 1, version: '7' }),
    )
    expect(title.value).toBe('未保存的模板')
  } finally {
    app.unmount()
    vi.mocked(api).mockReset()
  }
})
