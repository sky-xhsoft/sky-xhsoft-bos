import { createApp, nextTick } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../../api'
import FormCapabilities from './FormCapabilities.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
afterEach(() => vi.resetAllMocks())
const profile = {
  id: 8,
  profile_key: 'standard',
  directory_parent_id: null,
  display_defaults: { ownerid: { displaywidth: 20 } },
  enabled: true,
  version: '44',
}
const data = {
  role: {
    key: 'catalog.table_sql',
    form: 'sys_tablesql',
    inputs: '生成权限',
    minimum_access: '父表 M 和伴随行 Q、M',
    parent: 'sys_table',
    foreign_key: 'sys_table_id',
    relation_id: 3,
    enabled: true,
  },
  profiles: [profile],
  selected: 8,
}
async function click(host: HTMLElement, label: string) {
  Array.from(host.querySelectorAll('button'))
    .find((b) => b.textContent?.includes(label))!
    .click()
  await Promise.resolve()
  await nextTick()
}
function mount(id: number) {
  const host = document.createElement('div')
  const app = createApp(FormCapabilities, { id })
  app.mount(host)
  return { host, app }
}
it('shows the protected role and its parent relation', async () => {
  vi.mocked(api).mockResolvedValue(data)
  const { host, app } = mount(10101)
  await click(host, '系统角色')
  expect(host.textContent).toContain('catalog.table_sql')
  expect(host.textContent).toContain('sys_table_id（关系 3）')
  expect(host.textContent).toContain('父表 M 和伴随行 Q、M')
  expect(host.querySelector('input')).toBeNull()
  app.unmount()
})
it('keeps invalid input for correction and saves the profile with its revision', async () => {
  vi.mocked(api).mockResolvedValue(data)
  const { host, app } = mount(10010)
  await click(host, '新建表单模板')
  await click(host, 'standard')
  const input = host.querySelector('textarea')!
  input.value = '{'
  input.dispatchEvent(new Event('input'))
  await click(host, '保存草稿')
  expect(host.querySelector('[role=alert]')).toBeTruthy()
  expect(api).toHaveBeenCalledTimes(1)
  input.value = '{"ownerid":{"description":"录入人"}}'
  input.dispatchEvent(new Event('input'))
  await click(host, '保存草稿')
  expect(api).toHaveBeenCalledWith('/forms/10010/system-capabilities', 'PUT', {
    ...profile,
    display_defaults: { ownerid: { description: '录入人' } },
  })
  app.unmount()
})
