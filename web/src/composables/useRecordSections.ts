import { recordLocks } from './recordLocks'
import type { RecordCounts } from '../api/screens'
import { computed, onScopeDispose, ref, watch, type Ref } from 'vue'
import { api, type Model, type Tab } from '../api'
import { dateTimeText } from '../components/common/dateTime'
import type { useObjectEditor } from './useObjectEditor'

type Editor = ReturnType<typeof useObjectEditor>

/** Arrow / Home / End keys move between the record's section tabs. */
export function sectionKeydown(event: KeyboardEvent) {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  const tabs = [
    ...(event.currentTarget as HTMLElement).querySelectorAll<HTMLButtonElement>(
      'button:not(:disabled)',
    ),
  ]
  const index = tabs.indexOf(event.target as HTMLButtonElement)
  const next =
    event.key === 'Home'
      ? 0
      : event.key === 'End'
        ? tabs.length - 1
        : (index + (event.key === 'ArrowRight' ? 1 : -1) + tabs.length) % tabs.length
  event.preventDefault()
  tabs[next]?.click()
  tabs[next]?.focus()
}

/**
 * Sections of an open record (fields / child tables / logs): the active section, child row
 * counts for the tab labels, and returning to the fields when a save reports field errors.
 */
export function useRecordSections(
  editor: Editor,
  childDirty: () => boolean | undefined,
  tabs: Ref<Tab[]> = computed(() => editor.model.value?.tabs ?? []),
  initialCounts?: Ref<Record<string, number>>,
  preferredSection?: () => string | undefined,
) {
  const { current, loading, saving, error } = editor
  const objectSection = ref('fields')
  const childCounts = ref<Record<string, number>>({})
  let generation = 0
  const countRequests = new Map<string, AbortController>()
  function cancelCounts() {
    for (const request of countRequests.values()) request.abort()
    countRequests.clear()
  }
  onScopeDispose(cancelCounts)
  function releaseCount(table: string) {
    const request = countRequests.get(table)
    countRequests.delete(table)
    if (request && ![...countRequests.values()].includes(request)) request.abort()
  }
  async function readCounts(tables: string[]) {
    const view = current.value
    if (!view?.id || loading.value || !tables.length) return
    const epoch = generation
    const request = new AbortController()
    for (const table of tables) {
      releaseCount(table)
      countRequests.set(table, request)
    }
    try {
      const data = await api<RecordCounts>(
        `/data/${view.table}/${view.id}/counts`,
        'GET',
        undefined,
        { signal: request.signal },
      )
      if (request.signal.aborted || current.value !== view || generation !== epoch) return
      for (const table of tables) {
        if (countRequests.get(table) === request && data.counts[table] !== undefined)
          childCounts.value[table] = data.counts[table]!
      }
    } catch {
      /* A child can independently deny read access. */
    }
  }
  async function refreshChildCount(table: string, unfilteredTotal?: number) {
    if (!current.value?.id || loading.value || !tabs.value.some((child) => child.table === table))
      return
    if (unfilteredTotal !== undefined) {
      releaseCount(table)
      childCounts.value[table] = unfilteredTotal
      return
    }
    await readCounts([table])
  }
  function changeSection(key: string | number) {
    if (loading.value || saving.value) return
    if (String(key) === objectSection.value) return
    if (childDirty()) {
      error.value = '请先保存或取消子表修改'
      return
    }
    objectSection.value = String(key)
  }
  watch(
    [
      () => current.value?.table,
      () => current.value?.id,
      loading,
      tabs,
      () => initialCounts?.value,
    ],
    ([table, id, busy], [previousTable, previousID, wasBusy]) => {
      generation++
      cancelCounts()
      if (busy) return
      // A policy refresh (e.g. saving an option row) or a late FILTER response can
      // replace tabs on the same record. Keep a still-valid selected child visible.
      const validSections = ['fields', 'logs', ...tabs.value.map((child) => child.table)]
      const preferred = preferredSection?.()
      if (
        table !== previousTable ||
        id !== previousID ||
        wasBusy ||
        !validSections.includes(objectSection.value)
      )
        objectSection.value = preferred && validSections.includes(preferred) ? preferred : 'fields'
      childCounts.value = { ...initialCounts?.value }
      if (!initialCounts) void readCounts(tabs.value.map((child) => child.table))
    },
  )
  watch(editor.fieldErrors, (errors) => {
    if (Object.keys(errors).length) objectSection.value = 'fields'
  })
  return { objectSection, childCounts, changeSection, refreshChildCount }
}

/** Apply the published row locks to both the form and its toolbar. */
export function useRecordAccess(editor: Editor, locked: Ref<boolean>) {
  const { viewOnly, current, model, form } = editor
  const statusLocked = computed(() => !!(current.value?.id && recordLocks(form.value).M))
  const objectReadonly = computed(() => viewOnly.value || locked.value || statusLocked.value)
  const fieldsReadonly = computed(
    () =>
      objectReadonly.value ||
      !!(
        model.value &&
        current.value &&
        !model.value.mask.includes(current.value.id === null ? 'A' : 'M')
      ),
  )
  const toolbarModel = computed<Model | undefined>(
    () =>
      model.value && {
        ...model.value,
        mask: [...model.value.mask]
          .filter(
            (op) =>
              !(locked.value && 'AM'.includes(op)) &&
              !(current.value?.id && recordLocks(form.value)[op]),
          )
          .join(''),
      },
  )
  const auditText = computed(() => {
    const values = form.value
    const display = (key: string) => {
      const value = values[key + '_label'] ?? values[key]
      if (value == null || value === '') return '—'
      return key.endsWith('date') ? dateTimeText(value) : String(value)
    }
    return `创建：${display('ownerid')} ${display('creationdate')} · 修改：${display('modifierid')} ${display('modifieddate')}`
  })
  return { objectReadonly, fieldsReadonly, toolbarModel, auditText }
}
