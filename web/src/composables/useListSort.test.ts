import { expect, it } from 'vitest'
import type { Layout, Model } from '../api'
import { layoutSort, nextSort } from './useListSort'
import { adjacentStart, scrollStart } from './useListPaging'

it('header clicks follow orderGrid2: reverse, add with a modifier, replace without', () => {
  const none = { sort: '', direction: 'asc' }
  expect(nextSort(none, 'name', false)).toEqual({ sort: 'name', direction: 'asc' })
  expect(nextSort({ sort: 'name', direction: 'asc' }, 'name', false)).toEqual({
    sort: 'name',
    direction: 'desc',
  })
  expect(nextSort({ sort: 'name', direction: 'desc' }, 'orderno', true)).toEqual({
    sort: 'name,orderno',
    direction: 'desc,asc',
  })
  expect(nextSort({ sort: 'name,orderno', direction: 'desc,asc' }, 'orderno', true)).toEqual({
    sort: 'name,orderno',
    direction: 'desc,desc',
  })
  expect(nextSort({ sort: 'name,orderno', direction: 'desc,asc' }, 'orderno', false)).toEqual({
    sort: 'orderno',
    direction: 'desc',
  })
})

it('reads QLC orders of the view as field keys', () => {
  const model = {
    name: 'sys_table',
    fields: [
      { key: 'name', original: 'NAME' },
      { key: 'orderno', original: 'ORDERNO' },
    ],
  } as Model
  const layout = {
    orders: [
      { c: 'SYS_TABLE.ORDERNO', t: false },
      { c: 'SYS_TABLE.MISSING', t: true },
      { c: 'SYS_TABLE.NAME' },
    ],
  } as unknown as Layout
  expect(layoutSort(model, layout)).toEqual({ sort: 'orderno,name', direction: 'desc,asc' })
  expect(layoutSort(model, undefined)).toEqual({ sort: '', direction: 'asc' })
})

it('pages by row offset like pc.scrollPage', () => {
  expect(scrollStart('begin', 40, 20, 95)).toBe(0)
  expect(scrollStart('prev', 10, 20, 95)).toBe(0)
  expect(scrollStart('prev', 40, 20, 95)).toBe(20)
  expect(scrollStart('next', 40, 20, 95)).toBe(60)
  expect(scrollStart('next', 80, 20, 95)).toBeUndefined()
  expect(scrollStart('end', 0, 20, 95)).toBe(-1)
  expect(adjacentStart(-1, 0, 20, 20, 95)).toBeUndefined()
  expect(adjacentStart(-1, 15, 20, 20, 95)).toBe(0)
  expect(adjacentStart(1, 60, 20, 20, 95)).toBe(80)
  expect(adjacentStart(1, 80, 20, 15, 95)).toBeUndefined()
})
