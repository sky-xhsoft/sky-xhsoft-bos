import type { Field } from '../../api'

export interface Choice {
  label: string
  value: string | number
  disabled?: boolean
}
export function selectionKind(field: Field, count: number, query = false) {
  if (field.profile_choices) return 'select'
  if (field.reference)
    return query || field.multiple || field.display_type === 'popup-multi'
      ? 'popup-multi'
      : 'popup-single'
  if (query && field.option_group) return count > 200 ? 'popup-options' : 'multiselect'
  const explicit = field.display_type?.toLowerCase().replace(/^obj_/, '')
  if (explicit === 'popup-multi' && field.option_group) return 'popup-options'
  if (['radio', 'check', 'checkbox-group', 'multiselect', 'select'].includes(explicit ?? ''))
    return explicit!
  // An explicit text display on an option column is the original's dropdown: DBSchemaLoader
  // always passes a display type, so the heuristic below only serves unset new columns.
  if (explicit === 'text' && field.option_group && !field.multiple) return 'select'
  if (field.option_group && field.multiple)
    return count > 200 ? 'popup-options' : count > 12 ? 'multiselect' : 'checkbox-group'
  if (field.option_group) return count > 5 ? 'select' : 'radio'
  return 'text'
}
export function optionValues(value: unknown): string[] {
  return Array.isArray(value)
    ? value.map(String)
    : value == null || value === ''
      ? []
      : String(value).split(',')
}
export function orderedValues(values: string[], choices: Choice[]) {
  const selected = new Set(values)
  return choices.filter((c) => selected.has(String(c.value))).map((c) => String(c.value))
}
export function matchingChoices(choices: Choice[], search: string) {
  const text = search.trim().toLocaleLowerCase()
  return choices.filter(
    (c) => !c.disabled && `${c.label} ${c.value}`.toLocaleLowerCase().includes(text),
  )
}
