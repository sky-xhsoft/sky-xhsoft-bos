import { afterEach, expect, it } from 'vitest'
import { readListPreferences, writeListPreferences } from './listPreferences'

afterEach(() => localStorage.clear())

it('round-trips the sort and the dragged column widths per table', () => {
  writeListPreferences('sys_table', {
    sort: { sort: 'name', direction: 'desc' },
    widths: { name: 240, orderno: 90 },
  })
  expect(readListPreferences('sys_table')).toEqual({
    sort: { sort: 'name', direction: 'desc' },
    widths: { name: 240, orderno: 90 },
  })
  expect(readListPreferences('sys_column')).toBeUndefined()
})

it('ignores damaged or mistyped stored values instead of applying them', () => {
  localStorage.setItem('xhsky-list-prefs:sys_table', '{not json')
  expect(readListPreferences('sys_table')).toBeUndefined()
  localStorage.setItem(
    'xhsky-list-prefs:sys_table',
    JSON.stringify({ sort: { sort: 3 }, widths: { name: 'wide', orderno: 80, id: -5 } }),
  )
  expect(readListPreferences('sys_table')).toEqual({ widths: { orderno: 80 } })
})

it('does not throw when storage is unavailable', () => {
  const original = Storage.prototype.setItem
  Storage.prototype.setItem = () => {
    throw new Error('quota')
  }
  try {
    expect(() => writeListPreferences('sys_table', { widths: { name: 100 } })).not.toThrow()
  } finally {
    Storage.prototype.setItem = original
  }
})
