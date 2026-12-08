import type { ListResult, ListScreen } from '../api/screens'
import { useLatestRequest, isCancelled } from './useLatestRequest'
import { listLegends } from '../components/list/optionStyles'
import { listTree } from '../modules/tree/tree'
import { dataApi as api } from '../views/dataSources'
import { resolveTablePage } from '../views/tablePages'
import { conditionDescription } from '../components/common/conditionDescription'
import { useListColumns } from './useListColumns'
import {
  loadedListContext,
  completeListContext,
  listContext,
  type LoadedListContext,
} from '../modules/listops/context'
import type { ListProps, ListEmit } from './listTypes'
import { computed, onMounted, onUnmounted, ref, watch, nextTick } from 'vue'
import { type GridApi, type SortChangedEvent } from 'ag-grid-community'
import { Modal } from '@arco-design/web-vue'
import { Message } from '../components/common/messages'
import { listVisible, type Model, type Row, type Field } from '../api'
import { gridSort, layoutSort, nextSort, useListSort } from './useListSort'
import { readListPreferences, writeListPreferences } from './listPreferences'
import { useListDrafts } from './useListDrafts'
import { adjacentStart, scrollStart, type ScrollKind } from './useListPaging'

// One list (or child table): query, paging, sorting, drafts and view switching. Sorting,
// drafts and paging rules live in useListSort / useListDrafts / useListPaging (P4).
export function useListTable(props: ListProps, emit: ListEmit) {
  const modelReads = useLatestRequest()
  const rowReads = useLatestRequest()
  const model = ref<Model>()
  const customPage = computed(
    () => props.allowCustomPage && resolveTablePage(model.value?.page, model.value?.page_target),
  )
  const rows = ref<Row[]>([])
  const total = ref(0)
  /** 总合计 belongs to the latest completed list query only. */
  const subtotal = ref<Record<string, unknown>>()
  const subtotalLoading = ref(false)
  /** Server notice for the query (e.g. ISBIG table needs a condition). */
  const notice = ref('')
  // Original paging is a row offset (pc.scrollPage / gridcontrol.scrollPage): the end button
  // shows the last `size` rows (start = total - size), not an aligned page.
  const start = ref(0)
  const page = computed(() => Math.floor(start.value / size.value) + 1)
  // 30 s without a result shows the original timeout box (刷新页面 / 再等等).
  const timedOut = ref(false)
  // Child-table quick search (gridcontrol.quickSearch).
  const quick = ref<{ key: string; value: string }>()
  // List pages default to 20 rows (user 2026-11-10); detail child tables keep 10 (Y line).
  const defaultSize = props.compact ? 10 : 20
  const size = ref(defaultSize)
  const layoutID = ref<number>()
  const filters = ref<Record<string, unknown>>({})
  const selected = ref<Row[]>([])
  const error = ref('')
  const loading = ref(false)
  const grid = ref<GridApi>()
  const sorting = useListSort(grid)
  // Per-browser memory of the sort and column widths. Child tables share their table's name, so
  // they keep the default layout.
  const prefKey = props.compact ? undefined : props.table
  // Widths the user dragged to, applied through the column definitions so every column rebuild keeps them.
  const remembered = ref<Record<string, number>>(
    (prefKey ? readListPreferences(prefKey)?.widths : undefined) ?? {},
  )
  const { sort, direction, syncGridSort, sortPriority } = sorting
  const configOpen = ref(false)
  const editing = ref(!!props.compact)
  const drafts = useListDrafts({
    props,
    model,
    rows,
    grid,
    editing,
    error,
    parentQuery,
    reload: () => load(),
  })
  const { changes, saving, dirtyCount, confirmDiscard, changed, stageNewRow, saveChanges } = drafts
  const appliedFilters = ref<Record<string, unknown>>({})
  const loadedContext = ref<LoadedListContext>()
  const operationContext = computed(() =>
    loadedContext.value
      ? listContext(loadedContext.value, selected.value, dirtyCount.value)
      : undefined,
  )
  // 当前过滤设置 in the original wording (QueryUtils.toSQLClauseDesc).
  const filterSummary = computed(() => {
    const parts: string[] = []
    for (const [key, v] of Object.entries(appliedFilters.value)) {
      const f = model.value?.fields.find((field) => field.key === key)
      const desc = conditionDescription(f?.label ?? key, f, v)
      if (desc) parts.push(desc)
    }
    if (quick.value?.value.trim()) {
      const f = model.value?.fields.find((field) => field.key === quick.value!.key)
      parts.push(conditionDescription(f?.label ?? quick.value.key, f, { input: quick.value.value }))
    }
    return parts.join(' 并且 ') || '无（全部记录）'
  })
  const legends = computed(() =>
    listLegends(model.value, layout.value, !!props.parent, editing.value),
  )
  function toggleEditing() {
    if (props.readonly) return
    grid.value?.stopEditing()
    if (dirtyCount.value) {
      error.value = '请先保存或取消列表修改'
      return
    }
    editing.value = !editing.value
    grid.value?.refreshCells({ force: true })
    // Inline choices load when editing starts (P3), then the editors are redrawn.
    if (editing.value)
      loadInlineChoices()
        .then(() => grid.value?.refreshCells({ force: true }))
        .catch((e: Error) => (error.value = e.message))
  }
  const cancelChanges = drafts.cancelChanges
  function favorite() {
    Modal.confirm({
      title: '是否添加到我的收藏夹？',
      content: model.value?.label ?? props.table,
      okText: '确认添加',
      cancelText: '取消',
      onOk: async () => {
        try {
          await api('/favorites', 'POST', { table: props.table })
          Message.success('已加入我的收藏夹')
          window.dispatchEvent(new Event('xhsky-favorites-changed'))
        } catch (e) {
          error.value = (e as Error).message
          throw e
        }
      },
    })
  }

  async function refreshModel(id?: number) {
    if (dirtyCount.value) {
      error.value = '请先保存或取消列表修改'
      return
    }
    const signal = modelReads.start()
    const next = await api<Model>(`/meta/${props.table}`, 'GET', undefined, { signal })
    if (signal.aborted) return
    model.value = next
    layoutID.value = id ?? model.value.default_layout
    changeLayout()
  }
  function applyView(id: number) {
    if (dirtyCount.value) {
      error.value = '请先保存或取消列表修改'
      return
    }
    layoutID.value = id
    changeLayout()
  }
  const layout = computed(
    () => model.value?.layouts.find((l) => l.id === layoutID.value) || model.value?.layouts[0],
  )
  const { columns, loadInlineChoices, picking, fieldEditing } = useListColumns(
    props,
    emit,
    model,
    layout,
    editing,
    changes,
    drafts.rememberOriginal,
  )
  async function reloadRows() {
    await load()
    await loadInlineChoices()
  }
  const conditions = computed(() =>
    (layout.value?.conditions ?? [])
      .map((s) => model.value?.fields.find((f) => f.key === s.key))
      .filter((f): f is Field => !!f),
  )
  // Quick-search columns: the child grid's displayed columns except the parent key.
  const quickFields = computed(() =>
    (layout.value?.selections ?? [])
      .map((s) => model.value?.fields.find((f) => f.key === s.key))
      .filter(
        (f): f is Field =>
          !!f &&
          listVisible(f, !!props.parent) &&
          f.physical !== false &&
          !f.original.includes(';') &&
          !(props.parent && f.reference_name === props.parent.table),
      ),
  )
  function parentQuery() {
    return props.parent ? `&parent_table=${props.parent.table}&parent_id=${props.parent.id}` : ''
  }
  const firstIds = ref<number[]>([])
  const highlightedIds = ref<number[]>([])
  let highlightTimer: ReturnType<typeof setTimeout> | undefined
  async function showCopies(ids: number[]) {
    if (dirtyCount.value) return
    firstIds.value = ids
    start.value = 0
    const expected = request + 1
    await loadUsing(appliedFilters.value, false, undefined, ids)
    if (disposed || request !== expected || error.value) return
    return rows.value.some((row) => ids.includes(row.id))
  }
  let request = 0
  let disposed = false
  let deferredPageChange = false
  function load(): Promise<void> {
    if (customPage.value) return Promise.resolve()
    return loadUsing(appliedFilters.value)
  }
  async function loadUsing(
    queryFilters: Record<string, unknown>,
    preserveSelection = false,
    initial?: ListResult,
    selectCopies: number[] = [],
  ): Promise<void> {
    if (disposed) return
    if (dirtyCount.value) {
      error.value = '请先保存或取消列表修改'
      return
    }
    const selectedIDs = new Set(preserveSelection ? selected.value.map((row) => row.id) : [])
    for (const id of selectCopies) selectedIDs.add(id)
    clearTimeout(highlightTimer)
    highlightedIds.value = []
    const seq = ++request
    const signal = rowReads.start()
    loading.value = true
    subtotal.value = undefined
    subtotalLoading.value = false
    error.value = ''
    timedOut.value = false
    const timer = setTimeout(() => {
      if (seq === request && loading.value) timedOut.value = true
    }, 30000)
    try {
      const requested = loadedListContext(
        props.table,
        queryFilters,
        sort.value,
        direction.value,
        layoutID.value,
        page.value,
        size.value,
        [],
        props.parent,
      )
      const requestFilter: Record<string, unknown> = { ...requested.appliedQuery.filter }
      if (quick.value?.value.trim()) requestFilter[quick.value.key] = { quick: quick.value.value }
      const query = new URLSearchParams({
        start: String(start.value),
        page_size: String(requested.pageSize),
        filter: JSON.stringify(requestFilter),
      })
      for (const id of firstIds.value) query.append('first_id', String(id))
      // An unknown page key (url) shows the generic list, so its rows are needed.
      if (props.allowCustomPage && !(model.value?.page && !customPage.value))
        query.set('custom_page', '1')
      if (sort.value) {
        query.set('sort', sort.value)
        query.set('direction', direction.value)
      }
      if (listTree(model.value, props.compact)) query.set('tree', '1')
      if (props.parent) {
        query.set('parent_table', props.parent.table)
        query.set('parent_id', String(props.parent.id))
      }
      const data =
        initial ??
        (await api<ListResult>(`/data/${props.table}?${query}`, 'GET', undefined, { signal }))
      if (signal.aborted || seq !== request || dirtyCount.value) return
      start.value = data.start ?? Math.max(0, start.value)
      rows.value = data.rows
      highlightedIds.value = data.rows
        .filter((row) => selectCopies.includes(row.id))
        .map((row) => row.id)
      if (highlightedIds.value.length) {
        highlightTimer = setTimeout(() => {
          highlightedIds.value = []
        }, 3000)
      }
      total.value = data.total
      subtotal.value = data.subtotal
      notice.value = data.message ?? ''
      if (
        !data.message &&
        model.value?.fields.some((f) => f.summethod === 'sum' && f.type === 'number')
      ) {
        subtotalLoading.value = true
        query.set('subtotal', 'only')
        // A refresh must not share an older in-flight aggregate for the same conditions.
        query.set('subtotal_request', String(seq))
        void loadSubtotal(query.toString(), seq, signal)
      }
      appliedFilters.value = JSON.parse(JSON.stringify(requested.appliedQuery.filter))
      loadedContext.value = completeListContext(
        { ...requested, exportFilter: requestFilter },
        data.rows,
      )
      emit('loaded', Object.keys(requestFilter).length === 0 ? data.total : undefined)
      await nextTick()
      if (seq !== request) return
      if (grid.value && !grid.value.isDestroyed())
        grid.value.forEachNode((node) => node.setSelected(selectedIDs.has(node.data?.id)))
      selected.value = data.rows.filter((row) => selectedIDs.has(row.id))
    } catch (e) {
      if (seq === request && !isCancelled(e)) {
        error.value = (e as Error).message
        if (listTree(model.value, props.compact)) {
          rows.value = []
          total.value = 0
          selected.value = []
          loadedContext.value = undefined
        }
      }
    } finally {
      clearTimeout(timer)
      if (seq === request) {
        loading.value = false
        timedOut.value = false
      }
    }
  }
  // Separate aggregate request: never delays or fails the rows, and uses the frozen query.
  async function loadSubtotal(query: string, seq: number, signal: AbortSignal) {
    try {
      const data = await api<{ subtotal?: Record<string, unknown> }>(
        `/data/${props.table}?${query}`,
        'GET',
        undefined,
        { signal },
      )
      if (seq === request && !disposed && !signal.aborted) subtotal.value = data.subtotal
    } catch {
      if (seq === request && !disposed && !signal.aborted) subtotal.value = undefined
    } finally {
      if (seq === request && !disposed && !signal.aborted) subtotalLoading.value = false
    }
  }
  /** Timeout box “刷新页面”: abandon the pending request and query again. */
  function timeoutRefresh() {
    ++request
    loading.value = false
    timedOut.value = false
    load()
  }
  /** Timeout box “再等等”. */
  function timeoutWait() {
    timedOut.value = false
  }
  async function initialize() {
    const signal = modelReads.start()
    try {
      const query = new URLSearchParams({
        screen: '1',
        compact: props.compact ? '1' : '0',
        filter: JSON.stringify({ ...props.initialFilter }),
      })
      if (props.allowCustomPage) query.set('custom_page', '1')
      if (props.initialLayout) query.set('initial_layout', String(props.initialLayout))
      if (props.parent) {
        query.set('parent_table', props.parent.table)
        query.set('parent_id', String(props.parent.id))
      }
      const data = await api<ListScreen>(`/data/${props.table}?${query}`, 'GET', undefined, {
        signal,
      })
      if (signal.aborted) return
      model.value = data.model
      size.value = data.query.page_size
      layoutID.value = data.query.layout
      editing.value =
        !!props.compact &&
        !props.readonly &&
        model.value.embedded_edit !== false &&
        model.value.mask.includes('M') &&
        !props.relation?.locked_operations?.includes('M')
      // A drill-down supplies the whole query. A saved view can contribute extra
      // defaults to the first screen; in that case fetch rows for the exact drill.
      const drillFilter = props.initialFilter
      const extraDefaults =
        drillFilter && Object.keys(data.query.filter).some((key) => !(key in drillFilter))
      filters.value = drillFilter ? { ...drillFilter } : data.query.filter
      const initialSort = { sort: data.query.sort, direction: data.query.direction }
      sorting.set(props.initialLayout ? initialSort : (preferredSort() ?? initialSort))
      if (customPage.value) {
        appliedFilters.value = data.query.filter
        return
      }
      syncGridSort()
      await loadUsing(
        filters.value,
        false,
        extraDefaults || (props.allowCustomPage && data.model.page) ? undefined : data,
      )
      if (!signal.aborted) await loadInlineChoices()
    } catch (e) {
      if (!isCancelled(e)) error.value = (e as Error).message
    }
  }
  async function search() {
    if (!(await confirmDiscard())) return
    firstIds.value = []
    selected.value = []
    start.value = 0
    loadUsing(filters.value)
  }
  async function quickSearch(key: string | undefined, value: string) {
    if (!(await confirmDiscard())) return
    quick.value = key ? { key, value } : undefined
    firstIds.value = []
    selected.value = []
    start.value = 0
    loadUsing(appliedFilters.value)
  }
  async function refresh() {
    if (!(await confirmDiscard())) return
    return load()
  }
  function clearFilters() {
    filters.value = {}
    search()
  }
  function reset() {
    filters.value = { ...layout.value?.defaults }
    search()
  }
  async function sortColumn(key: string, multi: boolean) {
    if (!(await confirmDiscard())) return
    firstIds.value = []
    sorting.set(nextSort(sorting.state(), key, multi))
    syncGridSort()
    savePreferences()
    selected.value = []
    loadUsing(appliedFilters.value)
  }
  function sortChanged(event: SortChangedEvent) {
    // Column creation and API synchronization can omit QLC order fields that
    // are deliberately absent from the visible grid. Only user gestures replace them.
    if (sorting.isRestoring() || event.source !== 'uiColumnSorted') return
    const next = gridSort(event)
    if (next.sort === sort.value && next.direction === direction.value) return
    if (dirtyCount.value) {
      syncGridSort()
      confirmDiscard().then((ok) => {
        if (!ok) return
        firstIds.value = []
        sorting.set(next)
        syncGridSort()
        savePreferences()
        selected.value = []
        loadUsing(appliedFilters.value)
      })
      return
    }
    firstIds.value = []
    sorting.set(next)
    savePreferences()
    selected.value = []
    loadUsing(appliedFilters.value)
  }
  function preferredSort() {
    return prefKey ? readListPreferences(prefKey)?.sort : undefined
  }
  function columnWidths(): Record<string, number> {
    return Object.fromEntries(
      (grid.value?.getColumnState() ?? []).flatMap((column) =>
        typeof column.width === 'number' ? [[column.colId, column.width]] : [],
      ),
    )
  }
  function savePreferences() {
    if (!prefKey || !grid.value || grid.value.isDestroyed()) return
    writeListPreferences(prefKey, {
      sort: { sort: sort.value, direction: direction.value },
      widths: columnWidths(),
    })
  }
  function resized() {
    remembered.value = columnWidths()
    savePreferences()
  }
  function columnsReady() {
    syncGridSort()
  }
  function applyLayoutSort() {
    sorting.set(layoutSort(model.value, layout.value))
    syncGridSort()
  }
  watch(grid, syncGridSort)
  function changeLayout() {
    if (grid.value?.isDestroyed()) return
    if (dirtyCount.value) {
      layoutID.value = loadedContext.value?.qlcId
      error.value = '请先保存或取消列表修改'
      return
    }
    selected.value = []
    filters.value = { ...layout.value?.defaults }
    start.value = 0
    firstIds.value = []
    applyLayoutSort()
    loadUsing(filters.value)
  }
  async function turnPage(value: number) {
    if (!(await confirmDiscard())) return
    selected.value = []
    start.value = Math.max(0, (value - 1) * size.value)
    loadUsing(appliedFilters.value)
  }
  /** Original 首页 / 上页 / 下页 / 末页 buttons. */
  async function scroll(kind: ScrollKind) {
    const next = scrollStart(kind, start.value, size.value, total.value)
    if (next === undefined) return
    if (!(await confirmDiscard())) return
    selected.value = []
    start.value = next
    loadUsing(appliedFilters.value)
  }
  async function adjacent(id: number, delta: number) {
    if (dirtyCount.value || loading.value) {
      error.value = '请先保存或取消列表修改'
      return
    }
    const index = rows.value.findIndex((row) => row.id === id)
    if (index < 0) return
    const same = rows.value[index + delta]
    if (same) return same
    const target = adjacentStart(delta, start.value, size.value, rows.value.length, total.value)
    if (target === undefined) return
    const oldStart = start.value
    start.value = target
    await loadUsing(appliedFilters.value)
    if (error.value) {
      start.value = oldStart
      return
    }
    return delta > 0 ? rows.value[0] : rows.value.at(-1)
  }
  async function pageSize(value: number) {
    if (!(await confirmDiscard())) return
    selected.value = []
    // Changing 行/页 keeps the current start row (scrollPage with the range select).
    size.value = value
    loadUsing(appliedFilters.value)
  }
  async function remove() {
    if (props.readonly) return
    if (!selected.value.length) return
    const ids = selected.value.map((r) => r.id)
    Modal.confirm({
      title: `删除 ${ids.length} 条记录？`,
      content: '删除后无法恢复。被子表或其他记录引用的数据会被阻止删除。',
      okText: '确认删除',
      cancelText: '取消',
      onOk: async () => {
        try {
          for (const id of ids) {
            if (id < 0) {
              delete changes.value[id]
              rows.value = rows.value.filter((r) => r.id !== id)
              continue
            }
            const row = selected.value.find((item) => item.id === id)
            const version = row?._version ?? row?.version
            const result = await api<{ message?: string }>(
              `/data/${props.table}/${id}${version != null ? '?version=' + version : ''}`,
              'DELETE',
            )
            Message.success(result.message ?? '删除成功')
          }
          await load()
        } catch (e) {
          error.value = (e as Error).message
          await load()
          throw e
        }
      },
    })
  }
  watch(
    [() => props.table, () => props.parent?.table, () => props.parent?.id],
    () => {
      ++request
      firstIds.value = []
      deferredPageChange = false
      rowReads.cancel()
      subtotal.value = undefined
      subtotalLoading.value = false
      loadedContext.value = undefined
      selected.value = []
      changes.value = {}
      rows.value = []
      start.value = 0
      quick.value = undefined
      filters.value = {}
      appliedFilters.value = {}
      void initialize()
    },
    { immediate: true },
  )

  async function policyChanged() {
    const signal = modelReads.start()
    const table = props.table
    try {
      const next = await api<Model>(`/meta/${table}`, 'GET', undefined, { signal })
      if (signal.aborted || disposed || props.table !== table) return
      deferredPageChange =
        !!props.allowCustomPage &&
        (dirtyCount.value > 0 || saving.value) &&
        (next.page !== model.value?.page ||
          next.page_target?.table !== model.value?.page_target?.table)
      model.value = deferredPageChange
        ? { ...next, page: model.value?.page, page_target: model.value?.page_target }
        : next
      if (customPage.value) {
        ++request
        rowReads.cancel()
        selected.value = []
        return
      }
      if (!next.layouts.some((item) => item.id === layoutID.value))
        layoutID.value = next.default_layout
      const allowed = new Set(next.fields.map((field) => field.key))
      const prune = (values: Record<string, unknown>) =>
        Object.fromEntries(Object.entries(values).filter(([key]) => allowed.has(key)))
      filters.value = prune(filters.value)
      sorting.prune(allowed)
      syncGridSort()
      if (dirtyCount.value) return
      // Reauthorize the displayed result without applying pending query inputs
      // or resetting the frozen operation context to the layout's defaults.
      await loadUsing(prune(appliedFilters.value), true)
      await loadInlineChoices()
    } catch (e) {
      if (signal.aborted || isCancelled(e)) return
      model.value = undefined
      rows.value = []
      error.value = (e as Error).message
    }
  }
  watch([dirtyCount, saving], ([count, busy]) => {
    if (deferredPageChange && !count && !busy) void policyChanged()
  })
  onMounted(() => window.addEventListener('xhsky-policy-changed', policyChanged))
  onUnmounted(() => {
    disposed = true
    clearTimeout(highlightTimer)
    ++request
    window.removeEventListener('xhsky-policy-changed', policyChanged)
  })
  return {
    showCopy: (id: number) => showCopies([id]),
    showCopies,
    highlightedIds,
    firstIds,
    adjacent,
    model,
    customPage,
    picking,
    fieldEditing,
    rows,
    total,
    subtotal,
    subtotalLoading,
    notice,
    page,
    start,
    size,
    timedOut,
    timeoutRefresh,
    timeoutWait,
    scroll,
    quickSearch,
    refresh,
    layoutID,
    filters,
    selected,
    error,
    loading,
    grid,
    configOpen,
    editing,
    dirtyCount,
    saving,
    conditions,
    quickFields,
    columns,
    filterSummary,
    operationContext,
    legends,
    changed,
    saveChanges,
    stageNewRow,
    stageExistingRow: drafts.stageExistingRow,
    toggleEditing,
    cancelChanges,
    favorite,
    refreshModel,
    applyView,
    changeLayout,
    turnPage,
    pageSize,
    remove,
    search,
    reset,
    clearFilters,
    load,
    sortChanged,
    sortColumn,
    sortPriority,
    columnsReady,
    resized,
    remembered,
    reloadRows,
  }
}
