export type Row = Record<string, unknown> & { id: number }
export interface User {
  id: number
  username: string
  name: string
  csrf: string
  /** sys_param portal.environment_name / portal.environment_short; blank hides the badge. */
  environment?: Environment
  capabilities?: Record<string, boolean>
  is_admin?: boolean
}
export interface Environment {
  name: string
  short: string
}
export interface Field {
  profile_choices?: { value: number; label: string }[]
  action_id?: number
  id: number
  key: string
  original: string
  label: string
  type: 'text' | 'number' | 'date' | 'boolean'
  /** SYS_COLUMN.COLTYPE: NUMBER(p,s) defines the subtotal fraction digits. */
  coltype?: string
  datetime?: boolean
  mask: string
  required: boolean
  modifiable: boolean
  obtain: string
  default: unknown
  physical: boolean
  reference?: number
  reference_name?: string
  reference_parent?: string
  reference_parents?: string[]
  /** Original ISUPPERCASE: query input is upper-cased. */
  uppercase?: boolean
  /** SYS_COLUMN.SUMMETHOD: 'sum' shows 页合计 / 总合计 under the list. */
  summethod?: string
  /** Referenced table ISDROPDOWN=Y: lookup is a dropdown table. */
  reference_dropdown?: boolean
  source_table?: string
  option_group?: number
  source_choices?: { value: string; label: string }[]
  max_length?: number
  /** SYS_COLUMN.ERRMSG: the message when the regular expression fails. */
  errmsg?: string
  /** Referenced table PROPS embed_obj_hide: hidden while editing in a list. */
  embed_hide?: boolean
  /** SYS_COLUMN.PROPS ispassword: shown masked. */
  password?: boolean
  /** SYS_COLUMN.STATSIZE (平均长度): characters in list editing / printing. */
  statsize?: number
  display_type?: string
  display_rows?: number
  display_cols?: number
  display_width?: number
  comments?: string
  show_comments?: boolean
  multiple?: boolean
  regex?: string
  /** SYS_COLUMN.DISPLAY_PROPS: parameters of the display type (fieldDisplay.ts). */
  display_props?: DisplayProps
  /** SYS_COLUMN.VISIBLE_WHEN: all conditions must hold for the field to show. */
  visible_when?: FieldCondition[]
  /** SYS_COLUMN.CLEAR_WHEN_HIDDEN: a hidden field keeps no value. */
  clear_when_hidden?: boolean
}
export interface FieldCondition {
  field: string
  op: 'eq' | 'ne' | 'empty' | 'present' | 'in'
  value?: string
  values?: string[]
}
export interface NumberFormat {
  symbol?: string
  /** Maximum fraction digits. */
  decimals?: number
  min_decimals?: number
  thousands?: boolean
}
export interface JsonFormOption {
  value: string
  label: string
}
export interface JsonFormItem {
  label: string
  type: 'text' | 'select' | 'boolean'
  required?: boolean
  placeholder?: string
  options?: JsonFormOption[]
}
export interface JsonFormProperty extends Omit<JsonFormItem, 'type'> {
  type: 'text' | 'select' | 'list' | 'boolean'
  /** A list contains either scalar items or object rows with these fields. */
  item?: JsonFormItem
  fields?: Record<string, JsonFormItem>
}
export type JsonFormSchema = Record<string, JsonFormProperty>
export interface DisplayProps {
  /** Reference fields leading from this record to a SYS_TABLE ID. */
  legacy_filter?: boolean
  target_table_path?: string[]
  /** The table each path step reads from (resolved by the server). */
  target_path_tables?: string[]
  type_field?: string
  types?: Record<string, 'boolean' | 'date' | 'datetime' | 'number' | 'text' | 'textarea'>
  item_key?: string
  reference_table?: string
  /** Resolved by the server from reference_table. */
  reference_id?: number
  field_filter?: 'physical'
  value?: 'id' | 'key'
  placeholder?: string
  multiple?: boolean
  group_key?: string
  format?: NumberFormat
  /** json-form: server-defined keys and their input controls. */
  schema?: JsonFormSchema
}
export interface Selection {
  c: string
  d: string
  key: string
}
export interface Layout {
  shared?: boolean
  revision?: string
  defaults?: Record<string, unknown>
  id: number
  name: string
  conditions: Selection[]
  selections: Selection[]
  orders: { c: string; t: boolean }[]
}
/** querydef.jsp “可用字段” tree node: column link, description, expandable reference. */
export interface ViewColumn {
  c: string
  d: string
  ref?: boolean
}
export interface Tab {
  locked_operations?: string
  component?: string
  table: string
  label: string
  foreign_key: string
  /** SYS_REFBYTABLE.FILTER: the tab shows only for master records that match it. */
  filter?: string
  /** SYS_REFBYTABLE: placement and editing are independent. */
  assoc?: string
  /** Y/B: row panel; N: menu-dependent popup; NP: allow popup; NS: forbid popup. */
  inline?: string
  /** I: below object fields; T: standalone tab (default). */
  display_mode?: string
  is_menu_object?: boolean
}
export interface TreeConfig {
  parent: string
  summary: string
}
export type DownloadSource = Record<'table' | 'title' | 'link' | 'icon' | 'active' | 'sort', string>

