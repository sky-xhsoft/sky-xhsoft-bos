import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import type { GridApi, SortChangedEvent } from 'ag-grid-community'
import { api, type Field, type Model } from '../api'
import { useListTable } from './useListTable'

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  api: vi.fn(),
}))
vi.mock('./useListColumns', () => ({
  useListColumns: () => ({ columns: [], loadInlineChoices: vi.fn() }),
}))
// Discard confirmation (“尚未保存更改，你确认要放弃?”): tests choose the answer.
const confirmAnswer = vi.hoisted(() => ({ ok: false, asked: [] as string[] }))
vi.mock('@arco-design/web-vue', () => ({
  Modal: {
    confirm: (options: { content: string; onOk: () => void; onCancel: () => void }) => {
      confirmAnswer.asked.push(options.content)
      if (confirmAnswer.ok) options.onOk()
      else options.onCancel()
    },
  },
  Message: { success: vi.fn() },
}))
async function flush() {
  for (let i = 0; i < 5; i++) await nextTick()
}
let app: App | undefined
let host: HTMLDivElement | undefined
afterEach(() => {
  confirmAnswer.ok = false
  confirmAnswer.asked = []
  app?.unmount()
  host?.remove()
  vi.mocked(api).mockReset()
})
async function setup(
  parent?: { table: string; id: number },
  emit: import('./listTypes').ListEmit = () => {},
) {
  const model = {
    name: 'example',
    mask: 'AMDQ',
    default_layout: 1,
    fields: [
      { key: 'name', original: 'NAME' },
      { key: 'orderno', original: 'ORDERNO' },
    ],
    layouts: [
      {
        id: 1,
        conditions: [],
        selections: [],
        orders: [
          { c: 'EXAMPLE.NAME', t: false },
          { c: 'EXAMPLE.ORDERNO', t: true },
        ],
      },
    ],
  } as unknown as Model
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.startsWith('/meta/')) return model as never
    if (path.includes('screen=1'))
      return {
        model,
        query: {
          filter: {},
          sort: 'name,orderno',
          direction: 'desc,asc',
          page_size: 20,
          layout: 1,
        },
        rows: [{ id: 7 }],
        total: 60,
      } as never
    return { rows: [{ id: 7 }], total: 60 } as never
  })
  let state!: ReturnType<typeof useListTable>
  const props = reactive({ table: 'example', parent })
  host = document.createElement('div')
  document.body.append(host)
  app = createApp({
    setup() {
      state = useListTable(props, emit)
      return () => h('div')
    },
  })
  app.mount(host)
  for (let i = 0; i < 5; i++) await nextTick()
  return { ...state, props }
}
function lastQuery() {
  const calls = vi.mocked(api).mock.calls.filter(([path]) => path.startsWith('/data/'))
  return new URL(calls.at(-1)![0], 'http://localhost').searchParams
}
it('applies every QLC order and keeps click priority in the frozen operation context', async () => {
  const state = await setup()
  expect(state.operationContext.value?.appliedQuery.sort).toBe('name,orderno')
  expect(state.operationContext.value?.appliedQuery.direction).toBe('desc,asc')
  expect(api).toHaveBeenCalledTimes(1)
  expect(lastQuery().get('screen')).toBe('1')
  const grid = {
    getColumnState: () => [
      { colId: 'name', sort: 'desc', sortIndex: 1 },
      { colId: 'orderno', sort: 'asc', sortIndex: 0 },
    ],
  } as unknown as GridApi
  state.sortChanged({ api: grid, source: 'uiColumnSorted' } as SortChangedEvent)
  await nextTick()
  expect(lastQuery().get('sort')).toBe('orderno,name')
  expect(lastQuery().get('direction')).toBe('asc,desc')
  expect(state.operationContext.value?.appliedQuery.sort).toBe('orderno,name')
  state.pageSize(30)
  await flush()
  expect(lastQuery().get('page_size')).toBe('30')
  expect(lastQuery().get('sort')).toBe('orderno,name')
  state.turnPage(2)
  await flush()
  expect(lastQuery().get('start')).toBe('30')
  // Changing 行/页 keeps the current start row (original scrollPage).
  state.pageSize(100)
  await flush()
  expect(lastQuery().get('start')).toBe('30')
  expect(lastQuery().get('page_size')).toBe('100')
})
it('asks to discard a draft before sort, page and size changes and keeps it when refused', async () => {
  const state = await setup()
  const applyColumnState = vi.fn()
  const grid = {
    isDestroyed: () => false,
    applyColumnState,
    getColumnState: () => [{ colId: 'name', sort: 'asc', sortIndex: 0 }],
  } as unknown as GridApi
  state.grid.value = grid
  await nextTick()
  state.changed({
    data: { id: 7 },
    colDef: { field: 'name' },
    oldValue: 'old',
    newValue: 'draft',
  } as Parameters<typeof state.changed>[0])
  const calls = vi.mocked(api).mock.calls.length
  state.sortChanged({ api: grid, source: 'uiColumnSorted' } as SortChangedEvent)
  state.sortColumn('name', true)
  state.turnPage(2)
  state.pageSize(30)
  await flush()
  expect(confirmAnswer.asked).toEqual(Array(4).fill('尚未保存更改，你确认要放弃?'))
  expect(vi.mocked(api).mock.calls).toHaveLength(calls)
  expect(state.page.value).toBe(1)
  // Refused size change keeps the list default (20 rows since 2026-11-10).
  expect(state.size.value).toBe(20)
  expect(state.dirtyCount.value).toBe(1)
  // Accepting discards the draft and continues.
  confirmAnswer.ok = true
  state.turnPage(2)
  await flush()
  expect(state.dirtyCount.value).toBe(0)
  expect(lastQuery().get('start')).toBe('20')
  expect(applyColumnState).toHaveBeenLastCalledWith({
    defaultState: { sort: null, sortIndex: null },
    state: [
      { colId: 'name', sort: 'desc', sortIndex: 0 },
      { colId: 'orderno', sort: 'asc', sortIndex: 1 },
    ],
  })
})
it('keeps the latest page-size result when an earlier page request completes later', async () => {
  const state = await setup()
  let finish!: (value: unknown) => void
  vi.mocked(api)
    .mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve
        }),
    )
    .mockResolvedValueOnce({ rows: [{ id: 99 }], total: 35 })
  state.turnPage(2)
  await flush()
  state.pageSize(30)
  await flush()
  expect(state.rows.value).toEqual([{ id: 99 }])
  finish({ rows: [{ id: 88 }], total: 60 })
  await flush()
  expect(state.rows.value).toEqual([{ id: 99 }])
  expect(state.total.value).toBe(35)
  expect(state.operationContext.value?.pageSize).toBe(30)
})

