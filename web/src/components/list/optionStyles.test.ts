import { expect, it } from 'vitest'
import type { Field, Layout, Model } from '../../api'
import {
  legacyStyleTones,
  listLegends,
  optionRowClasses,
  renderStyledOption,
  styleTone,
} from './optionStyles'

it('accepts only known complete tokens, including the original combined class', () => {
  for (const [name, tone] of Object.entries(legacyStyleTones)) expect(styleTone(name)).toBe(tone)
  expect(styleTone(' red-font-row   bold-row ')).toBe('danger')
  for (const name of [
    '',
    null,
    'constructor',
    '__proto__',
    'toString',
    'Danger',
    'red-font-row evil',
    'color:red',
    'url(javascript:bad)',
    'danger;display:none',
    '<style>body{}</style>',
  ])
    expect(styleTone(name)).toBeUndefined()
})
const field = { key: 'status', label: '状态', mask: '1111111111', option_group: 12 } as Field
const model = {
  fields: [field],
  option_styles: {
    12: [
      { value: '1', label: '未提交', cssclass: 'muted' },
      { value: '3', label: '<img onerror=bad()>', cssclass: 'blue-italic-row' },
      { value: '4', label: '未知', cssclass: 'evil' },
    ],
  },
} as unknown as Model
const layout = { selections: [{ key: 'status', d: '单据状态' }] } as Layout
it('groups all styled options in dictionary order, independent of the current page', () => {
  const groups = listLegends(model, layout, false, false)
  expect(groups[0]?.label).toBe('单据状态')
  expect(groups[0]?.items.map((i) => i.value)).toEqual(['1', '3'])
  expect(listLegends(model, { selections: [] } as unknown as Layout, false, false)).toEqual([])
  expect(
    listLegends({ ...model, fields: [{ ...field, mask: '1111011111' }] }, layout, false, false),
  ).toEqual([])
  expect(
    listLegends({ ...model, fields: [{ ...field, embed_hide: true }] }, layout, true, true),
  ).toEqual([])
  expect(listLegends({ ...model, option_styles: {} }, layout, false, false)).toEqual([])
  expect(optionRowClasses(groups, undefined)).toEqual([])
  expect(optionRowClasses(groups, { id: 1, status: 1 })).toEqual(['list-row-muted'])
  expect(optionRowClasses(groups, { id: 1, status: ['1', '3'] })).toEqual([
    'list-row-muted',
    'list-row-info',
  ])
})
it('renders raw values as escaped text, never metadata CSS, and ignores unknown styles', () => {
  const cell = renderStyledOption(field, model, '3', '旧标签')!
  expect(cell.textContent).toBe('<img onerror=bad()>')
  expect(cell.querySelector('img')).toBeNull()
  expect(cell.querySelector('.list-tone-info')).not.toBeNull()
  expect(cell.querySelector('.blue-italic-row')).toBeNull()
  expect(renderStyledOption(field, model, '4', '未知')).toBeUndefined()
  expect(renderStyledOption(field, model, null, '')).toBeUndefined()
  expect(renderStyledOption({ ...field, password: true }, model, '3', '')).toBeUndefined()
})

it('selects legend fields without changing cell styles, and empty selection keeps all', () => {
  const other = { ...field, key: 'priority', label: '优先级', option_group: 13 }
  const noCSS = { ...field, key: 'plain', label: '无样式', option_group: 14 }
  const multi = {
    ...model,
    fields: [field, other, noCSS],
    option_styles: {
      ...model.option_styles,
      13: [{ value: 'H', label: '高', cssclass: 'danger' }],
      14: [{ value: 'A', label: '无CSS', cssclass: '' }],
    },
  }
  const all = {
    ...layout,
    selections: [
      ...layout.selections,
      { key: 'priority', d: '优先级' },
      { key: 'plain', d: '无样式' },
    ],
  } as Layout
  for (const show_legends of [undefined, '', '  '])
    expect(listLegends({ ...multi, show_legends }, all, false, false).map((g) => g.key)).toEqual([
      'status',
      'priority',
    ])
  const selected = { ...multi, show_legends: 'priority,plain,deleted' }
  const groups = listLegends(selected, all, false, false)
  expect(groups.map((g) => g.key)).toEqual(['priority'])
  expect(optionRowClasses(groups, { id: 1, status: '1', priority: 'H' })).toEqual([
    'list-row-danger',
  ])
  expect(optionRowClasses(groups, { id: 1, status: '1', priority: 'L' })).toEqual([])
  expect(renderStyledOption(field, selected, '1', '未提交')?.className).toBe('list-option-values')
  expect(listLegends({ ...multi, show_legends: 'deleted' }, all, false, false)).toEqual([])
  expect(listLegends(selected, layout, false, false)).toEqual([])
  expect(listLegends({ ...selected, fields: [field, noCSS] }, all, false, false)).toEqual([])
  expect(
    listLegends(
      { ...selected, fields: [field, { ...other, mask: '1111001111' }] },
      all,
      false,
      false,
    ),
  ).toEqual([])
  expect(
    listLegends({ ...multi, show_legends: 'status,priority' }, all, false, false),
  ).toHaveLength(2)
})
