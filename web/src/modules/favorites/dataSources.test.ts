import { beforeEach, expect, it, vi } from 'vitest'
import { api, type Model } from '../../api'
import { favoriteSource } from './dataSources'
import { DataPage, resolveTableView } from '../../views/registry'
import {
  dataApi,
  hasControlledDataSource,
  registerModelSource,
  registerSourceTables,
} from '../../views/dataSources'
vi.mock('../../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api')>()),
  api: vi.fn(),
}))
const rows = [
  {
    id: 9,
    name: '文件',
    link: 'file:///a',
    target: '_popup',
    order: 0,
    active: true,
    public: false,
    owner: 1,
    version: 4,
    writable: true,
  },
  {
    id: 10,
    name: '只读',
    link: 'https://example.test',
    target: '_blank',
    order: 1,
    active: true,
    public: true,
    owner: 2,
    version: 3,
    writable: false,
  },
]
const model = (table: string): Model => ({
  id: 188029,
  name: table.toUpperCase(),
  label: '已发布的收藏',
  source_key: table === 'mu_favorite' ? 'favorites.menu' : 'favorites.link',
  fields: ['type', 'name', 'link', 'search'].map((key, id) => ({
    id,
    key,
    original: key.toUpperCase(),
    label: key,
    type: 'text',
    mask: '1111111111',
    required: false,
    modifiable: true,
    obtain: 'byPage',
    default: null,
    physical: true,
  })),
  mask: 'AMDQ',
  tabs: [],
  default_layout: 0,
  layouts: [{ id: 0, name: '标准视图', orders: [], conditions: [], selections: [] }],
  ui: { 'controlled-source': true, 'object-fields': 't-favorite-fields' },
})
const request = (extra: Partial<import('../../views/dataSources').DataRequest> = {}) => ({
  section: 'data',
  table: 'u_favorite',
  method: 'GET',
  query: new URLSearchParams(),
  model: model(extra.table ?? 'u_favorite'),
  ...extra,
})
beforeEach(() => {
  // GET /menu carries the published source keys the adapters register under.
  registerSourceTables([
    { table: 'mu_favorite', source_key: 'favorites.menu' },
    { table: 'u_favorite', source_key: 'favorites.link' },
  ])
  vi.mocked(api).mockReset()
  vi.mocked(api).mockImplementation(async (path, method) => {
    if (path.startsWith('/meta/')) return model(path.slice(6))
    return method === 'POST' ? { id: 9 } : structuredClone(rows)
  })
})
it('both entries use DataPage, with controlled metadata and record permissions', async () => {
  for (const table of ['mu_favorite', 'u_favorite']) expect(resolveTableView(table)).toBe(DataPage)
  const row = (await favoriteSource(request({ id: 10 }))) as Record<string, unknown>
  expect(row._permissions).toEqual({ M: false, D: false, V: true })
})
it('filters type and case insensitive name/link before paginating; no selection means all', async () => {
  expect(await favoriteSource(request())).toMatchObject({ total: 2 })
  expect(
    await favoriteSource(
      request({
        query: new URLSearchParams({
          filter: JSON.stringify({ type: 'file', search: { input: 'FILE' } }),
          page_size: '1',
        }),
      }),
    ),
  ).toMatchObject({ total: 1, rows: [{ id: 9 }] })
})
it('patch merges untouched target/ownership semantics and keeps original optimistic version', async () => {
  await favoriteSource(request({ id: 9, method: 'PATCH', body: { name: '更新', _version: 4 } }))
  expect(api).toHaveBeenLastCalledWith(
    '/favorites/manage?kind=link&form=u_favorite',
    'POST',
    expect.objectContaining({
      id: 9,
      values: { name: '更新' },
      version: 4,
    }),
  )
  await expect(
    favoriteSource(request({ id: 9, method: 'PATCH', body: { _version: 3 } })),
  ).rejects.toThrow('已修改')
  await expect(
    favoriteSource(
      request({ id: 10, method: 'DELETE', query: new URLSearchParams({ version: '3' }) }),
    ),
  ).rejects.toThrow('只读')
})
it('menu identities remain stable across refresh and sorting, save maps virtual id back to table', async () => {
  vi.mocked(api).mockResolvedValueOnce([
    { ...rows[0], id: 0, table: 'sys_table' },
    { ...rows[0], id: 0, table: 'sys_column' },
  ])
  const first = (await favoriteSource(request({ table: 'mu_favorite' }))) as {
    rows: { id: number; table: string }[]
  }
  vi.mocked(api).mockResolvedValueOnce([
    { ...rows[0], id: 0, table: 'sys_column' },
    { ...rows[0], id: 0, table: 'sys_table' },
  ])
  const second = (await favoriteSource(request({ table: 'mu_favorite' }))) as typeof first
  expect(second.rows.map((r) => r.id)).toEqual(first.rows.map((r) => r.id).reverse())
  vi.mocked(api).mockResolvedValueOnce([{ ...rows[0], id: 0, table: 'sys_table' }])
  await favoriteSource(
    request({
      table: 'mu_favorite',
      id: first.rows[0]!.id,
      method: 'DELETE',
      query: new URLSearchParams({ version: '4' }),
    }),
  )
  expect(api).toHaveBeenLastCalledWith(
    '/favorites/manage?kind=menu&form=mu_favorite',
    'POST',
    expect.objectContaining({ table: 'sys_table', delete: true, version: 4 }),
  )
})

