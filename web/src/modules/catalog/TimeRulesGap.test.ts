import { createApp, nextTick } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../../api'
import TimeRules from './TimeRules.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
afterEach(() => vi.resetAllMocks())

it('saves several anchor date fields with the later-or-earlier choice and a related offset path', async () => {
  vi.mocked(api).mockResolvedValueOnce([]).mockResolvedValueOnce({}).mockResolvedValueOnce([])
  const host = document.createElement('div')
  const app = createApp(TimeRules, { id: 9 })
  app.mount(host)
  const click = async (label: string) => {
    Array.from(host.querySelectorAll('button'))
      .find((b) => b.textContent === label)!
      .click()
    await new Promise((resolve) => setTimeout(resolve, 0))
    await nextTick()
  }
  const set = async (label: string, tag: 'input' | 'select', value: string) => {
    const label_ = Array.from(host.querySelectorAll('label')).find((l) =>
      l.textContent?.trim().startsWith(label),
    )!
    const el = label_.querySelector(tag)!
    el.value = value
    el.dispatchEvent(new Event(tag === 'select' ? 'change' : 'input'))
    await nextTick()
  }
  await click('提醒/定时规则')
  await click('新增规则')
  await set('规则编码', 'input', 'recycle')
  await set('锚点', 'select', 'fields')
  await set('锚点字段（', 'input', 'assigned_at, followed_at ,creationdate')
  await set('偏移来源', 'select', 'field')
  await set('偏移字段', 'input', 'team_id.rule_id.idle_days')
  await click('保存草稿')
  const sent = vi.mocked(api).mock.calls.find((c) => c[1] === 'PUT')![2] as {
    code: string
    definition: Record<string, unknown>
  }
  expect(sent.code).toBe('recycle')
  expect(sent.definition).toMatchObject({
    anchor_fields: ['assigned_at', 'followed_at', 'creationdate'],
    anchor_pick: 'latest',
    offset_field: 'team_id.rule_id.idle_days',
  })
  expect(sent.definition).not.toHaveProperty('anchor_field')
  expect(sent.definition).not.toHaveProperty('offset')
  app.unmount()
})
