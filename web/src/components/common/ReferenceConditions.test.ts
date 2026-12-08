import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, ref, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import ReferenceConditions from './ReferenceConditions.vue'
import { useConditionRows } from './useConditionRows'
import type { Field } from '../../api'
let app: App
let host: HTMLElement
async function settle() {
  for (let i = 0; i < 4; i++) await nextTick()
}
afterEach(() => {
  app?.unmount()
  host?.remove()
})
it('shows three condition rows, protects filled hidden fields, and forwards the original model and fallback query', async () => {
  const values: Record<string, unknown> = {},
    state = reactive({
      fields: Array.from(
        { length: 10 },
        (_, i) =>
          ({ key: 'f' + i, label: '字段' + i, type: 'string', mask: '111111' }) as unknown as Field,
      ),
      modelValue: values,
      fallback: false,
      query: '',
    })
  const update = vi.fn(),
    query = vi.fn(),
    search = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp({
    setup() {
      const element = ref<HTMLFormElement>()
      const form = { element }
      const rows = useConditionRows(
        element,
        () => state.fields.map((f) => f.key),
        () => state.modelValue,
        3,
      )
      return () =>
        h(ReferenceConditions, {
          ...state,
          form,
          conditionRows: rows,
          'onUpdate:modelValue': update,
          'onUpdate:query': query,
          onSearch: search,
        })
    },
  }).use(Arco)
  app.mount(host)
  await settle()
  const condition = () => host.querySelectorAll<HTMLElement>('.reference-condition')
  expect(condition()[9]!.style.display).toBe('none')
  state.modelValue.f9 = { input: '已填写' }
  await settle()
  expect(condition()[9]!.style.display).not.toBe('none')
  expect(host.querySelector<HTMLButtonElement>('.query-more')!.disabled).toBe(true)
  const input = condition()[0]!.querySelector('input')!
  input.value = '甲'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await settle()
  expect(update.mock.calls[0]?.[0]).toBe(state.modelValue)
  expect(state.modelValue.f0).toEqual({ input: '甲' })
  host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  expect(search).toHaveBeenCalledOnce()
  state.fallback = true
  state.fields = []
  await settle()
  const fallback = host.querySelector<HTMLInputElement>('.reference-conditions label input')!
  fallback.value = '无模型'
  fallback.dispatchEvent(new Event('input', { bubbles: true }))
  expect(query).toHaveBeenCalledWith('无模型')
})
