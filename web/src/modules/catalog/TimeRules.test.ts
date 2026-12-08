import { createApp, nextTick } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../../api'
import TimeRules from './TimeRules.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
afterEach(() => vi.resetAllMocks())
function mountRules() {
  const host = document.createElement('div')
  const app = createApp(TimeRules, { id: 9 })
  app.mount(host)
  async function click(label: string) {
    Array.from(host.querySelectorAll('button'))
      .find((b) => b.textContent === label)!
      .click()
    await new Promise((resolve) => setTimeout(resolve, 0))
    await nextTick()
  }
  return { app, host, click }
}

it('edits a published-form reminder draft and replaces the inactive offset choice', async () => {
  const original = {
    id: 5,
    version: '12',
    code: 'expiry',
    definition: {
      timezone: 'Asia/Shanghai',
      anchor_field: 'due_on',
      offset: 3,
      unit: 'days',
      period: 'once',
      recipient: 'ownerid',
      message: '{record} 到期',
      escalate_minutes: 60,
      escalate_to: 'team_id.manager_id',
    },
  }
  vi.mocked(api)
    .mockResolvedValueOnce([original])
    .mockResolvedValueOnce({})
    .mockResolvedValueOnce([])
  const { app, host, click } = mountRules()
  await click('提醒/定时规则')
  expect(host.textContent?.replace(/\s+/g, ' ')).toContain(
    '定时 · due_on · 一次 · 延后 3 天 · 内联提醒',
  )
  await click('expiry')
  const mode = host.querySelectorAll('select')[1]!
  mode.value = 'field'
  mode.dispatchEvent(new Event('change'))
  await nextTick()
  const field = Array.from(host.querySelectorAll('label'))
    .find((l) => l.textContent?.trim() === '偏移字段')!
    .querySelector('input')!
  field.value = 'remind_days'
  field.dispatchEvent(new Event('input'))
  await click('保存草稿')
  const { offset, ...definition } = original.definition
  expect(offset).toBe(3)
  expect(api).toHaveBeenCalledWith('/forms/9/time-rules', 'PUT', {
    ...original,
    definition: { ...definition, offset_field: 'remind_days' },
  })
  app.unmount()
})

it('shows the missing-recipient receipt for its rule version and record', async () => {
  vi.mocked(api)
    .mockResolvedValueOnce([])
    .mockResolvedValueOnce([
      {
        code: 'expiry',
        version: 7,
        record: 42,
        kind: 'escalate',
        due: '2026-11-25T08:00:00Z',
        recipient: 0,
        status: 'no_recipient',
        attempts: 1,
      },
    ])
  const { app, host, click } = mountRules()
  await click('提醒/定时规则')
  await click('查看回执')
  expect(api).toHaveBeenCalledWith('/forms/9/time-rules?view=receipts')
  const values = Array.from(host.querySelectorAll('td')).map((td) => td.textContent)
  expect(values).toEqual(['expiry / 7', '42', expect.any(String), '升级', '—', '无接收人', '1'])
  app.unmount()
})

it('saves an immediate event using the managed template without calendar or inline overrides', async () => {
  vi.mocked(api)
    .mockResolvedValueOnce([
      {
        id: 7,
        version: '3',
        code: 'event',
        definition: {
          timezone: 'UTC',
          anchor_fields: ['start_at', 'due_at'],
          anchor_pick: 'latest',
          period: 'once',
          unit: 'days',
          message: 'old',
          recipient: 'ownerid',
        },
      },
    ])
    .mockResolvedValueOnce({})
    .mockResolvedValueOnce([])
  const { app, host, click } = mountRules()
  await click('提醒/定时规则')
  await click('event')
  const control = (label: string) =>
    Array.from(host.querySelectorAll('label')).find((l) => l.textContent?.trim().startsWith(label))!
  const select = control('触发方式').querySelector('select')!
  select.value = 'complete'
  select.dispatchEvent(new Event('change'))
  await nextTick()
  const input = control('受管模板 ID').querySelector('input')!
  input.value = '81'
  input.dispatchEvent(new Event('input'))
  await click('保存草稿')
  expect(api).toHaveBeenCalledWith('/forms/9/time-rules', 'PUT', {
    id: 7,
    version: '3',
    code: 'event',
    definition: { event_key: 'complete', timezone: 'UTC', template_ref: 81 },
  })
  app.unmount()
})
