import type { Field, Row, Tab } from '../api'

export interface ListProps {
  table: string
  initialFilter?: Record<string, unknown>
  initialLayout?: number
  parent?: { table: string; id: number }
  readonly?: boolean
  compact?: boolean
  relation?: Tab
  allowCustomPage?: boolean
}
export type ListEmit = {
  (event: 'open', id: number | null): void
  (event: 'jump', table: string, id: number): void
  (event: 'loaded', unfilteredTotal?: number): void
}

/** Inline editors share the original row and a transaction-owned confirmation callback. */
export interface ListFieldEditing {
  field: Field
  record: Row
  confirm: (value: unknown) => void
}
