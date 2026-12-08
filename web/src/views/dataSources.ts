import { api, type Model } from '../api'
import { layoutSort } from '../composables/useListSort'
import type { ListScreen } from '../api/screens'
import type { ApiOptions } from '../api/client'
export type DataRequest = {
  section: string
  table: string
  id?: number
  tail?: string
  query: URLSearchParams
  method: string
  body?: unknown
  model?: Model
  options?: ApiOptions
}
export type DataSource = (request: DataRequest) => Promise<unknown>
/** Modules register adapters by the published model.source_key (sys_table.source_key). */
type SourceModule = { dataSources: Record<string, DataSource> }
const sources = new Map<string, DataSource>()
for (const module of Object.values(
  import.meta.glob<SourceModule>('../modules/*/dataSources.ts', { eager: true }),
)) {
  for (const [key, source] of Object.entries(module.dataSources)) {
    if (sources.has(key)) throw new Error('重复数据源：' + key)
    sources.set(key, source)
  }
}
/**
 * Table key to source_key. A published model (GET /meta/{table}, or a first
 * screen) is authoritative; the authorized menu (GET /menu) only pre-registers
 * entries, so a form opened from a link or home widget still finds its adapter.
 */
const sourceTables = new Map<string, string>()

export function registerSourceTables(items: { table: string; source_key?: string }[]) {
  for (const item of items) if (item.source_key) sourceTables.set(item.table, item.source_key)
}

/** Registers (or clears) the adapter of a published model by its source_key. */
export function registerModelSource(table: string, model: Pick<Model, 'source_key'> | undefined) {
  if (!model) return
  if (model.source_key) sourceTables.set(table, model.source_key)
  else sourceTables.delete(table)
}

function controlledSource(table: string): DataSource | undefined {
  const key = sourceTables.get(table)
  return key ? sources.get(key) : undefined
}

export function hasControlledDataSource(table: string): boolean {
  return !!controlledSource(table)
}

// Controlled sources adapt existing authorized APIs; ordinary tables keep the metadata API.
export function dataApi<T>(
  path: string,
  method = 'GET',
  body?: unknown,
  options?: ApiOptions,
): Promise<T> {
  const url = new URL(path, 'http://xhsky.local')
  const [, section, table, id, tail] = url.pathname.split('/')
  const source = table && controlledSource(table)
  const screen = section === 'data' && method === 'GET' && url.searchParams.get('screen') === '1'
  if (source && screen) {
    return sourceScreen(source, {
      section,
      table,
      id: id ? Number(id) : undefined,
      query: url.searchParams,
      method,
      options,
    }) as Promise<T>
  }
  if (table && !source && (screen || (section === 'meta' && !id && method === 'GET')))
    return registeredRead<T>(path, method, body, options, {
      section,
      table,
      id: id ? Number(id) : undefined,
      query: url.searchParams,
      method,
      options,
    })
  if (source && section === 'data')
    return source({
      section,
      table,
      id: id ? Number(id) : undefined,
      tail,
      query: url.searchParams,
      method,
      body,
      options,
    }) as Promise<T>
  return options ? api<T>(path, method, body, options) : api<T>(path, method, body)
}

// A model read registers the table's source; a first screen of a controlled
// form returns only its model ({model, controlled}) and continues in the adapter.
async function registeredRead<T>(
  path: string,
  method: string,
  body: unknown,
  options: ApiOptions | undefined,
  request: DataRequest,
): Promise<T> {
  const result = await (options ? api<T>(path, method, body, options) : api<T>(path, method, body))
  if (request.section === 'meta') {
    registerModelSource(request.table, result as Model | undefined)
    return result
  }
  const screen = result as { model?: Model; controlled?: boolean } | undefined
  registerModelSource(request.table, screen?.model)
  const source = controlledSource(request.table)
  if (screen?.controlled && screen.model && source)
    return sourceScreen(source, request, screen.model) as Promise<T>
  return result
}

// Controlled sources keep their existing authorized service adapter.
async function sourceScreen(source: DataSource, request: DataRequest, known?: Model) {
  const model =
    known ?? (await api<Model>(`/meta/${request.table}`, 'GET', undefined, request.options))
  registerModelSource(request.table, model)
  request = { ...request, model }
  if (request.id != null) return { model, record: await source(request) }
  const initial = request.query.get('initial_layout')
  const layout =
    model.layouts.find(
      (layout) => layout.id === (initial ? Number(initial) : model.default_layout),
    ) ?? (initial ? undefined : model.layouts[0])
  if (initial && (!layout || layout.id <= 0)) throw new Error('受管视图不可用')
  const state: ListScreen['query'] = {
    filter: { ...layout?.defaults, ...JSON.parse(request.query.get('filter') || '{}') },
    ...layoutSort(model, layout),
    page_size: Math.min(
      100,
      Math.max(
        1,
        Number(model.display?.list.pagesize) || (request.query.get('compact') === '1' ? 10 : 20),
      ),
    ),
    layout: layout?.id ?? model.default_layout,
  }
  const query = new URLSearchParams(request.query)
  query.set('filter', JSON.stringify(state.filter))
  query.set('page_size', String(state.page_size))
  query.set('start', '0')
  if (state.sort) {
    query.set('sort', state.sort)
    query.set('direction', state.direction)
  }
  return { ...((await source({ ...request, query })) as object), model, query: state }
}
