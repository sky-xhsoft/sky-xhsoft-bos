import { useLatestRequest, isCancelled } from '../../composables/useLatestRequest'
import { useMoreImport } from './useMoreImport'
import { useMoreExport } from './useMoreExport'
import { useMorePrint } from './useMorePrint'
import { savedMessage } from '../../api/metadataDraft'
import { randomKey } from '../../api/randomKey'
import { computed, ref, onMounted, onUnmounted, watch, nextTick } from 'vue'
import { useCloseScope } from '../../components/common/closeScope'
import { Message } from '../../components/common/messages'
import { api, type Model, type Field } from '../../api'
import type { ListContext } from './context'
import type { Action, Capabilities, Plan, Outcome, Artifact, Assignments } from './types'
export interface MoreProps {
  model: Model
  singleCopy?: (id: number, name?: string) => void
  copyParentKey?: string
  object?: boolean
  context?: ListContext
  total: number
  save: () => Promise<boolean | void>
  discard: () => Promise<void>
  /** SYS_ACTION menu items (listmenuitem / objmenuitem) listed after the 更多 operations. */
  extraActions?: MoreExtraAction[]
}
import type { MoreExtraAction } from '../../api'
// Shared with the generic list / object pages, so it lives in the API types.
export type { MoreExtraAction } from '../../api'
export function useMoreActions(props: MoreProps, saved: () => void) {
  const caps = ref<Capabilities>()
  const action = ref<Action>()
  const pending = ref<Action>()
  const dirtyDialog = ref(false)
  const loading = ref(false)
  const error = ref('')
  const resumeError = ref('')
  const plan = ref<Plan>()
  const rows = ref<Record<string, unknown>[]>([])
  const outcome = ref<Outcome>()
  const assignments = ref<Assignments>({})
  const editMode = ref('rows')
  const strategy = ref('per-row')
  const scope = ref<'page' | 'selected' | 'result'>('result')
  const exportState = useMoreExport(props, caps, action, run)
  const separator = ref(',')
  const artifact = ref<Artifact>()
  const copyFrom = ref(false)
  const skipInvalid = ref(false)
  const background = ref(false)
  const lastOperation = ref(sessionStorage.getItem('a-operation-' + props.model.name) ?? '')
  const recentResults = ref<{ operation_id: string; state?: string }[]>([])
  const attempt = ref<{ fingerprint: string; key: string }>()
  const acceptedDraft = ref('')
  const {
    mode,
    file,
    sheet,
    canImport,
    importHistory,
    isCurrentImportPlan,
    uniqueKey,
    ignoreEmpty,
    startRow,
    startColumn,
    skipRows,
    templateFile,
    upload,
    chooseFile,
    invalidateValidation,
    resetImport,
  } = useMoreImport(props, {
    strategy,
    separator,
    skipInvalid,
    plan,
    rows,
    outcome,
    attempt,
    error,
    run,
  })
  const {
    templateID,
    templates,
    remember,
    jrxmlTemplates,
    jrxmlTemplate,
    loadTemplates,
    autoTemplate,
    canGenerate,
    printPreview,
  } = useMorePrint(props, {
    caps,
    artifact,
    run,
    query,
    acceptDraft: () => {
      acceptedDraft.value = draftSnapshot()
    },
  })
  const draftSnapshot = () =>
    JSON.stringify([
      rows.value,
      assignments.value,
      editMode.value,
      strategy.value,
      scope.value,
      action.value === 'export' && [
        exportState.format,
        exportState.displayed,
        exportState.disabled,
        exportState.filename,
        exportState.separator,
      ],
      separator.value,
      templateID.value,
      jrxmlTemplate.value,
      remember.value,
      mode.value,
      file.value && [file.value.name, file.value.size, file.value.lastModified],
      uniqueKey.value,
      skipInvalid.value,
      background.value,
      ignoreEmpty.value,
      startRow.value,
      startColumn.value,
      skipRows.value,
    ])
  const pendingDraft = () =>
    !!action.value &&
    (draftSnapshot() !== acceptedDraft.value ||
      (!!plan.value && ['copy', 'import'].includes(action.value) && !outcome.value) ||
      !!(
        outcome.value &&
        action.value !== 'result' &&
        (outcome.value.failed || outcome.value.skipped || outcome.value.rolled_back)
      ))
  const { requestClose: guardClose } = useCloseScope(
    pendingDraft,
    () => !!action.value && loading.value,
  )
  let poll: ReturnType<typeof setTimeout> | undefined
  const fields = computed(() =>
    props.model.fields.filter((field) => {
      const spec = caps.value?.schema.fields.find((item) => item.key === field.key)
      return action.value === 'copy' || (action.value === 'import' && mode.value === 'create')
        ? spec?.create
        : spec?.modify
    }),
  )
  const invalidRows = computed(() => plan.value?.rows.filter((row) => row.error) ?? [])
  const copyField = computed<Field>(() => ({
    id: props.model.id,
    key: 'id',
    original: 'ID',
    label: '复制来源',
    type: 'number',
    mask: '1111111111',
    required: true,
    modifiable: true,
    obtain: 'object',
    default: null,
    physical: true,
    reference: props.model.id,
    reference_name: props.model.name,
  }))
  function query() {
    const context = props.context
    if (!context) throw new Error('请等待列表加载完成')
    if (context.hasUnsavedChanges) throw new Error('请先保存或取消列表修改')
    return {
      scope: scope.value,
      ids:
        scope.value === 'page'
          ? context.rows.map((row) => row.id)
          : scope.value === 'selected'
            ? context.selectedIds
            : [],
      ...context.appliedQuery,
      parent: context.parent,
    }
  }
  async function run(work: () => Promise<void>) {
    loading.value = true
    error.value = ''
    try {
      await work()
    } catch (e) {
      error.value = (e as Error).message
    } finally {
      loading.value = false
    }
  }
  async function prepare(ids?: string[]) {
    if (resumeError.value) {
      error.value = resumeError.value
      return
    }
    await run(async () => {
      const listQuery = query()
      const sourceQuery = ids ? { scope: 'selected', ids, parent: listQuery.parent } : listQuery
      const prepared = await api<Plan>(
        `/a/lists/${props.model.name}/plans/${action.value}`,
        'POST',
        {
          query: sourceQuery,
          strategy: action.value === 'selected' ? 'atomic' : strategy.value,
          assignments: action.value === 'result' ? assignments.value : undefined,
        },
      )
      if (action.value === 'copy' && sourceQuery.ids.length > 1) {
        const received = new Set(prepared.rows.map((row) => row.record.id))
        const missing = sourceQuery.ids.filter((id) => !received.has(id))
        if (missing.length)
          throw new Error('未能准备来源：#' + missing.join('、#') + '。请重新选择来源。')
        if (prepared.rows.length !== sourceQuery.ids.length)
          throw new Error('复制草稿与所选来源不一致，请重新选择来源。')
      }
      plan.value = prepared
      rows.value = prepared.rows.map((row) => ({ ...row.draft }))
      outcome.value = undefined
      attempt.value = undefined
    })
    if (ids && error.value && plan.value) error.value += ' 当前仍显示原复制草稿。'
  }

  async function open(value: Action) {
    if ((value === 'copy' || value === 'selected') && !props.context?.selectedIds.length) {
      Message.warning('请在要选择的行首打勾确认！')
      return
    }
    if (
      (value === 'copy' || value === 'selected') &&
      (props.context?.selectedIds.length ?? 0) > 20
    ) {
      Message.warning('请选择不超过20行的数据，以保证客户端响应速度！')
      return
    }
    if (props.context?.hasUnsavedChanges) {
      pending.value = value
      dirtyDialog.value = true
      return
    }
    if (value === 'copy' && props.singleCopy && props.context?.selectedIds.length === 1) {
      props.singleCopy(Number(props.context.selectedIds[0]))
      return
    }
    action.value = value
    importHistory.value = undefined
    resumeError.value = ''
    error.value = ''
    plan.value = undefined
    outcome.value = undefined
    artifact.value = undefined
    assignments.value = {}
    attempt.value = undefined
    editMode.value = value === 'selected' ? 'uniform' : 'rows'
    scope.value = value === 'copy' || value === 'selected' ? 'selected' : 'result'
    strategy.value = value === 'selected' ? 'atomic' : 'per-row'
    if (value === 'result') background.value = true
    if (value === 'export') exportState.reset()
    if (value === 'copy' || value === 'selected') await prepare()
    if (value === 'result') {
      try {
        const data = await api<{ operations: { operation_id: string; state?: string }[] }>(
          `/a/lists/${props.model.name}/operations?kind=result`,
        )
        recentResults.value = data.operations ?? []
      } catch {
        recentResults.value = []
      }
    }
    if (value === 'print') await run(loadTemplates)
    if (value === 'import') {
      mode.value = caps.value?.create ? 'create' : 'update'
      resetImport()
    }
    acceptedDraft.value = draftSnapshot()
  }
  async function resolveDirty(save: boolean) {
    await run(async () => {
      if (save) {
        if ((await props.save()) === false) throw new Error('保存失败，请修正列表修改')
      } else await props.discard()
      await nextTick()
      if (props.context?.hasUnsavedChanges) throw new Error('保存失败，请修正列表修改')
      dirtyDialog.value = false
      if (pending.value) await open(pending.value)
    })
  }
  function applyUniform() {
    rows.value = rows.value.map((row) => ({
      ...row,
      ...Object.fromEntries(
        Object.entries(assignments.value).map(([key, value]) => [
          key,
          value.mode === 'null' ? null : value.mode === 'empty' ? '' : value.value,
        ]),
      ),
    }))
    Message.success('已应用到草稿，尚未保存')
  }
  function rememberOperation(id: string) {
    lastOperation.value = id
    sessionStorage.setItem('a-operation-' + props.model.name, id)
  }
  async function execute() {
    const currentPlan = plan.value
    const isImport = action.value === 'import'
    if (!currentPlan || (isImport && (!canImport.value || loading.value))) return
    await run(async () => {
      const body = {
        rows: action.value === 'copy' || action.value === 'selected' ? rows.value : undefined,
        skip_invalid: skipInvalid.value,
        background: background.value,
      }
      const fingerprint = JSON.stringify(body)
      if (attempt.value?.fingerprint !== fingerprint)
        attempt.value = { fingerprint, key: randomKey() }
      const result = await api<Outcome>(`/a/operations/${currentPlan.id}/execute`, 'POST', {
        ...body,
        key: attempt.value!.key,
      })
      const inProgress = ['queued', 'running'].includes(result.state)
      if (!isImport || isCurrentImportPlan(currentPlan)) {
        outcome.value = result
        if (inProgress || (!result.failed && !result.skipped && !result.rolled_back))
          acceptedDraft.value = draftSnapshot()
      }
      rememberOperation(currentPlan.id)
      if (inProgress) pollStatus(isImport ? currentPlan : undefined)
      else {
        saved()
        if (result.failed === 0 && result.skipped === 0)
          Message.success(savedMessage(props.model, '保存完成'))
      }
    })
  }
  function pollStatus(importPlan?: Plan) {
    clearTimeout(poll)
    poll = setTimeout(async () => {
      try {
        const data = await api<{ outcome: Outcome }>(
          `/a/operations/${importPlan?.id ?? lastOperation.value}`,
        )
        if (!importPlan || (action.value === 'import' && isCurrentImportPlan(importPlan)))
          outcome.value = data.outcome
        if (['queued', 'running'].includes(data.outcome.state)) {
          if (!importPlan || action.value === 'import') pollStatus(importPlan)
        } else saved()
      } catch (e) {
        if (!importPlan || isCurrentImportPlan(importPlan)) error.value = (e as Error).message
      }
    }, 800)
  }
  async function resume(id?: string) {
    await run(async () => {
      const data = await api<{ plan: Plan; outcome: Outcome }>(
        `/a/operations/${id ?? lastOperation.value}`,
      )
      if (data.plan.kind === 'import') {
        importHistory.value = { id: data.plan.id, outcome: data.outcome }
        return
      }
      if (id) lastOperation.value = id
      importHistory.value = undefined
      action.value = data.plan.kind as Action
      if (data.plan.kind === 'result') {
        assignments.value = data.plan.assignments ?? {}
        await nextTick()
      }
      resumeError.value = data.plan.resume_error ?? ''
      error.value = resumeError.value
      plan.value = data.plan
      rows.value = data.plan.rows.map((row) => ({ ...row.draft }))
      outcome.value = data.outcome
      acceptedDraft.value = draftSnapshot()
      if (['queued', 'running'].includes(data.outcome.state)) pollStatus()
    })
  }
  function close() {
    guardClose(() => {
      action.value = undefined
      importHistory.value = undefined
      copyFrom.value = false
      clearTimeout(poll)
    })
  }
  async function chooseCopy(value: unknown) {
    const selection = value as { ids: number[]; labels?: string[]; rules?: unknown[] }
    const ids = selection.ids.map(String)
    copyFrom.value = false
    if (!ids.length || ids.length > 20 || selection.rules?.length) {
      error.value = '请直接选择 1 至 20 条来源记录'
      return
    }
    guardClose(async () => {
      if (ids.length === 1 && props.singleCopy) {
        action.value = undefined
        props.singleCopy(Number(ids[0]), selection.labels?.[0])
      } else await prepare(ids)
    })
  }
  async function exportFile() {
    await run(async () => {
      artifact.value = await api<Artifact>(`/a/lists/${props.model.name}/exports`, 'POST', {
        query: { ...query(), ...exportState.query },
        format: exportState.format,
        columns: exportState.columns,
        filename: exportState.filename,
        separator: exportState.separator,
      })
      acceptedDraft.value = draftSnapshot()
    })
  }

  async function download(item: Artifact) {
    await run(async () => {
      const response = await fetch(`/api/a/files/${item.id}`)
      if (!response.ok) {
        const body = await response.json()
        throw new Error(body.error)
      }
      const href = URL.createObjectURL(await response.blob())
      const anchor = document.createElement('a')
      anchor.href = href
      anchor.download = item.filename
      anchor.click()
      setTimeout(() => URL.revokeObjectURL(href), 1000)
    })
  }
  async function previewExport() {
    if (!plan.value) return
    let file: Artifact | undefined
    await run(async () => {
      file = await api<Artifact>(`/a/operations/${plan.value!.id}/preview-export`, 'POST', {})
    })
    if (file) await download(file)
  }
  async function retryFailed(index?: number) {
    if (!plan.value) return
    await run(async () => {
      outcome.value = await api<Outcome>(`/a/operations/${plan.value!.id}/execute`, 'POST', {
        key: randomKey(),
        retry_failed: true,
        indexes: index === undefined ? undefined : [index],
        background: true,
      })
      if (['queued', 'running'].includes(outcome.value.state)) pollStatus()
    })
  }
  async function errorsFile() {
    if (!plan.value || (!invalidRows.value.length && !outcome.value?.failed)) return
    let report: Artifact | undefined
    await run(async () => {
      report = await api<Artifact>(`/a/operations/${plan.value!.id}/errors`)
    })
    if (report) await download(report)
  }

  watch(
    assignments,
    () => {
      if (action.value === 'result') {
        plan.value = undefined
        outcome.value = undefined
      }
    },
    { deep: true },
  )
  watch(
    [
      mode,
      strategy,
      startRow,
      startColumn,
      skipRows,
      separator,
      uniqueKey,
      ignoreEmpty,
      () => props.model.name,
      () => props.context?.parent?.table,
      () => props.context?.parent?.id,
    ],
    () => {
      if (action.value === 'import') invalidateValidation()
    },
    { flush: 'sync' },
  )
  const capabilityReads = useLatestRequest()
  async function loadCapabilities() {
    const signal = capabilityReads.start()
    try {
      const next = await api<Capabilities>(
        `/a/lists/${props.model.name}/capabilities`,
        'GET',
        undefined,
        { signal },
      )
      if (!signal.aborted) caps.value = next
    } catch (e) {
      if (!isCancelled(e)) error.value = (e as Error).message
    }
  }
  watch(() => props.model.name, loadCapabilities, { immediate: true })
  onMounted(() => window.addEventListener('xhsky-policy-changed', loadCapabilities))
  onUnmounted(() => {
    clearTimeout(poll)
    window.removeEventListener('xhsky-policy-changed', loadCapabilities)
  })
  return {
    caps,
    resumeError,
    action,
    dirtyDialog,
    loading,
    error,
    plan,
    rows,
    outcome,
    assignments,
    editMode,
    strategy,
    scope,
    exportState,
    separator,
    artifact,
    templateID,
    templates,
    jrxmlTemplate,
    jrxmlTemplates,
    remember,
    copyFrom,
    mode,
    file,
    sheet,
    canImport,
    importHistory,
    uniqueKey,
    skipInvalid,
    background,
    ignoreEmpty,
    startRow,
    startColumn,
    skipRows,
    lastOperation,
    recentResults,
    fields,
    invalidRows,
    copyField,
    open,
    prepare,
    resolveDirty,
    applyUniform,
    execute,
    resume,
    close,
    chooseCopy,
    exportFile,
    autoTemplate,
    canGenerate,
    printPreview,
    download,
    errorsFile,
    previewExport,
    retryFailed,
    rememberOperation,
    templateFile,
    upload,
    chooseFile,
  }
}
