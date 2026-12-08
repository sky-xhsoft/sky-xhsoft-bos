import { expect, it } from 'vitest'
import type { Field } from '../../api'
import { matchingChoices, orderedValues, optionValues, selectionKind } from './selectionControl'
const field = { option_group: 1 } as Field
it('shows the published form profiles in a dropdown, including an empty catalog', () => {
  expect(selectionKind({ ...field, profile_choices: [{ value: 7, label: 'standard' }] }, 1)).toBe(
    'select',
  )
  expect(selectionKind({ ...field, profile_choices: [] }, 0)).toBe('select')
})
it('uses explicit display settings before automatic single/multiple thresholds', () => {
  expect(selectionKind({ ...field, display_type: 'popup-multi' }, 2)).toBe('popup-options')
  expect(selectionKind(field, 5)).toBe('radio')
  expect(selectionKind({ ...field, display_type: 'text' }, 2)).toBe('select')
  expect(selectionKind(field, 6)).toBe('select')
  expect(selectionKind({ ...field, display_type: 'OBJ_RADIO' }, 20)).toBe('radio')
  expect(selectionKind({ ...field, display_type: 'check' }, 2)).toBe('check')
  expect(selectionKind({ ...field, display_type: 'checkbox-group' }, 13)).toBe('checkbox-group')
  expect(selectionKind({ ...field, display_type: 'multiselect' }, 20)).toBe('multiselect')
  expect(selectionKind({ ...field, multiple: true }, 12)).toBe('checkbox-group')
  expect(selectionKind({ ...field, multiple: true }, 13)).toBe('multiselect')
  expect(selectionKind({ ...field, multiple: true }, 201)).toBe('popup-options')
  expect(selectionKind(field, 200, true)).toBe('multiselect')
  expect(selectionKind(field, 201, true)).toBe('popup-options')
  expect(selectionKind({ ...field, reference: 1 }, 0)).toBe('popup-single')
  expect(selectionKind({ ...field, reference: 1 }, 0, true)).toBe('popup-multi')
})
it('normalizes option order, matches name/code and excludes inactive choices from select-all', () => {
  const choices = [
    { value: 'A', label: '新增' },
    { value: 'M', label: '修改' },
    { value: 'D', label: '删除', disabled: true },
  ]
  expect(orderedValues(['M', 'A', 'M'], choices)).toEqual(['A', 'M'])
  expect(optionValues('A,M')).toEqual(['A', 'M'])
  expect(optionValues(null)).toEqual([])
  expect(matchingChoices(choices, 'm')).toEqual([choices[1]])
  expect(matchingChoices(choices, '新')).toEqual([choices[0]])
  expect(matchingChoices(choices, '')).toHaveLength(2)
})