export interface Model {
  source_key?: string
  source_options?: Record<string, { value: string; label: string }[]>
  report_role?: string
  submit_capability?: string
  extensions?: Record<string, string[]>
  page_target?: NavigationTarget
  download_source?: DownloadSource
  state_field?: string
  workflow_roles?: Record<string, string>
  match_enabled?: boolean
  merge_enabled?: boolean
  /** Explicit blank companion initialization; does not grant generic A permission. */
  initialize_empty?: boolean
  configuration?: boolean
  /** Ordered dictionary styles; class names are data and require a whitelist mapping. */
  option_styles?: Record<number, { value: string; label: string; cssclass: string }[]>
  /** Empty means all visible styled fields; otherwise a CSV of selected field keys. */
  show_legends?: string
  real_table?: string
  tree?: TreeConfig
  path?: string
  ui?: Record<string, string | boolean>
  embedded_edit?: boolean
  /** SYS_TABLE.PROPS isFold: the object page opens with only the first group expanded. */
  fold?: boolean
  /** 短信报表 available: ISSMS on the table and the user (R4 T11). */
  sms_report?: boolean
  list_print?: boolean
  /** SYS_TABLE.URL 网页链接: replaces the single-object page (opened with ?id=). */
  page?: string
  row_url?: string
  row_target?: string
  default_source?: string
  display?: { list: Record<string, unknown>; object: Record<string, unknown> }
  ak?: string
  dk?: string
  id: number
  name: string
  label: string
  mask: string
  /** Original table configuration; mask remains the authorized actions. */
  configured_mask?: string
  default_layout: number
  fields: Field[]
  layouts: Layout[]
  tabs: Tab[]
}
export interface NavigationTarget {
  kind?: 'page' | 'report'
  page_key?: string
  props?: Record<string, unknown>
  report_id?: number
  bound_template?: boolean
  table: string
  portal?: string
  layout?: number
}
export interface MenuItem {
  target?: NavigationTarget
  aliasname?: string
  icon?: string
  subsystem_id: number
  subsystem: string
  module: number
  category_id: number
  category: string
  accordion_id?: number
  order?: number
  table: string
  label: string
  /** sys_table.source_key of a controlled virtual form (F5-07). */
  source_key?: string
}
export interface Ref {
  ak?: string
  id: number
  label: string
}

export interface ParentRecord {
  table: string
  id: number
}
export interface ObjectView {
  table: string
  id: number | null
  parent?: ParentRecord
}
export interface FieldGroup {
  key: string
  title: string
  fields: Field[]
}

/** An SYS_ACTION menu item handed to the 更多 menu (list or object toolbar). */
export interface MoreExtraAction {
  id: number
  label: string
  icon?: string
  enabled: boolean
  reason?: string
}
