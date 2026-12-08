import { afterEach, expect, it, vi } from 'vitest'
import { useViewColumnTree } from './useViewColumnTree'
import { api } from '../api'
vi.mock('../api', () => ({ api: vi.fn() }))
afterEach(() => vi.resetAllMocks())
it('keeps depth-first visible rows and only fetches reference children on first expansion', async () => {
  const state = useViewColumnTree(() => 'demo', vi.fn())
  vi.mocked(api).mockResolvedValueOnce([{ c: 'DEMO.R', d: '关联', ref: true }])
  await state.loadTree()
  const node = state.tree.value[0]!
  vi.mocked(api).mockResolvedValueOnce([{ c: 'DEMO.R.N', d: '关联.名称' }])
  await state.toggle(node)
  expect(vi.mocked(api).mock.calls).toEqual([
    ['/views/demo/columns'],
    ['/views/demo/columns?path=R'],
  ])
  expect(state.rows.value.map((row) => [row.node.c, row.depth])).toEqual([
    ['DEMO.R', 0],
    ['DEMO.R.N', 1],
  ])
  await state.toggle(node)
  expect(state.rows.value).toHaveLength(1)
  await state.toggle(node)
  expect(vi.mocked(api)).toHaveBeenCalledTimes(2)
})
it('preserves a loaded tree on root failure, clears the error on retry, and collapses a failed reference', async () => {
  const say = vi.fn(),
    state = useViewColumnTree(() => 'demo', say)
  state.tree.value = [{ c: 'DEMO.R', d: '关联', ref: true }]
  vi.mocked(api).mockRejectedValueOnce(new Error('根请求失败'))
  await state.loadTree()
  expect(state.treeError.value).toBe('根请求失败')
  expect(state.tree.value).toHaveLength(1)
  vi.mocked(api).mockRejectedValueOnce(new Error('子请求失败'))
  const node = state.tree.value[0]!
  await state.toggle(node)
  expect(node.open).toBe(false)
  expect(node.loading).toBe(false)
  expect(say).toHaveBeenCalledWith('子请求失败')
  vi.mocked(api).mockResolvedValueOnce([])
  await state.loadTree()
  expect(state.treeError.value).toBe('')
  expect(state.tree.value).toEqual([])
})
