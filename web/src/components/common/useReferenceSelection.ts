import { computed, ref, watch, type Ref as VueRef } from 'vue'
import { api, type Field, type Ref, type Row } from '../../api'
import { referenceParams } from '../../modules/catalog/references'
import { Message } from './messages'
import type { ReferenceRule, ReferenceSelection } from './referenceSelection'

type Preview = {
  included: number
  excluded: number
  ids: number[]
  excluded_ids: number[]
}

export type ReferencePreview = Preview

/**
 * Multi-select result of a lookup (object_query.js multi_result): chosen records with 包含 /
 * 不包含, condition rules for large “添加全部”, and the server preview that resolves rules for
 * the visible candidates. Split from ReferencePicker (P4).
 */
export function useReferenceSelection(options: {
  field: () => Field
  referenceRecord: () => Record<string, unknown> | undefined
  visible: () => boolean
  rows: VueRef<Row[]>
  error: VueRef<string>
}) {
  const selected = ref<Record<number, Ref>>({})
  const excluded = ref<Record<number, boolean>>({})
  /** The 排除 checkbox: new additions become exclusions. */
  const exclude = ref(false)
  const removing = ref<number[]>([])
  const rules = ref<ReferenceRule[]>([])
  const preview = ref<Preview>()
  const previewBusy = ref(false)
  let previewRequest = 0

  const selectedIDs = computed(() => Object.keys(selected.value).map(Number))
  const checkedIDs = computed(() => [
    ...new Set([
      ...selectedIDs.value,
      ...(preview.value?.ids ?? []),
      ...(preview.value?.excluded_ids ?? []),
    ]),
  ])
  const includedCount = computed(() => selectedIDs.value.filter((id) => !excluded.value[id]).length)
  const excludedCount = computed(() => selectedIDs.value.length - includedCount.value)
  /** “* 多选结果:” line: 包含(a),不包含(b). */
  const resultText = computed(() =>
    Object.values(selected.value)
      .map((item) => `${excluded.value[item.id] ? '不包含' : '包含'}(${item.label})`)
      .concat(
        rules.value
          .filter((r) => r.filter)
          .map((r) => `${r.exclude ? '不包含' : '包含'}(${r.label})`),
      )
      .join(','),
  )

  watch(
    [rules, options.rows],
    async () => {
      const request = ++previewRequest
      if (!options.visible() || !rules.value.length) {
        preview.value = undefined
        previewBusy.value = false
        return
      }
      previewBusy.value = true
      try {
        const field = options.field()
        const candidates = [
          ...new Set([...options.rows.value.map((row) => row.id), ...selectedIDs.value]),
        ]
        const aggregate: Preview = { included: 0, excluded: 0, ids: [], excluded_ids: [] }
        const snapshot = JSON.parse(JSON.stringify(rules.value))
        for (let index = 0; index < Math.max(1, candidates.length); index += 100) {
          const data = await api<Preview>(
            `/references/${field.reference}/selection-preview?${referenceParams(field, options.referenceRecord()).replace(/^&/, '')}`,
            'POST',
            { rules: snapshot, candidates: candidates.slice(index, index + 100) },
          )
          if (request !== previewRequest || !options.visible()) return
          aggregate.included = data.included
          aggregate.excluded = data.excluded
          aggregate.ids.push(...data.ids)
          aggregate.excluded_ids.push(...data.excluded_ids)
        }
        preview.value = aggregate
        for (const id of selectedIDs.value) {
          if (aggregate.ids.includes(id)) excluded.value[id] = false
          else if (aggregate.excluded_ids.includes(id)) excluded.value[id] = true
        }
      } catch (e) {
        if (request === previewRequest) options.error.value = (e as Error).message
      } finally {
        if (request === previewRequest) previewBusy.value = false
      }
    },
    { deep: true },
  )

  /** Start from the field's current value when the lookup opens. */
  function reset(value: unknown, modelLabel?: string) {
    selected.value = {}
    excluded.value = {}
    removing.value = []
    const v = value as ReferenceSelection | null
    rules.value = JSON.parse(JSON.stringify(v?.rules ?? []))
    exclude.value = !!v?.exclude
    if (v?.ids)
      for (const [i, id] of v.ids.entries()) {
        selected.value[id] = { id, label: v.labels?.[i] ?? String(id) }
        excluded.value[id] = !!v.exclude
      }
    else if (typeof value === 'number')
      selected.value[value] = { id: value, label: modelLabel || String(value) }
    for (const [i, id] of (v?.excluded_ids ?? []).entries()) {
      selected.value[id] = { id, label: v?.excluded_labels?.[i] ?? String(id) }
      excluded.value[id] = true
    }
  }
  function rememberRule(rule: ReferenceRule) {
    if (!rules.value.length) {
      if (includedCount.value)
        rules.value.push({ ids: selectedIDs.value.filter((id) => !excluded.value[id]) })
      if (excludedCount.value)
        rules.value.push({
          ids: selectedIDs.value.filter((id) => excluded.value[id]),
          exclude: true,
        })
    }
    rules.value.push(rule)
  }
  function invert(id: number) {
    excluded.value[id] = !excluded.value[id]
    if (rules.value.length) rules.value.push({ ids: [id], exclude: excluded.value[id] })
  }
  /**
   * The page's checkboxes changed to `keys`: checked rows join with the current 排除 state,
   * unchecked rows leave; a row already held with the opposite condition stays and warns
   * (object_query.return_content “已被选择 / 已被排除”).
   */
  function check(keys: (string | number)[], rowRef: (row: Row) => Ref) {
    const ids = keys.map(Number)
    for (const r of options.rows.value) {
      if (ids.includes(r.id)) {
        if (
          !selected.value[r.id] &&
          (preview.value?.ids.includes(r.id) || preview.value?.excluded_ids.includes(r.id))
        )
          continue
        if (selected.value[r.id] && !!excluded.value[r.id] !== exclude.value) {
          Message.warning(
            `${selected.value[r.id]!.label}${excluded.value[r.id] ? '已被排除' : '已被选择'}`,
          )
          continue
        }
        if (!selected.value[r.id]) {
          excluded.value[r.id] = exclude.value
          if (rules.value.length) rules.value.push({ ids: [r.id], exclude: exclude.value })
        }
        selected.value[r.id] = rowRef(r)
      } else {
        if (
          (selected.value[r.id] ||
            preview.value?.ids.includes(r.id) ||
            preview.value?.excluded_ids.includes(r.id)) &&
          rules.value.length
        )
          rules.value.push({
            ids: [r.id],
            exclude: !(excluded.value[r.id] || preview.value?.excluded_ids.includes(r.id)),
          })
        delete selected.value[r.id]
        delete excluded.value[r.id]
      }
    }
  }
  /** “添加全部 / 排除全部” with every matching record listed. */
  function addAll(additions: Record<number, Ref>) {
    if (rules.value.length)
      rules.value.push({ ids: Object.keys(additions).map(Number), exclude: exclude.value })
    for (const [key, item] of Object.entries(additions)) {
      const id = Number(key)
      excluded.value[id] = exclude.value
      selected.value[id] = item
    }
  }
  function add(item: Ref) {
    selected.value[item.id] = item
    excluded.value[item.id] = exclude.value
  }
  function removeAll() {
    selected.value = {}
    excluded.value = {}
    rules.value = []
  }
  function removeSelected() {
    for (const id of removing.value) {
      if (rules.value.length) rules.value.push({ ids: [id], exclude: true })
      delete selected.value[id]
      delete excluded.value[id]
    }
    removing.value = []
  }
  /** Nothing chosen and no rule: 确定 refuses (“没有数据需要处理”). */
  const empty = computed(() => !selectedIDs.value.length && !rules.value.length)
  /** The value returned to the field. */
  function result(revision?: number): ReferenceSelection {
    return {
      ...(revision ? { _revision: revision } : {}),
      ...(rules.value.length ? { rules: rules.value } : {}),
      ids: selectedIDs.value.filter((id) => !excluded.value[id]),
      exclude: false,
      excluded_ids: selectedIDs.value.filter((id) => excluded.value[id]),
      excluded_labels: Object.values(selected.value)
        .filter((v) => excluded.value[v.id])
        .map((v) => v.label),
      labels: Object.values(selected.value)
        .filter((v) => !excluded.value[v.id])
        .map((v) => v.label),
    }
  }
  return {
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
    empty,
    reset,
    rememberRule,
    invert,
    check,
    addAll,
    add,
    removeAll,
    removeSelected,
    result,
  }
}
