export interface FieldSpec {
  key: string
  label: string
  type: string
  create: boolean
  modify: boolean
  read: boolean
  export: boolean
  export_blocked?: string
  child_export_blocked?: string
  /** G3 workflow-role state column that a copy resets to its default. */
  copy_reset?: boolean
}
export interface PlanRow {
  index: number
  action: string
  record: { id: string; version: string; values: Record<string, unknown> }
  draft: Record<string, unknown>
  error?: string
  details?: CopyDetail[]
  comparison_hidden?: boolean
  unchanged?: boolean
}
export interface Plan {
  copy_unique?: string[]
  id: string
  table: string
  kind: string
  resume_error?: string
  assignments?: Assignments
  strategy: string
  rows: PlanRow[]
  fields: FieldSpec[]
  state: string
}
export interface RowResult {
  index: number
  id?: string
  action: string
  success: boolean
  error?: string
}
export interface Outcome {
  message?: string
  operation_id: string
  state: string
  found: number
  succeeded: number
  failed: number
  skipped: number
  rolled_back: boolean
  rows: RowResult[]
}
export interface Artifact {
  id: string
  filename: string
  rows: number
  size: number
}
export interface Assignment {
  mode: 'value' | 'null' | 'empty' | 'formula'
  value?: unknown
}
export type Assignments = Record<string, Assignment>
export interface Capabilities {
  create: boolean
  modify: boolean
  export: boolean
  formats: string[]
  schema: { fields: FieldSpec[]; unique_keys: string[][] }
}
export type Action = 'copy' | 'selected' | 'result' | 'export' | 'import' | 'print'

export interface ListCopySource {
  id: number
  name: string
  parent?: import('../../api').ParentRecord
}

export interface CopyDetail {
  copy_blocked?: string
  table: string
  label: string
  count: number
  readable: boolean
  creatable: boolean
  bundled?: boolean
  reason?: string
}
