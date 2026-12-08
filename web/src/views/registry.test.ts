import { expect, it } from 'vitest'
import { DataPage, resolveTableView } from './registry'

it('retires the independent long-text view while retaining normal metadata pages', () => {
  expect(resolveTableView('f_clobs')).toBe(DataPage)
  expect(resolveTableView('sys_dw_tools')).toBe(DataPage)
  expect(resolveTableView('sys_v_param')).toBe(DataPage)
})
