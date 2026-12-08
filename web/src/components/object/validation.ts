import type { InjectionKey, Ref } from 'vue'
import { editable, visible, type Model } from '../../api'
import { safeFileURL } from '../common/fileUpload'
import { fieldJsonError, jsonInputField } from '../common/jsonDisplay'
import { xmlError } from '../common/xmlDisplay'
import { richtextValidationValue } from '../common/richtextDisplay'
export const fieldErrorsKey: InjectionKey<Ref<Record<string, string>>> =
  Symbol('object-field-errors')
function matches(pattern: string, value: string) {
  try {
    return new RegExp(pattern).test(value)
  } catch {
    return true // the server checks patterns the browser cannot compile
  }
}
export function validateObject(
  model: Model,
  values: Record<string, unknown>,
  isNew: boolean,
  changes: Record<string, unknown> = values,
  original: Record<string, unknown> = {},
) {
  const errors: Record<string, string> = {}
  for (const field of model.fields) {
    if (!editable(field, isNew) || !visible(field, isNew)) continue
    const value =
      field.display_type === 'richtext'
        ? richtextValidationValue(values[field.key])
        : values[field.key]
    if (
      field.required &&
      field.display_type !== 'check' &&
      (value == null ||
        (typeof value === 'string' && value.trim() === '') ||
        (Array.isArray(value) && !value.length) ||
        (field.multiple &&
          field.reference &&
          !(
            (value as { ids?: unknown[]; rules?: unknown[] })?.ids?.length ||
            (value as { rules?: unknown[] })?.rules?.length
          )))
    )
      errors[field.key] = field.label + '为必填项'
    // Legacy required checks cover the whole editable form; value rules cover the PATCH.
    else if ((isNew || Object.hasOwn(changes, field.key)) && value != null && value !== '') {
      if (field.multiple && field.reference) continue
      if (field.max_length && [...String(value)].length > field.max_length)
        errors[field.key] = field.label + '超出最大长度'
      else if (field.type === 'number' && !/^-?\d+(\.\d+)?$/.test(String(value)))
        errors[field.key] = field.label + '必须是数字'
      else if (field.regex && !matches(field.regex, String(value)))
        // REGEXPRESSION / ERRMSG (ColumnCheckImpl).
        errors[field.key] = field.errmsg || field.label + '格式无效'
      if (!errors[field.key] && field.display_type === 'file' && !safeFileURL(value))
        errors[field.key] = field.label + '必须是 http/https 地址或上传的文件'
      const jsonInput = jsonInputField(field, value) || jsonInputField(field, original[field.key])
      if (!errors[field.key] && (field.display_type === 'xml' || jsonInput)) {
        const error = field.display_type === 'xml' ? xmlError(value) : fieldJsonError(field, value)
        if (error) errors[field.key] = error
      }
    }
  }
  return errors
}
