import { computed, ref } from 'vue'
import { api, type Model } from '../../api'
import type { Scope } from './ScopeEditor.vue'

import type { RelationPolicy } from './RelationPolicyEditor.vue'

export interface Grant {
  relation_policy?: RelationPolicy
  directory_id: number
  permission: number
  scope: Scope
  fkfilters?: Scope[]
  filterdesc: string
  label: string
  table: string
  subsystem_id: number
  subsystem: string
  category_id: number
  category: string
}
export interface LastModified {
  at: string
  actor: string
}
export interface Matrix {
  group_id: number
  name: string
  description: string
  version: number
  last_modified?: LastModified | null
  rows: Grant[]
}
export type Chip = 'all' | 'granted' | 'ungranted' | 'scoped' | 'changed'
export interface Selection {
  subsystem?: number
  category?: number
}

export const bits = [
  { bit: 1, label: '读' },
  { bit: 2, label: '写(增删改)' },
  { bit: 4, label: '提交' },
  { bit: 8, label: '反提交' },
  { bit: 16, label: '批量导出' },
]

const operators: Record<string, string> = {
  eq: '等于',
  ne: '不等于',
  gt: '大于',
  gte: '大于等于',
  lt: '小于',
  lte: '小于等于',
  in: '包含在',
  notIn: '不包含在',
  contains: '文字包含',
  isNull: '为空',
  notNull: '非空',
}
const contexts: Record<string, string> = {
  userId: '当前用户',
  clientId: '当前客户',
  orgId: '当前组织',
  orgAndDescendants: '当前组织及下级',
}

/** Text for a condition: field label + comparison + value source. */
export function scopeText(scope: Scope | undefined, labels: Record<string, string> = {}): string {
  if (!scope || scope.kind === 'true') return '不限'
  if (scope.kind === 'false') return '不允许任何记录'
  if (scope.kind === 'predicate') {
    const field = labels[scope.field ?? ''] || scope.field || ''
    const op = operators[scope.op ?? ''] ?? scope.op ?? ''
    if (scope.op === 'isNull' || scope.op === 'notNull') return `${field} ${op}`
    const value = scope.context
      ? (contexts[scope.context] ?? scope.context)
      : (scope.values ?? []).join('、')
    return `${field} ${op} ${value}`
  }
  const terms = (scope.terms ?? []).map((t) => {
    const text = scopeText(t, labels)
    return t.terms && t.terms.length > 1 && t.kind !== 'not' ? `(${text})` : text
  })
  if (scope.kind === 'not') return `排除 ${terms.join(' ')}`
  return terms.join(scope.kind === 'and' ? ' 且 ' : ' 或 ')
}
export function hasScope(row: Pick<Grant, 'scope' | 'fkfilters' | 'relation_policy'>) {
  return !!row.relation_policy?.enabled || row.scope.kind !== 'true' || !!row.fkfilters?.length
}
/** Range summary: the description when set, otherwise text generated from the condition. */
export function scopeSummary(
  row: Pick<Grant, 'scope' | 'fkfilters' | 'relation_policy' | 'filterdesc'>,
  labels: Record<string, string> = {},
): string {
  if (row.filterdesc) return row.filterdesc
  if (row.relation_policy?.enabled)
    return `按操作关系范围（${row.relation_policy.rules?.length ?? 0} 条规则）`
  if (row.scope.kind === 'true') return row.fkfilters?.length ? '已设置关联条件' : '不限'
  return scopeText(row.scope, labels)
}

export function permissionState(rows: Grant[], mask: number) {
  const count = rows.filter((r) => (r.permission & mask) === mask).length
  return {
    checked: rows.length > 0 && count === rows.length,
    indeterminate: count > 0 && count < rows.length,
  }
}
/** Any bit also grants read; clearing read or the whole row clears every bit. */
export function applyToggle(rows: Grant[], mask: number, checked: boolean) {
  for (const row of rows) {
    row.permission = checked
      ? row.permission | mask | 1
      : mask === 1 || mask === 31
        ? 0
        : row.permission & ~mask
  }
}
const clone = <T>(value: T): T => (value === undefined ? value : JSON.parse(JSON.stringify(value)))
export function rowChanged(a: Grant, b: Grant) {
  return (
    JSON.stringify(a.relation_policy ?? { enabled: false }) !==
      JSON.stringify(b.relation_policy ?? { enabled: false }) ||
    a.permission !== b.permission ||
    a.filterdesc !== b.filterdesc ||
    JSON.stringify(a.scope) !== JSON.stringify(b.scope) ||
    JSON.stringify(a.fkfilters ?? []) !== JSON.stringify(b.fkfilters ?? [])
  )
}