it('preserves QLC sorts on fields absent from grid columns during API initialization', async () => {
  const state = await setup()
  const calls = vi.mocked(api).mock.calls.length
  const grid = {
    getColumnState: () => [{ colId: 'name', sort: 'desc', sortIndex: 0 }],
  } as unknown as GridApi
  for (const source of ['api', 'gridOptionsChanged'])
    state.sortChanged({ api: grid, source } as SortChangedEvent)
  expect(vi.mocked(api).mock.calls).toHaveLength(calls)
  expect(state.operationContext.value?.appliedQuery.sort).toBe('name,orderno')
  expect(state.operationContext.value?.appliedQuery.direction).toBe('desc,asc')
})

it('keeps hidden QLC orders during additive clicks and drops them on an ordinary click', async () => {
  const state = await setup()
  state.sortColumn('name', true)
  await nextTick()
  expect(state.sortPriority('name')).toBe(1)
  expect(state.sortPriority('orderno')).toBe(2)
  expect(lastQuery().get('sort')).toBe('name,orderno')
  expect(lastQuery().get('direction')).toBe('asc,asc')
  state.sortColumn('orderno', true)
  await nextTick()
  expect(lastQuery().get('sort')).toBe('name,orderno')
  expect(lastQuery().get('direction')).toBe('asc,desc')
  state.sortColumn('orderno', false)
  await nextTick()
  expect(lastQuery().get('sort')).toBe('orderno')
  expect(lastQuery().get('direction')).toBe('asc')
  expect(state.sortPriority('orderno')).toBeUndefined()
})

