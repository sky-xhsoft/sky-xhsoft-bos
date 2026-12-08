import { recordLocks } from './recordLocks'
import { useLatestRequest, isCancelled } from './useLatestRequest'
import { computed, onUnmounted, ref, watch } from 'vue'
import { Modal } from '@arco-design/web-vue'
import { api, type Model, type ParentRecord, type Row, type Tab } from '../api'
import { useObjectEditor } from './useObjectEditor'
import { useCloseGuard } from '../components/common/closeScope'
import { Message } from '../components/common/messages'

/** One-to-one lifecycle and writes; props remain reactive and the host owns rendering. */
export function useOneToOneChild(
  props: { relation: Tab; parent: ParentRecord; readonly?: boolean },
  loaded: (total: number) => void,
) {
  const editor = useObjectEditor()
  const { model, form, groups, logGroups, current, dirty, error, loading, saving, viewOnly } =
    editor
  const emptyModel = ref<Model>()
  const finding = ref(false)
  const deleting = ref(false)
  const initializing = ref(false)
  const found = ref(false)
  const conflict = ref(false)
  let generation = 0
  const reads = useLatestRequest()
  const parentQuery = () =>
    `?parent_table=${encodeURIComponent(props.parent.table)}&parent_id=${props.parent.id}`
  const busy = computed(
    () => finding.value || loading.value || saving.value || deleting.value || initializing.value,
  )
  const isNew = computed(() => current.value?.id === null)
  const locked = computed(() => !isNew.value && !!recordLocks(form.value).M)
  const canSave = computed(
    () =>
      !props.readonly &&
      !viewOnly.value &&
      !locked.value &&
      !props.relation.locked_operations?.includes(isNew.value ? 'A' : 'M') &&
      !!model.value?.mask.includes(isNew.value ? 'A' : 'M'),
  )
  const canCreate = computed(
    () =>
      !props.readonly &&
      !props.relation.locked_operations?.includes('A') &&
      (!!emptyModel.value?.mask.includes('A') || !!emptyModel.value?.initialize_empty),
  )
  const canDelete = computed(
    () =>
      !props.readonly &&
      !recordLocks(form.value).D &&
      !props.relation.locked_operations?.includes('D') &&
      !isNew.value &&
      !!model.value?.mask.includes('D'),
  )
  useCloseGuard(
    () => dirty.value,
    () => saving.value || deleting.value || initializing.value,
  )
  async function load() {
    const seq = ++generation
    const signal = reads.start()
    // The old record may have been deleted. Ignore its pending policy refreshes.
    current.value = undefined
    finding.value = true
    found.value = false
    conflict.value = false
    error.value = ''
    try {
      const [metadata, result] = await Promise.all([
        api<Model>(`/meta/${props.relation.table}`, 'GET', undefined, { signal }),
        api<{ total: number; rows: Row[] }>(
          `/data/${props.relation.table}${parentQuery()}&page_size=2`,
          'GET',
          undefined,
          { signal },
        ),
      ])
      if (signal.aborted || seq !== generation) return
      emptyModel.value = metadata
      if (result.total > 1) {
        conflict.value = true
        error.value = '此一对一关联存在多条记录，请先清理重复数据后刷新'
      } else if (result.total === 1) {
        await editor.open(props.relation.table, result.rows[0]!.id, props.parent)
        if (signal.aborted || seq !== generation) return
        found.value = !error.value
      }
      loaded(result.total)
    } catch (e) {
      if (seq === generation && !isCancelled(e)) error.value = (e as Error).message
    } finally {
      if (seq === generation) finding.value = false
    }
  }
  async function create() {
    if (!canCreate.value || busy.value || conflict.value) return
    if (emptyModel.value?.initialize_empty) {
      initializing.value = true
      try {
        await api(`/data/${props.relation.table}/initialize${parentQuery()}`, 'POST')
        await load()
        viewOnly.value = false
      } catch (e) {
        error.value = (e as Error).message
      } finally {
        initializing.value = false
      }
      return
    }
    await editor.open(props.relation.table, null, props.parent)
    if (error.value) return
    found.value = true
    dirty.value = true
  }
  async function validate() {
    if (!dirty.value) return true
    if (busy.value || !canSave.value) return false
    return editor.validate()
  }
  async function save() {
    if (!dirty.value) return true
    if (busy.value || !canSave.value) return false
    return persist()
  }
  async function persist() {
    const saved = await editor.save()
    if (saved) await load()
    return !!saved
  }
  async function cancel() {
    if (busy.value) return
    dirty.value = false
    await load()
  }
  function remove() {
    if (!canDelete.value || busy.value || dirty.value) return
    Modal.confirm({
      title: `删除${props.relation.label}？`,
      content: '删除后可重新新建关联档案。',
      okText: '确认删除',
      cancelText: '取消',
      onOk: async () => {
        deleting.value = true
        try {
          const version = form.value.version == null ? '' : `&version=${form.value.version}`
          await api(
            `/data/${props.relation.table}/${current.value!.id}${parentQuery()}${version}`,
            'DELETE',
          )
          Message.success('关联档案已删除')
          await load()
        } catch (e) {
          error.value = (e as Error).message
          throw e
        } finally {
          deleting.value = false
        }
      },
    })
  }
  watch([() => props.relation.table, () => props.parent.table, () => props.parent.id], load, {
    immediate: true,
  })
  onUnmounted(() => generation++)
  return {
    model,
    form,
    groups,
    logGroups,
    dirty,
    error,
    loading,
    viewOnly,
    finding,
    busy,
    isNew,
    locked,
    canSave,
    canCreate,
    canDelete,
    found,
    save,
    validate,
    create,
    cancel,
    remove,
    load,
  }
}
