import { api } from '../../api'

export interface DefinitionField {
  id: number
  key: string
  label: string
  type: string
}
export interface Dimension {
  ba_bucket?: string
  columnlink: string
  description: string
  position_: 'V' | 'H' | 'P'
  orderno: number
  hidehtml: string
  measure_order: string
  isactive: string
}
export interface Fact {
  sys_column_id: number
  description: string
  function_: string
  valuename: string
  userfact: string
  valueformat: string
  sgrade: number
  orderno: number
  isactive: string
}
export interface Filter {
  field: string
  op: string
  values: string[]
}
export interface Parameter {
  name: string
  description: string
  paratype: string
  defaultvalue: string
  nullable: string
  selectiontype: string
}
export interface Definition {
  filters?: Filter[]
  row_totals?: boolean
  column_totals?: boolean
  revision: number
  dimensions: Dimension[]
  facts: Fact[]
}
export interface DefinitionView extends Definition {
  can_export?: boolean
  can_modify?: boolean
  parameters?: Parameter[]
  name: string
  source_table: string
  fields: DefinitionField[]
  warnings: string[]
  runtime_status: string
}
export const definitionPath = (id: number, query = false) =>
  query ? `/e/queries/${id}` : `/e/config/templates/${id}`
export const getDefinition = (id: number, query = false, published = false) =>
  api<DefinitionView>(`${definitionPath(id, query)}/definition${published ? '?published=1' : ''}`)
export const saveDefinition = (id: number, definition: Definition, query = false) =>
  api<{ id: number; revision: number }>(
    `${definitionPath(id, query)}/definition`,
    'PUT',
    definition,
  )

export function definitionDraft(view: DefinitionView): Definition {
  return structuredClone({
    revision: view.revision,
    filters: view.filters ?? [],
    row_totals: view.row_totals ?? true,
    column_totals: view.column_totals ?? true,
    dimensions: view.dimensions,
    facts: view.facts,
  })
}
export function addDimension(field: DefinitionField, table: string): Dimension {
  return {
    columnlink: `${table}.${field.key}`.toUpperCase(),
    description: field.label,
    position_: 'V',
    orderno: 0,
    hidehtml: 'N',
    measure_order: '',
    isactive: 'Y',
  }
}
export function addFact(field: DefinitionField, existing: Fact[]): Fact {
  let index = existing.length + 1
  const names = new Set(existing.map((f) => f.valuename.toUpperCase()))
  while (names.has(`VALUE_${index}`)) index++
  return {
    sys_column_id: field.id,
    description: field.label,
    function_: field.type === 'number' ? 'SUM' : 'COUNT',
    valuename: `VALUE_${index}`,
    userfact: '',
    valueformat: '#0',
    sgrade: 0,
    orderno: 0,
    isactive: 'Y',
  }
}
export function moveDefinition<T extends { orderno: number }>(
  items: T[],
  index: number,
  delta: number,
) {
  const target = index + delta
  if (target < 0 || target >= items.length) return
  const [item] = items.splice(index, 1)
  if (item) items.splice(target, 0, item)
  items.forEach((row, i) => (row.orderno = (i + 1) * 10))
}
