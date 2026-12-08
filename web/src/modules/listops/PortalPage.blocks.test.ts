/* eslint-disable vue/one-component-per-file -- Multiple createApp(PortalPage) mounts in test helpers. */
import Arco from '@arco-design/web-vue'
import { afterEach, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { api } from '../../api'
import PortalPage from './PortalPage.vue'

const blocks = vi.hoisted(() => ({ inboxRefresh: vi.fn(), favoritesRefresh: vi.fn() }))

vi.mock('../../api', () => ({ api: vi.fn() }))
// Each mock builds its nodes with the same Vue instance the components use, and
// is a module for the async component loaders (extensions.ts).
vi.mock('../../views/DataPage.vue', async () => {
  const { h } = await import('vue')
  return {
    __esModule: true,
    default: {
      props: ['table'],
      setup: (props: { table: string }) => () => h('div', { class: 'data-page-stub' }, props.table),
    },
  }
})
vi.mock('./PortalObject.vue', async () => {
  const { h } = await import('vue')
  return {
    __esModule: true,
    default: {
      props: ['table', 'id', 'config'],
      setup: (props: { table: string; id: number }) => () =>
        h('div', {
          class: 'portal-object-stub',
          'data-table': props.table,
          'data-id': String(props.id),
        }),
    },
  }
})
// The registered component blocks, reduced to what the page passes them.
vi.mock('../workflow/InboxWidget.vue', async () => {
  const { h } = await import('vue')
  return {
    __esModule: true,
    default: {
      props: ['label', 'rowLimit'],
      setup(
        props: { label: string; rowLimit: number },
        { expose }: { expose: (value: unknown) => void },
      ) {
        expose({ refresh: blocks.inboxRefresh })
        return () =>
          h('div', { class: 'x-inbox', 'data-label': props.label }, String(props.rowLimit))
      },
    },
  }
})
vi.mock('../favorites/FavoritesWidget.vue', async () => {
  const { h } = await import('vue')
  return {
    __esModule: true,
    default: {
      props: ['label', 'rowLimit'],
      setup(
        props: { label: string; rowLimit: number },
        { expose }: { expose: (value: unknown) => void },
      ) {
        expose({ refresh: blocks.favoritesRefresh })
        return () =>
          h('div', { class: 'x-favorites', 'data-label': props.label }, String(props.rowLimit))
      },
    },
  }
})
vi.mock('./ExportDirectoryCard.vue', async () => {
  const { h } = await import('vue')
  return { __esModule: true, default: { render: () => h('i', 'exports') } }
})

const sizes = { widths: [6, 12], heights: ['compact', 'standard', 'tall'] as const }
const catalog = [
  {
    key: 'inbox',
    title: '待办',
    kind: 'component',
    order_no: 10,
    width: 12,
    height: 'standard',
    allowed_sizes: sizes,
    row_limit: 10,
    component_key: 'inbox',
    available: true,
  },
  {
    key: 'favorites',
    title: '收藏夹',
    kind: 'component',
    order_no: 20,
    width: 6,
    height: 'compact',
    allowed_sizes: sizes,
    row_limit: 0,
    component_key: 'favorites',
    available: true,
  },
  {
    key: 'notice',
    title: '系统公告',
    kind: 'list',
    order_no: 30,
    width: 6,
    height: 'standard',
    allowed_sizes: sizes,
    row_limit: 2,
    available: true,
    list: {
      title: '系统公告',
      table: 'sys_v_announcement',
      total: 3,
      page: 1,
      page_size: 2,
      warnings: [],
      columns: [
        { key: 'title', label: '标题' },
        { key: 'publish_at', label: '发布时间' },
      ],
      rows: [
        { id: '1', values: { title: '第一条公告', publish_at: null } },
        { id: '2', values: { title: '第二条公告', publish_at: null } },
      ],
      data: { mainurl: '' },
      ui: { columncount: 2 },
      object_ui: {},
    },
  },
  {
    key: 'private',
    title: '无权查看',
    kind: 'list',
    order_no: 40,
    width: 6,
    height: 'compact',
    allowed_sizes: sizes,
    row_limit: 5,
    available: false,
  },
]
type LayoutItem = { key: string; width: number; height?: string; visible: boolean }
let currentLayout: LayoutItem[] | undefined
// Blocks added to the portal after a layout was saved.
let extra: Record<string, unknown>[] = []

// The page the server builds: the saved visible blocks in their saved order and
// size, then every block the reader never saved; defaults when nothing is saved.
function page() {
  const all = [...catalog, ...extra]
  const saved = currentLayout
  const shown = saved
    ? [
        ...saved.filter((item) => item.visible).map((item) => item.key),
        ...all.map((block) => block.key).filter((key) => !saved.some((item) => item.key === key)),
      ]
    : all.map((block) => block.key)
  return {
    id: '190752',
    title: '工作首页',
    table: '',
    columns: [],
    rows: [],
    total: 0,
    page: 1,
    page_size: 10,
    data: {},
    ui: {},
    object_ui: {},
    warnings: [],
    blocks: shown.map((key) => {
      const block = all.find((item) => item.key === key)!
      const item = saved?.find((entry) => entry.key === key)
      return item ? { ...block, width: item.width, height: item.height } : block
    }),
    block_catalog: all,
    ...(saved ? { layout: saved } : {}),
  }
}

let dispose = () => {}
afterEach(() => {
  dispose()
  vi.resetAllMocks()
  currentLayout = undefined
  extra = []
})

async function mount() {
  vi.mocked(api).mockImplementation(async (path, method, body) => {
    if (path.startsWith('/a/portal/190752?')) return page()
    if (path === '/a/portal/190752/layout' && method === 'PUT') {
      currentLayout = (body as { components: LayoutItem[] }).components
      return { saved: true }
    }
    if (path === '/a/portal/190752/layout' && method === 'DELETE') {
      currentLayout = undefined
      return { removed: true }
    }
    if (path === '/meta/sys_v_announcement') return { label: '有效公告' }
    throw Error(`${method} ${path}`)
  })
  const host = document.createElement('div')
  document.body.append(host)
  const app = createApp(PortalPage, { portalId: '190752' }).use(Arco)
  app.mount(host)
  dispose = () => {
    app.unmount()
    host.remove()
  }
  await vi.waitFor(() => expect(host.querySelectorAll('.portal-block')).toHaveLength(4))
  return host
}
const labels = (host: HTMLElement) =>
  [...host.querySelectorAll('.portal-block')].map((node) => node.getAttribute('aria-label'))
const button = (host: HTMLElement, name: string) =>
  [...host.querySelectorAll<HTMLButtonElement>('button')].find(
    (node) => node.textContent?.trim() === name || node.getAttribute('aria-label') === name,
  )!

it('renders a portal of blocks: registered components, list rows, and an unreadable block without data', async () => {
  const host = await mount()
  expect(host.querySelector('h1')?.textContent).toBe('工作首页')
  expect(labels(host)).toEqual(['待办', '收藏夹', '系统公告', '无权查看'])
  await vi.waitFor(() => expect(host.querySelector('.x-inbox')?.textContent).toBe('10'))
  expect(host.querySelector('.x-inbox')?.getAttribute('data-label')).toBe('待办')
  expect(host.querySelector('.x-favorites')?.getAttribute('data-label')).toBe('收藏夹')
  // The configured width: 待办 takes the whole row, the others half of it.
  expect(host.querySelector('.portal-block')?.getAttribute('style')).toContain('span 12')
  expect(host.querySelectorAll('.portal-block')[1]?.getAttribute('style')).toContain('span 6')
  expect(host.querySelector('.portal-block-body')?.getAttribute('style')).toContain('360px')
  expect(
    host
      .querySelectorAll('.portal-block')[3]
      ?.querySelector('.portal-block-body')
      ?.getAttribute('style'),
  ).toContain('240px')
  const list = host.querySelector('.portal-block-list')!
  expect(list.querySelector('h2')?.textContent).toBe('系统公告')
  expect([...list.querySelectorAll('tbody tr')].map((row) => row.textContent)).toEqual([
    expect.stringContaining('第一条公告'),
    expect.stringContaining('第二条公告'),
  ])
  expect(host.querySelector('.portal-card')).toBeNull()
  expect(host.querySelector('.portal-select')).toBeNull()
  // The block the reader may not read says so and shows nothing else.
  const denied = host.querySelectorAll('.portal-block')[3]!
  expect(denied.textContent).toContain('没有查看此区块数据的权限')
  expect(denied.querySelector('table')).toBeNull()
})

it('keeps the single-list portal page for a portal without blocks', async () => {
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.startsWith('/a/portal/7?'))
      return {
        id: '7',
        title: 'Portal',
        table: 'sys_dw_tools',
        total: 1,
        page: 1,
        page_size: 10,
        columns: [{ key: 'name', label: 'Name' }],
        rows: [{ id: '2', values: { name: 'Record' } }],
        data: { mainurl: '/object?table=sys_dw_tools&id=@ID@' },
        ui: { liststyle: 'UL', columncount: 1 },
        object_ui: {},
        warnings: [],
      }
    throw Error(path)
  })
  const host = document.createElement('div')
  document.body.append(host)
  const app = createApp(PortalPage, { portalId: '7' }).use(Arco)
  app.mount(host)
  dispose = () => {
    app.unmount()
    host.remove()
  }
  await vi.waitFor(() => expect(host.querySelector('.portal-link')).not.toBeNull())
  expect(host.querySelector('h1')?.textContent).toBe('门户')
  expect(host.querySelector('.portal-block-grid')).toBeNull()
})