it('sorts on the current page and keeps pending inputs out of sorting, paging and page-size requests', async () => {
  const state = await setup()
  state.turnPage(2)
  await flush()
  state.filters.value = { name: '尚未查找' }
  state.sortColumn('name', true)
  await flush()
  expect(lastQuery().get('start')).toBe('20')
  expect(JSON.parse(lastQuery().get('filter')!)).toEqual({})
  state.turnPage(3)
  await flush()
  expect(lastQuery().get('start')).toBe('40')
  expect(JSON.parse(lastQuery().get('filter')!)).toEqual({})
  const grid = {
    getColumnState: () => [{ colId: 'orderno', sort: 'desc', sortIndex: 0 }],
  } as unknown as GridApi
  state.sortChanged({ api: grid, source: 'uiColumnSorted' } as SortChangedEvent)
  await flush()
  expect(lastQuery().get('start')).toBe('40')
  expect(JSON.parse(lastQuery().get('filter')!)).toEqual({})
  await state.load()
  expect(lastQuery().get('start')).toBe('40')
  expect(JSON.parse(lastQuery().get('filter')!)).toEqual({})
  expect(state.filters.value).toEqual({ name: '尚未查找' })
})

it('pages by row offset: the end button asks for the last rows and adopts the server start', async () => {
  const state = await setup()
  vi.mocked(api).mockResolvedValue({ rows: [{ id: 99 }], total: 35, start: 15 } as never)
  await state.scroll('end')
  await flush()
  expect(lastQuery().get('start')).toBe('-1')
  expect(state.start.value).toBe(15)
  await state.scroll('next')
  await flush()
  expect(lastQuery().get('start')).toBe('-1')
  vi.mocked(api).mockResolvedValue({ rows: [{ id: 1 }], total: 35, start: 0 } as never)
  await state.scroll('prev')
  await flush()
  expect(lastQuery().get('start')).toBe('0')
  await state.scroll('next')
  await flush()
  expect(lastQuery().get('start')).toBe('20')
})

it('shows the timeout box after 30 seconds and refreshes on request', async () => {
  vi.useFakeTimers()
  try {
    const state = await setup()
    vi.mocked(api).mockImplementationOnce(() => new Promise(() => {}))
    void state.load()
    await vi.advanceTimersByTimeAsync(30000)
    expect(state.timedOut.value).toBe(true)
    vi.mocked(api).mockResolvedValueOnce({ rows: [{ id: 5 }], total: 1, start: 0 } as never)
    state.timeoutRefresh()
    await vi.advanceTimersByTimeAsync(0)
    expect(state.timedOut.value).toBe(false)
    expect(state.rows.value).toEqual([{ id: 5 }])
  } finally {
    vi.useRealTimers()
  }
})

