/* eslint vue/one-component-per-file: "off" -- Each case mounts its own composable fixture. */
import { createApp, defineComponent, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { Modal } from '@arco-design/web-vue'
import { api, type Model } from '../../api'
import { useMoreActions } from './useMoreActions'
import type { ListContext } from './context'
vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('@arco-design/web-vue', () => ({ Modal: { confirm: vi.fn() } }))
vi.mock('../../components/common/messages', () => ({
  Message: { success: vi.fn(), warning: vi.fn() },
}))
it('protects copy drafts and failed edits, accepts successful/background execution, and protects subsequent edits again', async () => {
  let outcome = { state: 'done', failed: 0, skipped: 0, rolled_back: false }
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.endsWith('/capabilities')) return { schema: { fields: [] } }
    if (path.includes('/plans/')) return { id: 'plan', rows: [{ draft: { name: 'original' } }] }
    if (path.endsWith('/execute')) return outcome
    throw Error(path)
  })
  let state!: ReturnType<typeof useMoreActions>
  const app = createApp(
    defineComponent({
      setup() {
        state = useMoreActions(
          {
            model: { name: 'example', fields: [], layouts: [] } as unknown as Model,
            context: {
              selectedIds: ['1'],
              appliedQuery: {},
              hasUnsavedChanges: false,
            } as ListContext,
            total: 1,
            save: async () => true,
            discard: async () => {},
          },
          vi.fn(),
        )
        return () => null
      },
    }),
  )
  app.mount(document.createElement('div'))
  try {
    await nextTick()
    await state.open('copy')
    state.close()
    expect(state.action.value).toBe('copy')
    expect(Modal.confirm).toHaveBeenCalledTimes(1)
    vi.mocked(Modal.confirm).mock.calls[0]![0].onOk!()
    expect(state.action.value).toBeUndefined()
    await state.open('selected')
    state.close()
    expect(state.action.value).toBeUndefined()
    await state.open('selected')
    state.rows.value[0]!.name = 'changed'
    outcome = { ...outcome, failed: 1 }
    await state.execute()
    state.close()
    expect(state.action.value).toBe('selected')
    expect(Modal.confirm).toHaveBeenCalledTimes(2)
    outcome = { ...outcome, failed: 0 }
    await state.execute()
    state.close()
    expect(state.action.value).toBeUndefined()
    await state.open('copy')
    outcome = { ...outcome, state: 'queued' }
    await state.execute()
    state.close()
    expect(state.action.value).toBeUndefined()
    await state.open('selected')
    outcome = { ...outcome, state: 'done' }
    await state.execute()
    state.rows.value[0]!.name = 'another edit'
    state.close()
    expect(state.action.value).toBe('selected')
    expect(Modal.confirm).toHaveBeenCalledTimes(3)
  } finally {
    app.unmount()
  }
})
it('结果集默认后台执行，并以新请求标识只重试失败行', async () => {
  const stored = { name: { mode: 'null' }, qty: { mode: 'formula', value: 'OLD + 1' } }
  const rule = { rules: [{ filter: { name: 'A' }, exclude: false }] }
  const restored = { ...stored, targets: { mode: 'value', value: rule } }
  vi.mocked(api).mockReset()
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.endsWith('/capabilities')) return { schema: { fields: [] } }
    if (path.endsWith('/operations/denied'))
      return {
        plan: { kind: 'result', assignments: stored, rows: [], resume_error: '无法完整恢复赋值' },
        outcome: { state: 'done' },
      }
    if (path.endsWith('/operations/history'))
      return {
        plan: {
          kind: 'result',
          rows: [{ draft: { name: null, qty: 2 }, record: { values: { name: null, qty: 1 } } }],
          assignments: restored,
        },
        outcome: { state: 'done' },
      }
    if (path.includes('/operations?')) return { operations: [] }
    if (path.endsWith('/plans/result')) return { id: 'plan', rows: [] }
    if (path.endsWith('/execute'))
      return { state: 'done', failed: 1, skipped: 0, rolled_back: false, rows: [] }
    throw Error(path)
  })
  let state!: ReturnType<typeof useMoreActions>
  const app = createApp(
    defineComponent({
      setup() {
        state = useMoreActions(
          {
            model: { name: 'example', fields: [], layouts: [] } as unknown as Model,
            context: {
              table: 'example',
              page: 1,
              pageSize: 10,
              rows: [],
              selectedIds: [],
              appliedQuery: { filter: {}, sort: '', direction: '' },
              hasUnsavedChanges: false,
            } as ListContext,
            total: 1,
            save: async () => true,
            discard: async () => {},
          },
          vi.fn(),
        )
        return () => null
      },
    }),
  )
  app.mount(document.createElement('div'))
  try {
    await state.open('result')
    await state.prepare()
    await state.execute()
    await state.retryFailed(2)
    const calls = vi.mocked(api).mock.calls.filter((call) => call[0].endsWith('/execute'))
    expect(calls[0]![2]).toMatchObject({ background: true })
    expect(calls[1]![2]).toMatchObject({ background: true, retry_failed: true, indexes: [2] })
    expect((calls[0]![2] as { key: string }).key).not.toBe((calls[1]![2] as { key: string }).key)
    await state.resume('history')
    expect(state.assignments.value).toEqual(restored)
    await state.prepare()
    expect(vi.mocked(api).mock.lastCall?.[2]).toMatchObject({ assignments: restored })
    await state.resume('denied')
    expect(state.error.value).toContain('无法完整恢复赋值')
    const requests = vi.mocked(api).mock.calls.length
    await state.prepare()
    expect(vi.mocked(api).mock.calls).toHaveLength(requests)
  } finally {
    app.unmount()
  }
})