it('saves order, visibility and sizes of the personal layout, and reports a block added later', async () => {
  const host = await mount()
  vi.mocked(api).mockClear()
  button(host, '编辑布局').click()
  await nextTick()
  button(host, '待办 下移').click()
  await vi.waitFor(() =>
    expect(api).toHaveBeenCalledWith('/a/portal/190752/layout', 'PUT', {
      components: [
        { key: 'favorites', width: 6, height: 'compact', visible: true },
        { key: 'inbox', width: 12, height: 'standard', visible: true },
        { key: 'notice', width: 6, height: 'standard', visible: true },
        { key: 'private', width: 6, height: 'compact', visible: true },
      ],
      previous: null,
    }),
  )
  await vi.waitFor(() => expect(labels(host)).toEqual(['收藏夹', '待办', '系统公告', '无权查看']))
  button(host, '收藏夹 隐藏').click()
  await vi.waitFor(() => expect(labels(host)).toEqual(['待办', '系统公告', '无权查看']))
  expect(api).toHaveBeenCalledWith(
    '/a/portal/190752/layout',
    'PUT',
    expect.objectContaining({
      components: expect.arrayContaining([
        { key: 'favorites', width: 6, height: 'compact', visible: false },
      ]),
      previous: [
        { key: 'favorites', width: 6, height: 'compact', visible: true },
        { key: 'inbox', width: 12, height: 'standard', visible: true },
        { key: 'notice', width: 6, height: 'standard', visible: true },
        { key: 'private', width: 6, height: 'compact', visible: true },
      ],
    }),
  )
  // A block added to the portal after the layout was saved still shows, last.
  extra = [
    {
      key: 'exports',
      title: '导出目录',
      kind: 'component',
      order_no: 50,
      width: 6,
      height: 'compact',
      allowed_sizes: sizes,
      row_limit: 5,
      component_key: 'exports',
      available: true,
    },
  ]
  button(host, '刷新门户').click()
  await vi.waitFor(() => expect(labels(host)).toEqual(['待办', '系统公告', '无权查看', '导出目录']))
  vi.mocked(api).mockClear()
  button(host, '完成编辑').click()
  await nextTick()
  button(host, '恢复默认').click()
  await vi.waitFor(() =>
    expect(api).toHaveBeenCalledWith('/a/portal/190752/layout', 'DELETE', {
      previous: expect.arrayContaining([
        expect.objectContaining({ key: 'favorites', visible: false }),
      ]),
    }),
  )
  // The configured order again, with the later block in its configured place.
  await vi.waitFor(() =>
    expect(labels(host)).toEqual(['待办', '收藏夹', '系统公告', '无权查看', '导出目录']),
  )
})

