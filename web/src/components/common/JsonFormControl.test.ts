import { afterEach, expect, it } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import type { Field } from '../../api'
import JsonFormControl from './JsonFormControl.vue'

let app: App | undefined
let host: HTMLDivElement | undefined
afterEach(() => {
  app?.unmount()
  host?.remove()
})

const schema: NonNullable<Field['display_props']>['schema'] = {
  parameters: {
    label: '参数',
    type: 'list',
    fields: {
      key: { label: '参数键', type: 'text', required: true },
      label: { label: '显示名称', type: 'text', required: true },
      required: { label: '必填', type: 'boolean' },
    },
  },
  permission: {
    label: '来源行权限',
    type: 'select',
    options: [
      { value: 'modify', label: '修改（默认）' },
      { value: 'assign', label: '分配' },
    ],
  },
  events: {
    label: '订阅事件',
    type: 'list',
    item: {
      label: '事件',
      type: 'select',
      options: [{ value: 'submit', label: '提交' }],
    },
  },
}

async function mount(value: unknown) {
  const state = reactive({ value })
  const field = {
    key: 'settings',
    label: '结构化设置',
    display_type: 'json-form',
    display_props: { schema },
  } as Field
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(JsonFormControl, {
      field,
      modelValue: state.value,
      'onUpdate:modelValue': (next: unknown) => (state.value = next),
    }),
  ).use(ArcoVue)
  app.mount(host)
  await nextTick()
  return state
}

it('renders any server schema, edits list rows and preserves unknown keys', async () => {
  const state = await mount({
    parameters: [{ key: 'target', label: '目标', required: false }],
    permission: 'modify',
    events: [],
    site_extension: { retained: true },
  })
  expect(host!.querySelector('select[aria-label="来源行权限"]')).not.toBeNull()
  expect(host!.textContent).toContain('修改（默认）')
  const key = host!.querySelector<HTMLInputElement>('input[aria-label="参数 1 参数键"]')!
  expect(key.value).toBe('target')
  key.value = 'chosen_parent'
  key.dispatchEvent(new Event('input'))
  await nextTick()
  expect(state.value).toMatchObject({
    parameters: [{ key: 'chosen_parent', label: '目标' }],
    site_extension: { retained: true },
  })
  host!.querySelector<HTMLInputElement>('input[aria-label="参数 1 必填"]')!.click()
  await nextTick()
  expect(state.value).toMatchObject({ parameters: [{ required: true }] })
  const permission = host!.querySelector<HTMLSelectElement>('select[aria-label="来源行权限"]')!
  permission.value = 'assign'
  permission.dispatchEvent(new Event('change'))
  await nextTick()
  expect(state.value).toMatchObject({ permission: 'assign' })
  host!.querySelector<HTMLButtonElement>('button[aria-label="添加参数"]')!.click()
  await nextTick()
  expect(state.value).toMatchObject({ parameters: [{ key: 'chosen_parent' }, {}] })
  host!.querySelector<HTMLButtonElement>('button[aria-label="添加订阅事件"]')!.click()
  await nextTick()
  const event = host!.querySelector<HTMLSelectElement>('select[aria-label="订阅事件 1"]')!
  event.value = 'submit'
  event.dispatchEvent(new Event('change'))
  await nextTick()
  expect(state.value).toMatchObject({ events: ['submit'] })
  host!.querySelector<HTMLButtonElement>('button[aria-label="删除参数 1"]')!.click()
  await nextTick()
  expect((state.value as Record<string, unknown[]>).parameters).toEqual([{}])
})

it('accepts stored JSON text and reports invalid object documents without discarding them', async () => {
  const state = await mount('{"permission":"claim","parameters":[]}')
  expect(host!.querySelector<HTMLSelectElement>('select[aria-label="来源行权限"]')!.value).toBe(
    'claim',
  )
  expect(host!.querySelector('[role="alert"]')).toBeNull()
  state.value = '{bad'
  await nextTick()
  expect(host!.textContent).toContain('不是有效的 JSON 对象')
  expect(host!.textContent).toContain('查看原始 JSON')
  expect(host!.querySelector('textarea')?.value).toBe('{bad')
  state.value = '[]'
  await nextTick()
  expect(host!.textContent).toContain('必须是对象')
})
