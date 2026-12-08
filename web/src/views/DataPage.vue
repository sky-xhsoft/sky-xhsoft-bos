<script setup lang="ts">
import { recordLocks } from '../composables/recordLocks'
import { Message } from '../components/common/messages'
import { useCloseScope } from '../components/common/closeScope'
import PageHeader from '../components/common/PageHeader.vue'
import ObjectActions from '../components/object/ObjectActions.vue'
import { checkDuplicates } from '../modules/catalog/checkDuplicates'
import ActionBar from '../modules/catalog/ActionBar.vue'
import DataTable from '../components/list/DataTable.vue'
import { resolveExtension } from './extensions'
import { resolveTablePage } from './tablePages'
import { fieldActionContext } from '../components/object/fieldActionContext'
import { extensionContext } from './extensionContext'
import {
  ref,
  watch,
  computed,
  inject,
  provide,
  onMounted,
  onUnmounted,
  defineAsyncComponent,
} from 'vue'
import type { RelatedTarget } from '../modules/catalog/relatedTarget'
import type { Row, Model, MoreExtraAction } from '../api'
import StateTransitions from '../components/object/StateTransitions.vue'
import ObjectToolbar from '../components/object/ObjectToolbar.vue'
import PrintButton from '../modules/print/PrintButton.vue'
import RecordDialogBody from '../components/object/RecordDialogBody.vue'
import ObjectChildTabs from '../components/object/ObjectChildTabs.vue'
import ObjectSubmit from '../components/object/ObjectSubmit.vue'
import ObjectWorkflow from '../components/object/ObjectWorkflow.vue'
import DialogMaxButton from '../components/common/DialogMaxButton.vue'
import { useDialogMaximize } from '../composables/useDialogMaximize'
import { useObjectEditor } from '../composables/useObjectEditor'
import { useChildTabPlacement, useRecordTabs } from '../composables/useRecordTabs'
import { useRecordAccess, useRecordSections } from '../composables/useRecordSections'
import RecordDialogTitle from '../components/object/RecordDialogTitle.vue'
import RecordSurface from '../components/object/RecordSurface.vue'
import RecordNavigation from '../components/object/RecordNavigation.vue'
import RecordSectionTabs from '../components/object/RecordSectionTabs.vue'
import SingleCopyNotice from '../modules/listops/SingleCopyNotice.vue'
import type { CopyDetail, ListCopySource, Outcome, Plan } from '../modules/listops/types'
import { api, payload } from '../api'
import { randomKey } from '../api/randomKey'
const { maximized: dialogMaximized } = useDialogMaximize()
const props = defineProps<{
  table: string
  initialFilter?: Record<string, unknown>
  initialLayout?: number
  initialTab?: string
  defaultValues?: Record<string, unknown>
  embedded?: boolean
  label: string
  recordParent?: ListCopySource['parent']
  record?: { table: string; id: number | null }
  listCopy?: ListCopySource
  genericList?: boolean
}>()
const emit = defineEmits<{
  selection: [rows: Row[]]
  recordClose: []
  copied: [id: number, again: boolean]
}>()
const objectMore = ref<InstanceType<typeof ObjectActions>>()
/** SYS_ACTION object menu items go into 更多 when it is shown (ObjMenuItemAction). */
const objectActions = ref<InstanceType<typeof ActionBar>>()
const objectMenu = ref<MoreExtraAction[]>([])
const tableRef = ref<InstanceType<typeof DataTable>>()
const editor = useObjectEditor()
const copyState = ref<{
  plan: Plan
  sourceId: number
  source: string
  fromList: boolean
  details: CopyDetail[]
}>()
const includeCopyDetails = ref(false)
let copyAttempt: { fingerprint: string; key: string } | undefined
const {
  stack,
  viewOnly,
  listVersion,
  current,
  model,
  form,
  error,
  loading,
  saving,
  dirty,
  groups,
  logGroups,
  save: saveObject,
  back: editorBack,
  remove: removeObject,
  refresh: refreshObject,
} = editor
const selected = ref<Row[]>([])
// SYS_REFBYTABLE tabs shown for this record (FILTER on the master row).
const initialChildCounts = ref<Record<string, number>>({})
const recordTabs = useRecordTabs(
  model,
  () => (loading.value ? undefined : (current.value?.id ?? undefined)),
  initialChildCounts,
)
const { inlineTabs, standaloneTabs } = useChildTabPlacement(recordTabs)
const inlineTab = ref('')
const standaloneTab = ref('')
const listIndex = computed(() =>
  current.value?.table === props.table
    ? (tableRef.value?.rows ?? []).findIndex((row) => row.id === current.value?.id)
    : -1,
)
const childTables = ref<InstanceType<typeof ObjectChildTabs>>()
const inlineChildTables = ref<InstanceType<typeof ObjectChildTabs>>()
const childDirty = () => !!childTables.value?.hasDirty() || !!inlineChildTables.value?.hasDirty()
watch(childDirty, (value) => {
  if (!value && error.value === '请先保存或取消子表修改') error.value = ''
})
const { objectSection, childCounts, changeSection, refreshChildCount } = useRecordSections(
  editor,
  childDirty,
  recordTabs,
  initialChildCounts,
  () => props.initialTab,
)
function allowParentAction() {
  if (!childDirty()) return true
  error.value = '请先保存或取消子表修改'
  return false
}
async function save(again = false) {
  if (copyState.value && current.value?.id === null && model.value) {
    if (saving.value || loading.value) return false
    saving.value = true
    error.value = ''
    try {
      if (!(await editor.validate())) return false
      const rows = [
        { ...copyState.value.plan.rows[0]!.draft, ...payload(model.value, form.value, true) },
      ]
      const body = { rows, include_details: includeCopyDetails.value }
      const fingerprint = JSON.stringify(body)
      if (copyAttempt?.fingerprint !== fingerprint) copyAttempt = { fingerprint, key: randomKey() }
      const result = await api<Outcome>(
        `/a/operations/${copyState.value.plan.id}/execute`,
        'POST',
        { ...body, key: copyAttempt.key },
      )
      const row = result.rows.find((item) => item.success && item.id)
      if (!row?.id) {
        if (result.state === 'failed' || result.state === 'partial') copyAttempt = undefined
        throw new Error(
          result.rows.find((item) => !item.success)?.error || result.message || '复制保存失败',
        )
      }
      const table = current.value.table
      dirty.value = false
      if (copyState.value.fromList) {
        emit('copied', Number(row.id), again)
        return true
      }
      copyState.value = undefined
      saving.value = false
      await editor.open(table, Number(row.id), current.value.parent)
      Message.success('保存成功')
      return true
    } catch (e) {
      error.value = (e as Error).message
      return false
    } finally {
      saving.value = false
    }
  }
  const children = [childTables.value, inlineChildTables.value].filter((child) => !!child)
  if (children.some((child) => child.hasListDirty())) {
    error.value = '请先保存或取消子表修改'
    return false
  }
  for (const child of children) if (!(await child.validateObjects())) return false
  return saveObject(async () => {
    for (const child of children) if (!(await child.saveObjects())) return false
    return true
  })
}
async function startCopy() {
  if (!current.value?.id || !model.value) return
  await editor.withDiscard(async () => {
    if (!current.value?.id || !model.value) return
    const table = current.value.table
    const parent = current.value.parent
    const sourceId = current.value.id
    const source = `${String(form.value.name || model.value.name.toUpperCase())}（#${sourceId}）`
    await prepareCopy(table, sourceId, source, parent, false)
  }, childDirty())
}
let disposed = false
onUnmounted(() => {
  disposed = true
})
async function prepareCopy(
  table: string,
  sourceId: number,
  source: string,
  parent: ListCopySource['parent'],
  fromList: boolean,
) {
  loading.value = true
  error.value = ''
  try {
    const plan = await api<Plan>(`/a/lists/${table}/plans/copy`, 'POST', {
      query: {
        ids: [String(sourceId)],
        parent: parent && { table: parent.table, id: String(parent.id) },
      },
    })
    const row = plan.rows[0] as (Plan['rows'][number] & { details?: CopyDetail[] }) | undefined
    if (!row || row.error) throw new Error(row?.error || '无法准备复制草稿')
    if (disposed) return
    await editor.open(table, null, parent)
    if (disposed) return
    if (error.value) throw new Error(error.value)
    form.value = { ...form.value, ...row.draft }
    copyState.value = { plan, sourceId, source, fromList, details: row.details ?? [] }
    includeCopyDetails.value = false
    copyAttempt = undefined
    dirty.value = true
  } catch (e) {
    if (disposed) return
    error.value = (e as Error).message
    if (fromList) {
      Message.error(error.value)
      emit('recordClose')
    }
  } finally {
    loading.value = false
  }
}
onMounted(() => {
  const source = props.listCopy
  if (source) void prepareCopy(props.table, source.id, source.name, source.parent, true)
})

