import type { Field } from '../../api'
import { legacySelectionText, type ReferenceSelection } from './referenceSelection'

/**
 * Description of one applied condition, following QueryUtils.toSQLClauseDesc:
 * text "(名称 包含 x)" / "(名称 = x)"; number "(序号=5)" / "(序号>5)" / "(序号:1~10)";
 * date "(日期 = 20260101)" / "(日期>=20260101)" / "(日期 在 a 到 b)"; option "(可用 = Y)";
 * reference selection "(表 满足 包含(a,b))". Returns '' for an empty condition.
 */
export function conditionDescription(
  label: string,
  field: Field | undefined,
  value: unknown,
): string {
  if (value == null || value === '') return ''
  if (Array.isArray(value)) return value.length ? `(${label} = ${value.join(',')})` : ''
  if (typeof value === 'object') {
    const o = value as { input?: string; quick?: string; min?: unknown; max?: unknown }
    const input = o.input ?? o.quick
    if (input != null) return input.trim() ? inputDescription(label, field, input.trim()) : ''
    if ('min' in o || 'max' in o) {
      const lo = o.min ?? ''
      const hi = o.max ?? ''
      if (lo === '' && hi === '') return ''
      if (lo !== '' && hi !== '') return `(${label} 在 ${lo} 到 ${hi})`
      return lo !== '' ? `(${label}>=${lo})` : `(${label}<=${hi})`
    }
    const text = legacySelectionText(value as ReferenceSelection)
    return text ? `(${label} 满足 ${text})` : ''
  }
  return `(${label} = ${value})`
}

function inputDescription(label: string, field: Field | undefined, input: string) {
  const type = field?.reference ? 'text' : field?.type
  if (type === 'number') {
    if (/^[\s><=]+/.test(input)) return `(${label}${input})`
    return input.includes('~') ? `(${label}:${input})` : `(${label}=${input})`
  }
  if (type === 'date') {
    const i = input.indexOf('~')
    if (i < 0) return /^[\s><=]+/.test(input) ? `(${label}${input})` : `(${label} = ${input})`
    return `(${label} 在 ${input.slice(0, i)} 到 ${input.slice(i + 1)})`
  }
  if (input.startsWith('=') || input.startsWith('＝')) return `(${label} = ${input.slice(1)})`
  if (/^(is|in) /i.test(input)) return `(${label} ${input})`
  return `(${label} 包含 ${input})`
}
