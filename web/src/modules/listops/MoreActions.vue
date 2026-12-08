<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import RecordMerge from '../catalog/RecordMerge.vue'
import MoreCopyPanel from './MoreCopyPanel.vue'
import MultiCopyDialog from './MultiCopyDialog.vue'
import MoreBatchPanel from './MoreBatchPanel.vue'
import ModifySelectedPanel from './ModifySelectedPanel.vue'
import MoreOperationScope from './MoreOperationScope.vue'
import MoreExportPanel from './MoreExportPanel.vue'
import MoreImportPanel from './MoreImportPanel.vue'
import ImportHistoryResult from './ImportHistoryResult.vue'
import MorePrintPanel from './MorePrintPanel.vue'
import ExportDirectory from './ExportDirectory.vue'
import ConfigIcon from '../../components/common/ConfigIcon.vue'
import ReferencePicker from '../../components/common/ReferencePicker.vue'
import { useMoreActions, type MoreProps } from './useMoreActions'
import type { Action } from './types'
const props = defineProps<MoreProps>()
const emit = defineEmits<{ saved: []; match: []; action: [id: number]; copied: [ids: number[]] }>()
const state = useMoreActions(props, () => emit('saved'))
const {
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
} = state
const multiCopyPlan = computed(() =>
  action.value === 'copy' && !outcome.value && (plan.value?.rows.length ?? 0) >= 2
    ? plan.value
    : undefined,
)
let copiedIds: number[] = []
function recordCopies(ids: number[]) {
  if (multiCopyPlan.value) state.rememberOperation(multiCopyPlan.value.id)
  copiedIds.push(...ids)
}
watch(multiCopyPlan, () => {
  if (copiedIds.length) emit('copied', copiedIds)
  copiedIds = []
})
const mergeOpen = ref(false)
const exportDirectory = ref(false)
const titles: Record<Action, string> = {
  copy: '复制',
  selected: '修改选中行',
  result: '修改结果集（批量修改）',
  export: '导出',
  import: '导入',
  print: '套打',
}
defineExpose({ copy: () => state.open('copy') })
const configured = computed(() => props.model.configured_mask ?? props.model.mask)
const title = computed(() => (action.value ? `${titles[action.value]} - ${props.model.label}` : ''))
const printPanel = ref<InstanceType<typeof MorePrintPanel>>()
function print() {
  printPanel.value?.print()
}
function select(value: string | number | Record<string, unknown> | undefined) {
  if (value === 'merge') {
    mergeOpen.value = props.context?.selectedIds.length === 2 && !props.context.hasUnsavedChanges
    return
  }
  if (value === 'match') {
    emit('match')
    return
  }
  // SYS_ACTION menu items run in their ActionBar (save prompt, confirmation, parameters).
  if (typeof value === 'string' && value.startsWith('action:'))
    emit('action', Number(value.slice(7)))
  else state.open(value as Action)
}
// 套打: one template list (original print/options.jsp “可用模板”) holding the JRXML
// templates (jr:) and the table templates (tb:).
const printChoice = computed({
  get: () =>
    jrxmlTemplate.value
      ? 'jr:' + jrxmlTemplate.value
      : templateID.value
        ? 'tb:' + templateID.value
        : undefined,
  set: (value?: string) => {
    jrxmlTemplate.value = value?.startsWith('jr:') ? value.slice(3) : ''
    templateID.value = value?.startsWith('tb:') ? value.slice(3) : undefined
    artifact.value = undefined
  },
})
const jrxmlChosen = computed(() =>
  jrxmlTemplates.value.find((t) => t.reference === jrxmlTemplate.value),
)
// JRXML prints saved records by id (1–100), so 全部结果 is not offered for it.
watch(jrxmlChosen, (chosen) => {
  if (chosen && scope.value === 'result')
    scope.value = props.context?.selectedIds.length ? 'selected' : 'page'
})
const jrxmlIds = computed(() =>
  scope.value === 'selected'
    ? (props.context?.selectedIds ?? [])
    : (props.context?.rows.map((row) => row.id) ?? []),
)
</script>
<template>
  <a-dropdown
    trigger="hover"
    animation-name="none"
    :duration="0"
    :popup-max-height="false"
    @select="select"
  >
    <a-button aria-label="更多操作" :disabled="(!context || !caps) && !extraActions?.length">
      更多
    </a-button>
    <template #content>
      <a-doption value="export" :disabled="!caps?.export">导出</a-doption>
      <!-- JRXML templates need no export right; table templates do (loadTemplates). -->
      <a-doption value="print">套打</a-doption>
      <a-doption
        v-if="/[AM]/.test(configured)"
        value="import"
        :disabled="!caps?.create && !caps?.modify"
      >
        <span>导入</span>
      </a-doption>
      <a-doption v-if="!object && configured.includes('A')" value="copy" :disabled="!caps?.create">
        <span>复制</span>
      </a-doption>
      <a-doption v-if="configured.includes('M')" value="selected" :disabled="!caps?.modify">
        <span>修改选中行</span>
      </a-doption>
      <a-doption v-if="configured.includes('M')" value="result" :disabled="!caps?.modify">
        <span>修改结果集（批量修改）</span>
      </a-doption>
      <a-doption v-if="object && model.match_enabled" value="match">查重</a-doption>
      <a-doption
        v-if="!object && model.merge_enabled"
        value="merge"
        :disabled="!caps?.modify || context?.selectedIds.length !== 2 || context.hasUnsavedChanges"
      >
        合并所选记录
      </a-doption>
      <a-dgroup v-if="extraActions?.length" title="动作">
        <a-doption
          v-for="item in extraActions"
          :key="item.id"
          :value="'action:' + item.id"
          :disabled="!item.enabled"
          :title="item.reason"
        >
          <template v-if="item.icon" #icon>
            <ConfigIcon :src="item.icon" />
          </template>
          <span>{{ item.label }}</span>
        </a-doption>
      </a-dgroup>
    </template>
  </a-dropdown>
  <RecordMerge
    v-if="mergeOpen && context"
    :table="context.table"
    :ids="context.selectedIds.map(Number)"
    @refresh="emit('saved')"
    @close="mergeOpen = false"
  />
  <a-modal
    v-model:visible="dirtyDialog"
    width="var(--density-dialog-small)"
    title="列表有未保存的修改"
    :mask-closable="false"
  >
    <p>选择如何继续；取消会保留当前输入和选择。</p>
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <template #footer>
      <div class="dialog-actions">
        <div class="dialog-secondary">
          <a-button status="danger" :disabled="loading" @click="state.resolveDirty(false)">
            放弃修改
          </a-button>
        </div>
        <a-button :disabled="loading" @click="dirtyDialog = false">取消</a-button>
        <a-button type="primary" :loading="loading" @click="state.resolveDirty(true)">
          保存后继续
        </a-button>
      </div>
    </template>
  </a-modal>
  <MultiCopyDialog
    v-if="multiCopyPlan"
    :key="multiCopyPlan.id"
    v-model:busy="loading"
    :plan="multiCopyPlan"
    :model="model"
    :parent="context?.parent"
    :parent-key="copyParentKey"
    :unique-keys="caps?.schema.unique_keys"
    :prepare-error="error"
    @copied="recordCopies"
    @complete="action = undefined"
    @close="state.close"
    @reselect="copyFrom = true"
  />
  <a-modal
    v-else-if="action"
    :visible="true"
    :title="title"
    :title-align="action === 'import' || action === 'export' ? 'start' : undefined"
    :width="action === 'export' ? 1100 : action === 'import' ? 960 : 'var(--density-dialog-large)'"
    :align-center="action !== 'import'"
    :top="action === 'import' ? 'min(40px, 6vh)' : undefined"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    :mask-closable="false"
    :modal-class="action === 'export' ? 'a-more-modal export-dialog' : 'a-more-modal'"
    @cancel="state.close"
  >
    <template v-if="action === 'import'" #title>
      <div class="import-dialog-title">
        <span>{{ title }}</span>
        <span class="import-dialog-hint">按模板整理数据后导入，先校验再写入</span>
      </div>
    </template>
    <template v-else-if="action === 'export'" #title>
      <span>{{ title }}</span>
      <small class="export-summary" :title="exportState.summary">{{ exportState.summary }}</small>
    </template>
    <a-alert v-if="error || resumeError" type="error">{{ error || resumeError }}</a-alert>
    <a-space v-if="lastOperation" wrap>
      <a-button type="text" @click="state.resume()">查看上次任务结果</a-button>
    </a-space>
    <a-space v-if="action === 'result' && recentResults.length" wrap>
      <a-button
        v-for="item in recentResults"
        :key="item.operation_id"
        type="text"
        @click="state.resume(item.operation_id)"
      >
        查看结果 {{ item.operation_id }}
      </a-button>
    </a-space>
    <a-spin :loading="loading" style="width: 100%" :inert="loading">
      <ImportHistoryResult
        v-if="importHistory"
        v-bind="importHistory"
        @close="importHistory = undefined"
      />
      <p v-if="action === 'copy' && !plan && loading" role="status">正在准备复制草稿…</p>
      <MoreCopyPanel
        v-if="action === 'copy' && plan"
        v-model:rows="rows"
        v-model:assignments="assignments"
        v-model:strategy="strategy"
        v-model:edit-mode="editMode"
        :action="action"
        :plan="plan"
        :fields="fields"
        :outcome="outcome"
        :loading="loading"
        @apply-uniform="state.applyUniform"
      />
      <ModifySelectedPanel
        v-if="action === 'selected'"
        v-model:rows="rows"
        v-model:assignments="assignments"
        v-model:edit-mode="editMode"
        :plan="plan"
        :fields="fields"
        :outcome="outcome"
        :loading="loading"
      />
      <MoreBatchPanel
        v-if="action === 'result'"
        v-model:assignments="assignments"
        :total="total"
        :plan="plan"
        :fields="fields"
        :filter="context?.appliedQuery.filter ?? {}"
        :all-fields="model.fields"
        :outcome="outcome"
      />
      <MoreOperationScope
        v-if="action === 'print'"
        v-model="scope"
        :page-count="context?.rows.length ?? 0"
        :selected-count="context?.selectedIds.length ?? 0"
        :total="total"
        :disabled-result="action === 'print' && !!jrxmlChosen"
      />
      <MoreExportPanel
        v-if="action === 'export'"
        :state="exportState"
        @open-directory="exportDirectory = true"
      />
      <MorePrintPanel
        v-if="action === 'print'"
        ref="printPanel"
        v-model:choice="printChoice"
        v-model:remember="remember"
        :can-export="!!caps?.export"
        :jrxml-templates="jrxmlTemplates"
        :templates="templates"
        :jrxml-chosen="jrxmlChosen"
        :model-name="model.name"
        :jrxml-ids="jrxmlIds"
        :object="object"
        :artifact="artifact"
      />
      <MoreImportPanel
        v-if="action === 'import'"
        v-model:mode="mode"
        v-model:unique-key="uniqueKey"
        v-model:strategy="strategy"
        v-model:start-row="startRow"
        v-model:start-column="startColumn"
        v-model:skip-rows="skipRows"
        v-model:separator="separator"
        v-model:ignore-empty="ignoreEmpty"
        v-model:skip-invalid="skipInvalid"
        v-model:background="background"
        :caps="caps"
        :file-name="file?.name"
        :sheet="sheet"
        :plan="plan"
        :invalid-rows="invalidRows"
        @choose-file="state.chooseFile"
        @template="state.templateFile"
        @validate="state.upload()"
      />
      <section v-if="outcome" class="operation-outcome">
        <a-alert v-if="outcome.message" type="error">{{ outcome.message }}</a-alert>
        <h3>
          {{
            outcome.state === 'queued' || outcome.state === 'running'
              ? '处理中'
              : outcome.rolled_back
                ? '整批已回滚'
                : '处理结果'
          }}
        </h3>
        <p>
          找到 {{ outcome.found }}，成功 {{ outcome.succeeded }}，失败 {{ outcome.failed }}，跳过
          {{ outcome.skipped }}
        </p>
        <a-button
          v-if="
            action === 'result' && outcome.failed && !['queued', 'running'].includes(outcome.state)
          "
          @click="state.retryFailed()"
        >
          重试全部失败行
        </a-button>
        <p
          v-for="row in outcome.rows.filter((row) => !row.success && row.action !== 'skipped')"
          :key="row.index"
        >
          第 {{ row.index }} 行 {{ row.id ? '#' + row.id : '' }}：{{ row.error }}
          <a-button
            v-if="action === 'result' && !['queued', 'running'].includes(outcome.state)"
            type="text"
            @click="state.retryFailed(row.index)"
          >
            重试
          </a-button>
        </p>
      </section>
      <section v-if="artifact" class="artifact">
        <p>
          文件已生成：{{ artifact.filename }} {{ artifact.rows ?? '' }}
          {{ artifact.rows !== undefined ? '条' : '' }}
        </p>
      </section>
    </a-spin>
    <template #footer>
      <div class="dialog-actions a-dialog-footer">
        <div class="dialog-secondary">
          <a-button
            v-if="artifact && action !== 'export'"
            :disabled="loading"
            @click="state.download(artifact)"
          >
            下载文件
          </a-button>
          <a-button v-if="artifact && action === 'export'" @click="exportDirectory = true">
            查看导出目录
          </a-button>
          <a-button v-if="artifact && action === 'print'" :disabled="loading" @click="print">
            打开打印对话框
          </a-button>
          <a-button v-if="action === 'copy'" :disabled="loading" @click="copyFrom = true">
            重新选择来源
          </a-button>
          <a-button
            v-if="action === 'result'"
            :disabled="loading || !!resumeError"
            @click="state.prepare()"
          >
            {{ plan ? '重新预览' : '预览修改' }}
          </a-button>
          <a-button
            v-if="action === 'result' && plan"
            :disabled="loading"
            @click="state.previewExport"
          >
            下载完整预览
          </a-button>
          <span v-if="action === 'selected'">
            将修改 {{ plan?.rows.length ?? 0 }} 条记录；整批成功才保存，任一条失败则全部不保存
          </span>
          <a-checkbox v-if="action === 'result'" v-model="background">
            后台执行（完成后通过消息通知）
          </a-checkbox>
          <a-button
            v-if="action === 'print' && state.canGenerate.value"
            :disabled="loading || !caps?.export"
            @click="state.autoTemplate"
          >
            根据缺省主模板创建
          </a-button>
          <a-button
            v-if="action === 'import' && plan && (invalidRows.length || outcome?.failed)"
            :disabled="loading"
            @click="state.errorsFile"
          >
            下载错误回报
          </a-button>
        </div>
        <a-button :disabled="loading" @click="state.close">
          {{ outcome || artifact ? '关闭' : '取消' }}
        </a-button>
        <a-button
          v-if="action === 'copy' || action === 'selected'"
          type="primary"
          :disabled="!plan || loading"
          @click="state.execute"
        >
          {{ action === 'copy' ? '保存(S)' : `保存修改（${plan?.rows.length ?? 0} 条）` }}
        </a-button>
        <a-button
          v-if="action === 'result'"
          type="primary"
          :disabled="!plan || loading || !!outcome"
          @click="state.execute"
        >
          确认修改
          {{ plan?.rows.filter((row) => !row.comparison_hidden && !row.unchanged).length ?? 0 }} 条
        </a-button>
        <a-button
          v-if="action === 'export'"
          type="primary"
          :disabled="loading || !exportState.canSubmit || !!artifact"
          @click="state.exportFile"
        >
          导出
        </a-button>
        <a-button
          v-if="action === 'print' && !jrxmlChosen"
          type="primary"
          :disabled="!templateID || loading"
          @click="state.printPreview"
        >
          生成预览
        </a-button>
        <a-button
          v-if="action === 'import'"
          type="primary"
          :disabled="!canImport || loading"
          @click="state.execute"
        >
          开始导入{{ plan ? `（${plan.rows.length - invalidRows.length} 行）` : '' }}
        </a-button>
      </div>
    </template>
  </a-modal>
  <ReferencePicker
    v-if="copyFrom"
    v-model:visible="copyFrom"
    :field="copyField"
    multiple
    :model-value="null"
    @confirm="state.chooseCopy"
  />
  <ExportDirectory v-model:visible="exportDirectory" />
</template>
<style scoped src="./morePanels.css"></style>
<style scoped>
.import-dialog-title {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  column-gap: 8px;
  font-weight: 600;
}
.import-dialog-hint {
  color: var(--color-text-3);
  font-size: 12px;
  font-weight: 400;
}
</style>

<style scoped>
.export-summary {
  margin-left: 8px;
  font-size: 12px;
  font-weight: normal;
  color: var(--color-text-3);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
:global(.export-dialog > .arco-modal-body) {
  background: var(--color-fill-1);
}
</style>
