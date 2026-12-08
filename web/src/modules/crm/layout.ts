export const widgets = [
  ['customers', '新增客户', 3],
  ['pipeline', '进行中商机金额', 3],
  ['deals', '成交额', 3],
  ['rate', '回款率', 3],
  ['funnel', '销售漏斗（按阶段金额）', 8],
  ['tasks', '我的待办（计划活动）', 4],
  ['payments', '即将到期回款（7 天内）', 4],
  ['pool', '公海即将回收（3 天内）', 4],
  ['contracts', '合同即将到期（30 天内）', 4],
  ['ranking', '成交排行（按负责人）', 6],
  ['leads', '新增线索趋势（近 30 天）', 6],
] as const
export type Widget = (typeof widgets)[number][0]
export interface ComponentLayout {
  key: Widget
  width: number
  visible: boolean
}
export interface PortalLayout {
  personal: ComponentLayout[] | null
  roles: { id: number; name: string; member: boolean; components?: ComponentLayout[] }[]
  manage_roles: boolean
}
export const title = (key: Widget) => widgets.find((w) => w[0] === key)![1]
export function normalize(saved?: ComponentLayout[] | null): ComponentLayout[] {
  const defaults = widgets.map(([key, , width], i) => ({ key, width, visible: i < 9 }))
  const known = new Set<Widget>()
  const items: ComponentLayout[] = []
  for (const item of saved ?? []) {
    if (!defaults.some((d) => d.key === item.key) || known.has(item.key)) continue
    known.add(item.key)
    items.push({ ...item })
  }
  return [...items, ...defaults.filter((d) => !known.has(d.key))]
}
export const inherited = (layout?: PortalLayout) =>
  layout?.roles.find((r) => r.member && r.components)?.components
export const effective = (layout?: PortalLayout) => normalize(layout?.personal ?? inherited(layout))