it('T05 saves each row independently and retains only failed drafts', async () => {
  const state = await setup()
  state.editing.value = true
  state.changed({
    data: { id: 7 },
    colDef: { field: 'name' },
    oldValue: 'old',
    newValue: 'invalid',
  } as never)
  state.changed({
    data: { id: 8 },
    colDef: { field: 'name' },
    oldValue: 'old',
    newValue: 'valid',
  } as never)
  vi.mocked(api).mockImplementation(async (path, method) => {
    if (method === 'PATCH' && path.includes('/7')) throw new Error('名称不能为空')
    return {} as never
  })
  expect(await state.saveChanges()).toBe(false)
  expect(
    vi
      .mocked(api)
      .mock.calls.filter(([, method]) => method === 'PATCH')
      .map(([path]) => path),
  ).toEqual(['/data/example/7', '/data/example/8'])
  expect(state.dirtyCount.value).toBe(1)
  expect(state.error.value).toContain('记录 7：名称不能为空')
})
it('T14 stages child additions without a request and creates them once when saved', async () => {
  const state = await setup()
  state.model.value!.mask = 'AQ'
  vi.mocked(api).mockClear()
  state.stageNewRow({ name: '新增行' })
  expect(api).not.toHaveBeenCalled()
  expect(state.rows.value.at(-1)?.id).toBe(-1)
  expect(state.dirtyCount.value).toBe(1)
  vi.mocked(api).mockImplementation(async (path, method) =>
    method === 'POST'
      ? ({ id: 20, name: '新增行' } as never)
      : ({ rows: [{ id: 20 }], total: 1 } as never),
  )
  expect(await state.saveChanges()).toBe(true)
  expect(vi.mocked(api).mock.calls.filter(([, method]) => method === 'POST')).toEqual([
    ['/data/example', 'POST', { name: '新增行' }],
  ])
  expect(state.dirtyCount.value).toBe(0)
  expect(state.rows.value).toEqual([{ id: 20 }])
})
it('T14 ignores a second save while a staged creation is in flight', async () => {
  const state = await setup()
  state.stageNewRow({ name: '只创建一次' })
  let release!: (value: unknown) => void
  const pending = new Promise((resolve) => {
    release = resolve
  })
  vi.mocked(api).mockImplementation(async (_path, method) =>
    method === 'POST' ? ((await pending) as never) : ({ rows: [{ id: 21 }], total: 1 } as never),
  )
  const saving = state.saveChanges()
  expect(state.saving.value).toBe(true)
  expect(await state.saveChanges()).toBeUndefined()
  expect(vi.mocked(api).mock.calls.filter(([, method]) => method === 'POST')).toHaveLength(1)
  release({ id: 21 })
  await saving
  expect(state.saving.value).toBe(false)
  expect(state.dirtyCount.value).toBe(0)
})
it('T05 keeps a draft when an earlier refresh response arrives after its input event', async () => {
  const state = await setup()
  let release!: (value: unknown) => void
  vi.mocked(api).mockImplementation(
    () =>
      new Promise((resolve) => {
        release = resolve
      }),
  )
  const loading = state.load()
  state.changed({
    data: { id: 7 },
    colDef: { field: 'name' },
    oldValue: 'old',
    newValue: '保留输入',
  } as never)
  release({ rows: [{ id: 9, name: '延迟响应' }], total: 1 })
  await loading
  expect(state.rows.value).toEqual([{ id: 7 }])
  expect(state.dirtyCount.value).toBe(1)
})

it('offers quick search only for columns visible in the current list scene', async () => {
  const state = await setup({ table: 'master', id: 1 })
  const fields = [
    { key: 'plain', original: 'PLAIN', mask: '1111101111' },
    { key: 'child', original: 'CHILD', mask: '1111011111' },
    { key: 'hidden', original: 'HIDDEN', mask: '1111001111' },
  ]
  state.model.value!.fields = fields as Model['fields']
  state.model.value!.layouts[0]!.selections = fields.map((f) => ({
    key: f.key,
    c: f.original,
    d: f.key,
  }))
  expect(state.quickFields.value.map((f) => f.key)).toEqual(['child'])
})

it.each([false, true])('图例仅来自当前列表实际可见的字典样式列，子表=%s', async (child) => {
  const state = await setup(child ? { table: 'master', id: 1 } : undefined)
  const model = state.model.value!
  const field = { key: 'enabled', label: '可用', option_group: 238, mask: '1111111111' } as Field
  model.fields.push(field)
  model.option_styles = { 238: [{ value: 'Y', label: '是', cssclass: 'success' }] }
  const expected = [
    {
      key: 'enabled',
      label: '可用',
      items: [{ value: 'Y', label: '是', cssclass: 'success', tone: 'success' }],
    },
  ]
  expect(state.legends.value).toEqual([])
  model.layouts[0]!.selections.push({ key: 'enabled', c: 'EXAMPLE.ENABLED', d: '可用' })
  await nextTick()
  expect(state.legends.value).toEqual(expected)
  model.fields.find((f) => f.key === 'enabled')!.mask = child ? '1111101111' : '1111011111'
  await nextTick()
  expect(state.legends.value).toEqual([])
  model.fields.find((f) => f.key === 'enabled')!.mask = '1111111111'
  model.fields.find((f) => f.key === 'enabled')!.embed_hide = true
  state.editing.value = true
  await nextTick()
  expect(state.legends.value).toEqual([])
  state.editing.value = false
  await nextTick()
  expect(state.legends.value).toEqual(expected)
})

