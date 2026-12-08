import type { Field } from '../../api'

export function jsonError(value: unknown): string {
  if (value == null || value === '') return ''
  try {
    if (typeof value === 'object') JSON.stringify(value)
    else JSON.parse(String(value))
    return ''
  } catch (error) {
    return '不是有效的 JSON：' + (error as Error).message
  }
}

export function jsonText(value: unknown, pretty = true): string {
  if (value == null || value === '') return ''
  if (typeof value === 'object') {
    try {
      return JSON.stringify(value, null, pretty ? 2 : undefined)
    } catch {
      return String(value)
    }
  }
  try {
    return JSON.stringify(JSON.parse(String(value)), null, pretty ? 2 : undefined)
  } catch {
    // Historical invalid data remains visible and can be corrected in the editor.
    return String(value)
  }
}

export function structuredTextValue(field: Field, value: unknown): string | undefined {
  if (
    ['text', 'textarea'].includes(field.display_type ?? '') &&
    value != null &&
    typeof value === 'object'
  )
    return jsonText(value)
}

/** JSON documents edited through either the explicit JSON controls or a JSON/JSONB text column. */
export function jsonInputField(field: Field, value: unknown): boolean {
  if (['json', 'json-form', 'scope-condition'].includes(field.display_type ?? '')) return true
  if (!['text', 'textarea'].includes(field.display_type ?? '')) return false
  return (
    /^JSONB?(?:\b|\()/i.test(field.coltype?.trim() ?? '') ||
    (value !== null && typeof value === 'object')
  )
}

/** Table filters may also contain a legacy text predicate, validated by the server. */
export function fieldJsonError(field: Field, value: unknown): string {
  if (
    field.display_type === 'scope-condition' &&
    field.display_props?.legacy_filter &&
    typeof value === 'string' &&
    !value.trimStart().startsWith('{')
  )
    return ''
  const syntaxError = jsonError(value)
  if (syntaxError || field.display_type !== 'json-form' || value == null || value === '')
    return syntaxError
  const parsed = typeof value === 'string' ? JSON.parse(value) : value
  return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? '' : '必须是 JSON 对象'
}
