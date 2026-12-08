import { reactive } from 'vue'
import { api } from '../../api'
export interface OptionDefinition {
  legacy_name?: string
  name: string
  label: string
  type: string
  length: number
  required: boolean
  default: string
  choices?: Record<string, string>
  comments: string
  group_key?: string
  unit?: string
  hint?: string
  display_type?: string
}
export interface OptionGroup {
  key: string
  title: string
  hint: string
}
export interface Options {
  user_id?: number
  groups?: OptionGroup[]
  definitions: OptionDefinition[]
  values: Record<string, string>
  sources: Record<string, string>
  version: number
}
export const userOptions = reactive<Options>({
  groups: [],
  definitions: [],
  // Values, including defaults (SYS_OPTION.VALUEDEFAULT), come from /c/me/options.
  values: {},
  sources: {},
  version: 1,
})
export function applyOptions(value: Options) {
  Object.assign(userOptions, value)
  window.dispatchEvent(new Event('xhsky-options-changed'))
}
export async function loadOptions(signal?: AbortSignal) {
  const options = await api<Options>('/c/me/options', 'GET', undefined, { signal })
  if (!signal?.aborted) applyOptions(options)
}
export function resetOptions() {
  userOptions.values = {}
  userOptions.user_id = undefined
  userOptions.groups = []
  userOptions.definitions = []
  userOptions.sources = {}
  userOptions.version = 1
}
export function submitConfirmed(message: string) {
  return userOptions.values.WARN_ON_SUBMIT !== 'Y' || window.confirm(message)
}
export function signatureRequired() {
  return userOptions.values.LOCAL_CASHIER_SIGN === 'Y'
}
export function reloadEligible(
  previous: number | undefined,
  now: number,
  minutes: number,
  urgent = false,
) {
  if (urgent || previous === undefined) return true
  return minutes > 0 && now - previous >= minutes * 60000
}
