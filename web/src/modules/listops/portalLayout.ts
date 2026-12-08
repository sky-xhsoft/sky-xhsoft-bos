// The block layout of a portal page (X3) and the API that saves a personal
// layout. A portal with blocks returns `blocks` (the reader's effective layout),
// `block_catalog` (every enabled block with its default sizes) and, when the
// reader saved one, `layout`.
import { api } from '../../api'
import { portalBlockComponents } from './extensions'

export type PortalHeight = 'compact' | 'standard' | 'tall'

/** One list result: the same shape the single-list portal page renders. */
export interface PortalList {
  title: string
  table: string
  columns: { key: string; label: string }[]
  rows: { id: string; values: Record<string, unknown> }[]
  total: number
  page: number
  page_size: number
  data: Record<string, unknown>
  ui: Record<string, unknown>
  object_ui: Record<string, unknown>
  warnings: string[]
}

export interface PortalBlock {
  key: string
  title: string
  kind: 'list' | 'component'
  order_no: number
  width: number
  height: PortalHeight
  allowed_sizes: { widths: number[]; heights: PortalHeight[] }
  row_limit: number
  component_key?: string
  /** False when the reader may not read the source of a list block. */
  available: boolean
  list?: PortalList
}

export interface PortalLayoutItem {
  key: string
  width: number
  height?: PortalHeight
  visible: boolean
}

// Height presets in pixels; the body of a block scrolls inside its preset height.
export const heightOptions: { value: PortalHeight; label: string; px: number }[] = [
  { value: 'compact', label: '紧凑', px: 240 },
  { value: 'standard', label: '标准', px: 360 },
  { value: 'tall', label: '高', px: 520 },
]
export const heightPx = (height: PortalHeight) =>
  heightOptions.find((option) => option.value === height)?.px ?? 360

// Width labels count the 12 columns of the portal grid.
export const widthLabel = (width: number) =>
  width >= 12 ? '宽' : width > 6 ? '3/4' : width >= 6 ? '窄' : `${width}/12`

/** The editor's copy of the layout: the saved items, then every block the
 * reader never saved (for instance one added to the portal later). */
export function portalLayoutItems(
  catalog: PortalBlock[],
  layout?: PortalLayoutItem[],
): PortalLayoutItem[] {
  const items: PortalLayoutItem[] = (layout ?? [])
    .filter((item) => catalog.some((block) => block.key === item.key))
    .map((item) => ({ ...item }))
  for (const block of catalog)
    if (!items.some((item) => item.key === block.key))
      items.push({ key: block.key, width: block.width, height: block.height, visible: true })
  return items
}

/** The component rendering a component block; undefined for an unregistered key. */
export const portalBlockComponent = (key?: string) =>
  key ? portalBlockComponents[key as keyof typeof portalBlockComponents] : undefined

export const savePortalLayout = (portalId: number | string, body: PortalLayoutRequest) =>
  api<{ saved: boolean }>(`/a/portal/${portalId}/layout`, 'PUT', body)
export const resetPortalLayout = (portalId: number | string, previous: PortalLayoutItem[] | null) =>
  api<{ removed: boolean }>(`/a/portal/${portalId}/layout`, 'DELETE', { previous })
export interface PortalLayoutRequest {
  components: PortalLayoutItem[]
  previous: PortalLayoutItem[] | null
}
