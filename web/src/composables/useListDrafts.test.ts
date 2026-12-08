import { expect, it, vi } from 'vitest'
import { ref } from 'vue'
import type { CellValueChangedEvent } from 'ag-grid-community'
import type { Model, Row } from '../api'
import { dataApi } from '../views/dataSources'
import { useListDrafts } from './useListDrafts'

vi.mock('../views/dataSources', () => ({ dataApi: vi.fn() }))
vi.mock('../components/common/messages', () => ({ Message: { success: vi.fn() } }))

it('blocks invalid JSON in direct list edits before any request, including former object values', async () => {
  const row = { id: 7, payload: { enabled: true } } as Row
  const model = ref({
    name: 'example',
    mask: 'AM',
    fields: [
      {
        key: 'payload',
        label: '内容',
        type: 'text',
        display_type: 'textarea',
        coltype: 'VARCHAR2(4000)',
        physical: true,
        modifiable: true,
        mask: '1111111111',
      },
    ],
  } as Model)
  const error = ref('')
  const refreshCells = vi.fn()
  const drafts = useListDrafts({
    props: { table: 'example' },
    model,
    rows: ref([row]),
    grid: ref({ stopEditing: vi.fn(), refreshCells } as never),
    editing: ref(true),
    error,
    parentQuery: () => '',
    reload: vi.fn(async () => {}),
  })
  drafts.changed({
    data: row,
    colDef: { field: 'payload' },
    oldValue: { enabled: true },
    newValue: '{bad',
  } as CellValueChangedEvent)
  expect(await drafts.saveChanges()).toBe(false)
  expect(dataApi).not.toHaveBeenCalled()
  expect(error.value).toContain('记录 7：内容不是有效的 JSON：')
  expect(row._saveError).toBe(true)
  expect(refreshCells).toHaveBeenCalled()

  drafts.changed({
    data: row,
    colDef: { field: 'payload' },
    oldValue: '{bad',
    newValue: '{"enabled":false}',
  } as CellValueChangedEvent)
  vi.mocked(dataApi).mockResolvedValue({ ...row, payload: { enabled: false } })
  expect(await drafts.saveChanges()).toBe(true)
  expect(dataApi).toHaveBeenCalledWith('/data/example/7', 'PATCH', { payload: '{"enabled":false}' })
})
