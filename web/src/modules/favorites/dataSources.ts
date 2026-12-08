import { api, type Model, type Row } from '../../api'
import { legacyReportID } from '../report/views'
import type { ApiOptions } from '../../api/client'
import type { DataRequest } from '../../views/dataSources'
export type Favorite = Row & {
  table?: string
  name: string
  link: string
  target: string
  order: number
  public: boolean
  active: boolean
  owner: number
  version: number
  created?: string
  modified: string
  writable: boolean
  is_report?: boolean
}
const menuIDs = new Map<string, number>()
function menuID(table: string) {
  if (!menuIDs.has(table)) menuIDs.set(table, menuIDs.size + 1)
  return menuIDs.get(table)!
}
export function favoriteKind(model: Model) {
  if (model.source_key === 'favorites.menu') return 'menu'
  if (model.source_key === 'favorites.link') return 'link'
  throw new Error('收藏来源未发布')
}
export function favoriteType(row: Favorite) {
  if (row.is_report || (row.link.startsWith('table:') && legacyReportID(row.link.slice(6))))
    return 'report'
  if (row.link.startsWith('table:')) return 'menu'
  if (row.link.startsWith('file:')) return 'file'
  return 'link'
}
function managePath(table: string, kind: string) {
  return '/favorites/manage?' + new URLSearchParams({ kind, form: table })
}
export async function favoriteRows(
  table: string,
  model: Model,
  options: ApiOptions = {},
): Promise<Favorite[]> {
  const kind = favoriteKind(model)
  const rows = await api<Favorite[]>(managePath(table, kind), 'GET', undefined, options)
  return rows.map((row) => ({
    ...row,
    id: kind === 'menu' ? menuID(row.table!) : row.id,
    type: favoriteType(row),
    search: row.name + ' ' + row.link,
    _version: row.version,
    _permissions: {
      M: row.writable && model.mask.includes('M'),
      D: row.writable && model.mask.includes('D'),
      V: true,
    },
    ownerid: row.owner,
    modifierid: row.owner,
    creationdate: row.created,
    modifieddate: row.modified,
  }))
}
function matchesFavorite(row: Favorite, filters: Record<string, unknown>, model: Model) {
  return Object.entries(filters).every(([key, value]) => {
    if (
      value == null ||
      value === '' ||
      !model.fields.some((f) => f.key === key && f.mask.includes('1'))
    )
      return true
    const input = typeof value === 'object' && 'input' in value ? value.input : value
    if (input == null || input === '') return true
    if (Array.isArray(input)) return input.includes(row[key])
    if (key === 'type' || typeof row[key] === 'boolean' || typeof row[key] === 'number')
      return String(row[key]) === String(input)
    return String(row[key] ?? '')
      .toLowerCase()
      .includes(String(input).toLowerCase())
  })
}
export async function favoriteSource(request: DataRequest) {
  const { table, id, method, body, query, tail } = request
  const model =
    request.model ?? (await api<Model>('/meta/' + table, 'GET', undefined, request.options))
  const kind = favoriteKind(model)
  if (tail === 'logs') return { rows: [], total: 0 }
  if (tail) throw new Error('收藏表单不支持此操作')
  const rows = await favoriteRows(table, model, request.options)
  const row = rows.find((row) => row.id === id)
  if (id != null && !row) throw new Error('收藏不存在或当前用户无权访问')
  if (method === 'GET') {
    if (row) return row
    const filters = JSON.parse(query.get('filter') || '{}')
    const matches = rows.filter((row) => matchesFavorite(row, filters, model))
    const directions = query.get('direction')?.split(',') ?? []
    const orders = (query.get('sort') ?? '')
      .split(',')
      .filter((key) => model.fields.some((f) => f.key === key && f.mask.includes('1')))
    if (orders.length)
      matches.sort((a, b) => {
        for (const [i, key] of orders.entries()) {
          const left = a[key],
            right = b[key]
          const delta =
            typeof left === 'number' && typeof right === 'number'
              ? left - right
              : String(left ?? '').localeCompare(String(right ?? ''))
          if (delta) return directions[i] === 'desc' ? -delta : delta
        }
        return 0
      })
    const size = Math.min(100, Math.max(1, Number(query.get('page_size')) || 20))
    const start = Math.max(
      0,
      Number(query.get('start') ?? ((Number(query.get('page')) || 1) - 1) * size) || 0,
    )
    return {
      rows: matches.slice(start, start + size),
      total: matches.length,
      start,
      page_size: size,
    }
  }
  const { _version, ...values } = (body ?? {}) as Record<string, unknown>
  const version = method === 'DELETE' ? Number(query.get('version')) : _version
  const allowed = method === 'DELETE' ? 'D' : row ? 'M' : 'A'
  if (!model.mask.includes(allowed) || (row && !row.writable)) throw new Error('此收藏只读')
  if (row && version !== row.version) throw new Error('收藏已修改，请刷新')
  const result = await api<{ id: number }>(managePath(table, kind), 'POST', {
    id: kind === 'menu' ? 0 : (id ?? 0),
    table: row?.table,
    version: row ? version : 0,
    delete: method === 'DELETE',
    create: !row && method === 'POST',
    values,
  })
  window.dispatchEvent(new Event('xhsky-favorites-changed'))
  return { id: kind === 'menu' ? menuID(String(row?.table ?? values.table)) : result.id }
}
export const dataSources = { 'favorites.menu': favoriteSource, 'favorites.link': favoriteSource }
