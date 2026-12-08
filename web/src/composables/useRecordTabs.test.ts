import { afterEach, expect, it, vi } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import { api, type Model, type Tab } from '../api'
import { useChildTabPlacement, useRecordTabs } from './useRecordTabs'
vi.mock('../api', () => ({ api: vi.fn() }))
const scope = effectScope()
afterEach(() => vi.mocked(api).mockReset())
const tab = (table: string, display_mode?: string, filter?: string): Tab => ({
  table,
  display_mode,
  filter,
  label: table,
  foreign_key: 'parent_id',
})
it('only DISPLAYMODE=I embeds, independently of legacy editors and configured order', () => {
  const tabs = ref([
    { ...tab('a', 'I'), inline: 'NS' },
    ...['T', 'Y', 'N', 'B', 'NP', 'NS', '', undefined].map((code, i) => tab('b' + i, code)),
    { ...tab('c', 'I'), inline: 'Y' },
  ])
  const { inlineTabs, standaloneTabs } = useChildTabPlacement(tabs)
  expect(inlineTabs.value.map((t) => t.table)).toEqual(['a', 'c'])
  expect(standaloneTabs.value).toHaveLength(8)
  tabs.value = [tab('d', 'I')]
  expect(inlineTabs.value[0]?.table).toBe('d')
  expect(standaloneTabs.value).toEqual([])
})
it('filters both placements before grouping, hides filtered tabs for new rows and ignores stale replies', async () => {
  const model = ref({
    name: 'master',
    tabs: [tab('always', 'I'), tab('inline', 'I', 'filter'), tab('separate', 'T', 'filter')],
  } as Model)
  const id = ref<number>()
  const tabs = scope.run(() => useRecordTabs(model, () => id.value))!
  const groups = useChildTabPlacement(tabs)
  expect(tabs.value.map((t) => t.table)).toEqual(['always'])
  expect(api).not.toHaveBeenCalled()
  let first!: (value: { tabs: string[] }) => void
  vi.mocked(api).mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        first = resolve
      }),
  )
  id.value = 1
  await nextTick()
  vi.mocked(api).mockResolvedValueOnce({ tabs: ['always', 'separate'] })
  id.value = 2
  await nextTick()
  await nextTick()
  first({ tabs: ['always', 'inline'] })
  await nextTick()
  expect(groups.inlineTabs.value.map((t) => t.table)).toEqual(['always'])
  expect(groups.standaloneTabs.value.map((t) => t.table)).toEqual(['separate'])
  scope.stop()
})

it('falls back to unfiltered tabs on errors and removes revoked tabs on a same-record policy refresh', async () => {
  const localScope = effectScope()
  const id = ref(1)
  const model = ref({
    name: 'master',
    tabs: [tab('always', 'I'), tab('private', 'T', 'filter')],
  } as Model)
  vi.mocked(api).mockResolvedValueOnce({ tabs: ['always', 'private'] })
  const tabs = localScope.run(() => useRecordTabs(model, () => id.value))!
  await nextTick()
  expect(tabs.value.map((item) => item.table)).toEqual(['always', 'private'])
  vi.mocked(api).mockRejectedValueOnce(new Error('权限刷新失败'))
  model.value = { ...model.value }
  await nextTick()
  await nextTick()
  expect(tabs.value.map((item) => item.table)).toEqual(['always'])
  model.value = { ...model.value, tabs: [] }
  await nextTick()
  expect(tabs.value).toEqual([])
  localScope.stop()
})

it('loads every tab count in one request and ignores a replaced record response', async () => {
  const localScope = effectScope()
  const id = ref<number | undefined>(1)
  const counts = ref<Record<string, number>>({})
  const model = ref({
    name: 'master',
    tabs: [{ table: 'a' }, { table: 'b', filter: 'condition' }],
  } as Model)
  let finish!: (value: unknown) => void
  vi.mocked(api)
    .mockReset()
    .mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve
        }),
    )
  const tabs = localScope.run(() => useRecordTabs(model, () => id.value, counts))!
  expect(api).toHaveBeenCalledTimes(1)
  expect(vi.mocked(api).mock.calls[0]![0]).toBe('/data/master/1/counts')
  vi.mocked(api).mockResolvedValueOnce({ tabs: ['a', 'b'], counts: { a: 0, b: 3 } })
  id.value = 2
  await nextTick()
  await nextTick()
  expect(counts.value).toEqual({ a: 0, b: 3 })
  expect(tabs.value.map((t) => t.table)).toEqual(['a', 'b'])
  finish({ tabs: ['a'], counts: { a: 99 } })
  await nextTick()
  expect(counts.value).toEqual({ a: 0, b: 3 })
  id.value = undefined
  await nextTick()
  expect(counts.value).toEqual({})
  expect(tabs.value.map((t) => t.table)).toEqual(['a'])
  expect(api).toHaveBeenCalledTimes(2)
  localScope.stop()
})
