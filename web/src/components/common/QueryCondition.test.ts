import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref, type SetupContext, type App } from 'vue'
import { api, type Field } from '../../api'
import QueryCondition from './QueryCondition.vue'
vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('./ReferencePicker.vue', () => ({ default: { render: () => null } }))
let app: App
let host: HTMLElement
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.mocked(api).mockReset()
})
it('reloads the same option group on a new published model and cancels obsolete subscriptions', async () => {
  const requests: { signal: AbortSignal; resolve: (data: unknown) => void }[] = []
  vi.mocked(api).mockImplementation(
    (_path, _method, _body, options) =>
      new Promise((resolve) => {
        requests.push({ signal: (options as { signal: AbortSignal }).signal, resolve })
      }),
  )
  const field = ref({ id: 1, key: 'kind', label: '分类', option_group: 238 } as Field)
  host = document.createElement('div')
  app = createApp(() => h(QueryCondition, { field: field.value, modelValue: '' }))
  for (const tag of ['a-select', 'a-option', 'a-input', 'a-button', 'a-popover', 'a-date-picker'])
    app.component(tag, (_props: unknown, { slots }: Pick<SetupContext, 'slots'>) =>
      h('span', slots.default?.()),
    )
  app.mount(host)
  await nextTick()
  expect(api).toHaveBeenCalledTimes(1)
  field.value = { ...field.value }
  await nextTick()
  expect(requests[0]!.signal.aborted).toBe(true)
  requests[1]!.resolve({ rows: [{ value: 'Y', description: '新发布' }] })
  requests[0]!.resolve({ rows: [{ value: 'Y', description: '过期标签' }] })
  for (let i = 0; i < 4; i++) await nextTick()
  expect(host.textContent).toContain('新发布')
  expect(host.textContent).not.toContain('过期标签')
  app.unmount()
  expect(requests[1]!.signal.aborted).toBe(true)
})
