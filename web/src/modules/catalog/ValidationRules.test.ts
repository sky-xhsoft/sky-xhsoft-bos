import { createApp, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { api } from '../../api'
import ValidationRules from './ValidationRules.vue'
import { newRule } from './validationRules'

vi.mock('../../api', () => ({ api: vi.fn() }))
const mountRules = (table: string) => createApp(ValidationRules, { table, id: 12 })
it('maintains a form rule using its saved version and reports a stale draft', async () => {
  const draft = newRule('range', 'amount')
  Object.assign(draft, { id: 8, version: '13' })
  Object.assign(draft.rule, { code: 'amount_range', message: '金额必须为正' })
  vi.mocked(api)
    .mockResolvedValueOnce({ field: 'amount', fields: ['amount'], rules: [draft] })
    .mockRejectedValueOnce(new Error('规则已更改，请重新载入'))
  const host = document.createElement('div')
  const app = mountRules('sys_table')
  app.mount(host)
  async function click(label: string) {
    const button = [...host.querySelectorAll('button')].find((b) => b.textContent?.includes(label))!
    button.click()
    await Promise.resolve()
    await nextTick()
  }
  await click('校验规则')
  expect(api).toHaveBeenCalledWith('/forms/12/validation-rules')
  await click('amount_range')
  await click('保存草稿')
  expect(api).toHaveBeenLastCalledWith('/forms/12/validation-rules', 'PUT', draft)
  expect(host.querySelector('[role=alert]')?.textContent).toContain('重新载入')
  app.unmount()
})

it('creates a conditional unique rule and a reference quota through the same form editor', () => {
  expect(newRule('unique', 'code')).toMatchObject({
    source: 'sys_unique_rule',
    rule: { fields: ['code'] },
  })
  expect(newRule('count_limit', 'team_id').rule).toMatchObject({
    assertion: 'count_limit',
    fields: [],
    error_field: 'team_id',
    event: 'save',
  })
})

it('shows field rules and their actual definitions without write controls', async () => {
  vi.mocked(api).mockReset()
  const draft = newRule('range', 'amount')
  draft.rule.code = 'amount_range'
  draft.rule.options.min = '12'
  vi.mocked(api).mockResolvedValue({ field: 'amount', fields: ['amount'], rules: [draft] })
  const host = document.createElement('div')
  const app = mountRules('sys_column')
  app.mount(host)
  host.querySelector('button')!.click()
  await Promise.resolve()
  await nextTick()
  expect(host.querySelector('pre')?.textContent).toContain('"min": "12"')
  expect(host.textContent).toContain('amount_range')
  expect(host.querySelector('input, select')).toBeNull()
  expect(host.textContent).not.toContain('保存草稿')
  expect(api).toHaveBeenCalledTimes(1)
  app.unmount()
})
