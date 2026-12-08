import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, type App, type Component } from 'vue'
import { api, type Model } from '../../api'
import { resolveExtension } from '../../views/extensions'
import FormPageBindings from './FormPageBindings.vue'
import CommandBindings from './CommandBindings.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
const request = vi.mocked(api)
let app: App
const host = document.createElement('div')
function mount(component: Component, props: Record<string, unknown> = {}) {
  app = createApp(component, props)
  app.component('AButton', (_, { slots }) => h('button', slots.default?.()))
  app.component('AAlert', (_, { slots }) => h('span', slots.default?.()))
  app.mount(host)
}

function button(caption: string) {
  return [...host.querySelectorAll('button')].find((el) => el.textContent?.includes(caption))!
}
afterEach(() => {
  app.unmount()
  request.mockReset()
})

it('edits only compatible components and saves text as a versioned form draft', async () => {
  const binding = {
    id: 17,
    slot: 'notice',
    component_key: 'text',
    priority: 5,
    isactive: 'Y',
    props: { text: '原说明' },
    version: '42',
  }
  const data = { bindings: [binding], components: { text: 'notice object-title' } }
  request.mockResolvedValue(data)
  mount(FormPageBindings, { id: 22 })
  button('页面与扩展').click()
  await vi.waitFor(() => expect(host.textContent).toContain('说明 · text'))
  button('说明 · text').click()
  await nextTick()
  const input = host.querySelector('textarea')!
  input.value = '现场说明'
  input.dispatchEvent(new Event('input'))
  button('保存草稿').click()
  await vi.waitFor(() =>
    expect(request).toHaveBeenCalledWith('/forms/22/ui-bindings', 'PUT', {
      ...binding,
      props: { text: '现场说明' },
    }),
  )
  await vi.waitFor(() => expect(button('添加绑定')).toBeDefined())
  button('添加绑定').click()
  await nextTick()
  expect([...host.querySelector('select')!.options].map((option) => option.value)).toEqual(['text'])
})

it('edits the extra directory and passes the command revision without updating the running list', async () => {
  const binding = {
    id: 1600,
    command_key: 'WIKI',
    label: '使用帮助',
    description: '本地帮助',
    directory_id: 1600,
    order_no: 4,
    isactive: 'Y',
    version: '13',
  }
  request.mockResolvedValue({ bindings: [binding] })
  mount(CommandBindings)
  button('入口绑定').click()
  await vi.waitFor(() => expect(host.textContent).toContain('WIKI'))
  button('WIKI').click()
  await nextTick()
  const input = host.querySelector<HTMLInputElement>('input[type="number"]')!
  input.value = '87'
  input.dispatchEvent(new Event('input'))
  button('保存草稿').click()
  await vi.waitFor(() =>
    expect(request).toHaveBeenCalledWith('/b/command-bindings', 'PUT', {
      ...binding,
      directory_id: 87,
    }),
  )
})

it('opens the registered sequence preview at the current record and displays its formatted number', async () => {
  request.mockResolvedValue({ value: 'Q-20261125-0042' })
  const model = { extensions: { 'object-details': ['sequence-preview'] } } as unknown as Model
  const panel = resolveExtension(model, 'object-details')!
  mount(panel, { table: 'sys_sequence', id: 42 })
  await vi.waitFor(() => expect(button('预览下一序号')).toBeDefined())
  button('预览下一序号').click()
  await vi.waitFor(() => expect(host.textContent).toContain('Q-20261125-0042（预览不消耗号码）'))
  expect(request.mock.calls).toEqual([['/b/sequences/42/preview']])
})

it('separates page bindings from component slots without treating drafts as published targets', async () => {
  request.mockResolvedValue({
    bindings: [
      {
        id: 1,
        slot: 'page',
        component_key: 'managed-page',
        props: { target_id: 31 },
        priority: 1,
        isactive: 'Y',
        version: '1',
      },
    ],
    components: {},
  })
  mount(FormPageBindings, { id: 22 })
  button('页面与扩展').click()
  await vi.waitFor(() => expect(host.textContent).toContain('目标表单 ID 31'))
  expect([...host.querySelectorAll('h4')].map((el) => el.textContent)).toEqual([
    '表单页面（page 插槽）',
    '组件扩展插槽',
  ])
  expect(host.textContent).toContain('运行中的页面取决于已发布配置')
  expect(host.textContent).toContain('普通网址与相对路径不等同于注册页面')
})
