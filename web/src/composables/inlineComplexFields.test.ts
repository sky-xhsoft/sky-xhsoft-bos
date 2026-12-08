import { expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { type Field, type Model, type Layout, type Row } from '../api'
import { useListColumns } from './useListColumns'

function setup(extra: Partial<Field>, readonly = false, id = 1) {
  const field = {
    id: 1,
    key: 'value',
    original: 'VALUE',
    label: '内容',
    type: 'text',
    physical: true,
    modifiable: true,
    mask: '1111111111',
    obtain: 'byPage',
    ...extra,
  } as Field
  const changes = ref<Record<number, Record<string, unknown>>>({})
  const state = useListColumns(
    { table: 'example', readonly },
    vi.fn(),
    ref({ mask: 'AM', fields: [field] } as Model),
    ref({ selections: [{ key: 'value', c: 'VALUE', d: '内容' }] } as Layout),
    ref(true),
    changes,
  )
  const row = { id, value: null, _saveError: true } as Row
  const refreshCells = vi.fn()
  const render = () =>
    state.columns.value
      .find((c) => c.field === 'value')!
      .cellRenderer({
        value: row.value,
        data: row,
        api: { refreshCells },
        node: { setDataValue: vi.fn() },
      }) as HTMLElement
  return { state, changes, row, render, refreshCells }
}
for (const display_type of ['checkbox-group', 'multiselect', 'popup-multi']) {
  it(`edits ${display_type} as the object-form comma separated value`, () => {
    const { state, changes, row, render } = setup({ display_type, option_group: 10 })
    row.value = 'A,B'
    const control = render()
    expect(control.querySelector('select')).toBeNull()
    control.querySelector('button')!.click()
    expect(state.fieldEditing.value?.record).toEqual(row)
    expect(changes.value).toEqual({})
    state.fieldEditing.value!.confirm('B,C')
    expect(row.value).toBe('B,C')
    expect(changes.value[1]?.value).toBe('B,C')
    expect(row._saveError).toBe(false)
    expect(state.fieldEditing.value).toBeUndefined()
  })
}
it('preserves multi-reference revision, conditions and exclusions and clears with revision', () => {
  const { state, changes, row, render } = setup({ reference: 1, type: 'number', multiple: true })
  row.value = { ids: [7, 8], labels: ['七', '八'], _revision: 3 }
  const control = render()
  expect(control.textContent).toContain('七、八')
  control.querySelector('button')!.click()
  expect(state.picking.value?.field.multiple).toBe(true)
  const value = { ids: [9], rules: [{ filter: { name: '甲' } }], excluded_ids: [8], _revision: 3 }
  state.picking.value!.confirm(value)
  expect(changes.value[1]?.value).toEqual(value)
  render().querySelector<HTMLButtonElement>('[aria-label="清除内容"]')!.click()
  expect(changes.value[1]?.value).toEqual({ ids: [], _revision: 3 })
})
it('stages uploaded image URL for new rows and respects read-only rows', () => {
  const { state, changes, render } = setup({ display_type: 'image' }, false, -1)
  render().querySelector('button')!.click()
  const url = '/api/files/0123456789abcdef0123456789abcdef'
  state.fieldEditing.value!.confirm(url)
  expect(changes.value[-1]?.value).toBe(url)
  expect(setup({ display_type: 'image' }, true).render()).toBe('—')
  const locked = setup({ reference: 1, multiple: true })
  locked.row._writable = false
  expect(locked.render()).toBe('—')
})

for (const display_type of ['richtext', 'xml']) {
  it(`opens ${display_type} in the shared field dialog and retains a cancellable draft`, () => {
    const { state, changes, row, render } = setup({ display_type })
    row.value = display_type === 'xml' ? '<r/>' : '<p>内容</p>'
    const control = render()
    expect(control.querySelector('input,textarea')).toBeNull()
    control.querySelector('button')!.click()
    expect(state.fieldEditing.value?.record).toEqual(row)
    expect(changes.value).toEqual({})
    state.fieldEditing.value!.confirm('')
    expect(row.value).toBe('')
    expect(changes.value[1]?.value).toBe('')
  })
}