function refresh() {
  if (copyState.value && current.value?.id === null) {
    void editor.withDiscard(() => {
      form.value = { ...editor.original.value, ...copyState.value!.plan.rows[0]!.draft }
      includeCopyDetails.value = false
      dirty.value = true
      error.value = ''
    })
    return
  }
  if (allowParentAction()) return refreshObject()
}
function remove() {
  if (allowParentAction()) removeObject()
}
const closeScope = useCloseScope(
  () => !!dirty.value || childDirty() || !!tableRef.value?.hasDirty(),
  () => saving.value,
)
defineExpose({ requestClose: closeScope.requestClose })
// Effect 11 (url new: / list:) from the object page's and the list toolbar's actions (as on boards).
const RelatedList = defineAsyncComponent(() => import('./DataPage.vue'))
const related = ref<{ table: string; filter: Record<string, string> }>()
function openRelated(target: RelatedTarget) {
  if (target.filter) related.value = { table: target.table, filter: target.filter }
  else if (target.id === 0) void requestOpen(target.table, null, target.parent, true)
}
function requestOpen(
  table: string,
  id: number | null,
  parent?: import('../api').ParentRecord,
  push = false,
  defaults?: Record<string, unknown>,
) {
  return editor.withDiscard(() => editor.open(table, id, parent, push, defaults), childDirty())
}
watch(
  () => props.record,
  (record) => {
    if (record)
      void requestOpen(record.table, record.id, props.recordParent, false, props.defaultValues)
  },
  { immediate: true },
)
watch(current, (record, previous) => {
  if (!record || record.id !== null) copyState.value = undefined
  if ((props.record || props.listCopy) && previous && !record) emit('recordClose')
})
function back() {
  if (closeScope.isBusy()) {
    Message.warning('正在处理操作，请稍后再关闭')
    return
  }
  if (childDirty() && !dirty.value) void editor.withDiscard(() => editorBack(), true)
  else editorBack()
}
const canPrevious = computed(
  () => listIndex.value > 0 || (listIndex.value === 0 && (tableRef.value?.start ?? 0) > 0),
)
const canNext = computed(
  () =>
    listIndex.value >= 0 &&
    (tableRef.value?.start ?? 0) + listIndex.value + 1 < (tableRef.value?.total ?? 0),
)
async function moveObject(delta: number) {
  if (!current.value?.id) return
  await editor.withDiscard(async () => {
    const row = await tableRef.value?.adjacent(current.value!.id!, delta)
    if (row) await editor.open(props.table, row.id)
  }, childDirty())
}
const listModel = ref<Model>()
const parentTables = inject<() => string[]>('navigation-form-path', () => [])
provide('navigation-form-path', () => [...parentTables(), props.table])
const allowCustomPage = computed(() => !props.genericList && !parentTables().includes(props.table))
const page = computed(() =>
  allowCustomPage.value && listModel.value?.name === props.table ? listModel.value.page : undefined,
)
const customPage = computed(() => resolveTablePage(page.value, listModel.value?.page_target))
const locked = ref(false)
provide(fieldActionContext, {
  dirty: () => dirty.value || childDirty(),
  save,
  refresh,
  related: openRelated,
  close: back,
})
const requestedObjectSection = ref<{ table: string; id: number; section: string }>()
watch(current, (record) => {
  const requested = requestedObjectSection.value
  if (requested && (record?.table !== requested.table || record.id !== requested.id))
    requestedObjectSection.value = undefined
})
function openObject(table: string, id: number, section: string) {
  return editor.withDiscard(() => {
    requestedObjectSection.value = { table, id, section }
    return editor.open(table, id, undefined, true)
  }, childDirty())
}
provide(extensionContext, {
  editor,
  selected,
  listModel,
  locked,
  openObject,
  requestedObjectSection,
})
const { objectReadonly, fieldsReadonly, toolbarModel, auditText } = useRecordAccess(editor, locked)
const objectMoreShown = computed(
  () =>
    !!model.value &&
    !!current.value?.id &&
    !objectReadonly.value &&
    !model.value.ui?.['controlled-source'],
)
watch(listVersion, () => tableRef.value?.reload())
async function reviewDuplicates() {
  if (!current.value) return
  try {
    await checkDuplicates(current.value.table, current.value.id, form.value, true)
  } catch (e) {
    error.value = (e as Error).message
  }
}
function selectRows(rows: Row[]) {
  selected.value = rows
  emit('selection', rows)
}
function refreshSource(event: Event) {
  if ((event as CustomEvent).detail === props.table) void tableRef.value?.reload()
}
onMounted(() => window.addEventListener('xhsky-c-refresh', refreshSource))
onUnmounted(() => window.removeEventListener('xhsky-c-refresh', refreshSource))
</script>
<template>
  <div :class="{ 'data-page': !listCopy }">
    <PageHeader
      v-if="!record && !listCopy && (!customPage || customPage.showTableHeader)"
      :title="label"
      :table="table"
    />
    <a-alert
      v-if="!record && !listCopy && page && !customPage"
      type="warning"
      role="alert"
      class="template-notice"
    >
      未知的定制页面标识 {{ page }}，已显示通用列表。请检查「表」的网页链接配置。
    </a-alert>
    <a-alert v-if="!customPage && listModel?.ui?.notice" class="template-notice">
      {{ listModel.ui.notice }}
    </a-alert>
    <component
      :is="customPage.component"
      v-if="!record && !listCopy && customPage"
      :key="page"
      v-bind="
        customPage.routed
          ? { target: listModel?.page_target, label }
          : listModel?.page_target?.props
      "
      @jump="requestOpen($event.table, $event.id)"
    />
    <component
      :is="resolveExtension(listModel, 'list-before')"
      v-else-if="!record && !listCopy"
      :key="table"
      :table="table"
    />
    <div v-if="!record && !listCopy" v-show="!customPage" class="data-page-base">
      <DataTable
        :key="table"
        ref="tableRef"
        :table="table"
        :initial-filter="initialFilter"
        :initial-layout="initialLayout"
        :allow-custom-page="allowCustomPage"
        @selection="selectRows"
        @model="listModel = $event"
        @open="requestOpen(table, $event)"
        @jump="(target: string, id: number) => requestOpen(target, id, undefined, true)"
        @related="openRelated"
      >
        <template #toolbar>
          <component :is="resolveExtension(listModel, 'toolbar')" :key="table" :table="table" />
        </template>
      </DataTable>
    </div>
    <component
      :is="resolveExtension(listModel, 'list-after')"
      v-if="!customPage && !listCopy"
      :key="table"
      :source="listModel?.download_source"
      :table="table"
    />
    <RecordSurface
      v-if="current"
      :embedded="embedded"
      width="var(--density-dialog-record-width)"
      :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
      :title="
        (model?.ui?.['object-title'] || model?.path || label) + ' - ' + (model?.label ?? label)
      "
      :modal-class="['object-modal', 'record-modal', { 'record-modal-max': dialogMaximized }]"
      @cancel="back"
    >
      <template #title>
        <div v-if="copyState" class="object-title">
          <span class="object-path">
            {{ model?.path || label }} / {{ model?.label }}
            <template v-if="copyState.fromList">· 列表</template>
          </span>
          <h1>新增{{ model?.label }} · 复制自 {{ copyState.source }}</h1>
          <a-tag color="arcoblue">新记录</a-tag>
          <DialogMaxButton />
        </div>
        <RecordDialogTitle
          v-else
          :id="current.id"
          :path="model?.ui?.['object-title'] || model?.path || label"
          :label="model?.label"
          :view-only="viewOnly"
        >
          <template #maximize><DialogMaxButton /></template>
        </RecordDialogTitle>
      </template>
      <slot
        name="object-toolbar"
        :model="model"
        :current="current"
        :form="form"
        :saving="saving"
        :readonly="objectReadonly"
        :loading="loading"
        :save="save"
        :remove="remove"
        :refresh="refresh"
        :close="back"
        :edit="() => (viewOnly = false)"
      >
        <ObjectToolbar
          :copy-enabled="!model?.ui?.['controlled-source']"
          :returning="stack.length > 0"
          :model="toolbarModel"
          :current="current"
          :saving="saving"
          :loading="loading"
          :readonly="viewOnly"
          :copy-disabled="objectReadonly"
          :footer-close="copyState?.fromList"
          @edit="viewOnly = false"
          @save="save()"
          @copy="startCopy"
          @remove="remove"
          @refresh="refresh"
          @close="back"
        >
          <template v-if="copyState?.fromList && toolbarModel?.mask.includes('A')" #after-save>
            <a-button :disabled="saving || loading" @click="save(true)">保存并继续复制</a-button>
          </template>
          <component
            :is="resolveExtension(model, 'object-toolbar')"
            v-if="current.id"
            :id="current.id"
            :table="current.table"
          />
          <button
            v-if="model?.match_enabled && !objectMoreShown"
            type="button"
            @click="reviewDuplicates"
          >
            查重
          </button>
          <PrintButton
            v-if="current.id"
            :table="current.table"
            :ids="[current.id]"
            mode="O"
            :dirty="dirty || childDirty()"
          />
          <ObjectSubmit
            v-if="model && current.id && !objectReadonly"
            :id="current.id"
            :model="model"
            :table="current.table"
            :version="form._version"
            :status="form[model.workflow_roles?.status || 'status']"
            :dirty="dirty || childDirty()"
            :save="save"
            @refresh="refresh"
          />
          <StateTransitions
            v-if="model?.state_field && current.id && model.mask.includes('M')"
            :id="current.id"
            :table="current.table"
            :dirty="dirty || childDirty()"
            @refresh="refresh"
          />
          <ObjectWorkflow
            v-if="model && current.id"
            :id="current.id"
            :model="model"
            :table="current.table"
            :form="form"
            @refresh="refresh"
          />
          <ActionBar
            v-if="model && !model!.ui?.['controlled-source']"
            ref="objectActions"
            :menu-in-more="objectMoreShown"
            :table="current.table"
            :placements="['objbutton', 'objmenuitem']"
            :readonly="fieldsReadonly"
            :ids="current.id ? [current.id] : []"
            :record="current.id || undefined"
            :draft="form"
            :dirty="dirty || childDirty()"
            :save="save"
            @menu="objectMenu = $event"
            @refresh="refresh"
            @close="back"
            @open="(target: string, id: number) => requestOpen(target, id, undefined, true)"
            @related="openRelated"
          />
          <ObjectActions
            v-if="objectMoreShown"
            ref="objectMore"
            :extra-actions="objectMenu"
            :model="toolbarModel!"
            :current="current"
            :dirty="dirty || childDirty()"
            :save="save"
            :discard="
              async () => {
                dirty = false
                await editor.open(current!.table, current!.id)
              }
            "
            @action="objectActions?.startByID($event)"
            @match="reviewDuplicates"
            @saved="refresh"
          />
          <template #navigation>
            <span v-if="copyState?.fromList" class="copy-unsaved">尚未保存</span>
            <RecordNavigation
              v-if="current.id"
              :dirty="dirty"
              :loading="loading"
              :saving="saving"
              :can-previous="canPrevious"
              :can-next="canNext"
              @move="moveObject"
            />
          </template>
        </ObjectToolbar>
      </slot>
      <component :is="resolveExtension(model, 'object-actions')" :key="current.table" />
      <slot
        name="object-actions"
        :current="current"
        :model="model"
        :form="form"
        :refresh="refresh"
        :open="requestOpen"
      />
      <a-alert v-if="error" type="error" class="error-alert">{{ error }}</a-alert>
      <RecordSectionTabs
        :active="objectSection"
        :tabs="standaloneTabs"
        :counts="childCounts"
        :persisted="!!current.id"
        :disabled="loading || saving"
        @select="changeSection"
      />
      <SingleCopyNotice
        v-if="copyState"
        v-model="includeCopyDetails"
        :source="
          copyState.fromList
            ? copyState.source + '（#' + copyState.sourceId + '）'
            : copyState.source
        "
        :count="Object.keys(copyState.plan.rows[0]?.draft ?? {}).length"
        :details="copyState.details"
        @source="requestOpen(current.table, copyState.sourceId, current.parent)"
      />
      <a-alert v-if="current.id && recordLocks(form).M" type="info">
        {{ recordLocks(form).M }}
      </a-alert>
      <RecordDialogBody
        v-model="form"
        :model="model"
        :current="current"
        :groups="groups"
        :log-groups="logGroups"
        :readonly="objectReadonly"
        :fields-readonly="fieldsReadonly"
        :loading="loading"
        :saving="saving"
        :section="objectSection"
        :dirty="dirty || childDirty()"
        @dirty="dirty = true"
        @save="save"
        @jump="(target, id) => requestOpen(target, id, undefined, true)"
      >
        <template v-if="$slots['object-fields']" #fields>
          <slot
            name="object-fields"
            :current="current"
            :model="model"
            :form="form"
            :groups="groups"
            :readonly="fieldsReadonly"
            :columns="Number(model!.display?.object.cols) || 4"
            :is-new="current.id === null"
            :dirty="dirty || childDirty()"
            :update="(value: Record<string, unknown>) => (form = value)"
            :mark-dirty="() => (dirty = true)"
            :save="save"
            :open="requestOpen"
          />
        </template>
        <template #details>
          <component
            :is="resolveExtension(model, 'object-details')"
            v-if="current.id"
            :id="current.id"
            :key="current.table + ':' + current.id"
            :table="current.table"
            @refresh="refresh"
          />
          <ActionBar
            v-if="current.id && !model!.ui?.['controlled-source']"
            :table="current.table"
            :placements="['tabbutton']"
            :readonly="fieldsReadonly"
            :ids="[current.id]"
            :record="current.id"
            :draft="form"
            :dirty="dirty || childDirty()"
            :save="save"
            @refresh="refresh"
            @close="back"
            @open="(target: string, id: number) => requestOpen(target, id, undefined, true)"
            @related="openRelated"
          />
        </template>
        <template #inlineChildren>
          <ObjectChildTabs
            v-if="inlineTabs.length"
            ref="inlineChildTables"
            :key="current.table + '-' + current.id"
            v-model="inlineTab"
            :tabs="inlineTabs"
            :counts="childCounts"
            :readonly="objectReadonly"
            :parent-writable="model!.mask.includes('M')"
            :parent="current.id ? { table: current.table, id: current.id } : undefined"
            @loaded="refreshChildCount"
            @open="(target, id, parent) => requestOpen(target, id, parent, true)"
            @jump="(target: string, id: number) => requestOpen(target, id, undefined, true)"
          />
        </template>
        <template #children>
          <ObjectChildTabs
            v-show="objectSection !== 'fields' && objectSection !== 'logs'"
            v-if="current.id"
            ref="childTables"
            :key="current.table + '-' + current.id"
            v-model="standaloneTab"
            :active-section="objectSection"
            :tabs="standaloneTabs"
            :readonly="objectReadonly"
            :parent-writable="model!.mask.includes('M')"
            :parent="{ table: current.table, id: current.id }"
            @loaded="refreshChildCount"
            @open="(target, id, parent) => requestOpen(target, id, parent, true)"
            @jump="(target: string, id: number) => requestOpen(target, id, undefined, true)"
          />
        </template>
      </RecordDialogBody>
      <template #footer>
        <div class="object-footer">
          <span v-if="copyState?.fromList">
            从列表复制（选中 1 条）。保存后返回列表；“保存并继续复制”将从同一来源再开一张。
          </span>
          <span v-else>{{ auditText }}</span>
          <a-button v-if="copyState?.fromList" :disabled="saving" @click="back">关闭</a-button>
        </div>
      </template>
    </RecordSurface>
    <a-modal
      v-if="related"
      role="dialog"
      aria-modal="true"
      :visible="true"
      :footer="false"
      width="var(--density-dialog-record-width)"
      :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
      @cancel="related = undefined"
    >
      <RelatedList :table="related.table" label="" :initial-filter="related.filter" generic-list />
    </a-modal>
  </div>
</template>

<style scoped>
.copy-unsaved {
  margin-inline-start: auto;
  color: rgb(var(--warning-6));
}
.template-notice {
  margin-bottom: var(--density-gap);
}
</style>
