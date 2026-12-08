import { afterEach, expect, it, vi } from 'vitest'
import {
  createApp,
  h,
  nextTick,
  provide,
  reactive,
  type App,
  type Component,
  ref,
  type Ref,
} from 'vue'
import ArcoVue from '@arco-design/web-vue'
import { api, type Field } from '../../api'
import { fieldActionContext } from './fieldActionContext'
import ObjectFields from './ObjectFields.vue'
import FieldControl from '../common/FieldControl.vue'
import { fieldErrorsKey } from './validation'

vi.mock('../../api', async (original) => ({
  ...(await original<object>()),
  api: vi.fn().mockResolvedValue([]),
}))

let app: App
let host: HTMLDivElement
afterEach(() => {
  app?.unmount()
  host?.remove()
})
async function mount(component: Component, props: object, errors?: Ref<Record<string, string>>) {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() => h(component, props)).use(ArcoVue)
  if (errors) app.provide(fieldErrorsKey, errors)
  app.mount(host)
  await nextTick()
}
function field(values: Partial<Field> = {}): Field {
  return {
    id: 1,
    key: 'description',
    original: 'DESCRIPTION',
    label: '说明',
    type: 'text',
    mask: '1111111111',
    modifiable: true,
    obtain: 'byPage',
    physical: true,
    required: false,
    default: null,
    ...values,
  }
}

it.each([true, false])('keeps the derived SYS_COLUMN.NAME readonly (isNew=%s)', async (isNew) => {
  await mount(ObjectFields, {
    groups: [
      {
        key: 'main',
        title: '字段',
        fields: [
          field({
            key: 'name',
            label: '名称',
            original: 'NAME',
            mask: '1010111001',
            modifiable: false,
            obtain: 'trigger',
          }),
          field({ key: 'dbname', label: '表内名称' }),
        ],
      },
    ],
    modelValue: { name: 'DEMO_CONTACT.NAME', dbname: 'NAME' },
    isNew,
  })
  const name = host.querySelector('[data-field-key="name"]')!
  expect(name.textContent).toContain('只读')
  expect(name.querySelector('.field-readonly')!.textContent).toContain('DEMO_CONTACT.NAME')
  expect(name.querySelector('input,textarea')).toBeNull()
  expect(host.querySelector('[data-field-key="dbname"] input')).not.toBeNull()
})

it('uses configured rows and width, lets explicit single rows override long text, and emits edits', async () => {
  const f = reactive(field({ display_rows: 3, display_width: 34, max_length: 400 }))
  const update = vi.fn()
  await mount(FieldControl, { field: f, modelValue: '原值', 'onUpdate:modelValue': update })
  const textarea = host.querySelector('textarea')!
  expect(textarea.rows).toBe(3)
  expect(textarea.cols).toBe(34)
  expect(host.querySelector<HTMLElement>('.arco-textarea-wrapper')!.style.width).toBe('34ch')
  textarea.value = '第一行\n第二行'
  textarea.dispatchEvent(new Event('input'))
  expect(update).toHaveBeenCalledWith('第一行\n第二行')
  f.display_rows = 1
  await nextTick()
  expect(host.querySelector('textarea')).toBeNull()
  expect(host.querySelector('input')!.value).toBe('原值')
})

it('uses long-text fallback for extension fields without sizes', async () => {
  await mount(FieldControl, { field: field({ max_length: 257 }), modelValue: '' })
  expect(host.querySelector('textarea')!.rows).toBe(6)
})

it('keeps query fields single line regardless of object dimensions', async () => {
  await mount(FieldControl, {
    field: field({ display_rows: 6, display_width: 60 }),
    modelValue: '',
    query: true,
  })
  expect(host.querySelector('textarea')).toBeNull()
  expect(host.querySelector('input')).not.toBeNull()
})

it('renders comments only when enabled, as plain text, in edit and readonly forms', async () => {
  const f = reactive(
    field({ display_rows: 1, display_cols: 2, comments: '<b>字段说明</b>', show_comments: true }),
  )
  const props = reactive({
    groups: [{ key: 'main', title: '基本信息', fields: [f] }],
    modelValue: { description: '内容' },
    isNew: false,
    readonly: false,
  })
  await mount(ObjectFields, props)
  expect(
    host.querySelector<HTMLElement>('.object-field')!.style.getPropertyValue('--field-columns'),
  ).toBe('2')
  expect(host.querySelector('.field-comment')!.textContent).toContain('<b>字段说明</b>')
  expect(host.querySelector('.field-comment b')).toBeNull()
  props.readonly = true
  await nextTick()
  expect(host.querySelector('.field-comment')).not.toBeNull()
  expect(host.querySelector('.field-readonly')).not.toBeNull()
  f.show_comments = false
  await nextTick()
  expect(host.querySelector('.field-comment')).toBeNull()
  f.show_comments = undefined
  await nextTick()
  expect(host.querySelector('.field-comment')).toBeNull()
})

