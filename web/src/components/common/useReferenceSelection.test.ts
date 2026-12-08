import { afterEach, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import type { Field, Row } from '../../api'
import { Message } from './messages'
import { useReferenceSelection } from './useReferenceSelection'

vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('./messages', () => ({ Message: { warning: vi.fn() } }))
afterEach(() => vi.mocked(Message.warning).mockClear())

function setup() {
  const rows = ref<Row[]>([
    { id: 1, name: 'A' },
    { id: 2, name: 'B' },
  ] as Row[])
  const s = useReferenceSelection({
    field: () => ({ reference: 10010 }) as Field,
    referenceRecord: () => undefined,
    visible: () => true,
    rows,
    error: ref(''),
  })
  const rowRef = (r: Row) => ({ id: r.id, label: String(r.name) })
  return { s, rowRef }
}

it('checks rows as 包含 or 不包含 and returns both lists', () => {
  const { s, rowRef } = setup()
  s.check([1], rowRef)
  s.exclude.value = true
  s.check([1, 2], rowRef)
  expect(s.resultText.value).toBe('包含(A),不包含(B)')
  expect(s.result()).toMatchObject({
    ids: [1],
    labels: ['A'],
    excluded_ids: [2],
    excluded_labels: ['B'],
    exclude: false,
  })
  expect(s.empty.value).toBe(false)
})

it('warns and keeps a record already held with the opposite condition', () => {
  const { s, rowRef } = setup()
  s.check([1], rowRef)
  s.exclude.value = true
  s.check([1], rowRef)
  expect(Message.warning).toHaveBeenCalledWith('A已被选择')
  expect(s.excluded.value[1]).toBe(false)
})

it('starts from the field value and clears with 移除全部', () => {
  const { s } = setup()
  s.reset({ ids: [5], labels: ['五'], excluded_ids: [6], excluded_labels: ['六'] })
  expect(s.resultText.value).toBe('包含(五),不包含(六)')
  s.removing.value = [5]
  s.removeSelected()
  expect(s.selectedIDs.value).toEqual([6])
  s.removeAll()
  expect(s.empty.value).toBe(true)
  s.reset(9, '九')
  expect(s.result().labels).toEqual(['九'])
  expect(s.result(3)._revision).toBe(3)
})
