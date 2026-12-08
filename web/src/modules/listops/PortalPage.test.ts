import { createApp, nextTick } from 'vue'
import Arco from '@arco-design/web-vue'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../../api'
import PortalPage from './PortalPage.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('../../views/DataPage.vue', () => ({ default: { render: () => null } }))
vi.mock('./PortalObject.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      props: { config: { type: Object, required: true } },
      setup: (props: { config: { cols: number; defaultaction: string } }) => () =>
        h('div', {
          class: 'portal-object-fields',
          'data-columns': props.config.cols,
          'data-action': props.config.defaultaction,
        }),
    },
  }
})

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (error: Error) => void
  const promise = new Promise<T>((yes, no) => {
    resolve = yes
    reject = no
  })
  return { promise, resolve, reject }
}
const bindings = { rows: [{ id: 1, title: 'portal' }] }
function portal(cols = 2, defaultaction = 'VIEW') {
  return {
    id: '1',
    title: 'Portal',
    table: 'sys_dw_tools',
    columns: [{ key: 'name', label: 'Name' }],
    rows: [{ id: '2', values: { name: 'Record' } }],
    total: 1,
    page: 1,
    page_size: 10,
    data: { mainurl: '/object?table=sys_dw_tools&id=@ID@' },
    ui: { liststyle: 'UL', columncount: 1 },
    object_ui: { cols, defaultaction },
    warnings: [],
  }
}
let dispose = () => {}
afterEach(() => {
  dispose()
  vi.resetAllMocks()
})
async function mount(portalId?: string) {
  vi.mocked(api).mockImplementation(async (path) => {
    if (path === '/a/portal') return bindings
    if (path.startsWith('/a/portal/')) return portal()
    if (path === '/meta/sys_dw_tools') return { label: 'Tools' }
    throw Error(path)
  })
  const host = document.createElement('div')
  document.body.append(host)
  const app = createApp(PortalPage, { portalId }).use(Arco)
  app.mount(host)
  dispose = () => {
    app.unmount()
    host.remove()
  }
  await vi.waitFor(() => expect(host.querySelector('.portal-link')).not.toBeNull())
  const refresh = [...host.querySelectorAll('button')].find(
    (button) => button.textContent === '刷新门户',
  )!
  return { host, refresh }
}

it('blocks old rows throughout binding and content refresh, then opens the published configuration', async () => {
  const { host, refresh } = await mount()
  const bindingResponse = deferred<typeof bindings>()
  const contentResponse = deferred<ReturnType<typeof portal>>()
  vi.mocked(api).mockImplementation(async (path) => {
    if (path === '/a/portal') return bindingResponse.promise
    if (path.startsWith('/a/portal/')) return contentResponse.promise
    if (path === '/meta/sys_dw_tools') return { label: 'Tools' }
    throw Error(path)
  })
  vi.mocked(api).mockClear()
  refresh.click()
  await nextTick()
  const row = host.querySelector<HTMLButtonElement>('.portal-link')!
  expect(row.disabled).toBe(true)
  expect(host.querySelector('.portal-card')?.hasAttribute('inert')).toBe(true)
  row.click()
  expect(api).not.toHaveBeenCalledWith('/meta/sys_dw_tools')
  bindingResponse.resolve(bindings)
  await vi.waitFor(() => expect(api).toHaveBeenCalledWith('/a/portal/1?page=1&search='))
  expect(row.disabled).toBe(true)
  contentResponse.resolve(portal(4, 'EDIT'))
  await vi.waitFor(() => expect(row.disabled).toBe(false))
  row.click()
  await vi.waitFor(() =>
    expect(host.querySelector('.portal-object-fields')?.getAttribute('data-columns')).toBe('4'),
  )
  expect(host.querySelector('.portal-object-fields')?.getAttribute('data-action')).toBe('EDIT')
})

it('reports a failed binding refresh and releases the controls for another attempt', async () => {
  const { host, refresh } = await mount()
  const bindingResponse = deferred<typeof bindings>()
  vi.mocked(api).mockImplementationOnce(() => bindingResponse.promise)
  refresh.click()
  await nextTick()
  expect(host.querySelector<HTMLButtonElement>('.portal-link')?.disabled).toBe(true)
  bindingResponse.reject(Error('绑定读取失败'))
  await vi.waitFor(() => expect(host.textContent).toContain('绑定读取失败'))
  expect(host.querySelector<HTMLButtonElement>('.portal-link')?.disabled).toBe(false)
  refresh.click()
  await vi.waitFor(() => expect(host.textContent).not.toContain('绑定读取失败'))
})

it('opens and refreshes the bound portal without enumerating portals', async () => {
  const { host, refresh } = await mount('908')
  expect(host.querySelector('.portal-select')).toBeNull()
  expect(api).toHaveBeenCalledExactlyOnceWith('/a/portal/908?page=1&search=')
  refresh.click()
  await vi.waitFor(() => expect(api).toHaveBeenCalledTimes(2))
  expect(vi.mocked(api).mock.calls[1]?.[0]).toBe('/a/portal/908?page=1&search=')
})

it('clears previously visible rows when the portal publication removes their binding', async () => {
  const { host, refresh } = await mount()
  vi.mocked(api).mockResolvedValueOnce({ rows: [] })
  refresh.click()
  await vi.waitFor(() => expect(host.querySelector('.portal-link')).toBeNull())
})
