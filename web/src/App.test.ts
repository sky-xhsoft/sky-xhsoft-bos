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
  default: { inheritAttrs: false, render: () => '商机看板页面' },
}))
vi.mock('./modules/listops/PortalPage.vue', () => ({
  __esModule: true,
  default: {
    inheritAttrs: false,
    props: ['portalId'],
    setup: (props: { portalId: number | string }) => () => '门户页面 ' + props.portalId,
  },
}))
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

it('loads sidebar actions only on logical tables', async () => {
  const menus = [
    { table: 'sys_table', label: '表', module: 1, subsystem_id: 1, category_id: 1 },
    { table: 're_report', label: '自动打印模板', module: 1, subsystem_id: 1, category_id: 1 },
    {
      table: 'ba_report_179401',
      label: '销售漏斗',
      module: 3,
      subsystem_id: 3,
      category_id: 2,
    },
    {
      table: 'mu_favorite',
      label: '我的收藏夹',
      module: 1,
      subsystem_id: 1,
      category_id: 3,
      source_key: 'favorites.menu',
    },
    {
      table: 'u_favorite',
      label: '收藏夹',
      module: 1,
      subsystem_id: 1,
      category_id: 3,
      source_key: 'favorites.link',
    },
  ]
  const responses: Record<string, unknown> = {
    '/api/me': { id: 1, username: 'admin', name: '开发', csrf: 'test' },
    '/api/menu': menus,
    '/api/b/navigation': {
      modules: [
        { id: 1, name: '系统管理', link: 'table:sys_table' },
        { id: 3, name: '报表分析' },
      ],
      accordions: [],
    },
  }
  const fetch = vi.fn(async (url: string) => new Response(JSON.stringify(responses[url] ?? [])))
  vi.stubGlobal('fetch', fetch)
  document.body.append(host)
  app = createApp(App)
  app.use(Arco).mount(host)
  await vi.waitFor(() =>
    expect(fetch).toHaveBeenCalledWith('/api/b/actions/sys_table', expect.anything()),
  )

  function navigate(table: string) {
    window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail: table }))
  }
  navigate('ba_report_179401')
  await vi.waitFor(() => expect(host.textContent).toContain('虚拟报表页面'))
  expect(fetch.mock.calls.map(([url]) => url)).not.toContain('/api/b/actions/ba_report_179401')
  for (const table of ['mu_favorite', 'u_favorite']) {
    navigate(table)
    await vi.waitFor(() => expect(host.querySelector('.workspace')?.textContent).toBe(table))
    expect(fetch.mock.calls.map(([url]) => url)).not.toContain('/api/b/actions/' + table)
  }

  navigate('re_report')
  await vi.waitFor(() =>
    expect(fetch).toHaveBeenCalledWith('/api/b/actions/re_report', expect.anything()),
  )
})

it('opens a managed subsystem home and keeps a directory report in the business subsystem', async () => {
  const responses: Record<string, unknown> = {
    '/api/me': { id: 1, username: 'admin', name: '开发', csrf: 'test' },
    '/api/menu': [
      { table: 'sys_table', label: '表', module: 1 },
      {
        table: 'managed:directory:9',
        label: '业务分析',
        module: 8,
        target: { kind: 'report', report_id: 44, bound_template: true, table: 'unrelated-key' },
      },
    ],
    '/api/b/navigation': {
      modules: [
        { id: 1, name: '系统管理', link: 'table:sys_table' },
        { id: 8, name: '业务空间', home_target: { table: 'example', layout: 22 } },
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
  const business = await vi.waitFor(() => {
    const button = [...host.querySelectorAll<HTMLButtonElement>('.module-nav button')].find(
      (node) => node.textContent?.includes('业务空间'),
    )
    expect(button).toBeDefined()
    return button!
  })
  business.click()
  await vi.waitFor(() => expect(host.querySelector('.workspace')?.textContent).toBe('example'))
  window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail: 'managed:directory:9' }))
  await vi.waitFor(() => expect(host.querySelector('.workspace')?.textContent).toBe('虚拟报表页面'))
  expect(business.classList.contains('active')).toBe(true)
})

