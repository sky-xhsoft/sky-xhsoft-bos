import { createApp, nextTick, type Component } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../../api'
import ReferenceLabelSettings from './ReferenceLabelSettings.vue'
import ReferenceSourceSettings from './ReferenceSourceSettings.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
afterEach(() => vi.resetAllMocks())

function mount(component: Component, id: number) {
  const host = document.createElement('div')
  const app = createApp(component, { id })
  app.mount(host)
  return { host, app }
}
async function click(host: HTMLElement, text: string) {
  Array.from(host.querySelectorAll('button'))
    .find((button) => button.textContent?.trim() === text)!
    .click()
  await Promise.resolve()
  await nextTick()
}

it('saves an ordered label list and an explicitly empty list using the draft version', async () => {
  vi.mocked(api).mockResolvedValue({
    configured: true,
    fields: [10, 11],
    version: '34',
    choices: [
      { value: 10, label: '标题' },
      { value: 11, label: '编号' },
    ],
  })
  const { host, app } = mount(ReferenceLabelSettings, 2)
  await click(host, '引用标签')
  await click(host, '下移')
  await click(host, '保存草稿')
  expect(api).toHaveBeenCalledWith('/forms/2/reference-labels', 'PUT', {
    configured: true,
    fields: [11, 10],
    version: '34',
  })
  await click(host, '移除')
  await click(host, '移除')
  await click(host, '保存草稿')
  expect(api).toHaveBeenCalledWith('/forms/2/reference-labels', 'PUT', {
    configured: true,
    fields: [],
    version: '34',
  })
  app.unmount()
})

it('saves the registered target and selected parent with the source revision', async () => {
  vi.mocked(api).mockResolvedValue({
    key: 'grade.columns',
    target_id: 3,
    parent_id: 0,
    version: '92',
    targets: { sys_column: 3 },
    parents: [{ value: 7, label: '表' }],
  })
  const { host, app } = mount(ReferenceSourceSettings, 6)
  await click(host, '引用')
  const parent = host.querySelectorAll('select')[1]!
  parent.selectedIndex = 1
  parent.dispatchEvent(new Event('change'))
  await nextTick()
  await click(host, '保存草稿')
  expect(api).toHaveBeenCalledWith('/fields/6/reference-source', 'PUT', {
    key: 'grade.columns',
    target_id: 3,
    parent_id: 7,
    version: '92',
  })
  app.unmount()
})
