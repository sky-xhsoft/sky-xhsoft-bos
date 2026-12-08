import { describe, expect, it } from 'vitest'
import { loadedListContext, completeListContext, listContext, scopeQuery } from './context'

describe('A02 immutable operation context', () => {
  it('freezes applied filters, parent, ordered page and selection independently of pending inputs', () => {
    const filters = { name: '已查找', ref: { ids: [1, 2], exclude: true } }
    const rows = Array.from({ length: 10 }, (_, i) => ({ id: i + 1 }))
    const parent = { table: 'sys_table', id: 10010 }
    const loaded = loadedListContext('sys_column', filters, 'name', 'desc', 3, 1, 10, rows, parent)
    const context = listContext(loaded, [{ id: 2 }, { id: 7 }, { id: 99 }], 0)
    filters.name = '尚未查找'
    filters.ref.ids.push(9)
    rows[0]!.id = 88
    parent.id = 999
    expect(context.appliedQuery.filter.name).toBe('已查找')
    expect(context.appliedQuery.filter.ref).toEqual({ ids: [1, 2], exclude: true })
    expect(context.rows[0]!.id).toBe('1')
    expect(Object.isFrozen(context.appliedQuery.filter.ref)).toBe(true)
    expect(scopeQuery(context, 'page').get('ids')).toBe('1,2,3,4,5,6,7,8,9,10')
    expect(scopeQuery(context, 'selected').get('ids')).toBe('2,7')
    expect(scopeQuery(context, 'result').has('ids')).toBe(false)
    expect(scopeQuery(context, 'result').get('parent_id')).toBe('10010')
    const completed = completeListContext(loaded, [{ id: 8 }])
    expect(completed.parent?.id).toBe('10010')
    expect(completed.rows).toEqual([{ id: '8' }])
  })
  it('blocks operations with unsaved changes while retaining input and selection', () => {
    const loaded = loadedListContext('sys_table', {}, '', 'asc', 0, 1, 10, [{ id: 5 }])
    const context = listContext(loaded, [{ id: 5 }], 1)
    expect(() => scopeQuery(context, 'result')).toThrow('请先保存或取消列表修改')
    expect(context.selectedIds).toEqual(['5'])
    expect(listContext(loaded, [], 0).selectedIds).toEqual([])
  })
})