it('opens the shared form for one list source and prepares the grid for multiple sources', async () => {
  const singleCopy = vi.fn()
  const context = { selectedIds: ['7'], appliedQuery: { filter: {} } } as ListContext
  const props = {
    singleCopy,
    context,
    total: 2,
    save: async () => true,
    discard: async () => {},
    model: { name: 'child', fields: [], layouts: [] } as unknown as Model,
  }
  vi.mocked(api).mockImplementation(async (path) =>
    path.endsWith('/capabilities')
      ? { schema: { fields: [] } }
      : { rows: ['7', '8'].map((id) => ({ record: { id }, draft: {} })) },
  )
  let state!: ReturnType<typeof useMoreActions>
  const app = createApp({
    setup() {
      state = useMoreActions(props, vi.fn())
      return () => null
    },
  })
  app.mount(document.createElement('div'))
  try {
    await state.open('copy')
    expect(singleCopy).toHaveBeenCalledWith(7)
    expect(state.action.value).toBeUndefined()
    context.selectedIds.push('8')
    await state.open('copy')
    expect(state.action.value).toBe('copy')
    expect(state.rows.value).toHaveLength(2)
    expect(singleCopy).toHaveBeenCalledTimes(1)
  } finally {
    app.unmount()
  }
})

it('按显式来源和父记录重新准备，多选回执不完整时保留原草稿', async () => {
  const context: ListContext = {
    table: 'child',
    page: 1,
    pageSize: 10,
    rows: [{ id: '7' }, { id: '8' }],
    selectedIds: ['7', '8'],
    hasUnsavedChanges: false,
    parent: { table: 'master', id: '13' },
    appliedQuery: { filter: { name: 'A' }, sort: 'name', direction: 'asc' },
  }
  let returnedIds = ['7']
  const queries: unknown[] = []
  vi.mocked(api).mockImplementation(async (path, _method, body) => {
    if (path.endsWith('/capabilities')) return { schema: { fields: [] } }
    queries.push((body as { query: unknown }).query)
    return { rows: returnedIds.map((id) => ({ record: { id }, draft: { name: id } })) }
  })
  let state!: ReturnType<typeof useMoreActions>
  const app = createApp({
    setup() {
      state = useMoreActions(
        {
          context,
          model: { name: 'child', fields: [], layouts: [] } as unknown as Model,
          total: 2,
          save: async () => true,
          discard: async () => {},
        },
        vi.fn(),
      )
      return () => null
    },
  })
  app.mount(document.createElement('div'))
  try {
    await state.open('copy')
    expect(queries[0]).toEqual({
      scope: 'selected',
      ids: ['7', '8'],
      parent: context.parent,
      ...context.appliedQuery,
    })
    expect(state.error.value).toContain('未能准备来源：#8')
    expect(state.plan.value).toBeUndefined()

    returnedIds = ['7', '20']
    await state.chooseCopy({ ids: [7, 20] })
    await vi.waitFor(() => expect(state.plan.value?.rows).toHaveLength(2))
    expect(queries.at(-1)).toEqual({ scope: 'selected', ids: ['7', '20'], parent: context.parent })
    state.rows.value[0]!.name = '手填'
    const original = state.plan.value
    returnedIds = ['7']
    await state.chooseCopy({ ids: [7, 21, 22] })
    await vi.mocked(Modal.confirm).mock.calls.at(-1)![0].onOk!()
    expect(state.error.value).toContain('未能准备来源：#21、#22')
    expect(state.error.value).toContain('当前仍显示原复制草稿')
    expect(state.plan.value).toBe(original)
    expect(state.rows.value[0]!.name).toBe('手填')
  } finally {
    app.unmount()
  }
})
