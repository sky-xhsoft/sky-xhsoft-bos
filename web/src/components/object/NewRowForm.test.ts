import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref, type App, type FunctionalComponent } from 'vue'
import NewRowForm from './NewRowForm.vue'
import { api, type Model } from '../../api'
vi.mock('../../api', async (original) => ({
  ...(await original<typeof import('../../api')>()),
  api: vi.fn(),
}))
vi.mock('@arco-design/web-vue', () => ({ Message: { success: vi.fn() } }))
vi.mock('../common/FieldControl.vue', async () => {
  const { h } = await import('vue')
  const Field: FunctionalComponent<
    { modelValue?: string | number; field: { label: string }; disabled?: boolean },
    ['update:modelValue']
  > = (props, { emit }) =>
    h('input', {
      value: props.modelValue ?? '',
      disabled: props.disabled,
      'aria-label': props.field.label,
      onInput: (event: Event) =>
        emit('update:modelValue', (event.target as HTMLInputElement).value),
    })
  Field.props = {
    modelValue: [String, Number],
    field: { type: Object, required: true },
    disabled: Boolean,
  }
  Field.emits = ['update:modelValue']
  return { default: Field }
})
let app: App, host: HTMLDivElement
async function flush() {
  await nextTick()
  await nextTick()
}
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.mocked(api).mockReset()
})
it('T14 keeps typed input on metadata/parent object refresh, resets only identity, and stages complete rows on Enter', async () => {
  const model = ref({
    name: 'child',
    mask: 'AMDQ',
    fields: [
      {
        key: 'name',
        label: '名称',
        original: 'NAME',
        required: true,
        physical: true,
        modifiable: true,
        mask: '1111111111',
        obtain: 'byPage',
      },
      {
        key: 'parent_id',
        label: '父表',
        original: 'PARENT_ID',
        required: true,
        physical: true,
        modifiable: true,
        mask: '1111111111',
        obtain: 'byPage',
        reference_name: 'parent',
      },
    ],
  } as Model)
  const parent = ref({ table: 'parent', id: 1 })
  const staged = vi.fn()
  const Button: FunctionalComponent<{ htmlType?: string }> = (props, { slots }) =>
    h('button', { type: props.htmlType ?? 'button' }, slots.default?.())
  Button.props = { htmlType: String }
  const Checkbox: FunctionalComponent<{ modelValue?: boolean }, ['update:modelValue']> = (
    props,
    { slots, emit },
  ) =>
    h('label', [
      h('input', {
        type: 'checkbox',
        checked: props.modelValue,
        onChange: (event: Event) =>
          emit('update:modelValue', (event.target as HTMLInputElement).checked),
      }),
      slots.default?.(),
    ])
  Checkbox.props = { modelValue: Boolean }
  Checkbox.emits = ['update:modelValue']
  const Alert: FunctionalComponent = (_props, { slots }) => h('div', slots.default?.())
  host = document.createElement('div')
  document.body.append(host)
  app = createApp({
    setup: () => () =>
      h(NewRowForm, { model: model.value, table: 'child', parent: parent.value, onStaged: staged }),
  })
  app.component('AButton', Button)
  app.component('ACheckbox', Checkbox)
  app.component('AAlert', Alert)
  app.mount(host)
  await flush()
  host.querySelector('button')!.click()
  await flush()
  const input = () => host.querySelector<HTMLInputElement>('[aria-label="名称"]')!
  input().value = '下一行'
  input().dispatchEvent(new Event('input'))
  await flush()
  model.value = { ...model.value, fields: [...model.value.fields] }
  parent.value = { ...parent.value }
  await flush()
  expect(input().value).toBe('下一行')
  parent.value = { table: 'parent', id: 2 }
  await flush()
  expect(input().value).toBe('')
  expect(host.querySelector<HTMLInputElement>('[aria-label="父表"]')!.value).toBe('2')
  const quick = Array.from(host.querySelectorAll('label'))
    .find((el) => el.textContent?.trim() === '输入后立刻保存')!
    .querySelector<HTMLInputElement>('input')!
  quick.checked = false
  quick.dispatchEvent(new Event('change'))
  await flush()
  input().value = '暂存'
  input().dispatchEvent(new Event('input'))
  await flush()
  input().dispatchEvent(
    new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true, bubbles: true, cancelable: true }),
  )
  await flush()
  expect(staged).not.toHaveBeenCalled()
  input().dispatchEvent(
    new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }),
  )
  await flush()
  expect(staged).toHaveBeenCalledWith({ name: '暂存', parent_id: 2 })
  expect(api).not.toHaveBeenCalled()
  expect(input().value).toBe('')
})