it('wraps a rich-text field in a div, so a click cannot activate its hidden upload input', async () => {
  const form = reactive<Record<string, unknown>>({ description: '', rich: '' })
  await mount(ObjectFields, {
    groups: [
      {
        key: 'basic',
        title: '基本信息',
        fields: [
          field(),
          field({
            id: 2,
            key: 'rich',
            original: 'RICH',
            label: '富文本',
            display_type: 'richtext',
          }),
        ],
      },
    ],
    modelValue: form,
    isNew: false,
    readonly: true,
  })
  expect(host.querySelector('[data-field-key="description"]')?.tagName).toBe('LABEL')
  expect(host.querySelector('[data-field-key="rich"]')?.tagName).toBe('DIV')
})

it('preserves blank cells and field slot updates without making placeholders editable', async () => {
  const props = reactive({
    groups: [
      {
        key: 'main',
        title: '信息',
        fields: [
          field({ key: 'blank', display_type: 'blank', display_cols: 3 }),
          field({ required: true }),
        ],
      },
    ],
    modelValue: { description: '' } as Record<string, unknown>,
    isNew: false,
    'onUpdate:modelValue': (value: Record<string, unknown>) => {
      props.modelValue = value
    },
    onDirty: vi.fn(),
  })
  await mount(ObjectFields, props)
  const blank = host.querySelector<HTMLElement>('[data-field-key=blank]')!
  expect(blank.classList.contains('object-blank')).toBe(true)
  expect(blank.getAttribute('aria-hidden')).toBe('true')
  expect(blank.style.getPropertyValue('--field-columns')).toBe('3')
  expect(blank.querySelector('input,label,button')).toBeNull()
  expect(host.querySelector('[data-field-key=description] b')?.textContent).toBe('*')
  const input = host.querySelector<HTMLInputElement>('[data-field-key=description] input')!
  input.value = '新内容'
  input.dispatchEvent(new Event('input'))
  await nextTick()
  expect(props.modelValue.description).toBe('新内容')
  expect(props.onDirty).toHaveBeenCalledOnce()
})

it('renders a presentation action without editing the record', async () => {
  const action = field({
    key: 'ba_define',
    label: '定义维度和度量',
    display_type: 'button',
    physical: false,
    modifiable: false,
  })
  const open = vi.fn()
  const dirty = vi.fn()
  await mount(
    () =>
      h(
        ObjectFields,
        {
          modelValue: {},
          isNew: false,
          groups: [{ key: 'main', title: '基本信息', fields: [action] }],
          onDirty: dirty,
        },
        { action: ({ field }: { field: Field }) => h('button', { onClick: open }, field.label) },
      ),
    {},
  )
  const control = host.querySelector<HTMLButtonElement>('[data-field-key=ba_define] button')!
  expect(control.textContent).toBe('定义维度和度量')
  control.click()
  expect(open).toHaveBeenCalledOnce()
  expect(dirty).not.toHaveBeenCalled()
  expect(host.querySelector('[data-field-key=ba_define] input')).toBeNull()
})

it('starts groups expanded and reveals a collapsed group when validation fails', async () => {
  const errors = ref<Record<string, string>>({})
  await mount(
    ObjectFields,
    {
      groups: [{ key: 'main', title: '信息', fields: [field()] }],
      modelValue: {},
      isNew: false,
      fold: true,
    },
    errors,
  )
  const content = host.querySelector<HTMLElement>('.arco-collapse-item-content')!
  const header = host.querySelector<HTMLElement>('.arco-collapse-item-header')!
  expect(content.style.display).not.toBe('none')
  header.click()
  await nextTick()
  expect(header.getAttribute('aria-expanded')).toBe('false')
  errors.value = { description: '请填写说明' }
  await nextTick()
  expect(header.getAttribute('aria-expanded')).toBe('true')
  expect(host.querySelector('[role=alert]')?.textContent).toContain('请填写说明')
})

