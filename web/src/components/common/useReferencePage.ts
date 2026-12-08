import { useLatestRequest, isCancelled } from '../../composables/useLatestRequest'
import { computed, ref, watch } from 'vue'
import { api, type Field, type Model, type Ref, type Row } from '../../api'
import type { TableData } from '@arco-design/web-vue'
import { referenceParams, referenceRowLabel } from '../../modules/catalog/references'
import { conditionDescription } from './conditionDescription'
import { Message } from './messages'
import { useReferenceSelection } from './useReferenceSelection'
import type { ReferenceSelection } from './referenceSelection'
export type ReferencePageProps = {
  visible: boolean
  field: Field
  multiple?: boolean
  reserveScrollbar?: boolean
  modelValue?: unknown
  modelLabel?: string
  referenceParentValue?: unknown
  referenceRecord?: Record<string, unknown>
  /** Text already typed in the condition box (search.jsp qdata): prefilled as the AK condition. */
  initialInput?: string
}
export type ReferencePageEvents = {
  'update:visible': [value: boolean]
  confirm: [value: unknown]
  'update:modelValue': [value: unknown]
  jump: [table: string, id: number]
}

export function useReferencePage(
  props: ReferencePageProps,
  emit: <K extends keyof ReferencePageEvents>(event: K, ...args: ReferencePageEvents[K]) => void,
) {
  const pageReads = useLatestRequest()
  const viewReads = useLatestRequest()
  const selectionReads = useLatestRequest()
  const model = ref<Model>()
  const rows = ref<Row[]>([])
  const total = ref(0)
  const page = ref(1)
  const pageSize = ref(10)
  const creating = ref(false)
  const appliedFilters = ref<Record<string, unknown>>({})
  const appliedQuery = ref('')
  let generation = 0
  let request = 0
  const filters = ref<Record<string, unknown>>({})
  const query = ref('')
  const currentFilter = computed(
    () =>
      Object.entries(appliedFilters.value)
        .map(([key, value]) =>
          conditionDescription(
            model.value?.fields.find((f) => f.key === key)?.label ?? key,
            model.value?.fields.find((f) => f.key === key),
            value,
          ),
        )
        .filter(Boolean)
        .join(' 并且 ') || '全部记录',
  )
  const loading = ref(false)
  const error = ref('')
  const selection = useReferenceSelection({
    field: () => props.field,
    referenceRecord: () => props.referenceRecord,
    visible: () => props.visible,
    rows,
    error,
  })
  const {
    selected,
    excluded,
    exclude,
    removing,
    rules,
    preview,
    previewBusy,
    selectedIDs,
    checkedIDs,
    includedCount,
    excludedCount,
    resultText,
    invert,
    removeAll,
    removeSelected,
  } = selection
  const layout = computed(
    () =>
      model.value?.layouts.find((l) => l.id === model.value?.default_layout) ??
      model.value?.layouts[0],
  )
  const conditionFields = computed(
    () =>
      layout.value?.conditions
        .map((s) => model.value?.fields.find((f) => f.key === s.key))
        .filter((f): f is Field => !!f) ?? [],
  )
  function label(row: Row) {
    return referenceRowLabel(model.value, row)
  }
  function rowRef(row: Row): Ref {
    return { id: row.id, label: label(row) }
  }
  async function fetchPage(
    index: number,
    size: number,
    criteria = appliedFilters.value,
    text = appliedQuery.value,
    signal?: AbortSignal,
  ) {
    if (props.field.reference_name) {
      const data = await api<{ rows: Row[]; total: number }>(
        `/data/${props.field.reference_name}?page=${index}&page_size=${size}&reference_labels=1&filter=${encodeURIComponent(JSON.stringify(criteria))}${referenceParams(props.field, props.referenceRecord)}`,
        'GET',
        undefined,
        { signal },
      )
      return data
    }
    const all = await api<Ref[]>(
      `/references/${props.field.reference}?limit=10000&q=${encodeURIComponent(text)}${referenceParams(props.field, props.referenceRecord)}${props.referenceParentValue ? `&parent_id=${Number(props.referenceParentValue)}` : ''}`,
      'GET',
      undefined,
      { signal },
    )
    return {
      rows: all.slice((index - 1) * size, index * size).map((r) => ({ ...r }) as Row),
      total: all.length,
    }
  }
  async function load() {
    const seq = ++request
    const signal = pageReads.start()
    loading.value = true
    error.value = ''
    try {
      const data = await fetchPage(
        page.value,
        pageSize.value,
        appliedFilters.value,
        appliedQuery.value,
        signal,
      )
      if (signal.aborted || seq !== request || !props.visible) return
      rows.value = data.rows
      total.value = data.total
      for (const row of data.rows) if (selected.value[row.id]) selected.value[row.id] = rowRef(row)
    } catch (e) {
      if (seq === request && !isCancelled(e)) error.value = (e as Error).message
    } finally {
      if (seq === request) loading.value = false
    }
  }
  function select(keys: (string | number)[]) {
    if (!props.multiple) {
      // Single lookup (returnRow): choosing a row returns it at once.
      const id = Number(keys[keys.length - 1])
      const row = rows.value.find((r) => r.id === id)
      selected.value = row ? { [id]: rowRef(row) } : {}
      if (row) confirm()
      return
    }
    selection.check(keys, rowRef)
  }
  async function addAll() {
    const opened = generation
    const signal = selectionReads.start()
    const criteria = JSON.parse(JSON.stringify(appliedFilters.value))
    const text = appliedQuery.value
    loading.value = true
    error.value = ''
    try {
      const initial = await fetchPage(1, 100, criteria, text, signal)
      if (signal.aborted) return
      if (initial.total > 500) {
        if (!signal.aborted && generation === opened && props.visible)
          selection.rememberRule({
            filter: criteria,
            exclude: exclude.value,
            label: currentFilter.value,
            count: initial.total,
          })
        return
      }
      const additions: Record<number, Ref> = {}
      for (let i = 1; i <= Math.ceil(initial.total / 100); i++) {
        const data = i === 1 ? initial : await fetchPage(i, 100, criteria, text, signal)
        if (signal.aborted) return
        for (const row of data.rows) additions[row.id] = rowRef(row)
      }
      if (!signal.aborted && generation === opened && props.visible) selection.addAll(additions)
    } catch (e) {
      if (generation === opened && !isCancelled(e)) error.value = (e as Error).message
    } finally {
      if (generation === opened) loading.value = false
    }
  }
  async function created(id: number) {
    const opened = generation
    const signal = selectionReads.start()
    try {
      const candidates = await api<Ref[]>(
        `/references/${props.field.reference}?id=${id}&limit=1${referenceParams(props.field, props.referenceRecord)}`,
        'GET',
        undefined,
        { signal },
      )
      if (signal.aborted || opened !== generation || !props.visible || !creating.value) return
      if (!candidates.length) throw new Error('新增记录不满足当前引用条件，请调整条件后查找')
      if (!props.multiple) selected.value = {}
      selection.add(candidates[0]!)
      creating.value = false
      // A single lookup returns the new record directly.
      if (!props.multiple) return confirm()
      await load()
    } catch (e) {
      if (!signal.aborted && opened === generation) {
        creating.value = false
        error.value = (e as Error).message
      }
    }
  }

  function doubleClick(row: TableData) {
    // Multiple: open the record (oq.mo); single: return it (returnRow).
    if (props.multiple) {
      if (props.field.reference_name) emit('jump', props.field.reference_name, Number(row.id))
      return
    }
    selected.value = { [Number(row.id)]: rowRef(row as Row) }
    confirm()
  }
  function clickRow(row: TableData) {
    if (props.multiple) return
    selected.value = { [Number(row.id)]: rowRef(row as Row) }
    confirm()
  }
  function resizePage(size: number) {
    pageSize.value = size
    turnPage(1)
  }
  function search() {
    appliedFilters.value = JSON.parse(JSON.stringify(filters.value))
    appliedQuery.value = query.value
    page.value = 1
    load()
  }
  function turnPage(value: number) {
    page.value = value
    load()
  }
  // A radio click fires both the row click and the selection change: return only once.
  let confirmed = false
  function confirm() {
    if (confirmed) return
    if (props.multiple && selection.empty.value) {
      // oq.return_result: nothing chosen.
      Message.warning('没有数据需要处理')
      return
    }
    if (props.multiple)
      emit('confirm', selection.result((props.modelValue as ReferenceSelection)?._revision))
    else emit('confirm', selectedIDs.value[0] ?? null)
    confirmed = true
    emit('update:visible', false)
  }
  watch(
    () => props.visible,
    async (value) => {
      generation++
      pageReads.cancel()
      selectionReads.cancel()
      const signal = viewReads.start()
      request++
      confirmed = false
      if (!value) {
        creating.value = false
        return
      }
      loading.value = true
      rows.value = []
      filters.value = {}
      query.value = ''
      page.value = 1
      error.value = ''
      selection.reset(props.modelValue, props.modelLabel)
      const opened = generation
      model.value = undefined
      try {
        const loaded = props.field.reference_name
          ? await api<Model>(`/meta/${props.field.reference_name}`, 'GET', undefined, { signal })
          : undefined
        if (signal.aborted || opened !== generation || !props.visible) return
        model.value = loaded
        filters.value = { ...layout.value?.defaults }
        const akField = conditionFields.value.find((f) => f.key === loaded?.ak)
        if (props.initialInput?.trim() && akField)
          filters.value[akField.key] = { input: props.initialInput.trim() }
        appliedFilters.value = JSON.parse(JSON.stringify(filters.value))
        appliedQuery.value = ''
        await load()
      } catch (e) {
        if (!signal.aborted && opened === generation) {
          error.value = (e as Error).message
          loading.value = false
        }
      }
    },
    { immediate: true },
  )

  return {
    model,
    rows,
    total,
    page,
    pageSize,
    creating,
    filters,
    query,
    currentFilter,
    loading,
    error,
    selected,
    excluded,
    exclude,
    removing,
    rules,
    preview,
    previewBusy,
    selectedIDs,
    checkedIDs,
    includedCount,
    excludedCount,
    resultText,
    invert,
    removeAll,
    removeSelected,
    layout,
    conditionFields,
    rowRef,
    load,
    select,
    addAll,
    created,
    doubleClick,
    clickRow,
    resizePage,
    search,
    turnPage,
    confirm,
  }
}
