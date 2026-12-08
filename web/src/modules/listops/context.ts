import type { ParentRecord, Row } from '../../api'

export interface LoadedListContext {
  table: string
  appliedQuery: {
    filter: Record<string, unknown>
    sort: string
    direction: string
  }
  /** Applied child-grid quick search, included in the full export result. */
  exportFilter?: Record<string, unknown>
  qlcId?: number
  page: number
  pageSize: number
  rows: { id: string }[]
  parent?: { table: string; id: string }
}

export interface ListContext extends LoadedListContext {
  selectedIds: string[]
  hasUnsavedChanges: boolean
}

// Freeze a JSON-only snapshot. Pending query inputs never enter an operation context.
function freeze<T>(value: T): T {
  if (value && typeof value === 'object') {
    Object.freeze(value)
    for (const child of Object.values(value)) freeze(child)
  }
  return value
}

export function loadedListContext(
  table: string,
  filter: Record<string, unknown>,
  sort: string,
  direction: string,
  qlcId: number | undefined,
  page: number,
  pageSize: number,
  rows: Row[],
  parent?: ParentRecord,
): LoadedListContext {
  return freeze(
    JSON.parse(
      JSON.stringify({
        table,
        appliedQuery: { filter, sort, direction },
        qlcId,
        page,
        pageSize,
        rows: rows.map((row) => ({ id: String(row.id) })),
        parent: parent ? { table: parent.table, id: String(parent.id) } : undefined,
      }),
    ) as LoadedListContext,
  )
}

export function completeListContext(loaded: LoadedListContext, rows: Row[]): LoadedListContext {
  return freeze({ ...loaded, rows: rows.map((row) => ({ id: String(row.id) })) })
}

export function listContext(
  loaded: LoadedListContext,
  selected: Row[],
  dirtyCount: number,
): ListContext {
  const pageIds = new Set(loaded.rows.map((row) => row.id))
  return freeze({
    ...loaded,
    selectedIds: [...new Set(selected.map((row) => String(row.id)))].filter((id) =>
      pageIds.has(id),
    ),
    hasUnsavedChanges: dirtyCount > 0,
  })
}

export function scopeQuery(context: ListContext, scope: 'page' | 'selected' | 'result') {
  if (context.hasUnsavedChanges) throw new Error('请先保存或取消列表修改')
  const ids =
    scope === 'page'
      ? context.rows.map((row) => row.id)
      : scope === 'selected'
        ? context.selectedIds
        : []
  const query = new URLSearchParams({
    scope,
    filter: JSON.stringify(context.appliedQuery.filter),
    sort: context.appliedQuery.sort,
    direction: context.appliedQuery.direction,
  })
  if (ids.length) query.set('ids', ids.join(','))
  if (context.parent) {
    query.set('parent_table', context.parent.table)
    query.set('parent_id', context.parent.id)
  }
  return query
}
