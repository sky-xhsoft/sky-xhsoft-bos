import { expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { api, type Model, type Layout, type Field, type Row } from '../api'
import { useListColumns } from './useListColumns'
vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  api: vi.fn(),
}))
function setup(readonly = false, parent?: { table: string; id: number }) {
  const fields = [
    { key: 'text', original: 'NAME', type: 'text', max_length: 20 },
    { key: 'number', original: 'AMOUNT', type: 'number' },
    { key: 'date', original: 'DATE', type: 'date' },
    { key: 'datetime', original: 'REMIND_AT', type: 'date', datetime: true },
    { key: 'memo', original: 'COMMENTS', type: 'text' },
    { key: 'option', original: 'OPTION', type: 'text', option_group: 10 },
    { key: 'boolean', original: 'ISACTIVE', type: 'text', option_group: 238 },
    { key: 'ref', original: 'REF_ID', type: 'number', reference: 1, reference_name: 'target' },
    { key: 'child', original: 'CHILD_ID', type: 'number', reference: 1, reference_parent: 'ref' },
  ].map((f) => ({
    ...f,
    label: f.key,
    physical: true,
    modifiable: true,
    mask: '1111111111',
    obtain: 'direct',
  })) as Field[]
  const model = ref({ name: 'example', mask: 'AM', fields } as Model)
  const layout = ref({
    selections: fields.map((f) => ({ key: f.key, c: f.original, d: f.label })),
  } as Layout)
  const changes = ref<Record<number, Record<string, unknown>>>({})
  const emit = vi.fn()
  const state = useListColumns(
    { table: 'example', readonly, parent },
    emit,
    model,
    layout,
    ref(true),
    changes,
  )
  const row = {
    id: 1,
    text: 'abc',
    number: 1.2,
    date: '2026-11-07T12:00:00Z',
    datetime: '2026-11-07T06:34:56-06:00',
    memo: '备注',
    option: 'Y',
    boolean: 'Y',
    ref: 8,
    child: 9,
  } as Row
  const refreshCells = vi.fn()
  const setDataValue = vi.fn()
  function render(key: string) {
    const def = state.columns.value.find((c) => c.field === key)!
    return def.cellRenderer({
      value: row[key],
      data: row,
      api: { refreshCells },
      node: { setDataValue },
    }) as HTMLElement
  }
  return { state, changes, row, emit, render, refreshCells, setDataValue, model, layout }
}
it('T05 uses text, decimal, date, multiline and option editors with published lengths', async () => {
  vi.mocked(api).mockImplementation(async (path) =>
    path.startsWith('/references')
      ? ([{ id: 8, label: '引用八' }] as never)
      : ({ rows: [{ value: 'Y', description: '是' }] } as never),
  )
  const { render, state, changes } = setup()
  await state.loadInlineChoices()
  expect((render('text') as HTMLInputElement).maxLength).toBe(20)
  const numeric = render('number') as HTMLInputElement
  expect(numeric.type).toBe('number')
  expect(numeric.step).toBe('any')
  numeric.value = '1.25'
  numeric.dispatchEvent(new Event('input'))
  expect(changes.value[1]?.number).toBe(1.25)
  const date = render('date') as HTMLInputElement
  expect(date.type).toBe('date')
  expect(date.value).toBe('2026-11-07')
  expect(render('memo')).toBeInstanceOf(HTMLTextAreaElement)
  const select = render('option') as HTMLSelectElement
  expect(select.options[1]?.text).toBe('是')
  expect(select.value).toBe('Y')
  const check = render('boolean') as HTMLInputElement
  expect(check.type).toBe('checkbox')
  expect(check.checked).toBe(true)
  document.body.append(check)
  check.click()
  check.remove()
  expect(changes.value[1]?.boolean).toBe('N')
})
it('T12 inline reference chooser preserves row context, clears dependents and jumps', () => {
  const { render, state, row, changes, emit } = setup()
  const control = render('ref')
  control.querySelector<HTMLButtonElement>('[aria-label="选择ref"]')!.click()
  expect(state.picking.value?.record).toEqual(row)
  state.picking.value!.confirm(12)
  expect(changes.value[1]).toEqual({ ref: 12, child: null })
  expect(row.child).toBeNull()
  const updated = render('ref')
  updated.querySelector<HTMLButtonElement>('[aria-label="跳转ref"]')!.click()
  expect(emit).toHaveBeenCalledWith('jump', 'target', 12)
})
it('T13 read-only children never instantiate mutation controls', () => {
  const { render } = setup(true)
  expect(render('text')).toBe('abc')
  expect(render('option')).toBe('Y')
  expect(render('ref').querySelector('select')).toBeNull()
})

