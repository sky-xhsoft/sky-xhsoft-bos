import { computed, ref } from 'vue'
import { api, defaultForm, visible, type Field, type Model } from '../../api'
import { randomKey } from '../../api/randomKey'
import { objectFieldGroups } from '../../components/object/objectFieldGroups'
import { updateDependentValues } from '../catalog/references'
import type { Outcome, Plan, PlanRow } from './types'

type Values = Record<string, unknown>
export interface CopyDraft {
  source: PlanRow
  values: Values
  details: boolean
  savedId?: number
  error?: string
}

const blank = (value: unknown) => value == null || String(value).trim() === ''
export function canCopyDetails(row: PlanRow) {
  const details = row.details ?? []
  return (
    details.some((d) => d.readable && d.creatable && d.count > 0) &&
    !details.some((d) => d.copy_blocked || (d.readable && d.count > 0 && !d.creatable))
  )
}

export function useMultiCopy(
  plan: Plan,
  model: Model,
  parentKey?: string,
  parentId?: string,
  uniqueKeys: string[][] = [],
) {
  const writable = new Set(plan.fields.filter((f) => f.create).map((f) => f.key))
  const unique = new Set(plan.copy_unique ?? [])
  const fields = model.fields
    .filter((f) => visible(f, true))
    .map((f) =>
      writable.has(f.key) && f.key !== parentKey
        ? f
        : { ...f, mask: f.mask.slice(0, 1) + '0' + f.mask.slice(2) },
    )
  const groups = objectFieldGroups(fields, model)
  const columns = fields.filter(
    (f) => f.physical || (f.original.includes(';') && f.key === model.dk),
  )
  const displayKey = [model.dk, 'description', model.ak, 'name'].find(
    (key) => key && key !== 'id' && columns.some((f) => f.key === key),
  )
  const combinations = uniqueKeys
    .filter((keys) => keys.length > 1)
    .map((keys) => keys.map((key) => columns.find((f) => f.key === key)))
    .filter((group): group is Field[] => group.every((f) => f !== undefined))
  const compact = [
    ...new Set([
      ...columns.filter((f) => f.key === displayKey),
      ...columns.filter((f) => unique.has(f.key)),
      ...combinations.flat(),
      ...columns.filter(generated),
    ]),
  ]
  const name = ['name', model.ak, ...unique]
    .map((key) => columns.find((f) => f.key === key))
    .find((f) => f?.type === 'text' && !f.reference && writable.has(f.key) && f.key !== parentKey)
  function generated(f: Field) {
    return (
      (f.key === 'orderno' && f.type === 'number' && writable.has(f.key) && !unique.has(f.key)) ||
      f.obtain === 'sheetNo'
    )
  }
  const drafts = ref<CopyDraft[]>(
    plan.rows.map((source) => {
      const values = { ...defaultForm(model), ...source.draft }
      for (const f of fields) {
        if (f.reference && values[f.key] != null && values[f.key] === source.record.values[f.key]) {
          values[f.key + '_label'] = source.record.values[f.key + '_label']
        }
      }
      if (parentKey && parentId) values[parentKey] = parentId
      return { source, values, details: false }
    }),
  )
  const remaining = computed(() => drafts.value.filter((d) => !d.savedId))
  const suffix = ref('_copy')
  function sourceLabel(d: CopyDraft) {
    const values = d.source.record.values
    const label = [displayKey, model.ak, 'description', 'name']
      .map((key) => key && (values[key + '_label'] ?? values[key]))
      .find((v) => !blank(v))
    return (label || model.label) + ' #' + d.source.record.id
  }
  const requiredInputs = fields.filter(
    (f) =>
      writable.has(f.key) &&
      (unique.has(f.key) || f.required) &&
      !generated(f) &&
      f.display_type !== 'check',
  )
  const missingByIndex = computed(
    () =>
      new Map(
        remaining.value.map((d) => [
          d.source.index,
          requiredInputs.filter((f) => blank(d.values[f.key])),
        ]),
      ),
  )
  function missing(d: CopyDraft) {
    return missingByIndex.value.get(d.source.index) ?? []
  }
  function copiedFieldCount(d: CopyDraft) {
    return fields.filter(
      (f) =>
        !generated(f) &&
        !unique.has(f.key) &&
        d.source.draft[f.key] != null &&
        Object.hasOwn(d.source.record.values, f.key) &&
        JSON.stringify(d.source.record.values[f.key]) === JSON.stringify(d.source.draft[f.key]),
    ).length
  }
  function status(d: CopyDraft) {
    if (d.error) return '失败：' + d.error
    const labels = missing(d).map((f) => f.label)
    return labels.length ? '待填写：' + labels.join('、') : '就绪'
  }
  function change(d: CopyDraft, values: Values) {
    d.values = values
    d.error = undefined
  }
  function setField(d: CopyDraft, key: string, value: unknown) {
    change(d, updateDependentValues(fields, d.values, key, value))
  }
  function fillNames() {
    if (!name) return
    for (const d of remaining.value) {
      const original = d.source.record.values[name.key]
      if (blank(d.values[name.key]) && !blank(original))
        setField(d, name.key, String(original) + suffix.value)
    }
  }
  let attempt: { body: string; key: string } | undefined
  async function execute() {
    const body = {
      rows: drafts.value.map((d) =>
        Object.fromEntries(
          Object.entries(d.values).filter(
            ([key, value]) =>
              writable.has(key) &&
              value !== undefined &&
              (value !== null || Object.hasOwn(d.source.draft, key)),
          ),
        ),
      ),
      detail_rows: drafts.value.filter((d) => d.details).map((d) => d.source.index),
    }
    const fingerprint = JSON.stringify(body)
    if (!attempt || attempt.body !== fingerprint) attempt = { body: fingerprint, key: randomKey() }
    const out = await api<Outcome>(`/a/operations/${plan.id}/execute`, 'POST', {
      ...body,
      key: attempt.key,
    })
    // A transport error retains its key. A completed attempt can retry an unchanged
    // failed row after the underlying conflict or permission issue is resolved.
    attempt = undefined
    const results = new Map(out.rows.map((r) => [r.index, r]))
    const saved: number[] = []
    for (const d of remaining.value) {
      const result = results.get(d.source.index)
      if (result?.success && Number(result.id) > 0 && !out.rolled_back) {
        d.savedId = Number(result.id)
        saved.push(d.savedId)
      } else {
        d.error = result?.error || out.message || '未收到该行的成功回执，请重试'
      }
    }
    return saved
  }
  return {
    columns,
    displayKey,
    combinations,
    compact,
    unique,
    fields,
    writable,
    groups,
    name,
    suffix,
    remaining,
    sourceLabel,
    generated,
    copiedFieldCount,
    missing,
    status,
    change,
    setField,
    fillNames,
    execute,
  }
}
