import { describe, expect, it } from 'vitest'
import {
  addDimension,
  addFact,
  definitionDraft,
  moveDefinition,
  type DefinitionView,
} from './definition'

describe('BA definition editing', () => {
  it('keeps cancelled edits separate from the loaded definition', () => {
    const field = { id: 7, key: 'amount', label: '金额', type: 'number' }
    const view: DefinitionView = {
      name: '测试',
      source_table: 'source',
      fields: [field],
      warnings: [],
      runtime_status: 'unconnected',
      revision: 3,
      dimensions: [addDimension(field, 'source')],
      facts: [addFact(field, [])],
    }
    const draft = definitionDraft(view)
    draft.facts[0]!.description = '未保存'
    draft.dimensions.splice(0, 1)
    expect(view.facts[0]!.description).toBe('金额')
    expect(view.dimensions).toHaveLength(1)
    expect(draft.revision).toBe(3)
  })
  it('chooses COUNT for text and never reuses a surviving variable name after removal', () => {
    const field = { id: 1, key: 'name', label: '名称', type: 'text' }
    const first = addFact(field, [])
    const second = addFact(field, [first])
    expect(first.function_).toBe('COUNT')
    expect(addFact(field, [second]).valuename).toBe('VALUE_3')
  })
  it('persists visible move order and treats invalid boundary moves as no-ops', () => {
    const rows = [
      { key: 'a', orderno: 0 },
      { key: 'b', orderno: 30 },
    ]
    moveDefinition(rows, 0, -1)
    expect(rows[0]!.orderno).toBe(0)
    moveDefinition(rows, 1, -1)
    expect(rows).toEqual([
      { key: 'b', orderno: 10 },
      { key: 'a', orderno: 20 },
    ])
  })
})