it('adapts screen requests through the controlled favorite service with the same readonly row', async () => {
  const { dataApi } = await import('../../views/dataSources')
  const { model, record } = await dataApi<import('../../api/screens').ObjectScreen>(
    '/data/u_favorite/10?screen=1',
  )
  expect(model.ui?.['controlled-source']).toBe(true)
  expect(record._permissions).toEqual({ M: false, D: false, V: true })
  const screen = await dataApi<import('../../api/screens').ListScreen>(
    '/data/u_favorite?screen=1&filter=%7B%22link%22%3A%22FILE%22%7D',
  )
  expect(screen.query).toMatchObject({ filter: { link: 'FILE' }, page_size: 20 })
  expect(screen.rows.map((row) => row.id)).toEqual([9])
  expect(vi.mocked(api).mock.calls.map(([path]) => path)).toEqual([
    '/meta/u_favorite',
    '/favorites/manage?kind=link&form=u_favorite',
    '/meta/u_favorite',
    '/favorites/manage?kind=link&form=u_favorite',
  ])
})

it('recognizes configured BA report favorites and removes static preview registration', async () => {
  const { favoriteType } = await import('./dataSources')
  expect(favoriteType({ ...rows[0]!, modified: '', link: 'table:ba_report_1000001' })).toBe(
    'report',
  )
  expect(favoriteType({ ...rows[0]!, modified: '', link: 'table:sys_table' })).toBe('menu')
  expect(resolveTableView('e_report_2541')).toBe(DataPage)
  expect(resolveTableView('ba_report_1000001')).not.toBe(DataPage)
})

it('uses the published operation mask and requires a registered source', async () => {
  const readonly = { ...model('u_favorite'), mask: 'Q' }
  const row = await favoriteSource(request({ id: 9, model: readonly }))
  expect(row).toMatchObject({ _permissions: { M: false, D: false, V: true } })
  await expect(favoriteSource(request({ model: readonly, method: 'POST' }))).rejects.toThrow('只读')
  await expect(
    favoriteSource(request({ model: { ...readonly, source_key: 'unknown' } })),
  ).rejects.toThrow('来源未发布')
})

