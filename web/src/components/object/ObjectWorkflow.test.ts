import { afterEach, expect, it } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import type { Model } from '../../api'
import ObjectWorkflow from './ObjectWorkflow.vue'
let app: App
let host: HTMLElement
afterEach(() => {
  app?.unmount()
  host?.remove()
})
it('P/U均为已提交对象的取消提交配置，审批历史独立于当前操作权限', async () => {
  const model = reactive({
    mask: 'QP',
    workflow_roles: { status: 'status', round_no: 'round_no' },
    fields: ['status', 'au_state', 'au_pi_id', 'round_no', 'execution_id', 'version'].map(
      (key) => ({ key, physical: true }),
    ),
  } as unknown as Model)
  const form = reactive({ status: 2, round_no: 1 })
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() => h(ObjectWorkflow, { model, table: 'example', id: 1, form })).use(ArcoVue)
  app.mount(host)
  expect(host.textContent).toContain('取消提交')
  model.mask = 'QU'
  await nextTick()
  expect(host.textContent).toContain('取消提交')
  model.mask = 'Q'
  await nextTick()
  expect(host.textContent).not.toContain('取消提交')
  expect(host.textContent).toContain('审批记录')
})
