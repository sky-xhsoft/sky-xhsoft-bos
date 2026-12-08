import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import FieldControl from './FieldControl.vue'
import { api, type Field } from '../../api'
import { updateDependentValues } from '../../modules/catalog/references'
vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('./ReferencePicker.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    default: defineComponent({
      props: { visible: Boolean, modelValue: { type: [Number, Object], default: null } },
      emits: ['confirm'],
      setup:
        (props, { emit }) =>
        () =>
          props.visible
            ? h(
                'button',
                { class: 'pick-current', onClick: () => emit('confirm', props.modelValue) },
                '选择当前引用',
              )
            : null,
    }),
  }
})
let app: App
let host: HTMLDivElement
vi.stubGlobal(
  'ResizeObserver',
  class {
    observe() {}
    unobserve() {}
    disconnect() {}
  },
)
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.mocked(api).mockReset()
})
it('re-selecting the current reference keeps its AK, jump and dependent values without emitting a change', async () => {
  const changed = vi.fn()
  const jump = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(FieldControl, {
      field: {
        id: 1,
        key: 'table_id',
        label: '关联表',
        reference: 10010,
        reference_name: 'sys_table',
      } as Field,
      modelValue: 10101,
      referenceRecord: { table_id_label: '表SQL', table_id_ak: 'SYS_TABLESQL', column_id: 1457 },
      'onUpdate:modelValue': changed,
      onJump: jump,
    }),
  ).use(Arco)
  app.mount(host)
  await nextTick()
  await nextTick()
  host.querySelector<HTMLButtonElement>('[aria-label="关联表选择引用"]')!.click()
  await nextTick()
  host.querySelector<HTMLButtonElement>('.pick-current')!.click()
  await nextTick()
  expect(host.querySelector<HTMLInputElement>('input[role="combobox"]')!.value).toBe('SYS_TABLESQL')
  expect(changed).not.toHaveBeenCalled()
  host.querySelector<HTMLButtonElement>('.reference-jump')!.click()
  expect(jump).toHaveBeenCalledWith('sys_table', 10101)
  expect(api).not.toHaveBeenCalled()
})
it('uses the saved field NAME as AK in edit and readonly references without an extra lookup', async () => {
  const readonly = ref(false)
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(FieldControl, {
      field: { id: 1, key: 'sys_column_id', label: '字段', reference: 18033 } as Field,
      modelValue: 181024,
      referenceRecord: { sys_column_id_label: '姓名', sys_column_id_ak: 'DEMO_CONTACT.NAME' },
      readonly: readonly.value,
    }),
  ).use(Arco)
  app.mount(host)
  await nextTick()
  await nextTick()
  expect(host.querySelector<HTMLInputElement>('input[role="combobox"]')!.value).toBe(
    'DEMO_CONTACT.NAME',
  )
  expect(host.querySelector<HTMLInputElement>('input[role="combobox"]')!.title).toBe('姓名')
  readonly.value = true
  await nextTick()
  expect(host.querySelector('.field-readonly')!.textContent).toContain('DEMO_CONTACT.NAME · 姓名')
  expect(api).not.toHaveBeenCalled()
})
it('required reference: clearing the AK box clears ID and jump; readonly renders a link', async () => {
  vi.mocked(api).mockResolvedValue([{ id: 7, label: '分类' }])
  const model = ref<unknown>(7)
  const readonly = ref(false)
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(FieldControl, {
      field: {
        id: 1,
        key: 'category',
        label: '类别',
        required: true,
        reference: 1,
        reference_name: 'sys_tablecategory',
      } as Field,
      modelValue: model.value,
      readonly: readonly.value,
      'onUpdate:modelValue': (value) => {
        model.value = value
      },
    }),
  )
  app.use(Arco)
  app.mount(host)
  await nextTick()
  await nextTick()
  // P3: without a row label the value is looked up once by id; suggestions wait for typing.
  expect(vi.mocked(api).mock.calls.map(([path]) => path)).toEqual([
    expect.stringContaining('id=7&limit=1'),
  ])
  expect(host.querySelector('.reference-jump')).toBeTruthy()
  const box = host.querySelector<HTMLInputElement>('input[role="combobox"]')!
  box.value = ''
  box.dispatchEvent(new Event('input'))
  box.dispatchEvent(new FocusEvent('blur'))
  await nextTick()
  expect(model.value).toBeNull()
  expect(host.querySelector('.reference-jump')).toBeNull()
  model.value = 7
  readonly.value = true
  await nextTick()
  await nextTick()
  expect(host.querySelector('input')).toBeNull()
  expect(host.querySelector('.field-readonly a')?.textContent).toContain('分类')
})
it('parent clear cascades through dependencies, drops stale labels and handles cycles', () => {
  const fields = [
    { key: 'b', reference_parents: ['a'] },
    { key: 'c', reference_parents: ['b'] },
    { key: 'a', reference_parents: ['c'] },
  ] as Field[]
  expect(
    updateDependentValues(
      fields,
      { a: 1, b: 2, c: 3, b_label: '旧', c_label: '旧', unrelated: 4 },
      'a',
      null,
    ),
  ).toEqual({ a: null, b: null, c: null, unrelated: 4 })
})

it('dependent multi-reference clear retains the revision for conflict detection', () => {
  const fields = [{ key: 'b', reference: 1, multiple: true, reference_parents: ['a'] }] as Field[]
  expect(updateDependentValues(fields, { a: 1, b: { ids: [2], _revision: 3 } }, 'a', null)).toEqual(
    { a: null, b: { ids: [], _revision: 3 } },
  )
})
it('readonly multi-reference shows each saved label as its own record link', async () => {
  const jump = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(FieldControl, {
      field: {
        key: 'targets',
        label: '关联记录',
        multiple: true,
        reference: 1,
        reference_name: 'sys_subsystem',
      } as Field,
      modelValue: { ids: [7, 9], labels: ['甲', '乙'], _revision: 2 },
      readonly: true,
      onJump: jump,
    }),
  )
  app.use(Arco)
  app.mount(host)
  await nextTick()
  expect(host.querySelectorAll('input,select,textarea')).toHaveLength(0)
  const links = host.querySelectorAll('a')
  expect(Array.from(links, (link) => link.textContent?.trim())).toEqual(['甲 ↗', '乙 ↗'])
  links[1]!.click()
  expect(jump).toHaveBeenCalledWith('sys_subsystem', 9)
  expect(api).not.toHaveBeenCalled()
})