it('applies an authorized layout filter and sort before row-offset pagination', async () => {
  const published = model('u_favorite')
  published.layouts.push({
    id: 17,
    name: '收藏自定义视图',
    conditions: [],
    selections: [],
    defaults: { link: 'file' },
    orders: [{ c: 'U_FAVORITE.NAME', t: false }],
  })
  vi.mocked(api).mockImplementation(async (path) => (path.startsWith('/meta/') ? published : rows))
  const { dataApi } = await import('../../views/dataSources')
  const screen = await dataApi<import('../../api/screens').ListScreen>(
    '/data/u_favorite?screen=1&initial_layout=17',
  )
  expect(screen.query).toMatchObject({
    filter: { link: 'file' },
    sort: 'name',
    direction: 'desc',
    layout: 17,
  })
  expect(screen.rows.map((row) => row.id)).toEqual([9])
  await expect(dataApi('/data/u_favorite?screen=1&initial_layout=99')).rejects.toThrow('视图不可用')
})

it('opens a historical report link through the existing navigation event', async () => {
  const { createApp, h } = await import('vue')
  const { default: FavoriteList } = await import('./FavoriteList.vue')
  const published = model('u_favorite')
  const record = { ...rows[0]!, name: '历史报表', link: 'table:ba_report_1000001' }
  const host = document.createElement('div')
  const navigate = vi.fn()
  window.addEventListener('xhsky-navigate', navigate)
  const app = createApp({
    render: () =>
      h(FavoriteList, {
        table: 'u_favorite',
        model: published,
        modelValue: {},
        conditions: [],
        fields: [published.fields.find((field) => field.key === 'name')!],
        rows: [record],
        total: 1,
        page: 1,
        size: 20,
        loading: false,
      }),
  })
  app.component('ATable', (_props, { slots }) => slots.columns?.())
  app.component('ATableColumn', (_props, { slots }) => slots.cell?.({ record }))
  app.component('AButton', (_props, { slots }) => h('button', slots.default?.()))
  app.component('APagination', () => null)
  try {
    app.mount(host)
    const report = Array.from(host.querySelectorAll('button')).find(
      (button) => button.textContent === '历史报表',
    )
    expect(report).toBeDefined()
    report!.click()
    expect(navigate).toHaveBeenCalledWith(expect.objectContaining({ detail: 'ba_report_1000001' }))
  } finally {
    app.unmount()
    window.removeEventListener('xhsky-navigate', navigate)
  }
})

it('selects the adapter by the published source key, not the table name', () => {
  registerSourceTables([
    { table: 'renamed_links', source_key: 'favorites.link' },
    { table: 'plain_table' },
  ])
  expect(hasControlledDataSource('renamed_links')).toBe(true)
  expect(hasControlledDataSource('plain_table')).toBe(false)
  // The menu only pre-registers; an entry without a key does not clear the model's.
  registerSourceTables([{ table: 'renamed_links' }])
  expect(hasControlledDataSource('renamed_links')).toBe(true)
  registerModelSource('renamed_links', { source_key: undefined })
  expect(hasControlledDataSource('renamed_links')).toBe(false)
})

it('a form opened outside the menu registers its adapter from the published model', async () => {
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.startsWith('/data/linked_favorites?'))
      return { model: { ...model('u_favorite'), source_key: 'favorites.link' }, controlled: true }
    if (path.startsWith('/meta/')) return { ...model('u_favorite'), source_key: 'favorites.link' }
    return structuredClone(rows)
  })
  expect(hasControlledDataSource('linked_favorites')).toBe(false)
  const screen = await dataApi<{ total: number; model: Model }>('/data/linked_favorites?screen=1')
  expect(hasControlledDataSource('linked_favorites')).toBe(true)
  expect(screen).toMatchObject({ total: 2, model: { source_key: 'favorites.link' } })
  // The adapter used the screen's model, then the link service, never /data rows.
  expect(
    vi
      .mocked(api)
      .mock.calls.map(([path]) => path)
      .filter((path) => path.startsWith('/data/')),
  ).toEqual(['/data/linked_favorites?screen=1'])
  // A model read registers too (object page for a new record).
  await dataApi('/meta/other_links')
  expect(hasControlledDataSource('other_links')).toBe(true)
})
