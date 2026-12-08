import Arco from '@arco-design/web-vue'
import { afterEach, expect, it, vi } from 'vitest'
import { createApp } from 'vue'
import { setUser } from './api'
import App from './App.vue'

vi.mock('./views/DataPage.vue', () => ({
  __esModule: true,
  default: {
    inheritAttrs: false,
    props: ['table'],
    setup: (props: { table: string }) => () => props.table,
  },
}))
vi.mock('./modules/report/ReportPage.vue', () => ({
  __esModule: true,
  default: { inheritAttrs: false, render: () => '虚拟报表页面' },
}))
vi.mock('./modules/crm/CrmHome.vue', () => ({
  __esModule: true,
  default: { inheritAttrs: false, render: () => 'CRM 首页页面' },
}))
vi.mock('./modules/crm/OpportunityBoard.vue', () => ({
  __esModule: true,
  default: {
    inheritAttrs: false,
    props: ['table'],
    setup: (props: { table: string }) => () => '商机看板页面 ' + props.table,
  },
}))
vi.mock('./modules/home/HomePage.vue', () => ({ default: { render: () => null } }))
vi.mock('./modules/catalog/ShellMenu.vue', () => ({ default: { render: () => null } }))
vi.mock('./modules/catalog/MetadataDraftNotice.vue', () => ({ default: { render: () => null } }))
vi.mock('./modules/system/NotificationCenter.vue', () => ({ default: { render: () => null } }))
vi.mock('./modules/system/UserSettings.vue', () => ({ default: { render: () => null } }))
vi.mock('./modules/system/options', async (load) => ({
  ...(await load<typeof import('./modules/system/options')>()),
  loadOptions: vi.fn(),
}))

const host = document.createElement('div')
let app: ReturnType<typeof createApp> | undefined

afterEach(() => {
  app?.unmount()
  host.remove()
  sessionStorage.clear()
  setUser(null)
  vi.unstubAllGlobals()
})

const home = { kind: 'page', page_key: 'crm:home', props: {}, table: 'crm:home' }

// X2a: the page target of a url action (商机看板, opened from the 商机 list menu) is rendered by
// its page key with its parameters, although no menu entry carries it.
async function signIn() {
  const responses: Record<string, unknown> = {
    '/api/me': { id: 1, username: 'admin', name: '开发', csrf: 'test' },
    '/api/menu': [
      { table: 'sys_table', label: '表', module: 1, subsystem: '系统管理' },
      { table: 'crm_opportunity', label: '商机', module: 6, subsystem: '客户关系', category_id: 1 },
    ],
    '/api/b/navigation': {
      modules: [
        { id: 1, name: '系统管理', link: 'table:sys_table' },
        { id: 6, name: '客户关系', home_target: home },
      ],
      accordions: [],
    },
  }
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => new Response(JSON.stringify(responses[url] ?? []))),
  )
  document.body.append(host)
  app = createApp(App)
  app.use(Arco).mount(host)
  const crm = await vi.waitFor(() => {
    const button = [...host.querySelectorAll<HTMLButtonElement>('.module-nav button')].find(
      (node) => node.textContent?.includes('客户关系'),
    )
    expect(button).toBeDefined()
    return button!
  })
  crm.click()
  await vi.waitFor(() => expect(host.querySelector('.workspace')?.textContent).toBe('CRM 首页页面'))
  const workspace = () => host.querySelector('.workspace')?.textContent ?? ''
  const moduleButton = () =>
    [...host.querySelectorAll<HTMLButtonElement>('.module-nav button')].find((node) =>
      node.textContent?.includes('客户关系'),
    )!
  return { workspace, moduleButton }
}

const board = { kind: 'page', page_key: 'crm:board', props: { table: 'crm_opportunity' } }
const navigate = (detail: unknown) =>
  window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail }))

it('opens the page target of a url action by its page key without a menu entry', async () => {
  const { workspace, moduleButton } = await signIn()
  navigate(board)
  await vi.waitFor(() => expect(workspace()).toBe('商机看板页面 crm_opportunity'))
  // No menu entry is highlighted, and the subsystem stays the current one.
  expect(moduleButton().classList.contains('active')).toBe(true)
  // Choosing the 商机 menu entry returns to the list.
  navigate('crm_opportunity')
  await vi.waitFor(() => expect(workspace()).toBe('crm_opportunity'))
  // It opens again from the list, and another subsystem replaces it.
  navigate(board)
  await vi.waitFor(() => expect(workspace()).toBe('商机看板页面 crm_opportunity'))
  const system = [...host.querySelectorAll<HTMLButtonElement>('.module-nav button')].find((node) =>
    node.textContent?.includes('系统管理'),
  )!
  system.click()
  await vi.waitFor(() => expect(workspace()).toBe('sys_table'))
  expect(moduleButton().classList.contains('active')).toBe(false)
})

it('ends the opened page when the user goes to the home page and returns to the subsystem', async () => {
  const { workspace, moduleButton } = await signIn()
  navigate(board)
  await vi.waitFor(() => expect(workspace()).toBe('商机看板页面 crm_opportunity'))
  host.querySelector<HTMLAnchorElement>('.shell-brand')!.click()
  await vi.waitFor(() => expect(workspace()).not.toContain('商机看板'))
  moduleButton().click()
  await vi.waitFor(() => expect(workspace()).toBe('CRM 首页页面'))
})

it('ends the opened page when the current subsystem button is clicked', async () => {
  const { workspace, moduleButton } = await signIn()
  navigate(board)
  await vi.waitFor(() => expect(workspace()).toBe('商机看板页面 crm_opportunity'))
  moduleButton().click()
  await vi.waitFor(() => expect(workspace()).toBe('CRM 首页页面'))
})

it('keeps the notice for a page key that is not registered', async () => {
  const { workspace } = await signIn()
  navigate({ kind: 'page', page_key: 'crm:nope', props: {} })
  await vi.waitFor(() => expect(workspace()).toContain('未知的定制页面标识 crm:nope'))
  // Menu keys (strings) keep opening their menu entries.
  navigate('crm_opportunity')
  await vi.waitFor(() => expect(workspace()).toBe('crm_opportunity'))
})
