import type { Field, Model, Ref, Row } from '../../api'

export function referenceParams(field: Field, record: Record<string, unknown> = {}) {
  if (!field.source_table) return ''
  const values: Record<string, unknown> = Object.fromEntries(
    referenceParents(field).map((key) => [key, record[key] ?? null]),
  )
  for (const [key, value] of Object.entries(values)) {
    if (value && typeof value === 'object') {
      const selection = value as { ids?: number[]; exclude?: boolean; excluded_ids?: number[] }
      values[key] =
        selection.ids?.length === 1 && !selection.exclude && !selection.excluded_ids?.length
          ? selection.ids[0]
          : null
    }
  }
  const params = new URLSearchParams({
    source_table: field.source_table,
    source_field: field.key,
    record: JSON.stringify(values),
  })
  const id = Number(record.id)
  if (Number.isSafeInteger(id) && id > 0) params.set('source_id', String(id))
  return `&${params}`
}

export function referenceText(value: Ref) {
  return value.ak && value.ak !== value.label ? `${value.ak} · ${value.label}` : value.label
}

export function referenceParents(field: Field): string[] {
  return field.reference_parents ?? (field.reference_parent ? [field.reference_parent] : [])
}

export function updateDependentValues(
  fields: Field[],
  record: Record<string, unknown>,
  key: string,
  value: unknown,
) {
  const result = { ...record, [key]: value }
  delete result[key + '_label']
  const changed = new Set([key])
  for (const parent of changed) {
    for (const field of fields) {
      if (!changed.has(field.key) && referenceParents(field).includes(parent)) {
        const revision = (record[field.key] as { _revision?: number } | null)?._revision
        result[field.key] =
          field.multiple && field.reference && revision ? { ids: [], _revision: revision } : null
        delete result[field.key + '_label']
        changed.add(field.key)
      }
    }
  }
  return result
}

export function referenceRowLabel(model: Model | undefined, row: Row): string {
  if (typeof row._reference_label === 'string') return row._reference_label
  const readable = (key: string) =>
    model?.fields.some(
      (field) => field.key === key && (field.mask[4] === '1' || field.mask[6] === '1'),
    )
  if (model?.dk && !model.fields.some((field) => field.key === model.dk)) return String(row.id)
  for (const key of [model?.dk, 'description', 'name'])
    if (key && readable(key) && row[key] !== undefined && row[key] !== null && row[key] !== '')
      return String(row[key])
  return String(row.label ?? row.id)
}
