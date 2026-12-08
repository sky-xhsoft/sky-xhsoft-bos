import type { Model, Field } from './types'
export function listVisible(field: Field, child: boolean) {
  return field.mask[child ? 5 : 4] === '1'
}
export function visible(field: Field, isNew: boolean) {
  return field.mask[isNew ? 0 : 2] === '1'
}
export function editable(field: Field, isNew: boolean) {
  return (
    field.physical &&
    field.mask[isNew ? 1 : 3] === '1' &&
    (isNew || field.modifiable) &&
    !['trigger', 'operate', 'sysdate', 'pk'].includes(field.obtain)
  )
}
export function payload(
  model: Model,
  form: Record<string, unknown>,
  isNew: boolean,
  original?: Record<string, unknown>,
) {
  const result: Record<string, unknown> = Object.fromEntries(
    model.fields
      .filter((f) => editable(f, isNew))
      .map((f) => [f.key, form[f.key] ?? null])
      .filter(
        ([key, value]) =>
          isNew ||
          !original ||
          JSON.stringify(value) !== JSON.stringify(original[String(key)] ?? null),
      ),
  )
  const version = model.workflow_roles?.version || 'version'
  if (!isNew && model.workflow_roles) result._version = form._version
  else if (!isNew && model.fields.some((field) => field.key === version))
    result._version = form[version]
  return result
}
export function defaultForm(model: Model) {
  return Object.fromEntries(
    model.fields.map((f) => [f.key, f.default ?? (f.display_type === 'check' ? 'N' : null)]),
  )
}