it('runs the published field binding on its own row and opens the returned record', async () => {
  const jump = vi.fn()
  vi.mocked(api)
    .mockResolvedValueOnce([
      {
        id: 29,
        placement: 'objmenuitem',
        label: '定义名',
        enabled: true,
        save: 'none',
        comments: '',
        parameters: [],
      },
    ])
    .mockResolvedValueOnce({ code: 7, target: 'destination/23' })
  await mount(
    {
      setup() {
        provide(fieldActionContext, {
          dirty: () => false,
          save: async () => true,
          refresh: vi.fn(),
        })
        return () =>
          h(ObjectFields, {
            modelValue: { id: 17 },
            isNew: false,
            groups: [
              {
                key: 'main',
                title: '信息',
                fields: [
                  field({
                    key: 'link_button',
                    label: '生成对象',
                    display_type: 'button',
                    action_id: 29,
                    source_table: 'source',
                  }),
                ],
              },
            ],
            onJump: jump,
          })
      },
    },
    {},
  )
  await vi.waitFor(() =>
    expect(host.querySelector('[data-field-key=link_button] button')?.textContent).toContain(
      '生成对象',
    ),
  )
  host.querySelector<HTMLButtonElement>('[data-field-key=link_button] button')!.click()
  await vi.waitFor(() => expect(jump).toHaveBeenCalledWith('destination', 23))
  expect(api).toHaveBeenCalledWith(
    '/b/actions/source/29/execute',
    'POST',
    expect.objectContaining({ ids: [17], confirmed: true }),
  )
})

it('renders one bound action, waits for save once, and respects readonly and unsaved records', async () => {
  vi.mocked(api).mockClear()
  const unlock = ref<() => void>()
  const save = vi.fn(
    () =>
      new Promise<boolean>((resolve) => {
        unlock.value = () => resolve(true)
      }),
  )
  const readonly = ref(true)
  const isNew = ref(true)
  const fields = ['first', 'second'].map((key) =>
    field({
      key,
      label: key,
      display_type: 'button',
      action_id: 91,
      source_table: 'source',
    }),
  )
  vi.mocked(api).mockImplementation(async (path) =>
    path.endsWith('/execute')
      ? { code: 0 }
      : [
          {
            id: 91,
            placement: 'fieldbutton',
            label: '定义名',
            type: 'ui',
            enabled: true,
            read_only: false,
            save: 'force',
            comments: '',
            parameters: [],
          },
        ],
  )
  await mount(
    {
      setup() {
        provide(fieldActionContext, { dirty: () => true, save, refresh: vi.fn() })
        return () =>
          h(ObjectFields, {
            modelValue: { id: 14 },
            isNew: isNew.value,
            readonly: readonly.value,
            groups: [{ key: 'main', title: '信息', fields }],
          })
      },
    },
    {},
  )
  const buttons = () => host.querySelectorAll<HTMLButtonElement>('[data-field-key] button')
  expect(buttons()).toHaveLength(0)
  isNew.value = false
  await vi.waitFor(() => expect(buttons()).toHaveLength(1))
  expect(buttons()[0]!.disabled).toBe(true)
  readonly.value = false
  await nextTick()
  buttons()[0]!.click()
  buttons()[0]!.click()
  expect(save).toHaveBeenCalledTimes(1)
  expect(vi.mocked(api).mock.calls.filter(([path]) => path.endsWith('/execute'))).toHaveLength(0)
  unlock.value!()
  await vi.waitFor(() =>
    expect(vi.mocked(api).mock.calls.filter(([path]) => path.endsWith('/execute'))).toHaveLength(1),
  )
})

it('shows fields by VISIBLE_WHEN and clears CLEAR_WHEN_HIDDEN values when they hide', async () => {
  const form = ref<Record<string, unknown>>({
    displaytype: 'button',
    action_id: 7,
    action_id_label: '动作',
  })
  const when = [{ field: 'displaytype', op: 'in' as const, values: ['button', 'obj_button'] }]
  await mount(ObjectFields, {
    groups: [
      {
        key: 'main',
        title: '字段',
        fields: [
          field({ key: 'displaytype', label: '显示类型' }),
          field({
            key: 'action_id',
            label: '按钮动作',
            visible_when: when,
            clear_when_hidden: true,
          }),
          field({ key: 'note', label: '备注', visible_when: when }),
        ],
      },
    ],
    modelValue: form.value,
    'onUpdate:modelValue': (v: Record<string, unknown>) => (form.value = v),
    isNew: false,
  })
  expect(host.querySelector('[data-field-key="action_id"]')).not.toBeNull()
  const input = host.querySelector<HTMLInputElement>('[data-field-key="displaytype"] input')!
  input.value = 'text'
  input.dispatchEvent(new Event('input'))
  await nextTick()
  expect(form.value).toEqual({ displaytype: 'text', action_id: null })
})
