import type { Field, FieldCondition, NumberFormat } from '../../api'

/** Display types whose control is chosen from SYS_COLUMN.DISPLAY_PROPS (ConfiguredControl). */
export const configuredDisplayTypes = [
  'condition',
  'scope-condition',
  'json-form',
  'multi-ref-json',
  'target-field',
  'typed-value',
  'line-list',
  'sound',
]

// The record value as database text; undefined for NULL (as the server's G2 conditions).
function conditionText(value: unknown): string | undefined {
  if (value == null) return undefined
  if (typeof value === 'boolean') return value ? 'true' : 'false'
  return String(value)
}

/** SYS_COLUMN.VISIBLE_WHEN: every condition must hold. Same rules as the server. */
export function conditionsHold(
  conditions: FieldCondition[] | undefined,
  record: Record<string, unknown>,
) {
  return (conditions ?? []).every((c) => {
    const text = conditionText(record[c.field])
    const blank = text === undefined || text.trim() === ''
    switch (c.op) {
      case 'eq':
        return text !== undefined && text === (c.value ?? '')
      case 'ne':
        return text !== undefined && text !== (c.value ?? '')
      case 'empty':
        return blank
      case 'present':
        return !blank
      case 'in':
        return text !== undefined && (c.values ?? []).includes(text)
      default:
        return false
    }
  })
}

export function fieldVisible(field: Field, record: Record<string, unknown>) {
  return conditionsHold(field.visible_when, record)
}

/** Fields configured with CLEAR_WHEN_HIDDEN keep no value while hidden. */
export function clearHiddenValues(fields: Field[], record: Record<string, unknown>) {
  let next = record
  for (const f of fields) {
    if (!f.clear_when_hidden || !f.visible_when?.length || fieldVisible(f, next)) continue
    if (next[f.key] == null && !(f.key + '_label' in next)) continue
    next = { ...next, [f.key]: null }
    delete next[f.key + '_label']
  }
  return next
}

/** DISPLAY_PROPS.format: currency symbol, fraction digits and grouping. */
export function formatNumber(value: unknown, format: NumberFormat | undefined): string | undefined {
  if (!format || value == null || value === '') return undefined
  const n = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(n)) return undefined
  const max = format.decimals ?? 20
  const text = n.toLocaleString('zh-CN', {
    minimumFractionDigits: Math.min(format.min_decimals ?? 0, max),
    maximumFractionDigits: max,
    useGrouping: format.thousands !== false,
  })
  return (format.symbol ?? '') + text
}

/** line-list: one item per line, stored as a JSON array or as {item_key: [...]}. */
export function lineListText(value: unknown, itemKey?: string): string {
  if (value == null || value === '') return ''
  try {
    const parsed = JSON.parse(String(value)) as unknown
    const items = itemKey ? (parsed as Record<string, unknown> | null)?.[itemKey] : parsed
    if (Array.isArray(items)) return items.map(String).join('\n')
  } catch {
    /* Not JSON: shown as entered. */
  }
  return String(value)
}
export function lineListValue(text: string, itemKey?: string): string | null {
  const items = text
    .split('\n')
    .map((v) => v.trim())
    .filter(Boolean)
  return JSON.stringify(itemKey ? { [itemKey]: items } : items)
}

/** multi-ref-json: selected IDs stored as a JSON array or as {item_key: [...]}. */
export function jsonIds(value: unknown, itemKey?: string): number[] {
  try {
    const parsed = JSON.parse(String(value || (itemKey ? '{}' : '[]'))) as unknown
    const ids = itemKey ? (parsed as Record<string, unknown> | null)?.[itemKey] : parsed
    return Array.isArray(ids) ? ids.map(Number).filter(Number.isFinite) : []
  } catch {
    return []
  }
}
export function jsonIdsValue(ids: number[], itemKey?: string): string {
  return JSON.stringify(itemKey ? { [itemKey]: ids } : ids)
}
