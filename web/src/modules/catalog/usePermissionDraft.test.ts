import { beforeEach, expect, it, vi } from 'vitest'
import { api } from '../../api'
import {
  applyToggle,
  permissionState,
  scopeSummary,
  usePermissionDraft,
  type Grant,
  type Matrix,
} from './usePermissionDraft'

vi.mock('../../api', () => ({ api: vi.fn() }))

function row(id: number, patch: Partial<Grant> = {}): Grant {
  return {
    directory_id: id,
    permission: 0,
    scope: { kind: 'true' },
    filterdesc: '',
    table: 't_' + id,
    label: '表' + id,
    subsystem_id: 1,
    subsystem: '系统',
    category_id: id <= 2 ? 10 : 11,
    category: id <= 2 ? '甲' : '乙',
    ...patch,
  }
}
function matrix(rows: Grant[], version = 3): Matrix {
  return { group_id: 1, name: '组', description: '', version, rows }
}
beforeEach(() => {
  vi.mocked(api).mockReset()
})

it('shows three states and cascades read', () => {
  const rows = [row(1, { permission: 31 }), row(2)]
  expect(permissionState(rows, 1)).toEqual({ checked: false, indeterminate: true })
  expect(permissionState([rows[0]!], 31)).toEqual({ checked: true, indeterminate: false })
  applyToggle([rows[1]!], 4, true)
  expect(rows[1]!.permission).toBe(5)
  applyToggle([rows[1]!], 1, false)
  expect(rows[1]!.permission).toBe(0)
  applyToggle([rows[0]!], 2, false)
  expect(rows[0]!.permission).toBe(29)
  applyToggle([rows[0]!], 31, false)
  expect(rows[0]!.permission).toBe(0)
})

it('batch toggles only the visible rows after filtering', async () => {
  vi.mocked(api).mockResolvedValue(matrix([row(1), row(2), row(3)]))
  const d = usePermissionDraft()
  await d.load(1)
  d.search.value = '表1'
  expect(d.visible.value.map((r) => r.directory_id)).toEqual([1])
  d.toggle(d.visible.value, 2, true)
  expect(d.rows.value.map((r) => r.permission)).toEqual([3, 0, 0])
  d.search.value = ''
  d.selection.value = { subsystem: 1, category: 11 }
  d.toggle(d.visible.value, 31, true)
  expect(d.rows.value.map((r) => r.permission)).toEqual([3, 0, 31])
  d.chip.value = 'changed'
  d.selection.value = {}
  expect(d.nodeRows({ category: 10 }).map((r) => r.directory_id)).toEqual([1])
})

it('tracks the changed set and undo restores the snapshot', async () => {
  vi.mocked(api).mockResolvedValue(matrix([row(1), row(2)]))
  const d = usePermissionDraft()
  await d.load(1)
  expect(d.dirty.value).toBe(false)
  d.toggle([d.rows.value[0]!], 1, true)
  expect([...d.changed.value]).toEqual([1])
  d.toggle([d.rows.value[0]!], 1, false)
  expect(d.dirty.value).toBe(false)
  d.toggle(d.rows.value, 31, true)
  expect(d.changed.value.size).toBe(2)
  d.undo()
  expect(d.dirty.value).toBe(false)
  expect(d.rows.value.map((r) => r.permission)).toEqual([0, 0])
})

it('summarizes the range from the description or the condition', () => {
  const base = { filterdesc: '', fkfilters: undefined }
  expect(scopeSummary({ ...base, scope: { kind: 'true' } })).toBe('不限')
  expect(scopeSummary({ ...base, filterdesc: '本组织', scope: { kind: 'false' } })).toBe('本组织')
  expect(
    scopeSummary(
      {
        ...base,
        scope: {
          kind: 'or',
          terms: [
            { kind: 'predicate', field: 'org', op: 'eq', context: 'orgId' },
            { kind: 'predicate', field: 'owner', op: 'notNull' },
          ],
        },
      },
      { org: '所属组织', owner: '创建人' },
    ),
  ).toBe('所属组织 等于 当前组织 或 创建人 非空')
  expect(
    scopeSummary({ ...base, scope: { kind: 'predicate', field: 'a', op: 'in', values: [1, 2] } }),
  ).toBe('a 包含在 1、2')
})

it('copies differing rows into the draft and sends copied_from on submit', async () => {
  const mine = matrix([row(1, { permission: 1 }), row(2), row(3)])
  const other = matrix([
    row(1, { permission: 1 }),
    row(2, { permission: 7, scope: { kind: 'false' } }),
    row(3),
  ])
  vi.mocked(api).mockImplementation(async (path: string, method?: string) => {
    if (method === 'PUT') return {}
    return path.includes('/9/') ? other : mine
  })
  const d = usePermissionDraft()
  await d.load(1)
  expect(await d.copyFrom(9)).toBe(1)
  expect([...d.changed.value]).toEqual([2])
  expect(d.rows.value[1]!.scope).toEqual({ kind: 'false' })
  await d.submit(1)
  const put = vi.mocked(api).mock.calls.find(([, m]) => m === 'PUT')!
  expect(put[2]).toMatchObject({
    version: 3,
    copied_from: 9,
    changes: [{ directory_id: 2, permission: 7 }],
  })
  expect(d.copiedFrom.value).toBeUndefined()
})
