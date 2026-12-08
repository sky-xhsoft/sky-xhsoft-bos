import { afterEach, expect, it, vi } from 'vitest'
import { useViewDefinition } from './useViewDefinition'
import type { Layout, Model } from '../api'
import { Message } from '../components/common/messages'
vi.mock('../components/common/messages', () => ({ Message: { warning: vi.fn() } }))
afterEach(() => vi.clearAllMocks())
const layout: Layout = {
  id: -1,
  name: '个人',
  defaults: { name: '甲' },
  selections: [
    { c: 'T.A', d: '甲', key: 'a' },
    { c: 'T.B', d: '乙', key: 'b' },
    { c: 'T.C', d: '丙', key: 'c' },
  ],
  conditions: [{ c: 'T.A', d: '甲', key: 'a' }],
  orders: [],
}
function definition() {
  return useViewDefinition(
    () => ({ name: 't', fields: [], layouts: [layout] }) as unknown as Model,
    () => layout,
  )
}
it('keeps contiguous multi-selection order at both list boundaries and inserts after the first selected index', () => {
  const state = definition()
  state.load(layout)
  state.picked.value.d = [0, 1]
  state.move('d', -1)
  expect(state.qdf.value.d.map((e) => e.d)).toEqual(['甲', '乙', '丙'])
  state.move('d', 1)
  expect(state.qdf.value.d.map((e) => e.d)).toEqual(['丙', '甲', '乙'])
  state.setColumn({ c: 'T.D', d: '丁' })
  expect(state.qdf.value.d.map((e) => e.d)).toEqual(['丙', '甲', '丁', '乙'])
  expect(state.view('复制').defaults).toEqual({ name: '甲' })
})
it('validates required display/condition lists and column descriptions without losing draft state', () => {
  const state = definition()
  state.load(layout)
  state.picked.value.d = [0]
  state.editColumn('d')
  state.saveColumn({ c: 'T.A', d: ' ' })
  expect(state.editOpen.value).toBe(true)
  expect(Message.warning).toHaveBeenLastCalledWith('描述不能为空!')
  state.qdf.value.d = []
  expect(state.complete()).toBe(false)
  expect(Message.warning).toHaveBeenLastCalledWith('请输入至少一个列表字段')
  state.load(layout)
  state.qdf.value.f = []
  expect(state.complete()).toBe(false)
  expect(Message.warning).toHaveBeenLastCalledWith('请输入至少一个条件字段')
})