it('keeps the layout when the save fails', async () => {
  const host = await mount()
  vi.mocked(api).mockClear()
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.startsWith('/a/portal/190752?')) return page()
    throw Error('布局已被修改，请关闭设置并刷新后重试')
  })
  button(host, '编辑布局').click()
  await nextTick()
  button(host, '待办 下移').click()
  await vi.waitFor(() => expect(document.body.textContent).toContain('布局已被修改'))
  expect(labels(host)).toEqual(['待办', '收藏夹', '系统公告', '无权查看'])
})

it('refreshes components in place through their exposed refresh and reads the lists again', async () => {
  const host = await mount()
  vi.mocked(api).mockClear()
  button(host, '刷新门户').click()
  await vi.waitFor(() => expect(api).toHaveBeenCalledTimes(1))
  expect(blocks.inboxRefresh).toHaveBeenCalledTimes(1)
  expect(blocks.favoritesRefresh).toHaveBeenCalledTimes(1)
  expect(vi.mocked(api).mock.calls[0]?.[0]).toBe('/a/portal/190752?page=1&search=')
})

it('opens a row of a list block in its object page and its source list in the source form', async () => {
  const host = await mount()
  button(host, '打开').click()
  await vi.waitFor(() =>
    expect(document.querySelector('.portal-object-stub')?.getAttribute('data-table')).toBe(
      'sys_v_announcement',
    ),
  )
  expect(document.querySelector('.portal-object-stub')?.getAttribute('data-id')).toBe('1')
  button(host, '查看来源列表').click()
  await vi.waitFor(() =>
    expect(document.querySelector('.data-page-stub')?.textContent).toBe('sys_v_announcement'),
  )
})

it('shows nothing to open for an unregistered component key', async () => {
  currentLayout = undefined
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.startsWith('/a/portal/190752?'))
      return {
        ...page(),
        blocks: [
          {
            key: 'recent',
            title: '最近查看',
            kind: 'component',
            order_no: 50,
            width: 6,
            height: 'compact',
            allowed_sizes: sizes,
            row_limit: 1,
            component_key: 'recent',
            available: true,
          },
        ],
        block_catalog: [],
      }
    throw Error(path)
  })
  const host = document.createElement('div')
  document.body.append(host)
  const app = createApp(PortalPage, { portalId: '190752' }).use(Arco)
  app.mount(host)
  dispose = () => {
    app.unmount()
    host.remove()
  }
  await vi.waitFor(() => expect(host.textContent).toContain('未在前端注册表登记'))
})