it('自动合计使用冻结条件，先显示列表；快速翻页只接受最新合计，失败不影响列表', async () => {
  const state = await setup()
  state.model.value!.fields.push({ key: 'amount', type: 'number', summethod: 'sum' } as Field)
  const pending: {
    resolve: (value: unknown) => void
    reject: (error: Error) => void
    path: string
  }[] = []
  vi.mocked(api).mockImplementation(async (path) => {
    if (new URL(path, 'http://local').searchParams.get('subtotal') === 'only')
      return new Promise((resolve, reject) => pending.push({ resolve, reject, path }))
    return { rows: [{ id: 42, amount: 7 }], total: 60 }
  })
  await state.load()
  expect(state.rows.value[0]?.id).toBe(42)
  expect(state.loading.value).toBe(false)
  expect(state.subtotalLoading.value).toBe(true)
  expect(pending).toHaveLength(1)
  state.filters.value.name = { input: '尚未应用' }
  expect(new URL(pending[0]!.path, 'http://local').searchParams.get('filter')).toBe('{}')
  state.turnPage(2)
  await flush()
  expect(pending).toHaveLength(2)
  pending[1]!.resolve({ subtotal: { amount: 99 } })
  await flush()
  expect(state.subtotal.value).toEqual({ amount: 99 })
  expect(state.subtotalLoading.value).toBe(false)
  pending[0]!.resolve({ subtotal: { amount: 1 } })
  await flush()
  expect(state.subtotal.value).toEqual({ amount: 99 })
  await state.load()
  expect(state.subtotal.value).toBeUndefined()
  expect(state.subtotalLoading.value).toBe(true)
  pending[2]!.reject(new Error('聚合失败'))
  await flush()
  expect(state.error.value).toBe('')
  expect(state.rows.value[0]?.id).toBe(42)
  expect(state.subtotalLoading.value).toBe(false)
  expect(state.subtotal.value).toBeUndefined()
})

it('无sum字段或ISBIG拒绝无条件查询时不请求合计，卸载后不接收未完成合计', async () => {
  const state = await setup()
  expect(vi.mocked(api).mock.calls.some(([path]) => path.includes('subtotal='))).toBe(false)
  state.model.value!.fields.push({ key: 'amount', type: 'number', summethod: 'sum' } as Field)
  vi.mocked(api).mockResolvedValue({ rows: [], total: 0, message: '请先输入查询条件' })
  await state.load()
  expect(vi.mocked(api).mock.calls.some(([path]) => path.includes('subtotal='))).toBe(false)
  let resolveTotal!: (value: unknown) => void
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.includes('subtotal=only'))
      return new Promise((resolve) => {
        resolveTotal = resolve
      })
    return { rows: [{ id: 1 }], total: 1 }
  })
  await state.load()
  app!.unmount()
  app = undefined
  resolveTotal({ subtotal: { amount: 11 } })
  await flush()
  expect(state.subtotal.value).toBeUndefined()
})

it('CX3 stages a complete panel edit and saves the fresh version under its fixed parent', async () => {
  const state = await setup({ table: 'master', id: 3 })
  state.model.value!.fields.push({ key: 'version' } as Field)
  state.rows.value[0]!._version = 2
  vi.mocked(api).mockClear()
  state.stageExistingRow({ id: 7, name: '面板修改', version: 4 }, { name: '面板修改', _version: 4 })
  expect(api).not.toHaveBeenCalled()
  vi.mocked(api).mockImplementation(async (path, method) => {
    if (method === 'PATCH') return { id: 7 } as never
    if (path.startsWith('/data/example/7')) return { id: 7, name: '面板修改', version: 5 } as never
    return { rows: [{ id: 7, name: '面板修改', _version: 5 }], total: 1 } as never
  })
  expect(await state.saveChanges()).toBe(true)
  expect(vi.mocked(api).mock.calls.find(([, method]) => method === 'PATCH')).toEqual([
    '/data/example/7?parent_table=master&parent_id=3',
    'PATCH',
    { name: '面板修改', _version: 4 },
  ])
})

