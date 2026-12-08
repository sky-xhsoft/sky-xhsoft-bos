import { createApp, h, nextTick, type SetupContext } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../../api'
import CrmHome from './CrmHome.vue'
import { normalize, type ComponentLayout, type PortalLayout } from './layout'

vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('../../views/DataPage.vue', () => ({
  default: (p: { table: string; 'initial-filter': unknown }) =>
    h('div', { class: 'generic-list' }, p.table + ' ' + JSON.stringify(p['initial-filter'])),
}))
let app: ReturnType<typeof createApp> | undefined
afterEach(() => {
  app?.unmount()
  vi.resetAllMocks()
})
const button = (host: HTMLElement, text: string) =>
  [...host.querySelectorAll('button')].find((el) => el.textContent?.trim() === text)!
async function render() {
  const tasks = normalize().map((item) => ({ ...item, visible: item.key === 'tasks' }))
  const config: PortalLayout = {
    personal: null,
    manage_roles: true,
    roles: [{ id: 8, name: '销售', member: true, components: tasks }],
  }
  vi.mocked(api).mockImplementation(async (path, method, body) => {
    if (path === '/menu') return []
    if (path === '/me') return { id: 7 }
    if (path.startsWith('/data/sys_portal?')) return { rows: [{ id: 12, name: 'CRM 我的待办' }] }
    if (path.startsWith('/a/portal/12/layout')) {
      if (method === 'PUT' || method === 'DELETE') {
        const items = (body as { components: ComponentLayout[] }).components
        if (path.endsWith('?group=8')) config.roles[0]!.components = items
        else config.personal = items ?? null
        return { saved: true }
      }
      return JSON.parse(JSON.stringify(config))
    }
    if (path.startsWith('/data/crm_task?'))
      return {
        rows: [{ id: 10, subject: '回访客户', kind_label: '电话', due_at: '2026-11-27' }],
        total: 1,
      }
    throw Error('Unexpected ' + path)
  })
  const host = document.createElement('div')
  app = createApp(CrmHome)
  app.component('ADrawer', {
    setup:
      (_: unknown, { slots }: SetupContext) =>
      () =>
        h('aside', [slots.default?.(), slots.footer?.()]),
  })
  app.mount(host)
  await vi.waitFor(() =>
    expect(host.querySelector('.crm-lines')?.textContent).toContain('回访客户'),
  )
  return { host, config }
}
it('uses the role default on entry and passes the same personal task conditions to the generic list', async () => {
  const { host } = await render()
  expect(host.querySelectorAll('.crm-panel')).toHaveLength(1)
  expect(vi.mocked(api).mock.calls.some(([path]) => path.startsWith('/data/crm_account'))).toBe(
    false,
  )
  button(host, '全部').click()
  await nextTick()
  expect(host.querySelector('.generic-list')?.textContent).toContain(
    'crm_task {"isactive":"Y","assignee_id":7,"task_state":["TODO","DOING"]}',
  )
})
it('saves a reordered personal twelve-column layout, then removes the override to inherit role changes', async () => {
  const { host, config } = await render()
  button(host, '布局设置').click()
  await vi.waitFor(() => expect(host.querySelector('aside')).toBeTruthy())
  const items = host.querySelectorAll('.crm-setting')
  const task = items[5]!
  task.querySelector('button')!.dispatchEvent(new Event('dragstart'))
  items[0]!.dispatchEvent(new Event('drop'))
  await nextTick()
  const width = host.querySelector<HTMLSelectElement>('.crm-setting select')!
  width.value = '12'
  width.dispatchEvent(new Event('change'))
  button(host, '保存布局').click()
  await vi.waitFor(() => expect(config.personal?.[0]?.width).toBe(12))
  expect(config.personal?.[0]?.key).toBe('tasks')
  await vi.waitFor(() => expect(host.querySelector('aside')).toBeNull())
  button(host, '布局设置').click()
  await vi.waitFor(() => expect(host.querySelector('aside')).toBeTruthy())
  button(host, '恢复默认').click()
  button(host, '保存布局').click()
  await vi.waitFor(() => expect(config.personal).toBeNull())
  expect(api).toHaveBeenCalledWith(
    '/a/portal/12/layout',
    'DELETE',
    expect.objectContaining({ previous: expect.any(Array) }),
  )
})
it('writes a role change only for the selected group and discards cancelled edits', async () => {
  const { host, config } = await render()
  button(host, '布局设置').click()
  await vi.waitFor(() => expect(host.querySelector('aside')).toBeTruthy())
  const role = host.querySelector<HTMLSelectElement>('fieldset > label select')!
  role.value = '8'
  role.dispatchEvent(new Event('change'))
  await nextTick()
  const toggle = host.querySelectorAll<HTMLInputElement>('.crm-setting input')[5]!
  toggle.checked = false
  toggle.dispatchEvent(new Event('change'))
  button(host, '保存布局').click()
  await vi.waitFor(() => expect(host.querySelector('aside')).toBeNull())
  expect(config.personal).toBeNull()
  expect(config.roles[0]!.components?.find((c) => c.key === 'tasks')?.visible).toBe(false)
  expect(host.textContent).toContain('当前布局已隐藏全部组件')
  button(host, '布局设置').click()
  await vi.waitFor(() => expect(host.querySelector('aside')).toBeTruthy())
  const writes = vi.mocked(api).mock.calls.filter(([, method]) => method === 'PUT').length
  button(host, '恢复默认').click()
  button(host, '取消').click()
  expect(vi.mocked(api).mock.calls.filter(([, method]) => method === 'PUT')).toHaveLength(writes)
})
