import { listVisible, type Field, type Layout, type Model, type Row } from '../../api'
import { optionValues } from '../common/selectionControl'

export const styleTones = ['muted', 'success', 'info', 'primary', 'warning', 'danger'] as const
export type StyleTone = (typeof styleTones)[number]
// Never pass metadata class names to classList or style. Every token must match.
export const legacyStyleTones: Readonly<Record<string, StyleTone>> = Object.freeze({
  success: 'success',
  warning: 'warning',
  danger: 'danger',
  info: 'info',
  muted: 'muted',
  primary: 'primary',
  'green-font-row': 'success',
  'green-font-bold-row': 'success',
  'green-light-bg-row': 'success',
  'italic-green-font-row': 'success',
  'request-row': 'success',
  'accept-row': 'success',
  'no-active': 'success',
  'yellow-font-row': 'warning',
  'yellow-light-bg-row': 'warning',
  'brown-light-bg-row': 'warning',
  'auditing-row': 'warning',
  'red-font-row': 'danger',
  'red-italic-row': 'danger',
  'red-light-bg-row': 'danger',
  'reject-row': 'danger',
  'zero-row': 'danger',
  'blue-font-row': 'info',
  'blue-italic-row': 'info',
  'blue-light-bg-row': 'info',
  'negative-row': 'info',
  'inactive-row': 'muted',
  'grey-light-bg-row': 'muted',
  'tanla-light-bg-row': 'muted',
  'italic-row': 'muted',
  'purple-font-row': 'primary',
  'italic-purple-font-row': 'primary',
  'pallida-light-bg-row': 'primary',
  'bold-row': 'primary',
  'positive-row': 'primary',
  'null-row': 'primary',
  'notnull-row': 'primary',
  'nonezero-row': 'primary',
})
export interface OptionStyle {
  value: string
  label: string
  cssclass: string
}
export interface StyledOption extends OptionStyle {
  tone: StyleTone
}
export interface LegendGroup {
  key: string
  label: string
  items: StyledOption[]
}
export function styleTone(raw: unknown): StyleTone | undefined {
  if (typeof raw !== 'string' || !raw.trim()) return
  const tokens = raw.trim().split(/\s+/)
  if (tokens.some((token) => !Object.hasOwn(legacyStyleTones, token))) return
  return [...styleTones]
    .reverse()
    .find((tone) => tokens.some((token) => legacyStyleTones[token] === tone))
}
export function styledOptions(model: Model | undefined, field: Field): StyledOption[] {
  if (!field.option_group || field.reference || field.password || field.obtain === 'password')
    return []
  return (model?.option_styles?.[field.option_group] ?? []).flatMap((item) => {
    const tone = styleTone(item.cssclass)
    return tone ? [{ ...item, tone }] : []
  })
}
export function listStyleFields(
  model: Model | undefined,
  layout: Layout | undefined,
  child: boolean,
  editing: boolean,
): Field[] {
  return (layout?.selections ?? []).flatMap((selection) => {
    const field = model?.fields.find((f) => f.key === selection.key)
    return field && listVisible(field, child) && !(editing && field.embed_hide) ? [field] : []
  })
}
export function listLegends(
  model: Model | undefined,
  layout: Layout | undefined,
  child: boolean,
  editing: boolean,
): LegendGroup[] {
  const selected = new Set(
    optionValues(model?.show_legends)
      .map((key) => key.trim())
      .filter(Boolean),
  )
  return listStyleFields(model, layout, child, editing).flatMap((field) => {
    if (selected.size && !selected.has(field.key)) return []
    const items = styledOptions(model, field)
    return items.length
      ? [
          {
            key: field.key,
            label: layout?.selections.find((s) => s.key === field.key)?.d || field.label,
            items,
          },
        ]
      : []
  })
}
export function optionRowClasses(groups: LegendGroup[], row: Row | undefined): string[] {
  if (!row) return []
  const tones = new Set(
    groups.flatMap((group) => {
      const values = optionValues(row[group.key])
      return group.items.filter((item) => values.includes(item.value)).map((item) => item.tone)
    }),
  )
  return styleTones.filter((tone) => tones.has(tone)).map((tone) => 'list-row-' + tone)
}
export function renderStyledOption(
  field: Field,
  model: Model | undefined,
  value: unknown,
  fallback: string,
): HTMLElement | undefined {
  const values = optionValues(value)
  const options = styledOptions(model, field)
  if (!values.some((v) => options.some((item) => item.value === v))) return
  const wrapper = document.createElement('span')
  wrapper.className = 'list-option-values'
  for (const v of values) {
    const item = options.find((item) => item.value === v)
    const tag = document.createElement('span')
    tag.className = item ? 'list-option-tag list-tone-' + item.tone : 'list-option-plain'
    if (item) {
      const dot = document.createElement('i')
      dot.className = 'list-style-dot'
      dot.setAttribute('aria-hidden', 'true')
      tag.append(dot)
    }
    tag.append(document.createTextNode(item?.label ?? (values.length === 1 ? fallback : v)))
    wrapper.append(tag)
  }
  wrapper.title = wrapper.textContent ?? ''
  return wrapper
}
