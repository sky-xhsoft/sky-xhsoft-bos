import { recordLocks } from './recordLocks'
import { checkDuplicates } from '../modules/catalog/checkDuplicates'
import { objectFieldGroups } from '../components/object/objectFieldGroups'
import type { ObjectScreen } from '../api/screens'
import { useLatestRequest, isCancelled } from './useLatestRequest'
import { savedMessage } from '../api/metadataDraft'
import { prepareRichtextValidation } from '../components/common/richtextDisplay'
import { dataApi as api } from '../views/dataSources'
import { computed, ref, onMounted, onUnmounted, nextTick, provide, watch } from 'vue'
import { fieldErrorsKey, validateObject } from '../components/object/validation'
import { Modal } from '@arco-design/web-vue'
import { Message } from '../components/common/messages'
import { ApiError, defaultForm, payload, visible, type Model, type Row } from '../api'
import { userOptions } from '../modules/system/options'
type View = import('../api').ObjectView

export function useObjectEditor() {
  const reads = useLatestRequest()
  const policyReads = useLatestRequest()
  const viewOnly = ref(false)
  const listVersion = ref(0)
  const current = ref<View>()
  const stack = ref<View[]>([])
  const model = ref<Model>()
  const form = ref<Record<string, unknown>>({})
  const original = ref<Record<string, unknown>>({})
  const error = ref('')
  const fieldErrors = ref<Record<string, string>>({})
  provide(fieldErrorsKey, fieldErrors)
  async function focusError() {
    // Failed validation/save must release the disabled, inert form before focus.
    saving.value = false
    await nextTick()
    await nextTick()
    const key = Object.keys(fieldErrors.value)[0]
    if (!key) return
    const modal = [...document.querySelectorAll<HTMLElement>('.arco-modal')]
      .filter(
        (el) => el.getClientRects().length > 0 && getComputedStyle(el).visibility === 'visible',
      )
      .at(-1)
    const field = [...(modal?.querySelectorAll<HTMLElement>('[data-field-key]') ?? [])].find(
      (el) => el.dataset.fieldKey === key,
    )
    const body = field?.closest<HTMLElement>('.record-content, .arco-modal-body')
    if (field && body) {
      body.scrollTop +=
        field.getBoundingClientRect().top -
        body.getBoundingClientRect().top -
        (body.clientHeight - field.offsetHeight) / 2
    }
    field
      ?.querySelector<HTMLElement>('input, textarea, button, [tabindex]')
      ?.focus({ preventScroll: true })
  }
  let loadGeneration = 0
  let policyPending = false
  const loading = ref(false)
  const saving = ref(false)
  const dirty = ref(false)
  const tab = ref('fields')
  const fixedParentKey = ref<string>()
  const fields = computed(
    () =>
      model.value?.fields
        .filter((f) => visible(f, current.value?.id === null))
        .map((f) =>
          f.key === fixedParentKey.value
            ? {
                ...f,
                modifiable: false,
                mask: f.mask.slice(0, 1) + '0' + f.mask.slice(2, 3) + '0' + f.mask.slice(4),
              }
            : f,
        ) ?? [],
  )
  const allGroups = computed(() => objectFieldGroups(fields.value, model.value))
  const groups = computed(() => allGroups.value.filter((group) => group.key !== 'logs'))
  const logGroups = computed(() => allGroups.value.filter((group) => group.key === 'logs'))
  function applyRecordPermissions(target: Model, row: Record<string, unknown>) {
    const locks = recordLocks(row)
    for (const field of target.fields) if (locks['field.' + field.key]) field.modifiable = false
    for (const tab of target.tabs ?? []) {
      tab.locked_operations = ['A', 'M', 'D']
        .filter((op) => locks[`child.${tab.table}.${tab.foreign_key}.${op}`])
        .join('')
    }
    const permissions = row._permissions as Record<string, boolean> | undefined
    if (!permissions) return
    for (const action of ['M', 'D', 'V'])
      if (!permissions[action]) target.mask = target.mask.replace(action, '')
    if (!permissions.M) for (const field of target.fields) field.modifiable = false
  }
  function withDiscard(work: () => void | Promise<void>, additionalDirty = false) {
    return new Promise<boolean>((resolve) => {
      const run = async () => {
        await work()
        resolve(true)
      }
      if (dirty.value || additionalDirty)
        Modal.confirm({
          title: '放弃未保存的修改？',
          content: '离开后，当前修改不会保存。',
          okText: '放弃修改',
          okButtonProps: { status: 'danger' },
          cancelText: '继续编辑',
          onOk: run,
          onCancel: () => resolve(false),
        })
      else void run()
    })
  }
  function requestOpen(
    table: string,
    id: number | null,
    parent?: View['parent'],
    push = false,
    defaults?: Record<string, unknown>,
  ) {
    return withDiscard(() => open(table, id, parent, push, defaults))
  }
  async function open(
    table: string,
    id: number | null,
    parent?: View['parent'],
    push = false,
    defaults?: Record<string, unknown>,
  ) {
    policyPending = false
    const generation = ++loadGeneration
    const signal = reads.start()
    policyReads.cancel()
    if (push && current.value) stack.value.push({ ...current.value })
    current.value = { table, id, parent }
    fixedParentKey.value = undefined
    loading.value = true
    error.value = ''
    fieldErrors.value = {}
    dirty.value = false
    tab.value = 'fields'
    try {
      const query = new URLSearchParams({ screen: '1' })
      if (parent) {
        query.set('parent_table', parent.table)
        query.set('parent_id', String(parent.id))
      }
      const screen =
        id === null
          ? undefined
          : await api<ObjectScreen>(`/data/${table}/${id}?${query}`, 'GET', undefined, { signal })
      const nextModel =
        screen?.model ?? (await api<Model>(`/meta/${table}`, 'GET', undefined, { signal }))
      if (signal.aborted || generation !== loadGeneration) return
      model.value = nextModel
      viewOnly.value = id !== null && nextModel.display?.object.defaultaction === 'VIEW'
      if (!nextModel.mask.includes(id === null ? 'A' : 'M')) {
        nextModel.fields = nextModel.fields.map((field) => ({
          ...field,
          modifiable: false,
          mask: field.mask.slice(0, 1) + '0' + field.mask.slice(2, 3) + '0' + field.mask.slice(4),
        }))
      }
      tab.value = nextModel.tabs[0]?.table ?? ''
      const nextForm = screen?.record ?? defaultForm(nextModel)
      if (id === null && defaults) {
        Object.assign(nextForm, defaults)
      }
      if (signal.aborted || generation !== loadGeneration) return
      if (id !== null) applyRecordPermissions(model.value, nextForm)
      if (screen) fixedParentKey.value = screen.parent_key
      if (parent && id === null) {
        const parentModel = await api<Model>(`/meta/${parent.table}`, 'GET', undefined, { signal })
        if (signal.aborted || generation !== loadGeneration) return
        const relation = parentModel.tabs.find((t) => t.table === table)
        fixedParentKey.value = relation?.foreign_key
        if (relation && id === null) nextForm[relation.foreign_key] = parent.id
      }
      form.value = nextForm
      original.value = JSON.parse(JSON.stringify(nextForm))
    } catch (e) {
      if (generation === loadGeneration && !isCancelled(e)) error.value = (e as Error).message
    } finally {
      if (generation === loadGeneration) loading.value = false
    }
  }
  async function validate(focusErrors = true) {
    if (!current.value || !model.value || loading.value) return false
    const v = current.value
    const changes = payload(model.value, form.value, v.id === null, original.value)
    const preparing = prepareRichtextValidation(model.value)
    if (preparing) {
      try {
        await preparing
      } catch {
        error.value = '富文本校验器加载失败，请刷新重试'
        return false
      }
    }
    fieldErrors.value = validateObject(
      model.value,
      form.value,
      v.id === null,
      changes,
      original.value,
    )
    if (Object.keys(fieldErrors.value).length) {
      error.value = `${Object.keys(fieldErrors.value).length} 个字段需要修改：${Object.values(fieldErrors.value).join('；')}`
      if (focusErrors) await focusError()
      return false
    }
    return true
  }
  // Legacy ProcessObject saves the master first, then its inline single object,
  // in separate transactions. Keep the form mounted if the latter fails.
  async function save(afterWrite?: () => Promise<boolean>) {
    if (!current.value || !model.value || viewOnly.value || loading.value || saving.value)
      return false
    saving.value = true
    if (!(await validate(false))) {
      saving.value = false
      // Busy forms are disabled/inert. Restore their controls before focusing.
      await focusError()
      return false
    }
    const v = current.value
    const changes = payload(model.value, form.value, v.id === null, original.value)
    let writeFinished = false
    error.value = ''
    try {
      const parentQuery = v.parent ? `?parent_table=${v.parent.table}&parent_id=${v.parent.id}` : ''
      if (v.id !== null && Object.keys(changes).every((key) => key === '_version')) {
        if (afterWrite && !(await afterWrite())) return false
        dirty.value = false
        Message.success(savedMessage(model.value))
        return true
      }
      if (model.value.match_enabled && !(await checkDuplicates(v.table, v.id, changes)))
        return false
      const result = await api<{ id: number; exited_view?: boolean }>(
        `/data/${v.table}${v.id === null ? '' : '/' + v.id}${parentQuery}`,
        v.id === null ? 'POST' : 'PATCH',
        changes,
      )
      if (afterWrite) {
        original.value = JSON.parse(JSON.stringify(form.value))
        dirty.value = false
        if (!(await afterWrite())) {
          error.value = '主对象已保存，关联档案保存失败；请修正关联表单后重试'
          // Refresh committed values/version without open(): that would reset the
          // selected tab and could discard the child draft that needs correction.
          try {
            const committed = await api<Row>(`/data/${v.table}/${result.id}${parentQuery}`)
            if (current.value === v) {
              form.value = committed
              original.value = JSON.parse(JSON.stringify(committed))
            }
          } catch {
            error.value += '；主对象重读失败，请在关联档案保存后刷新主对象'
          }
          return false
        }
      }
      Message.success(savedMessage(model.value))
      if (result.exited_view) {
        dirty.value = false
        backNow()
        return
      }
      // The write is complete. A cancellable GET must not keep Close disabled.
      writeFinished = true
      saving.value = false
      await open(v.table, result.id, v.parent)
      return true
    } catch (e) {
      saving.value = false
      error.value = (e as Error).message
      if (e instanceof ApiError && e.fieldErrors) {
        fieldErrors.value = e.fieldErrors
        await focusError()
        return false
      }
      const field = model.value.fields.find((f) => error.value.includes(f.label))
      if (field) {
        fieldErrors.value = { [field.key]: error.value }
        error.value = '1 个字段需要修改：' + error.value
        await focusError()
      }
      return false
    } finally {
      if (!writeFinished) saving.value = false
    }
  }
  function refresh() {
    const v = current.value
    if (v) requestOpen(v.table, v.id, v.parent)
  }
  function backNow() {
    // Invalidate reads before returning to a parent or closing the record.
    loadGeneration++
    reads.cancel()
    policyReads.cancel()
    loading.value = false
    const previous = stack.value.pop()
    if (previous) open(previous.table, previous.id, previous.parent)
    else {
      current.value = undefined
      if (userOptions.values.REFRESH_PORTAL_GRID !== 'N') listVersion.value++
    }
    dirty.value = false
  }
  function back() {
    if (saving.value) {
      Message.warning('正在保存，请稍后再关闭')
      return
    }
    if (dirty.value)
      Modal.confirm({
        title: '放弃未保存的修改？',
        content: '离开后，当前修改不会保存。',
        okText: '放弃修改',
        okButtonProps: { status: 'danger' },
        cancelText: '继续编辑',
        onOk: backNow,
      })
    else backNow()
  }
  function remove() {
    if (!current.value?.id) return
    Modal.confirm({
      title: '删除当前记录？',
      content: '被引用的记录会被阻止删除。',
      okText: '确认删除',
      cancelText: '取消',
      onOk: async () => {
        try {
          const result = await api<{ message?: string }>(
            `/data/${current.value!.table}/${current.value!.id}${form.value.version != null ? '?version=' + form.value.version : ''}`,
            'DELETE',
          )
          Message.success(result.message ?? '删除成功')
          backNow()
        } catch (e) {
          error.value = (e as Error).message
          throw e
        }
      },
    })
  }

  async function policyChanged() {
    if (saving.value || loading.value) {
      policyPending = true
      return
    }
    const signal = policyReads.start()
    const view = current.value
    if (!view) return
    try {
      const nextModel = await api<Model>(`/meta/${view.table}`, 'GET', undefined, { signal })
      if (signal.aborted) return
      if (view.id !== null) {
        const row = await api<Row>(`/data/${view.table}/${view.id}`, 'GET', undefined, { signal })
        applyRecordPermissions(nextModel, row)
      }
      if (!signal.aborted && current.value === view) model.value = nextModel
    } catch (e) {
      if (!signal.aborted && current.value === view) {
        error.value = (e as Error).message
        model.value = undefined
      }
    }
  }
  watch([saving, loading], ([writing, reading]) => {
    if (!writing && !reading && policyPending) {
      policyPending = false
      void policyChanged()
    }
  })
  watch(
    current,
    (view) => {
      if (!view) {
        reads.cancel()
        policyReads.cancel()
      }
    },
    { flush: 'sync' },
  )
  onMounted(() => window.addEventListener('xhsky-policy-changed', policyChanged))
  onUnmounted(() => {
    loadGeneration++
    window.removeEventListener('xhsky-policy-changed', policyChanged)
  })
  return {
    withDiscard,
    open,
    stack,
    viewOnly,
    listVersion,
    current,
    model,
    form,
    original,
    error,
    fieldErrors,
    loading,
    saving,
    dirty,
    tab,
    groups,
    logGroups,
    requestOpen,
    validate,
    save,
    back,
    remove,
    refresh,
  }
}
