import { expect, it } from 'vitest'
import type { Field } from '../../api'
import { conditionDescription } from './conditionDescription'

const text = { key: 'name', label: '名称', type: 'text' } as Field
const number = { key: 'orderno', label: '序号', type: 'number' } as Field
const date = { key: 'd', label: '日期', type: 'date' } as Field
const ref = { key: 't', label: '表', type: 'number', reference: 10010 } as Field

it('describes conditions in the original wording (toSQLClauseDesc)', () => {
  expect(conditionDescription('名称', text, { input: 'abc' })).toBe('(名称 包含 abc)')
  expect(conditionDescription('名称', text, { input: '=abc' })).toBe('(名称 = abc)')
  expect(conditionDescription('名称', text, { input: 'is null' })).toBe('(名称 is null)')
  expect(conditionDescription('序号', number, { input: '5' })).toBe('(序号=5)')
  expect(conditionDescription('序号', number, { input: '>5' })).toBe('(序号>5)')
  expect(conditionDescription('序号', number, { input: '1~10' })).toBe('(序号:1~10)')
  expect(conditionDescription('日期', date, { input: '20260101' })).toBe('(日期 = 20260101)')
  expect(conditionDescription('日期', date, { input: '20260101~20260131' })).toBe(
    '(日期 在 20260101 到 20260131)',
  )
  expect(conditionDescription('可用', undefined, 'Y')).toBe('(可用 = Y)')
  expect(conditionDescription('表', ref, { input: 'AD' })).toBe('(表 包含 AD)')
  expect(
    conditionDescription('表', ref, {
      ids: [1, 2],
      labels: ['A', 'B'],
      excluded_ids: [3],
      excluded_labels: ['C'],
    }),
  ).toBe('(表 满足 包含(A,B),不包含(C))')
  expect(conditionDescription('名称', text, { input: '  ' })).toBe('')
  expect(conditionDescription('名称', text, null)).toBe('')
})