export function usePermissionDraft() {
  const matrix = ref<Matrix>()
  const snapshot = ref<Grant[]>([])
  const rows = ref<Grant[]>([])
  const copiedFrom = ref<number>()
  const error = ref('')
  const busy = ref(false)
  const search = ref('')
  const chip = ref<Chip>('all')
  const selection = ref<Selection>({})
  const labels = ref<Record<string, Record<string, string>>>({})

  const changedRows = computed(() => {
    const before = new Map(snapshot.value.map((r) => [r.directory_id, r]))
    return rows.value.filter((r) => {
      const old = before.get(r.directory_id)
      return !old || rowChanged(old, r)
    })
  })
  const changed = computed(() => new Set(changedRows.value.map((r) => r.directory_id)))
  const dirty = computed(() => changed.value.size > 0)

  function accept(data: Matrix) {
    matrix.value = data
    snapshot.value = clone(data.rows)
    rows.value = clone(data.rows)
    copiedFrom.value = undefined
  }
  async function load(group: number) {
    busy.value = true
    error.value = ''
    try {
      accept(await api<Matrix>(`/b/groups/${group}/permissions`))
      selection.value = {}
      void loadLabels()
    } catch (e) {
      error.value = (e as Error).message
    } finally {
      busy.value = false
    }
  }
  async function loadLabels() {
    for (const table of new Set(rows.value.filter(hasScope).map((r) => r.table))) {
      if (!table || labels.value[table]) continue
      try {
        const model = await api<Model>(`/meta/${table}`)
        labels.value[table] = Object.fromEntries((model?.fields ?? []).map((f) => [f.key, f.label]))
      } catch {
        labels.value[table] = {}
      }
    }
  }
  function summary(row: Grant) {
    return scopeSummary(row, labels.value[row.table])
  }
  function undo() {
    rows.value = clone(snapshot.value)
    copiedFrom.value = undefined
  }

  const filtered = computed(() => {
    const word = search.value.trim().toLowerCase()
    return rows.value.filter((r) => {
      if (word && !`${r.label} ${r.table}`.toLowerCase().includes(word)) return false
      if (chip.value === 'granted') return r.permission > 0
      if (chip.value === 'ungranted') return r.permission === 0
      if (chip.value === 'scoped') return hasScope(r)
      if (chip.value === 'changed') return changed.value.has(r.directory_id)
      return true
    })
  })
  function inNode(row: Grant, node: Selection) {
    return (
      (node.subsystem === undefined || row.subsystem_id === node.subsystem) &&
      (node.category === undefined || row.category_id === node.category)
    )
  }
  const visible = computed(() => filtered.value.filter((r) => inNode(r, selection.value)))
  function nodeRows(node: Selection) {
    return filtered.value.filter((r) => inNode(r, node))
  }
  const counts = computed(() => ({
    all: rows.value.length,
    granted: rows.value.filter((r) => r.permission > 0).length,
    ungranted: rows.value.filter((r) => r.permission === 0).length,
    scoped: rows.value.filter(hasScope).length,
    changed: changed.value.size,
  }))
  const tree = computed(() => {
    const subsystems = new Map<
      number,
      { id: number; label: string; granted: number; total: number }
    >()
    const categories = new Map<
      number,
      { id: number; label: string; subsystem: number; granted: number; total: number }
    >()
    for (const r of rows.value) {
      const s = subsystems.get(r.subsystem_id) ?? {
        id: r.subsystem_id,
        label: r.subsystem,
        granted: 0,
        total: 0,
      }
      s.total++
      if (r.permission > 0) s.granted++
      subsystems.set(r.subsystem_id, s)
      const c = categories.get(r.category_id) ?? {
        id: r.category_id,
        label: r.category,
        subsystem: r.subsystem_id,
        granted: 0,
        total: 0,
      }
      c.total++
      if (r.permission > 0) c.granted++
      categories.set(r.category_id, c)
    }
    return [...subsystems.values()].map((s) => ({
      id: s.id,
      label: s.label,
      granted: s.granted,
      total: s.total,
      categories: [...categories.values()].filter((c) => c.subsystem === s.id),
    }))
  })
  function toggle(target: Grant[], mask: number, checked: boolean) {
    applyToggle(target, mask, checked)
  }

  function setScope(row: Grant, scope: Scope, description: string, policy?: RelationPolicy) {
    const target = rows.value.find((r) => r.directory_id === row.directory_id)
    if (!target) return
    if (policy) target.relation_policy = clone(policy)
    target.scope = clone(scope)
    target.filterdesc = description
  }
  /** Writes the rows that differ from the other group into the draft. */
  async function copyFrom(group: number) {
    const source = await api<Matrix>(`/b/groups/${group}/permissions`)
    const incoming = new Map(source.rows.map((r) => [r.directory_id, r]))
    let count = 0
    for (const row of rows.value) {
      const from = incoming.get(row.directory_id)
      if (!from || !rowChanged(row, from)) continue
      row.relation_policy = clone(from.relation_policy ?? { enabled: false })
      row.permission = from.permission
      row.scope = clone(from.scope)
      row.fkfilters = clone(from.fkfilters)
      row.filterdesc = from.filterdesc
      count++
    }
    if (count) copiedFrom.value = group
    return count
  }
  async function submit(group: number) {
    if (!matrix.value) return false
    error.value = ''
    busy.value = true
    try {
      await api(`/b/groups/${group}/permissions`, 'PUT', {
        version: matrix.value.version,
        changes: changedRows.value.map((r) => ({
          directory_id: r.directory_id,
          permission: r.permission,
          relation_policy: r.relation_policy,
          scope: r.scope,
          fkfilters: r.fkfilters,
          filterdesc: r.filterdesc,
        })),
        ...(copiedFrom.value ? { copied_from: copiedFrom.value } : {}),
      })
      busy.value = false
      await load(group)
      return !error.value
    } catch (e) {
      error.value = (e as Error).message
      return false
    } finally {
      busy.value = false
    }
  }
  return {
    matrix,
    rows,
    error,
    busy,
    search,
    chip,
    selection,
    changed,
    changedRows,
    dirty,
    filtered,
    visible,
    counts,
    tree,
    copiedFrom,
    load,
    undo,
    summary,
    nodeRows,
    toggle,
    setScope,
    copyFrom,
    submit,
  }
}
