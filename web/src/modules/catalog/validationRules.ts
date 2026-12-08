export const assertions = {
  required: '条件必填',
  exactly_one: '恰一非空',
  range: '数值区间',
  date_order: '日期次序',
  reference_equal: '引用归属一致',
  attachment_type: '附件类型',
  count_limit: '分组数量上限',
  sum_limit: '分组合计上限',
  unique: '条件组合唯一',
}
export type Assertion = keyof typeof assertions
export type Condition = { field: string; op: 'eq' | 'ne' | 'empty' | 'present'; value?: string }
export interface Rule {
  code: string
  event?: 'save' | 'submit' | 'action'
  assertion?: Exclude<Assertion, 'unique'>
  fields: string[]
  partition_keys: string[]
  condition: Condition[]
  reference_path: string[] | null
  options: {
    min?: string
    max?: string
    exclusive_min?: boolean
    exclusive_max?: boolean
    mime_types?: string[]
  }
  error_field: string
  message: string
}
export interface Draft {
  source: 'sys_validation_rule' | 'sys_unique_rule'
  id: number
  version: string
  rule: Rule
}
export interface RuleState {
  rules: Draft[]
  fields: string[]
  field: string
}
export function newRule(kind: Assertion, field: string): Draft {
  const unique = kind === 'unique'
  return {
    source: unique ? 'sys_unique_rule' : 'sys_validation_rule',
    id: 0,
    version: '',
    rule: {
      code: '',
      ...(unique ? {} : { event: 'save' as const, assertion: kind }),
      fields: field && kind !== 'count_limit' ? [field] : [],
      partition_keys: [],
      condition: [],
      reference_path: [],
      options: {},
      error_field: field,
      message: '',
    },
  }
}
