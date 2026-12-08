import { expect, it } from 'vitest'
import { payload, type Field, type Model } from '../../api'
import { validateObject } from './validation'
it('checks editable visible fields, permits N checkboxes, and preserves error order', () => {
  const field = {
    key: 'name',
    label: '名称',
    type: 'text',
    physical: true,
    modifiable: true,
    mask: '1111111111',
    required: true,
  } as Field
  const model = {
    fields: [
      field,
      { ...field, key: 'ref', label: '类别' },
      { ...field, key: 'flag', label: '可用' },
      { ...field, key: 'hidden', mask: '0000000000' },
    ],
  } as Model
  expect(validateObject(model, { name: '', ref: null, flag: 'N' }, true)).toEqual({
    name: '名称为必填项',
    ref: '类别为必填项',
  })
  expect(validateObject(model, { name: '甲', ref: 2, flag: 'N' }, false)).toEqual({})
})

it('blocks invalid JSON before saving and keeps required/readonly rules', () => {
  const field = {
    key: 'payload',
    label: '内容',
    type: 'text',
    display_type: 'json',
    physical: true,
    modifiable: true,
    mask: '1111111111',
    required: false,
  } as Field
  const model = { fields: [field] } as Model
  for (const isNew of [true, false]) {
    expect(validateObject(model, { payload: '{bad' }, isNew).payload).toMatch(/^不是有效的 JSON：/)
    for (const payload of ['', null, '{"ok":true}', '[1,null]', 'false'])
      expect(validateObject(model, { payload }, isNew)).toEqual({})
  }
  field.required = true
  expect(validateObject(model, { payload: '' }, true)).toEqual({ payload: '内容为必填项' })
  field.mask = '0000000000'
  expect(validateObject(model, { payload: '{bad' }, false)).toEqual({})
})

const legacyField = {
  key: 'value',
  label: '内容',
  type: 'text',
  physical: true,
  modifiable: true,
  mask: '1111111111',
} as Field

for (const [rule, value, message] of [
  [{ max_length: 2 }, '旧的超长备注', '内容超出最大长度'],
  [{ type: 'number' }, '旧数字', '内容必须是数字'],
  [{ regex: '^[A-Z]+$', errmsg: '必须大写' }, 'old', '必须大写'],
  [{ display_type: 'json' }, '{bad', '不是有效的 JSON：'],
] as const) {
  it(`validates changed/new values but retains unchanged legacy values: ${message}`, () => {
    const model = {
      fields: [
        { ...legacyField, ...rule },
        { ...legacyField, key: 'orderno', type: 'number' },
      ],
    } as Model
    const original = { value, orderno: 1 }
    const form = { ...original, orderno: 2 }
    const changes = payload(model, form, false, original)
    expect(changes).toEqual({ orderno: 2 })
    expect(validateObject(model, form, false, changes)).toEqual({})
    const changed = { ...form, value: value + 'x' }
    expect(
      validateObject(model, changed, false, payload(model, changed, false, original)).value,
    ).toContain(message)
    expect(validateObject(model, form, true, {} /* creates always validate all */).value).toContain(
      message,
    )
    // Editing then reverting uses the same comparison as the submitted PATCH.
    expect(payload(model, { ...changed, value }, false, original)).toEqual(changes)
  })
}

it('keeps legacy required checks on unchanged inputs and skips readonly/hidden inputs', () => {
  const field = { ...legacyField, required: true }
  for (const value of [null, undefined, '', ' \t\n', []]) {
    expect(validateObject({ fields: [field] } as Model, { value }, false, {})).toEqual({
      value: '内容为必填项',
    })
  }
  for (const extra of [{ modifiable: false }, { mask: '1101111111' }, { obtain: 'sysdate' }])
    expect(
      validateObject({ fields: [{ ...field, ...extra }] } as Model, { value: '' }, false, {}),
    ).toEqual({})
})

it('shares PATCH comparison for nulls, collections and revision tokens', () => {
  const model = {
    fields: [legacyField, { ...legacyField, key: 'refs' }, { ...legacyField, key: 'version' }],
  } as Model
  const original = { value: null, refs: { ids: [1, 2], _revision: 3 }, version: 5 }
  const form = { ...original, value: undefined, refs: structuredClone(original.refs) }
  expect(payload(model, form, false, original)).toEqual({ _version: 5 })
  form.refs.ids = [2]
  expect(payload(model, form, false, original)).toEqual({ refs: form.refs, _version: 5 })
})

it('validates JSON-backed text after an object value becomes edited text', () => {
  const field = {
    ...legacyField,
    display_type: 'textarea',
    coltype: 'VARCHAR2(4000)',
  } as Field
  const model = { fields: [field] } as Model
  const original = { value: { enabled: true } }
  const changed = { value: '{bad' }
  const changes = payload(model, changed, false, original)
  expect(validateObject(model, changed, false, changes, original).value).toContain(
    '不是有效的 JSON：',
  )
  expect(
    validateObject(model, { value: 'plain text' }, false, { value: 'plain text' }, {}),
  ).toEqual({})
  field.coltype = 'JSONB'
  expect(validateObject(model, { value: '{bad' }, true).value).toContain('不是有效的 JSON：')
})

it('counts Unicode characters consistently with Go rune and PostgreSQL char_length', () => {
  const model = { fields: [{ ...legacyField, max_length: 2 }] } as Model
  expect(validateObject(model, { value: '中😀' }, true)).toEqual({})
  expect(validateObject(model, { value: '中😀文' }, true)).toEqual({ value: '内容超出最大长度' })
})
