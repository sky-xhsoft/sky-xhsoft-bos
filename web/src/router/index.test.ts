import Arco from '@arco-design/web-vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp } from 'vue'
import { setUser } from '../api'
import App from '../App.vue'
import { createMemoryAppRouter } from './index'

vi.mock('../views/DataPage.vue', () => ({
  __esModule: true,
  default: {
    inheritAttrs: false,
    props: ['table', 'record', 'initialTab', 'defaultValues', 'embedded'],
    setup:
      (props: {
        table: string
        record?: { table: string; id: number | null }
        initialTab?: string
        defaultValues?: Record<string, unknown>
      }) =>
      () =>
        props.record
          ? `record:${props.record.table}:${props.record.id ?? 'new'}:${props.initialTab ?? ''}`
          : props.table,
  },
}))
vi.mock('../modules/report/ReportPage.vue', () => ({
  __esModule: true,
  default: {
    inheritAttrs: false,
    props: ['reportId', 'boundTemplate'],
    setup: (props: { reportId?: number; boundTemplate?: boolean }) => () =>
      `report:${props.reportId}:${Boolean(props.boundTemplate)}`,
  },
}))
vi.mock('../modules/crm/CrmHome.vue', () => ({
  __esModule: true,
  default: { inheritAttrs: false, render: () => 'CRM 首页页面' },
}))
vi.mock('../modules/crm/OpportunityBoard.vue', () => ({
  __esModule: true,
  default: {
    inheritAttrs: false,
    props: ['table'],
    setup: (props: { table?: string }) => () => `board:${props.table ?? ''}`,
  },
}))
vi.mock('../modules/listops/PortalPage.vue', () => ({
  __esModule: true,
  default: {
    inheritAttrs: false,
    props: ['portalId'],
    setup: (props: { portalId: number | string }) => () => `portal:${props.portalId}`,
  },
}))
vi.mock('../modules/catalog/ShellMenu.vue', () => ({ default: { render: () => null } }))
vi.mock('../modules/catalog/MetadataDraftNotice.vue', () => ({ default: { render: () => null } }))
vi.mock('../modules/system/NotificationCenter.vue', () => ({ default: { render: () => null } }))
vi.mock('../modules/system/UserSettings.vue', () => ({ default: { render: () => null } }))
vi.mock('../modules/system/options', async (load) => ({
  ...(await load<typeof import('../modules/system/options')>()),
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

describe('router configuration and guards', () => {
  it('redirects / to /app/home only when authenticated', async () => {
    let authed = false
    const router = createMemoryAppRouter('/', { isAuthenticated: () => authed })
    await router.push('/')
    await router.isReady()
    expect(router.currentRoute.value.path).toBe('/')

    authed = true
    await router.push('/app/crm/table/crm_account')
    await router.push('/')
    expect(router.currentRoute.value.path).toBe('/app/home')
  })

  it('resolves all business runtime and Studio routes cleanly without 404', async () => {
    const router = createMemoryAppRouter('/', { isAuthenticated: () => true })

    await router.push('/app/crm/table/crm_account')
    expect(router.currentRoute.value.name).toBe('app-table')
    expect(router.currentRoute.value.params).toEqual({ appKey: 'crm', table: 'crm_account' })

    await router.push('/app/crm/portal/crm:home')
    expect(router.currentRoute.value.name).toBe('app-portal')
    expect(router.currentRoute.value.params).toEqual({ appKey: 'crm', id: 'crm:home' })

    await router.push('/app/report/report/5?template=1')
    expect(router.currentRoute.value.name).toBe('app-report')
    expect(router.currentRoute.value.params).toEqual({ appKey: 'report', id: '5' })

    await router.push('/app/crm/record/crm_account/10?tab=contacts')
    expect(router.currentRoute.value.name).toBe('app-record')
    expect(router.currentRoute.value.params).toEqual({
      appKey: 'crm',
      table: 'crm_account',
      id: '10',
    })
    expect(router.currentRoute.value.query.tab).toBe('contacts')

    await router.push('/app/crm/page/crm:board?table=crm_opportunity')
    expect(router.currentRoute.value.name).toBe('app-page')
    expect(router.currentRoute.value.params).toEqual({ appKey: 'crm', key: 'crm:board' })

    for (const [path, expectedName] of [
      ['/studio/apps', 'studio-apps'],
      ['/studio/apps/crm', 'studio-app-overview'],
      ['/studio/apps/crm/forms/crm_account', 'studio-form-workbench'],
      ['/studio/publish', 'studio-publish'],
      ['/studio/extensions', 'studio-extensions'],
      ['/studio/trace', 'studio-trace'],
    ] as const) {
      await router.push(path)
      expect(router.currentRoute.value.name).toBe(expectedName)
    }

    await router.push('/studio')
    expect(router.currentRoute.value.path).toBe('/studio/apps')
  })
})

describe('App.vue dual-mode shell and router sync', () => {
  function mockFetch(responses: Record<string, unknown>) {
    return vi.fn(async (url: string) => {
      const data = responses[url]
      if (data instanceof Response) return data
      return new Response(JSON.stringify(data ?? []))
    })
  }

  it('renders login on / when unauthenticated and redirects to /app/home when authenticated', async () => {
    vi.stubGlobal(
      'fetch',
      mockFetch({
        '/api/me': new Response(JSON.stringify({ error: '未登录' }), { status: 401 }),
        '/api/login/modules': { modules: ['系统管理'] },
      }),
    )
    const router = createMemoryAppRouter('/')
    document.body.append(host)
    app = createApp(App)
    app.use(Arco).use(router).mount(host)
    await router.isReady()

    await vi.waitFor(() => expect(host.querySelector('.login-screen')).not.toBeNull())
    expect(router.currentRoute.value.path).toBe('/')
  })

  it('shows 进入 Studio for capable users, switches between Studio and Business topbars, and navigates Studio views', async () => {
    vi.stubGlobal(
      'fetch',
      mockFetch({
        '/api/me': { id: 1, username: 'admin', name: '开发', csrf: 'test' },
        '/api/b/capabilities': { 'permission.manage': true, 'metadata.publish': true },
        '/api/menu': [
          { table: 'sys_table', label: '表', module: 1 },
          { table: 'crm_account', label: '客户', module: 6 },
        ],
        '/api/b/navigation': {
          modules: [
            { id: 1, app_key: 'system', name: '系统管理', link: 'table:sys_table' },
            { id: 6, app_key: 'crm', name: '客户关系' },
          ],
          accordions: [],
        },
        '/api/studio/apps': {
          apps: [
            {
              id: 6,
              app_key: 'crm',
              name: '客户关系',
              app_type: 'business',
              table_prefix: 'crm_',
              draft_revision: 2,
              is_published: true,
              table_count: 5,
            },
          ],
        },
      }),
    )

    const router = createMemoryAppRouter('/')
    document.body.append(host)
    app = createApp(App)
    app.use(Arco).use(router).mount(host)
    await router.isReady()

    await vi.waitFor(() =>
      expect(host.querySelector('.shell-brand')?.textContent).toContain('SKY-BOS'),
    )
    expect(router.currentRoute.value.path).toBe('/app/home')
    const enterBtn = await vi.waitFor(() => {
      const btn = host.querySelector<HTMLButtonElement>('[aria-label="进入 Studio"]')
      expect(btn).not.toBeNull()
      return btn!
    })
    enterBtn.click()

    await vi.waitFor(() => expect(router.currentRoute.value.path).toBe('/studio/apps'))
    expect(host.querySelector('.studio-brand')?.textContent).toContain('SKY-BOS Studio')
    expect(host.querySelector('.studio-nav')?.textContent).toContain('应用')
    expect(host.querySelector('.studio-nav')?.textContent).toContain('变更与发布')
    expect(host.querySelector('.studio-nav')?.textContent).toContain('扩展目录')
    expect(host.querySelector('.studio-nav')?.textContent).toContain('运行追溯')
    expect(host.textContent).toContain('客户关系')

    await router.push('/studio/apps/crm/forms/crm_account')
    await vi.waitFor(() => expect(host.textContent).toContain('表单工作台 · crm_account'))

    await router.push('/studio/publish')
    await vi.waitFor(() => expect(host.textContent).toContain('变更与发布'))

    await router.push('/studio/extensions')
    await vi.waitFor(() => expect(host.textContent).toContain('top-banner'))

    await router.push('/studio/trace')
    await vi.waitFor(() => expect(host.textContent).toContain('运行追溯'))

    const switchBack = host.querySelector<HTMLButtonElement>('[aria-label="切换业务端"]')!
    switchBack.click()
    await vi.waitFor(() => expect(router.currentRoute.value.path).toBe('/app/home'))
    expect(host.querySelector('.shell-brand')?.textContent).toContain('SKY-BOS')
  })

  it('hides 进入 Studio when capabilities deny Studio access', async () => {
    vi.stubGlobal(
      'fetch',
      mockFetch({
        '/api/me': { id: 2, username: 'sales', name: '销售', csrf: 'test' },
        '/api/b/capabilities': { 'permission.manage': false, 'metadata.publish': false },
        '/api/menu': [{ table: 'crm_account', label: '客户', module: 6 }],
        '/api/b/navigation': {
          modules: [{ id: 6, app_key: 'crm', name: '客户关系' }],
          accordions: [],
        },
      }),
    )

    const router = createMemoryAppRouter('/')
    document.body.append(host)
    app = createApp(App)
    app.use(Arco).use(router).mount(host)
    await router.isReady()

    await vi.waitFor(() => expect(router.currentRoute.value.path).toBe('/app/home'))
    expect(host.querySelector('[aria-label="进入 Studio"]')).toBeNull()
  })

  it('syncs deep links /app/:appKey/table/:table and /app/:appKey/record/:table/:id', async () => {
    vi.stubGlobal(
      'fetch',
      mockFetch({
        '/api/me': { id: 1, username: 'admin', name: '开发', csrf: 'test' },
        '/api/menu': [{ table: 'crm_account', label: '客户', module: 6 }],
        '/api/b/navigation': {
          modules: [{ id: 6, app_key: 'crm', name: '客户关系' }],
          accordions: [],
        },
      }),
    )

    const router = createMemoryAppRouter('/app/crm/table/crm_account')
    document.body.append(host)
    app = createApp(App)
    app.use(Arco).use(router).mount(host)
    await router.isReady()

    await vi.waitFor(() =>
      expect(host.querySelector('.workspace')?.textContent).toBe('crm_account'),
    )
    await router.push('/app/crm/record/crm_account/10?tab=contacts')
    await vi.waitFor(() =>
      expect(host.querySelector('.workspace')?.textContent).toBe('record:crm_account:10:contacts'),
    )
  })
})
