import { ref, type Ref } from 'vue'
import type { GridApi, SortChangedEvent } from 'ag-grid-community'
import type { Layout, Model } from '../api'

export interface SortState {
  sort: string
  direction: string
}

/** Header click (portalcontrol.orderGrid2): reverse an existing column, add with ctrl/alt/shift. */
export function nextSort(current: SortState, key: string, multi: boolean): SortState {
  const keys = current.sort ? current.sort.split(',') : []
  const directions = current.direction.split(',')
  const orders = keys.map((k, i) => ({ key: k, direction: directions[i] ?? 'asc' }))
  const existing = orders.find((order) => order.key === key)
  const next = { key, direction: existing?.direction === 'asc' ? 'desc' : 'asc' }
  if (multi && existing) existing.direction = next.direction
  else if (multi) orders.push(next)
  const result = multi ? orders : [next]
  return {
    sort: result.map((order) => order.key).join(','),
    direction: result.map((order) => order.direction).join(','),
  }
}

/** Sort of the grid after a user gesture, in priority order. */
export function gridSort(event: SortChangedEvent): SortState {
  const columns = event.api
    .getColumnState()
    .filter((c) => c.sort)
    .sort((a, b) => (a.sortIndex ?? 0) - (b.sortIndex ?? 0))
  return {
    sort: columns.map((c) => c.colId).join(','),
    direction: columns.map((c) => c.sort).join(',') || 'asc',
  }
}

/** The view's QLC orders (TABLE.COLUMN, t=false for descending) as field keys. */
export function layoutSort(model: Model | undefined, layout: Layout | undefined): SortState {
  const orders = (layout?.orders ?? []).flatMap((order) => {
    const field = model?.fields.find((f) => model.name.toUpperCase() + '.' + f.original === order.c)
    return field ? [{ key: field.key, direction: order.t === false ? 'desc' : 'asc' }] : []
  })
  return {
    sort: orders.map((order) => order.key).join(','),
    direction: orders.map((order) => order.direction).join(',') || 'asc',
  }
}

/** Sort state of one list and its synchronization with the AG Grid header indicators. */
export function useListSort(grid: Ref<GridApi | undefined>) {
  const sort = ref('')
  const direction = ref('asc')
  let restoring = false
  function set(state: SortState) {
    sort.value = state.sort
    direction.value = state.direction
  }
  function state(): SortState {
    return { sort: sort.value, direction: direction.value }
  }
  function syncGridSort() {
    if (!grid.value || grid.value.isDestroyed()) return
    const keys = sort.value ? sort.value.split(',') : []
    const directions = direction.value.split(',')
    restoring = true
    try {
      grid.value.applyColumnState({
        defaultState: { sort: null, sortIndex: null },
        state: keys.map((colId, sortIndex) => ({
          colId,
          sort: (directions[sortIndex] ?? 'asc') as 'asc' | 'desc',
          sortIndex,
        })),
      })
    } finally {
      restoring = false
    }
  }
  function sortPriority(key: string) {
    const keys = sort.value ? sort.value.split(',') : []
    const index = keys.indexOf(key)
    return keys.length > 1 && index >= 0 ? index + 1 : undefined
  }
  /** Drop orders on fields that are no longer published. */
  function prune(allowed: Set<string>) {
    const keys = sort.value ? sort.value.split(',') : []
    const directions = direction.value.split(',')
    const orders = keys.flatMap((key, i) =>
      allowed.has(key) ? [{ key, direction: directions[i] ?? 'asc' }] : [],
    )
    set({
      sort: orders.map((order) => order.key).join(','),
      direction: orders.map((order) => order.direction).join(',') || 'asc',
    })
  }
  /** Changes reported while applying state are not user gestures. */
  function isRestoring() {
    return restoring
  }
  return { sort, direction, set, state, syncGridSort, sortPriority, prune, isRestoring }
}