it('opens the packaged CRM home and board pages by their menu keys', async () => {
  const home = { kind: 'page', page_key: 'crm:home', props: {} }
  const responses: Record<string, unknown> = {
    '/api/me': { id: 1, username: 'admin', name: '开发', csrf: 'test' },
    '/api/menu': [
      { table: 'sys_table', label: '表', module: 1, subsystem: '系统管理' },
      { table: 'managed:directory:21', label: '首页', module: 6, target: home },
      {
        table: 'managed:directory:22',
        label: '看板',
        module: 6,
        target: { kind: 'page', page_key: 'crm:board', props: { table: 'demo_deal' } },
      },
      { table: 'demo_deal', label: '交易', module: 6, subsystem: '业务' },
    ],
    '/api/b/navigation': {
      modules: [
        { id: 1, name: '系统管理', link: 'table:sys_table' },
        { id: 6, name: '业务', home_target: home, home_menu: 'managed:directory:21' },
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
  const business = await vi.waitFor(() => {
    const button = [...host.querySelectorAll<HTMLButtonElement>('.module-nav button')].find(
      (node) => node.textContent?.includes('业务'),
    )
    expect(button).toBeDefined()
    return button!
  })
  business.click()
  await vi.waitFor(() => expect(host.querySelector('.workspace')?.textContent).toBe('CRM 首页页面'))
  window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail: 'managed:directory:22' }))
  await vi.waitFor(() => expect(host.querySelector('.workspace')?.textContent).toBe('商机看板页面'))
  window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail: 'managed:directory:21' }))
  await vi.waitFor(() => expect(host.querySelector('.workspace')?.textContent).toBe('CRM 首页页面'))
  expect(business.classList.contains('active')).toBe(true)
})

it('shows the configured environment and the signed-in user initial', async () => {
  const responses: Record<string, unknown> = {
    '/api/me': {
      id: 1,
      username: 'admin',
      name: '王五',
      csrf: 'test',
      environment: { name: '测试环境', short: 'T1' },
    },
    '/api/menu': [{ table: 'sys_table', label: '表', module: 1 }],
    '/api/b/navigation': { modules: [{ id: 1, name: '系统管理' }], accordions: [] },
  }
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => new Response(JSON.stringify(responses[url] ?? []))),
  )
  document.body.append(host)
  app = createApp(App)
  app.use(Arco).mount(host)
  await vi.waitFor(() => expect(host.querySelector('.avatar')?.textContent).toBe('王'))
  expect([...host.querySelectorAll('.environment')].map((e) => e.textContent)).toEqual([
    '测试环境',
    'T1',
  ])
})

it('opens the configured work home as a navigation target, or shows a bare home when none is allowed', async () => {
  const home = { kind: 'page', page_key: 'page:portal', props: { portalId: 190752 } }
  const responses: Record<string, unknown> = {
    '/api/me': { id: 1, username: 'admin', name: '开发', csrf: 'test' },
    '/api/menu': [{ table: 'sys_table', label: '表', module: 1 }],
    '/api/b/navigation': {
      modules: [{ id: 1, name: '系统管理', link: 'table:sys_table' }],
      accordions: [],
      home,
    },
  }
  const fetch = vi.fn(async (url: string) => new Response(JSON.stringify(responses[url] ?? [])))
  vi.stubGlobal('fetch', fetch)
  document.body.append(host)
  app = createApp(App)
  app.use(Arco).mount(host)
  // The home is not looked up in the menu: the configured target opens directly.
  await vi.waitFor(() =>
    expect(host.querySelector('.workspace')?.textContent).toBe('门户页面 190752'),
  )
  expect(fetch.mock.calls.map(([url]) => url)).not.toContain('/api/home/layout')
  app.unmount()
  host.remove()
  delete responses['/api/b/navigation']
  responses['/api/b/navigation'] = {
    modules: [{ id: 1, name: '系统管理', link: 'table:sys_table' }],
    accordions: [],
  }
  document.body.append(host)
  app = createApp(App)
  app.use(Arco).mount(host)
  await vi.waitFor(() => expect(host.querySelector('.workspace h1')?.textContent).toBe('首页'))
  expect(host.querySelector('.workspace')?.textContent).not.toContain('门户页面')
})

it('hides a blank environment and names the public one on the login page', async () => {
  const fetch = vi.fn(async (url: string) =>
    url === '/api/me'
      ? new Response(JSON.stringify({ error: '未登录' }), { status: 401 })
      : new Response(
          JSON.stringify({ modules: ['系统管理'], environment: { name: '预发布', short: '' } }),
        ),
  )
  vi.stubGlobal('fetch', fetch)
  document.body.append(host)
  app = createApp(App)
  app.use(Arco).mount(host)
  await vi.waitFor(() => expect(host.querySelector('.login-note')?.textContent).toContain('预发布'))
  expect(host.textContent).not.toContain('本地开发环境')
})
