export interface ReferenceRule {
  filter?: Record<string, unknown>
  ids?: number[]
  exclude?: boolean
  label?: string
  count?: number
}
export interface ReferenceSelection {
  _revision?: number
  rules?: ReferenceRule[]
  ids?: number[]
  labels?: string[]
  exclude?: boolean
  excluded_ids?: number[]
  excluded_labels?: string[]
}
export function referenceSelectionLabel(value?: ReferenceSelection | null) {
  const parts: string[] = []
  if (value?.rules?.some((r) => r.filter))
    return (
      '条件：' +
      value.rules
        .filter((r) => r.filter)
        .map((r) => (r.exclude ? '排除 ' : '') + (r.label || '全部记录'))
        .join('；')
    )
  if (value?.ids?.length)
    parts.push(
      `${value.exclude ? '排除' : '包含'} ${value.labels?.join('、') || value.ids.join(',')}`,
    )
  if (value?.excluded_ids?.length)
    parts.push(`排除 ${value.excluded_labels?.join('、') || value.excluded_ids.join(',')}`)
  return parts.join('；')
}

/** Original multi-select description (object_query.js): 包含(a,b),不包含(c). */
export function legacySelectionText(value?: ReferenceSelection | null) {
  const parts: string[] = []
  for (const rule of value?.rules ?? [])
    if (rule.filter) parts.push(`${rule.exclude ? '不包含' : '包含'}(${rule.label || '全部记录'})`)
  if (value?.ids?.length)
    parts.push(
      `${value.exclude ? '不包含' : '包含'}(${value.labels?.join(',') || value.ids.join(',')})`,
    )
  if (value?.excluded_ids?.length)
    parts.push(`不包含(${value.excluded_labels?.join(',') || value.excluded_ids.join(',')})`)
  return parts.join(',')
}