it('locks only the published field on a writable row', () => {
  const { render, row } = setup()
  row._state_locks = { 'field.text': '当前状态已锁定此操作' }
  expect(render('text')).toBe('abc')
  expect(render('number')).toBeInstanceOf(HTMLInputElement)
})

it('compacts JSON display cells with a full tooltip and preserves inline editors', () => {
  const row = { id: 1, payload: '' } as Row
  const field = {
    key: 'payload',
    original: 'PAYLOAD',
    label: '内容',
    type: 'text',
    display_type: 'json',
    physical: true,
    modifiable: true,
    mask: '1111111111',
  } as Field
  const editing = ref(false)
  const columns = useListColumns(
    { table: 'example' },
    vi.fn(),
    ref({ mask: 'AM', fields: [field] } as Model),
    ref({ selections: [{ key: 'payload', c: 'PAYLOAD', d: '内容' }] } as Layout),
    editing,
    ref({}),
  ).columns
  row.payload = '{\n "text": "<b>内容</b>", "items": [1, 2]\n}'
  const renderer = columns.value.find((c) => c.field === 'payload')!.cellRenderer
  const params = { value: row.payload, data: row }
  const cell = renderer(params) as HTMLElement
  expect(cell.textContent).toBe('{"text":"<b>内容</b>","items":[1,2]}')
  expect(cell.title).toBe(JSON.stringify(JSON.parse(String(row.payload)), null, 2))
  expect(cell.style.textOverflow).toBe('ellipsis')
  expect(cell.style.whiteSpace).toBe('nowrap')
  expect(cell.querySelector('b')).toBeNull()
  editing.value = true
  expect(renderer(params)).toBeInstanceOf(HTMLInputElement)
})

it('renders JSONB objects and arrays in text and textarea columns as formatted JSON', () => {
  for (const display_type of ['text', 'textarea']) {
    const field = {
      key: 'payload',
      original: 'PAYLOAD',
      label: '内容',
      type: 'text',
      display_type,
      physical: true,
      modifiable: true,
      mask: '1111111111',
    } as Field
    const editing = ref(false)
    const columns = useListColumns(
      { table: 'example' },
      vi.fn(),
      ref({ mask: 'AM', fields: [field] } as Model),
      ref({ selections: [{ key: 'payload', c: 'PAYLOAD', d: '内容' }] } as Layout),
      editing,
      ref({}),
    ).columns
    const value = display_type === 'text' ? [1, 2] : { items: [1, { label: '中' }] }
    const column = columns.value.find((c) => c.field === 'payload')!
    const cell = column.cellRenderer({ value, data: { id: 1, payload: value } }) as HTMLElement
    expect(cell.textContent).toBe(JSON.stringify(value, null, 2))
    expect(cell.title).toBe(JSON.stringify(value, null, 2))
    expect(cell.style.whiteSpace).toBe('pre-wrap')
    const format = column.valueFormatter as (params: unknown) => string
    expect(format({ value, data: { id: 1 } })).toBe(JSON.stringify(value, null, 2))
    editing.value = true
    const editor = column.cellRenderer({
      value,
      data: { id: 1, payload: value },
    }) as HTMLTextAreaElement
    expect(editor.value).toBe(JSON.stringify(value, null, 2))
  }
})

it('filters stored and generated layout columns by the current list MASK bit', async () => {
  for (const parent of [undefined, { table: 'master', id: 1 }]) {
    const { model, state } = setup(false, parent)
    model.value.fields.find((f) => f.key === 'ref')!.mask = '1111101111'
    model.value.fields.find((f) => f.key === 'text')!.mask = '1111011111'
    model.value.fields.find((f) => f.key === 'option')!.mask = '1111001111'
    const keys = state.columns.value.map((c) => c.field)
    expect(keys.includes('ref')).toBe(!parent)
    expect(keys.includes('text')).toBe(!!parent)
    expect(keys).not.toContain('option')
    vi.mocked(api).mockClear()
    vi.mocked(api).mockImplementation(
      async (path) => (path.startsWith('/references') ? [] : { rows: [] }) as never,
    )
    await state.loadInlineChoices()
    expect(
      vi.mocked(api).mock.calls.some(([path]) => path.includes('sys_limitvalue_group_id%22%3A10')),
    ).toBe(false)
  }
})

