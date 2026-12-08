import { Alert, Button, Tabs, TabPane } from '@arco-design/web-vue'
import { createApp, h, nextTick, ref } from 'vue'
import { expect, it, vi } from 'vitest'
import FormSettings from './FormSettings.vue'
import { useExtensionContext } from '../../views/extensionContext'

vi.mock('../../views/extensionContext', () => ({ useExtensionContext: vi.fn() }))

function mount(section?: string) {
  const id = ref(42)
  const model = ref({ mask: 'M' })
  const form = ref({ name: 'CRM_OPPORTUNITY', description: '商机' })
  vi.mocked(useExtensionContext).mockReturnValue({
    editor: { model, form },
    requestedObjectSection: ref(section ? { table: 'sys_table', id: 42, section } : undefined),
  } as unknown as ReturnType<typeof useExtensionContext>)
  const host = document.createElement('div')
  const app = createApp({ render: () => h(FormSettings, { id: id.value, table: 'sys_table' }) })
  app.component('AAlert', Alert)
  app.component('AButton', Button)
  app.component('ATabs', Tabs)
  app.component('ATabPane', TabPane)
  app.mount(host)
  return { id, model, form, host, app }
}

vi.mock('./ReferenceLabelSettings.vue', () => ({
  default: { template: '<input aria-label="引用标签草稿">' },
}))

vi.mock('../../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api')>()),
  api: vi
    .fn()
    .mockResolvedValue({ draft: { source_key: '', source_props: null }, registered_source: null }),
}))

it('shows configuration by topic and keeps the editor mounted across tab switches', async () => {
  const { host, app } = mount()
  try {
    await nextTick()
    const input = host.querySelector<HTMLInputElement>('input[aria-label="引用标签草稿"]')!
    expect(host.textContent).toContain('商机')
    expect(host.textContent).toContain('CRM_OPPORTUNITY')
    input.value = '未保存的输入'
    expect(host.textContent).not.toContain('校验规则')

    const tabs = Array.from(host.querySelectorAll<HTMLElement>('.arco-tabs-tab'))
    tabs.find((tab) => tab.textContent?.includes('规则与参数'))!.click()
    await nextTick()
    expect(host.textContent).toContain('校验规则')

    tabs.find((tab) => tab.textContent?.includes('数据与引用'))!.click()
    await nextTick()
    expect(host.querySelector('input[aria-label="引用标签草稿"]')).toBe(input)
    expect(input.value).toBe('未保存的输入')
  } finally {
    app.unmount()
  }
})

it('resets the configuration editors for a different record and hides them after permission is removed', async () => {
  const { host, app, id, model, form } = mount()
  const selector = 'input[aria-label="引用标签草稿"]'
  try {
    await nextTick()
    const previous = host.querySelector<HTMLInputElement>(selector)!
    previous.value = '旧表单草稿'
    id.value = 43
    form.value = { name: 'CRM_QUOTE', description: '报价' }
    await nextTick()
    await nextTick()
    const current = host.querySelector<HTMLInputElement>(selector)
    expect(current).not.toBe(previous)
    expect(current?.value).toBe('')
    expect(host.textContent).toContain('报价')

    model.value = { mask: 'Q' }
    await nextTick()
    expect(host.querySelector('[aria-label="表单配置"]')).toBeNull()
  } finally {
    app.unmount()
  }
})

it('opens the requested rules tab for the owning form and scrolls it into view', async () => {
  const scroll = vi.fn()
  Element.prototype.scrollIntoView = scroll
  const focus = vi.spyOn(HTMLElement.prototype, 'focus')
  const { host, app } = mount('rules')
  try {
    await nextTick()
    await nextTick()
    expect(host.textContent).toContain('校验规则')
    expect(host.querySelector('input[aria-label="引用标签草稿"]')).toBeNull()
    expect(scroll).toHaveBeenCalledTimes(1)
    expect(scroll.mock.instances[0]).toBe(host.querySelector('[aria-label="表单配置"]'))
    expect(focus.mock.instances.map((el) => (el as HTMLElement).textContent)).toContain(
      '规则与参数',
    )
  } finally {
    focus.mockRestore()
    app.unmount()
  }
})

it('does not scroll when the form is opened normally', async () => {
  const scroll = vi.fn()
  Element.prototype.scrollIntoView = scroll
  const { app } = mount()
  try {
    await nextTick()
    await nextTick()
    expect(scroll).not.toHaveBeenCalled()
  } finally {
    app.unmount()
  }
})
