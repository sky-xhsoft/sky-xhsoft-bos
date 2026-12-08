import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import type { Field } from '../../api'
import ScopeConditionControl from './ScopeConditionControl.vue'

vi.mock('../../api', async (original) => ({
  ...(await original<object>()),
  api: vi.fn(),
}))

let app: App
let host: HTMLDivElement
afterEach(() => {
  app?.unmount()
  host?.remove()
})

const field = {
  id: 1,
  key: 'filter',
  label: '过滤条件',
  display_type: 'scope-condition',
} as unknown as Field
const fields = [
  { id: 2, key: 'name', label: '名称', type: 'text', physical: true },
] as unknown as Field[]
const condition = (value: string) =>
  JSON.stringify({ kind: 'predicate', field: 'name', op: 'eq', values: [value] })

it('replaces the JSON text when the value changes outside and keeps that value when switching back', async () => {
  const model = ref<unknown>(condition('A'))
  const update = vi.fn((value: string) => (model.value = value))
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(ScopeConditionControl, {
      field,
      fields,
      modelValue: model.value,
      'onUpdate:modelValue': update,
    }),
  ).use(ArcoVue)
  app.mount(host)
  await nextTick()
  host.querySelector<HTMLButtonElement>('button[aria-label="切换到 JSON"]')!.click()
  await nextTick()
  const text = () =>
    host.querySelector<HTMLTextAreaElement>('textarea[aria-label="过滤条件 JSON"]')!.value
  expect(text()).toContain('"A"')

  // The parent replaces the value (another record, a cancelled edit ...).
  model.value = condition('B')
  await nextTick()
  await nextTick()
  expect(text()).toContain('"B"')
  expect(text()).not.toContain('"A"')

  host.querySelector<HTMLButtonElement>('button[aria-label="切换到可视化"]')!.click()
  await nextTick()
  await nextTick()
  expect(update.mock.calls.some(([value]) => value === condition('A'))).toBe(false)
  expect(model.value).toBe(condition('B'))
})