it('preserves seconds in datetime-local editing, saving and read-only formatting', () => {
  const { render, changes, state, row, setDataValue } = setup()
  const input = render('datetime') as HTMLInputElement
  expect(input.type).toBe('datetime-local')
  expect(input.step).toBe('1')
  expect(input.value).toBe('2026-11-07T20:34:56')
  input.value = '2026-12-08T13:45:57'
  input.dispatchEvent(new Event('input'))
  expect(changes.value[1]?.datetime).toBe('2026-12-08T13:45:57+08:00')
  input.dispatchEvent(new Event('change'))
  expect(setDataValue).toHaveBeenLastCalledWith('datetime', '2026-12-08T13:45:57+08:00')
  input.value = ''
  input.dispatchEvent(new Event('input'))
  expect(changes.value[1]?.datetime).toBeNull()
  const column = state.columns.value.find((c) => c.field === 'datetime')!
  const format = column.valueFormatter as (params: unknown) => string
  expect(format({ value: '2026-11-07T06:34:56-06:00', data: row })).toBe('2026-11-07 20:34:56')
  expect(format({ value: null, data: row })).toBe('—')
})

for (const display_type of ['richtext', 'xml']) {
  it(`renders ${display_type} as non-executable summary with complete tooltip`, () => {
    const field = {
      key: 'text',
      original: 'NAME',
      label: '内容',
      type: 'text',
      display_type,
      physical: true,
      modifiable: true,
      mask: '1111111111',
    } as Field
    const columns = useListColumns(
      { table: 'example' },
      vi.fn(),
      ref({ mask: 'AM', fields: [field] } as Model),
      ref({ selections: [{ key: 'text', c: 'NAME', d: '内容' }] } as Layout),
      ref(false),
      ref({}),
    ).columns
    const value =
      display_type === 'richtext'
        ? '<p>甲</p><script>bad()</script><p>' + '文'.repeat(110) + '</p>'
        : '<r>\n <img onerror="alert(1)"/>\n</r>'
    const cell = columns.value
      .find((c) => c.field === 'text')!
      .cellRenderer({ value, data: { id: 1, text: value } }) as HTMLElement
    expect(cell.querySelector('script,img,r')).toBeNull()
    expect(cell.style.textOverflow).toBe('ellipsis')
    if (display_type === 'richtext') {
      expect(cell.textContent).toHaveLength(101)
      expect(cell.title).toBe('甲 ' + '文'.repeat(110))
    } else {
      expect(cell.textContent).toBe('<r> <img onerror="alert(1)"/> </r>')
      expect(cell.title).toBe(value)
    }
  })
}

it('renders styled options in reading mode and retains inline editors and safe text', () => {
  const { render, model, row } = setup(true)
  model.value.option_styles = {
    10: [{ value: 'Y', label: '<img src=x onerror=bad()>', cssclass: 'red-font-row bold-row' }],
  }
  const cell = render('option')
  expect(cell.querySelector('.list-tone-danger')).not.toBeNull()
  expect(cell.textContent).toBe('<img src=x onerror=bad()>')
  expect(cell.querySelector('img')).toBeNull()
  row.option = 'missing'
  expect(render('option')).toBe('missing')
  const editable = setup()
  editable.model.value.option_styles = model.value.option_styles
  expect(editable.render('option')).toBeInstanceOf(HTMLSelectElement)
})

it('updates option draft row colors without replacing the focused editor', () => {
  const { render, model, row, changes } = setup()
  model.value.option_styles = {
    10: [
      { value: 'Y', label: '危险', cssclass: 'danger' },
      { value: 'N', label: '普通', cssclass: 'info' },
    ],
  }
  const input = render('option') as HTMLSelectElement
  input.add(new Option('普通', 'N'))
  const element = document.createElement('div')
  element.className = 'ag-row list-row-danger'
  element.append(input)
  document.body.append(element)
  input.focus()
  input.value = 'N'
  input.dispatchEvent(new Event('input'))
  expect(row.option).toBe('N')
  expect(changes.value[1]?.option).toBe('N')
  expect(element.classList.contains('list-row-danger')).toBe(false)
  expect(element.classList.contains('list-row-info')).toBe(true)
  expect(document.activeElement).toBe(input)
  element.remove()
})

it.each([
  ['Y', true, false, '编辑行 1'],
  ['B', false, false, '编辑行 1'],
  ['N', true, false, '打开记录 1'],
  ['NP', false, false, '打开记录 1'],
  ['N', false, true, '打开记录 1'],
  ['NS', true, true, '打开记录 1'],
] as const)('CX3 %s/menu=%s controls the actual grid row action', (inline, menu, hidden, label) => {
  const { model, layout } = setup()
  const state = useListColumns(
    {
      table: 'example',
      parent: { table: 'master', id: 1 },
      relation: {
        table: 'example',
        label: '子表',
        foreign_key: 'master_id',
        inline,
        is_menu_object: menu,
      },
    },
    vi.fn(),
    model,
    layout,
    ref(true),
    ref({}),
  )
  const action = state.columns.value.find((c) => c.colId === 'open')!
  expect(action.hide).toBe(hidden)
  expect(
    (action.cellRenderer({ data: { id: 1 } }) as HTMLButtonElement).getAttribute('aria-label'),
  ).toBe(label)
})
