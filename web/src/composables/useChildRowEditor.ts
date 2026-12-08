import { recordLocks } from './recordLocks'
import { savedMessage } from '../api/metadataDraft'
import { computed, onUnmounted, ref, watch } from 'vue'
import {
  api,
  defaultForm,
  editable,
  payload,
  visible,
  type Model,
  type ParentRecord,
  type Row,
} from '../api'
import { useCloseGuard } from '../components/common/closeScope'
import { Message } from '../components/common/messages'
import { validateObject } from '../components/object/validation'

export interface ChildRowProps {
  model: Model
  table: string
  parent?: ParentRecord
  foreignKey?: string
  readonly?: boolean
  blocked?: boolean
}
export type ChildRowEmit = {
  (event: 'saved'): void
  (event: 'staged', values: Record<string, unknown>): void
  (event: 'updated', row: Row, values: Record<string, unknown>): void
  (event: 'error', message: string): void
}

/** The legacy eo_ panel reads a full row, independently of the list's projection. */
export function useChildRowEditor(props: ChildRowProps, emit: ChildRowEmit) {
  const opened = ref(false)
  const recordID = ref<number | null>(null)
  const form = ref<Record<string, unknown>>({})
  const original = ref<Record<string, unknown>>({})
  const baseline = ref('')
  const clearAfter = ref(true)
  const quickSave = ref(true)
  const error = ref('')
  const busy = ref(false)
  const saving = ref(false)
  let generation = 0
  const isNew = computed(() => recordID.value === null)
  const fixedKey = computed(
    () =>
      props.foreignKey ??
      props.model.fields.find((f) => f.reference_name === props.parent?.table)?.key,
  )
  const fields = computed(() =>
    props.model.fields
      .map((field) =>
        recordLocks(original.value)['field.' + field.key] ? { ...field, modifiable: false } : field,
      )
      .filter(
        (f) =>
          visible(f, isNew.value) &&
          (!f.key.startsWith('virtual_') ||
            f.original.includes(';') ||
            f.display_type === 'blank' ||
            f.display_type === 'hr') &&
          !f.embed_hide &&
          (!isNew.value ||
            editable(f, true) ||
            f.display_type === 'blank' ||
            f.display_type === 'hr'),
      ),
  )
  const canSave = computed(
    () =>
      !props.readonly &&
      !props.blocked &&
      props.model.mask?.includes(isNew.value ? 'A' : 'M') &&
      form.value._writable !== false &&
      (form.value._permissions as { M?: boolean } | undefined)?.M !== false &&
      (isNew.value || !recordLocks(original.value).M),
  )
  const snapshot = () => JSON.stringify(payload(props.model, form.value, isNew.value))
  const hasDirty = () => snapshot() !== baseline.value
  useCloseGuard(hasDirty, () => saving.value)
  function initialize() {
    recordID.value = null
    form.value = defaultForm(props.model)
    if (props.parent && fixedKey.value) form.value[fixedKey.value] = props.parent.id
    original.value = {}
    baseline.value = snapshot()
    error.value = ''
  }
  function cancel() {
    if (busy.value) return
    initialize()
    opened.value = false
  }
  async function activate(id: number | null) {
    if (busy.value || props.blocked || hasDirty()) {
      Message.warning('请先保存或取消子表修改')
      return
    }
    if (id === null) {
      if (props.readonly || !props.model.mask?.includes('A')) return
      initialize()
      opened.value = true
      return
    }
    const seq = ++generation
    busy.value = true
    error.value = ''
    try {
      const row = await api<Row>(`/data/${props.table}/${id}${parentQuery()}`)
      if (seq !== generation) return
      recordID.value = id
      form.value = row
      original.value = structuredClone(row)
      baseline.value = snapshot()
      opened.value = true
    } catch (e) {
      error.value = (e as Error).message
    } finally {
      if (seq === generation) busy.value = false
    }
  }
  function parentQuery() {
    return props.parent
      ? `?parent_table=${encodeURIComponent(props.parent.table)}&parent_id=${props.parent.id}`
      : ''
  }
  async function save() {
    if (busy.value || !canSave.value) return
    const values = payload(props.model, form.value, isNew.value, original.value)
    error.value =
      Object.values(
        validateObject(
          { ...props.model, fields: fields.value },
          form.value,
          isNew.value,
          values,
          original.value,
        ),
      )[0]?.replace('为必填项', '不能为空') ?? ''
    if (error.value) return
    if (!quickSave.value) {
      if (isNew.value) emit('staged', JSON.parse(JSON.stringify(values)))
      else emit('updated', JSON.parse(JSON.stringify(form.value)) as Row, values)
      if (!isNew.value || clearAfter.value) initialize()
      else baseline.value = snapshot()
      return
    }
    busy.value = true
    saving.value = true
    try {
      const creating = isNew.value
      const path = `/data/${props.table}${creating ? '' : '/' + recordID.value}${parentQuery()}`
      await api(path, creating ? 'POST' : 'PATCH', values)
      Message.success(savedMessage(props.model, creating ? '新增行已保存' : '行修改已保存'))
      if (!creating || clearAfter.value) initialize()
      else baseline.value = snapshot()
      emit('saved')
    } catch (e) {
      error.value = (e as Error).message
      emit('error', error.value)
    } finally {
      saving.value = false
      busy.value = false
    }
  }
  watch(
    [() => props.model.name, () => props.parent?.table, () => props.parent?.id],
    () => {
      generation++
      busy.value = false
      initialize()
    },
    { immediate: true },
  )
  onUnmounted(() => generation++)
  return {
    opened,
    recordID,
    form,
    fields,
    fixedKey,
    isNew,
    canSave,
    clearAfter,
    quickSave,
    error,
    busy,
    hasDirty,
    activate,
    cancel,
    save,
  }
}
