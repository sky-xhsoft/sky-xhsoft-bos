import { expect, it } from 'vitest'
import { createApp, h } from 'vue'
import ChangePreview from './ChangePreview.vue'
import MoreBatchPanel from './MoreBatchPanel.vue'
import Arco from '@arco-design/web-vue'
import type { Field } from '../../api'
import type { Plan } from './types'

const field = { key: 'title', label: '职务', type: 'text' } as Field
const plan: Plan = {
  id: 'p',
  table: 'contact',
  kind: 'result',
  strategy: 'per-row',
  state: 'ready',
  fields: [],
  rows: [
    {
      index: 1,
      action: 'update',
      record: { id: '1', version: '1', values: { title: '联系人' } },
      draft: { title: '销售主管' },
    },
    {
      index: 2,
      action: 'update',
      record: { id: '2', version: '1', values: { title: '销售主管' } },
      draft: { title: '销售主管' },
      unchanged: true,
    },
  ],
}
it('展示原值、新值和无变化记录', () => {
  const host = document.createElement('div')
  const app = createApp(() =>
    h(ChangePreview, {
      plan,
      rows: plan.rows.map((row) => row.draft),
      fields: [field],
      keys: ['title'],
    }),
  )
  app.mount(host)
  expect(host.textContent).toContain('2 条记录 · 1 处变化')
  expect(host.querySelector('del')?.textContent).toBe('联系人')
  expect(host.querySelector('mark')?.textContent).toBe('销售主管')
  expect(host.textContent).toContain('无变化，跳过')
  app.unmount()
})
it('结果集显示中文条件和冻结范围', () => {
  const host = document.createElement('div')
  const app = createApp(() =>
    h(MoreBatchPanel, {
      total: 2,
      plan,
      fields: [field],
      allFields: [field],
      filter: { title: '联系人' },
      assignments: { title: { mode: 'value', value: '销售主管' } },
    }),
  ).use(Arco)
  app.mount(host)
  expect(host.textContent).toContain('职务：联系人')
  expect(host.textContent).toContain('将修改 1 条')
  expect(host.textContent).not.toContain('{"title"')
  app.unmount()
})

it('隐藏比较的行不计入将修改、无变化和字段变化数', () => {
  const hidden = { ...plan.rows[0]!, comparison_hidden: true, draft: { title: null } }
  const host = document.createElement('div')
  const app = createApp(() =>
    h(MoreBatchPanel, {
      total: 2,
      plan: { ...plan, rows: [hidden, plan.rows[1]!] },
      fields: [field],
      allFields: [field],
      filter: {},
      assignments: { title: { mode: 'formula', value: '${OLD.link}' } },
    }),
  ).use(Arco)
  app.mount(host)
  expect(host.textContent).toContain('将修改 0 条')
  expect(host.textContent).toContain('无变化 1 条')
  expect(host.textContent).toContain('0 处变化')
  expect(host.textContent).toContain('比较结果不可见')
  expect(host.querySelector('mark')).toBeNull()
  app.unmount()
})