it('aborts superseded list queries and unmounted lists without applying late rows', async () => {
  const state = await setup()
  let resolve!: (value: unknown) => void
  let signal!: AbortSignal
  vi.mocked(api).mockImplementation((_path, _method, _body, options) => {
    signal = (options as { signal: AbortSignal }).signal
    return new Promise((done) => {
      resolve = done
    })
  })
  const first = state.load()
  const oldSignal = signal
  const finishOld = resolve
  const next = state.load()
  expect(oldSignal.aborted).toBe(true)
  resolve({ rows: [{ id: 8 }], total: 1 })
  await next
  finishOld({ rows: [{ id: 99 }], total: 99 })
  await first
  expect(state.rows.value).toEqual([{ id: 8 }])
  const pending = state.load()
  app!.unmount()
  app = undefined
  expect(signal.aborted).toBe(true)
  resolve({ rows: [{ id: 100 }], total: 100 })
  await pending
  expect(state.rows.value).toEqual([{ id: 8 }])
})

it('reuses totals only for child queries without additional conditions', async () => {
  const emit = vi.fn()
  const state = await setup({ table: 'master', id: 3 }, emit)
  expect(emit).toHaveBeenCalledWith('loaded', 60)
  emit.mockClear()
  state.filters.value = { name: { input: 'filtered' } }
  await state.search()
  await flush()
  expect(emit).toHaveBeenCalledWith('loaded', undefined)
})

it('does not reinitialize when a render rebuilds the same parent object', async () => {
  const state = await setup({ table: 'master', id: 3 })
  vi.mocked(api).mockClear()
  state.props.parent = { table: 'master', id: 3 }
  await flush()
  expect(api).not.toHaveBeenCalled()
  state.props.parent = { table: 'master', id: 4 }
  await flush()
  expect(lastQuery().get('parent_id')).toBe('4')
  expect(vi.mocked(api).mock.calls.filter(([path]) => path.includes('screen=1'))).toHaveLength(1)
})

it('locates a copy in the applied query and keeps it selected after its highlight expires', async () => {
  const state = await setup({ table: 'master', id: 13 })
  state.filters.value = { name: 'applied' }
  await state.search()
  await flush()
  state.filters.value = { name: 'pending' }
  vi.useFakeTimers()
  try {
    vi.mocked(api).mockResolvedValueOnce({ rows: [{ id: 31 }, { id: 7 }], total: 60 })
    expect(await state.showCopy(31)).toBe(true)
    expect(lastQuery().get('first_id')).toBe('31')
    expect(lastQuery().get('start')).toBe('0')
    expect(lastQuery().get('parent_id')).toBe('13')
    expect(JSON.parse(lastQuery().get('filter')!)).toEqual({ name: 'applied' })
    expect(state.highlightedIds.value).toEqual([31])
    vi.advanceTimersByTime(3000)
    expect(state.highlightedIds.value).toEqual([])
    expect(state.operationContext.value?.selectedIds).toEqual(['31'])
    vi.mocked(api).mockResolvedValueOnce({ rows: [{ id: 41 }, { id: 42 }], total: 2 })
    await state.showCopies([41, 42, 43])
    expect(lastQuery().getAll('first_id')).toEqual(['41', '42', '43'])
    expect(state.highlightedIds.value).toEqual([41, 42])
    expect(state.operationContext.value?.selectedIds).toEqual(['41', '42'])
    expect(await state.showCopy(32)).toBe(false)
    expect(state.selected.value).toEqual([])
    vi.mocked(api).mockRejectedValueOnce(new Error('刷新失败'))
    expect(await state.showCopy(33)).toBeUndefined()
    expect(state.error.value).toBe('刷新失败')
  } finally {
    vi.useRealTimers()
  }
})
