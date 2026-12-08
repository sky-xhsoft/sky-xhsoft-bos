import type { MenuItem } from '../../api'
export interface MenuAction {
  ui_effect?: string
  id: number
  name: string
  label: string
  enabled: boolean
  reason: string
  comments: string
  save: string
  parameters: { key: string; label: string; required: boolean }[]
}
export interface ActionEntry extends MenuItem {
  action: MenuAction
  action_table: string
}
export function menuAction(item: MenuItem): ActionEntry | undefined {
  const value = item as Partial<ActionEntry>
  return value.action && value.action_table ? (value as ActionEntry) : undefined
}
