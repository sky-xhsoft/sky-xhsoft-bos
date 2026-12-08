import type { MenuItem, NavigationTarget } from '../../api'
export function searchMenu(items: MenuItem[], query: string) {
  const value = query.trim().toLowerCase()
  if (!value) return []
  return items
    .filter(
      (item) =>
        item.aliasname?.toLowerCase().startsWith(value) ||
        item.label.toLowerCase().includes(value) ||
        item.table.toLowerCase().includes(value),
    )
    .sort(
      (a, b) =>
        Number(b.aliasname?.toLowerCase() === value) - Number(a.aliasname?.toLowerCase() === value),
    )
}
export interface Accordion {
  id: number
  name: string
  category_id: number
  order: number
  subsystem_id?: number
  subsystem?: string
  category?: string
  module?: number
}
export interface ShellModule {
  home_target?: NavigationTarget
  /** The menu entry whose target is the home (directory nav_home). */
  home_menu?: string
  id: number
  app_key?: string
  config_name?: string
  name: string
  sidebar_style?: 'standard' | 'report'
  tag?: string
  icon: string
  link: string
  /** The subsystem's 网页链接, already limited to http(s) by the server. */
  url?: string
}
export interface ShellSubsystem {
  id: number
  name: string
  module: number
  icon: string
}
interface Node {
  key: string
  label: string
  order: number
  children?: MenuItem[]
  item?: MenuItem
}
interface Group {
  key: string
  aliases: string[]
  module?: number
  label: string
  items: Node[]
}
export function menuGroups(items: MenuItem[], accordions: Accordion[]) {
  const groups = new Map<string, Group>()
  for (const item of items) {
    const key = `${item.subsystem_id}-${item.category_id}`
    let group = groups.get(key)
    if (!group) {
      group = {
        key,
        aliases: [key],
        module: item.module,
        label: item.category.trim(),
        items: accordions
          .filter((a) => a.category_id === item.category_id)
          .map((a) => ({ key: `accordion-${a.id}`, label: a.name, order: a.order, children: [] })),
      }
      groups.set(key, group)
    }
    const accordion = group.items.find((n) => n.key === `accordion-${item.accordion_id}`)
    if (accordion) accordion.children!.push(item)
    else group.items.push({ key: item.table, label: item.label, order: item.order ?? 0, item })
  }
  for (const a of accordions) {
    if (a.subsystem_id === undefined || !a.subsystem || !a.category) continue
    const key = `${a.subsystem_id}-${a.category_id}`
    if (!groups.has(key))
      groups.set(key, {
        key,
        aliases: [key],
        module: a.module,
        label: a.category.trim(),
        items: accordions
          .filter((v) => v.category_id === a.category_id)
          .map((v) => ({ key: `accordion-${v.id}`, label: v.name, order: v.order, children: [] })),
      })
  }
  // Present one heading for same-caption categories within a subsystem.
  const merged = new Map<string, Group>()
  for (const group of groups.values()) {
    const caption = JSON.stringify([group.module, group.label])
    const existing = merged.get(caption)
    if (existing) {
      existing.aliases.push(...group.aliases)
      existing.items.push(...group.items)
    } else merged.set(caption, group)
  }
  const ordered = (a: MenuItem, b: MenuItem) =>
    (a.order ?? 0) - (b.order ?? 0) || a.table.localeCompare(b.table)
  for (const group of merged.values()) for (const node of group.items) node.children?.sort(ordered)
  return [...merged.values()].map((g) => ({
    ...g,
    items: g.items.sort((a, b) => a.order - b.order || a.key.localeCompare(b.key)),
  }))
}
