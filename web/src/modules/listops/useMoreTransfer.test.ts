import { afterEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, nextTick, type App } from 'vue'
import { api, type Model } from '../../api'
import { useMoreActions } from './useMoreActions'
import type { ListContext } from './context'
import type { Outcome, Plan } from './types'
vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('@arco-design/web-vue', () => ({ Modal: { confirm: vi.fn() } }))
vi.mock('../../components/common/messages', () => ({
  Message: { success: vi.fn(), warning: vi.fn() },
}))
let app: App | undefined
afterEach(() => {
  app?.unmount()
  vi.resetAllMocks()
})
async function mount(canExport = true) {
  let state!: ReturnType<typeof useMoreActions>
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.endsWith('/capabilities'))
      return {
        create: true,
        modify: true,
        export: canExport,
        schema: {
          fields: [
            { key: 'code', label: '代码', create: true, modify: true, read: true },
            { key: 'create_name', label: '名称', create: true, modify: false, read: true },
            { key: 'update_name', label: '名称', create: false, modify: true, read: true },
          ],
        },
      }
    if (path.endsWith('/imports'))
      return {
        sheet: 'Sheet1',
        headers: ['CODE', '代码', '未知'],
        plan: { id: 'p', rows: [{ draft: { code: '0001' } }] },
      }
    if (path.endsWith('/execute'))
      return { state: 'done', failed: 0, skipped: 0, rolled_back: false }
    if (path.endsWith('/templates'))
      return path.startsWith('/bc')
        ? { templates: [{ reference: 't1', name: 'JR', type: 'L' }], preferred: 't1' }
        : { rows: [], preferred: '' }
    if (path.endsWith('/print')) return { id: 'html', filename: '打印.html' }
    throw Error(path)
  })
  app = createApp(
    defineComponent({
      setup() {
        state = useMoreActions(
          {
            model: { name: 'example', fields: [], layouts: [] } as unknown as Model,
            total: 1,
            context: {
              rows: [{ id: '1' }],
              selectedIds: ['1'],
              appliedQuery: { filter: { name: '原值' } },
              hasUnsavedChanges: false,
              parent: { table: 'parent', id: 9 },
            } as unknown as ListContext,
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
  await nextTick()
  return state
}
it('导入检查仅读取工作表，校验保留当前选项和父条件并清除旧结果', async () => {
  const state = await mount()
  await state.open('import')
  await state.upload()
  expect(state.error.value).toBe('请选择导入文件')
  const file = new File(['CODE\n0001'], 'input.csv', { type: 'text/csv' })
  await state.chooseFile(file)
  expect(state.sheet.value).toBe('Sheet1')
  expect(state.plan.value).toBeUndefined()
  state.uniqueKey.value = 'code,id'
  state.startRow.value = 3
  state.startColumn.value = 2
  state.skipRows.value = 1
  state.ignoreEmpty.value = true
  await nextTick()
  state.outcome.value = { message: '旧结果' } as Outcome
  await state.upload()
  expect(state.rows.value).toEqual([{ code: '0001' }])
  expect(state.outcome.value).toBeUndefined()
  const calls = vi.mocked(api).mock.calls.filter(([p]) => p.endsWith('/imports'))
  const inspect = calls[0]![2] as FormData
  expect(inspect.get('file')).toBe(file)
  expect(JSON.parse(String(inspect.get('options')))).toMatchObject({
    mode: 'inspect',
    parent: { table: 'parent', id: 9 },
  })
  const options = JSON.parse(String((calls[1]![2] as FormData).get('options')))
  expect(options).toEqual({
    mode: 'create',
    strategy: 'per-row',
    unique_key: ['code', 'id'],
    start_row: 3,
    start_column: 2,
    skip_rows: 1,
    ignore_empty: true,
    parent: { table: 'parent', id: 9 },
  })
  expect(state.plan.value?.id).toBe('p')
  state.startRow.value = 4
  await nextTick()
  expect(state.plan.value).toBeUndefined()
})
it('更改唯一键或分隔符后须重新校验，过期响应不能恢复旧计划', async () => {
  const state = await mount()
  await state.open('import')
  await state.chooseFile(new File(['CODE;NAME\nA1;名称'], 'input.csv'))
  state.mode.value = 'update'
  await state.upload()
  expect(state.plan.value?.id).toBe('p')

  state.uniqueKey.value = 'code'
  expect(state.plan.value).toBeUndefined()
  let finishValidation!: (response: unknown) => void
  vi.mocked(api).mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finishValidation = resolve
      }),
  )
  const pending = state.upload()
  state.separator.value = ';'
  finishValidation({ plan: { id: 'stale', rows: [] } })
  await pending
  expect(state.plan.value).toBeUndefined()

  await state.upload()
  const form = vi.mocked(api).mock.lastCall?.[2] as FormData
  expect(form.get('separator')).toBe(';')
  const options = JSON.parse(String(form.get('options')))
  expect(options.unique_key).toEqual(['code'])
  expect(options).not.toHaveProperty('mapping')
  expect(state.plan.value?.id).toBe('p')

  state.separator.value = ','
  expect(state.plan.value).toBeUndefined()
})
it('导入时将重复显示名交给服务端按当前模式匹配', async () => {
  const state = await mount()
  await state.open('import')
  const parsed = { sheet: '表', headers: ['名称'] }
  vi.mocked(api).mockImplementationOnce(async () => parsed)
  await state.chooseFile(new File(['名称\n示例'], 'duplicate.csv'))

  for (const [mode, field] of [
    ['create', 'create_name'],
    ['update', 'update_name'],
  ] as const) {
    state.mode.value = mode
    vi.mocked(api).mockImplementationOnce(async (_path, _method, body) => {
      const form = body as FormData
      const options = JSON.parse(String(form.get('options')))
      expect(form.get('separator')).toBe(',')
      expect(options.mode).toBe(mode)
      expect(options).not.toHaveProperty('mapping')
      return { ...parsed, plan: { id: mode, rows: [{ draft: { [field]: '示例' } }] } }
    })
    await state.upload()
    expect(state.rows.value).toEqual([{ [field]: '示例' }])
  }
})
it('导入换文件或改设置会清除校验结果与跳过确认，并拦截未经当前校验的计划', async () => {
  const state = await mount()
  await state.open('import')
  const row = { index: 2, action: 'create', draft: {}, record: { id: '', version: '', values: {} } }
  const mixed: Plan = {
    id: 'validated',
    table: 'example',
    kind: 'import',
    strategy: 'per-row',
    state: 'prepared',
    fields: [],
    rows: [row, { ...row, index: 3, error: '含错误' }],
  }
  const mockedValidation = () => vi.mocked(api).mockResolvedValueOnce({ sheet: '表', plan: mixed })
  await state.chooseFile(new File(['代码\n0001'], 'first.csv'))
  for (const change of [
    () => state.chooseFile(new File(['代码\n0002'], 'second.csv')),
    () => {
      state.startRow.value = 3
    },
  ]) {
    mockedValidation()
    await state.upload()
    expect(state.canImport.value).toBe(false)
    state.skipInvalid.value = true
    expect(state.canImport.value).toBe(true)
    state.outcome.value = { message: '旧结果' } as Outcome
    await change()
    expect(state.plan.value).toBeUndefined()
    expect(state.outcome.value).toBeUndefined()
    expect(state.rows.value).toEqual([])
    expect(state.skipInvalid.value).toBe(false)
    expect(state.canImport.value).toBe(false)
  }
  state.plan.value = mixed
  state.skipInvalid.value = true
  await state.execute()
  expect(vi.mocked(api).mock.calls.some(([path]) => path.endsWith('/execute'))).toBe(false)
})
it('旧后台导入的轮询结果不会覆盖换文件后的当前状态', async () => {
  const state = await mount()
  await state.open('import')
  await state.chooseFile(new File(['代码\n0001'], 'first.csv'))
  await state.upload()
  const key = 'a-operation-example'
  const previous = sessionStorage.getItem(key)
  vi.useFakeTimers()
  try {
    vi.mocked(api).mockResolvedValueOnce({ state: 'queued' })
    await state.execute()
    expect(state.outcome.value?.state).toBe('queued')
    await state.chooseFile(new File(['代码\n0002'], 'second.csv'))
    vi.mocked(api).mockResolvedValueOnce({ outcome: { state: 'done', failed: 1 } })
    await vi.advanceTimersByTimeAsync(800)

    expect(api).toHaveBeenCalledWith('/a/operations/p')
    expect(state.outcome.value).toBeUndefined()
    expect(state.canImport.value).toBe(false)
  } finally {
    vi.useRealTimers()
    if (previous === null) sessionStorage.removeItem(key)
    else sessionStorage.setItem(key, previous)
  }
})
it('打印无导出权仍加载JRXML；表格预览沿用query/template/remember并接受快照', async () => {
  const state = await mount(false)
  await state.open('print')
  expect(api).not.toHaveBeenCalledWith('/a/lists/example/templates')
  expect(state.jrxmlTemplate.value).toBe('t1')
  expect(state.templates.value).toEqual([])
  state.jrxmlTemplate.value = ''
  state.templateID.value = 'table1'
  state.remember.value = true
  state.scope.value = 'page'
  await state.printPreview()
  expect(api).toHaveBeenCalledWith('/a/lists/example/print', 'POST', {
    query: {
      scope: 'page',
      ids: ['1'],
      filter: { name: '原值' },
      parent: { table: 'parent', id: 9 },
    },
    template_id: 'table1',
    remember: true,
  })
  expect(state.artifact.value?.id).toBe('html')
  state.close()
  expect(state.action.value).toBeUndefined()
})
