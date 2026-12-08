import { expect, it } from 'vitest'
import type { Field } from '../../api'
import {
  clearHiddenValues,
  conditionsHold,
  formatNumber,
  jsonIds,
  jsonIdsValue,
  lineListText,
  lineListValue,
} from './fieldDisplay'

it('evaluates VISIBLE_WHEN like the server (NULL fails eq / ne / in)', () => {
  expect(conditionsHold([{ field: 'k', op: 'in', values: ['a', 'b'] }], { k: 'b' })).toBe(true)
  expect(conditionsHold([{ field: 'k', op: 'in', values: ['a'] }], {})).toBe(false)
  expect(conditionsHold([{ field: 'k', op: 'eq', value: '1' }], { k: 1 })).toBe(true)
  expect(conditionsHold([{ field: 'k', op: 'ne', value: '1' }], { k: null })).toBe(false)
  expect(conditionsHold([{ field: 'k', op: 'empty' }], { k: '  ' })).toBe(true)
  expect(conditionsHold([{ field: 'k', op: 'present' }], { k: 'x' })).toBe(true)
  expect(conditionsHold(undefined, {})).toBe(true)
})

it('clears only configured hidden fields and their labels', () => {
  const when = [{ field: 'kind', op: 'eq' as const, value: 'A' }]
  const fields = [
    { key: 'a', visible_when: when, clear_when_hidden: true },
    { key: 'b', visible_when: when },
  ] as Field[]
  const record = { kind: 'B', a: 1, a_label: 'x', b: 2 }
  expect(clearHiddenValues(fields, record)).toEqual({ kind: 'B', a: null, b: 2 })
  const shown = { kind: 'A', a: 1 }
  expect(clearHiddenValues(fields, shown)).toBe(shown)
})

it('formats numbers with the configured currency format', () => {
  const money = { symbol: '¥ ', decimals: 2, thousands: true }
  // Same text as the former CRM money(): '¥ ' + toLocaleString('zh-CN', { maximumFractionDigits: 2 }).
  for (const n of [0, 1234.5, 1234567.891, -20])
    expect(formatNumber(n, money)).toBe(
      '¥ ' + n.toLocaleString('zh-CN', { maximumFractionDigits: 2 }),
    )
  expect(formatNumber('12.5', { decimals: 2, min_decimals: 2, thousands: false })).toBe('12.50')
  expect(formatNumber(12345, { thousands: false })).toBe('12345')
  expect(formatNumber(null, money)).toBeUndefined()
  expect(formatNumber('x', money)).toBeUndefined()
  expect(formatNumber(1, undefined)).toBeUndefined()
})

it('stores line lists and multi-reference IDs as JSON', () => {
  expect(lineListText('{"addresses":["local:a","local:b"]}', 'addresses')).toBe('local:a\nlocal:b')
  expect(lineListText('free text', 'addresses')).toBe('free text')
  expect(lineListValue(' local:a \n\nlocal:b', 'addresses')).toBe(
    '{"addresses":["local:a","local:b"]}',
  )
  expect(lineListValue('a\nb')).toBe('["a","b"]')
  expect(jsonIds('{"ids":[1,"2"]}', 'ids')).toEqual([1, 2])
  expect(jsonIds('bad', 'ids')).toEqual([])
  expect(jsonIds(null)).toEqual([])
  expect(jsonIdsValue([3], 'ids')).toBe('{"ids":[3]}')
})
