import { savedMessage } from '../api/metadataDraft'
import { computed, ref, type Ref } from 'vue'
import type { CellValueChangedEvent, GridApi } from 'ag-grid-community'
import { Modal } from '@arco-design/web-vue'
import { dataApi as api } from '../views/dataSources'
import { Message } from '../components/common/messages'
import type { Model, Row } from '../api'
import { fieldJsonError, jsonInputField } from '../components/common/jsonDisplay'
import type { ListProps } from './listTypes'

/**
 * Edit-mode drafts of one list: changed cells, staged new rows (negative ids), saving each row
 * independently, and the original discard confirmation (_checkDirty).
 */
export function useListDrafts(options: {
  props: ListProps
  model: Ref<Model | undefined>
  rows: Ref<Row[]>
  grid: Ref<GridApi | undefined>
  editing: Ref<boolean>
  error: Ref<string>
  parentQuery: () => string
  reload: () => Promise<void>
}) {
  const { props, model, rows, grid, editing, error } = options
  const changes = ref<Record<number, Record<string, unknown>>>({})
  const saving = ref(false)
  const jsonOriginals = new Map<string, unknown>()
  const dirtyCount = computed(() => Object.keys(changes.value).length)
  let nextDraftID = -1

  /** "尚未保存更改，你确认要放弃?"; resolves true when clean or discarded. */
  function confirmDiscard(): Promise<boolean> {
    grid.value?.stopEditing?.()
    if (!dirtyCount.value) return Promise.resolve(true)
    return new Promise((resolve) => {
      Modal.confirm({
        title: '提示',
        content: '尚未保存更改，你确认要放弃?',
        okText: '确定',
        cancelText: '取消',
        onOk: () => {
          discard()
          resolve(true)
        },
        onCancel: () => resolve(false),
      })
    })
  }
  function discard() {
    changes.value = {}
    jsonOriginals.clear()
    rows.value = rows.value.filter((row) => row.id > 0)
  }
  function rememberOriginal(id: number, key: string, value: unknown) {
    const originalKey = `${id}.${key}`
    if (value && typeof value === 'object' && !jsonOriginals.has(originalKey))
      jsonOriginals.set(originalKey, value)
  }
  function changed(e: CellValueChangedEvent) {
    if (!e.data || !e.colDef.field || e.newValue === e.oldValue) return
    const key = e.colDef.field
    rememberOriginal(e.data.id, key, e.oldValue)
    changes.value[e.data.id] = { ...(changes.value[e.data.id] ?? {}), [key]: e.newValue }
  }
  function stageNewRow(values: Record<string, unknown>) {
    if (props.readonly || !model.value?.mask.includes('A')) return
    const id = nextDraftID--
    editing.value = true
    rows.value = [...rows.value, { ...values, id } as Row]
    changes.value[id] = values
  }
  function stageExistingRow(row: Row, values: Record<string, unknown>) {
    if (props.readonly || !model.value?.mask.includes('M') || row._writable === false) return
    const target = rows.value.find((r) => r.id === row.id)
    if (!target) return
    for (const key of Object.keys(values)) rememberOriginal(row.id, key, target[key])
    Object.assign(target, row)
    if (row.version != null) target._version = row.version
    changes.value[row.id] = { ...(changes.value[row.id] ?? {}), ...values }
    editing.value = true
    grid.value?.refreshCells({ force: true })
  }
  function jsonFieldError(id: string, values: Record<string, unknown>): string {
    for (const field of model.value?.fields ?? []) {
      if (!Object.hasOwn(values, field.key)) continue
      const value = values[field.key]
      if (
        !jsonInputField(field, value) &&
        !jsonInputField(field, jsonOriginals.get(`${id}.${field.key}`))
      )
        continue
      const invalid = fieldJsonError(field, value)
      if (invalid) return `${field.label}${invalid}`
    }
    return ''
  }
  async function saveChanges() {
    if (saving.value || props.readonly || !editing.value || !dirtyCount.value) return
    grid.value?.stopEditing()
    saving.value = true
    error.value = ''
    const parent = props.parent ? '?' + options.parentQuery().slice(1) : ''
    const versioned = model.value?.fields.some((f) => f.key === 'version')
    try {
      const failures: string[] = []
      for (const [id, values] of Object.entries(changes.value)) {
        const invalid = jsonFieldError(id, values)
        if (invalid) {
          const failed = rows.value.find((row) => String(row.id) === id)
          if (failed) failed._saveError = true
          grid.value?.refreshCells({ force: true })
          failures.push(`记录 ${id}：${invalid}`)
          continue
        }
        try {
          const creating = Number(id) < 0
          const fresh = await api<Row>(
            `/data/${props.table}${creating ? '' : '/' + id}${parent}`,
            creating ? 'POST' : 'PATCH',
            {
              ...values,
              ...(!creating && versioned
                ? { _version: rows.value.find((r) => String(r.id) === id)?._version }
                : {}),
            },
          )
          delete changes.value[Number(id)]
          for (const key of Object.keys(values)) jsonOriginals.delete(`${id}.${key}`)
          if (creating) {
            const row = rows.value.find((r) => String(r.id) === id)
            if (row) Object.assign(row, fresh)
          }
          if (!creating && versioned) {
            try {
              const reread = await api<Row>(`/data/${props.table}/${id}${parent}`)
              Object.assign(
                rows.value.find((r) => String(r.id) === id)!,
                reread,
              )
            } catch {
              const row = rows.value.find((r) => String(r.id) === id)
              if (row) row._writable = false
            }
          }
        } catch (e) {
          const failed = rows.value.find((row) => String(row.id) === id)
          if (failed) failed._saveError = true
          grid.value?.refreshCells({ force: true })
          failures.push(`记录 ${id}：${(e as Error).message}`)
        }
      }
      if (failures.length) {
        error.value = failures.join('；')
        return false
      }
      Message.success(savedMessage(model.value, '列表修改已保存'))
      await options.reload()
      return true
    } finally {
      saving.value = false
    }
  }
  function cancelChanges() {
    changes.value = {}
    jsonOriginals.clear()
    return options.reload()
  }
  return {
    changes,
    saving,
    dirtyCount,
    confirmDiscard,
    discard,
    changed,
    rememberOriginal,
    stageNewRow,
    stageExistingRow,
    saveChanges,
    cancelChanges,
  }
}
