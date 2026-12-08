/* eslint-disable vue/one-component-per-file -- 用轻量下拉桩验证菜单项配置与权限，避免浮层布局依赖。 */
import { afterEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, reactive, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import { api, type Model } from '../../api'
import MoreActions from './MoreActions.vue'
vi.mock('../../api', async (original) => ({ ...(await original<object>()), api: vi.fn() }))
let app: App
let host: HTMLElement
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.mocked(api).mockReset()
})
it('无配置隐藏导入复制批改；有配置无权限保留禁用，导出/套打仍可见', async () => {
  vi.mocked(api).mockResolvedValue({
    create: false,
    modify: false,
    export: false,
    schema: { fields: [] },
  })
  const model = reactive({
    name: 'example',
    mask: 'Q',
    configured_mask: 'Q',
    fields: [],
    layouts: [],
  } as unknown as Model)
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(MoreActions, { model, total: 0, save: async () => true, discard: async () => {} }),
  )
  app.use(ArcoVue)
  app.component(
    'ADropdown',
    defineComponent({
      setup:
        (_, { slots }) =>
        () =>
          h('div', [slots.default?.(), slots.content?.()]),
    }),
  )
  app.component(
    'ADoption',
    defineComponent({
      props: { value: { type: String, default: '' }, disabled: Boolean },
      setup:
        (p, { slots }) =>
        () =>
          h('button', { 'data-operation': p.value, disabled: p.disabled }, slots.default?.()),
    }),
  )
  app.mount(host)
  for (let i = 0; i < 5; i++) await nextTick()
  const option = (value: string) =>
    host.querySelector<HTMLButtonElement>(`[data-operation="${value}"]`)
  for (const value of ['import', 'copy', 'selected', 'result']) expect(option(value)).toBeNull()
  expect(option('export')?.disabled).toBe(true)
  expect(option('print')).not.toBeNull()
  model.configured_mask = 'QAM'
  await nextTick()
  expect(option('copy')?.textContent).toBe('复制')
  expect(option('import')?.textContent).toBe('导入')
  for (const value of ['import', 'copy', 'selected', 'result'])
    expect(option(value)?.disabled).toBe(true)
})
