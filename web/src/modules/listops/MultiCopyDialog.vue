<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, provide, ref, watch } from 'vue'
import type { Model, ParentRecord } from '../../api'
import FieldControl from '../../components/common/FieldControl.vue'
import RecordDialogBody from '../../components/object/RecordDialogBody.vue'
import RecordSectionTabs from '../../components/object/RecordSectionTabs.vue'
import { fieldErrorsKey } from '../../components/object/validation'
import type { Plan } from './types'
import { useMultiCopy, type CopyDraft } from './useMultiCopy'
import MultiCopyNotice from './MultiCopyNotice.vue'

const props = defineProps<{
  plan: Plan
  model: Model
  parent?: { table: string; id: string }
  parentKey?: string
  uniqueKeys?: string[][]
  prepareError: string
}>()
const busy = defineModel<boolean>('busy', { required: true })
const emit = defineEmits<{ close: []; complete: []; copied: [ids: number[]]; reselect: [] }>()
const RecordPage = defineAsyncComponent(() => import('../../views/DataPage.vue'))
const opened = ref<{ table: string; id: number; parent?: ParentRecord }>()
const copy = useMultiCopy(
  props.plan,
  props.model,
  props.parentKey,
  props.parent?.id,
  props.uniqueKeys,
)
const { remaining, suffix } = copy
const all = ref(false)
const rowView = ref(false)
const active = ref(0)
const current = computed(() => remaining.value[active.value])
const section = ref('fields')
const error = ref('')
const panel = ref<HTMLElement>()
const tableFields = computed(() => (all.value ? copy.columns : copy.compact))
const resetKeys = new Set(props.plan.fields.filter((f) => f.copy_reset).map((f) => f.key))
const missingCount = computed(() => remaining.value.filter((d) => copy.missing(d).length).length)
const failedCount = computed(() => remaining.value.filter((d) => d.error).length)
const rules = computed(() =>
  copy.fields
    .flatMap((f) => {
      if (copy.unique.has(f.key)) return [f.label + '（须唯一，请填写）']
      if (f.obtain === 'sheetNo') return [f.label + '（保存时自动生成）']
      if (copy.generated(f)) return [f.label + '（按规则重新生成）']
      if (resetKeys.has(f.key)) return [f.label + '（重置为默认）']
      const drafts = rowView.value && current.value ? [current.value] : remaining.value
      if (drafts.some((d) => copy.missing(d).includes(f))) return [f.label + '（必填，请补充）']
      return []
    })
    .concat(
      copy.combinations.map((group) => group.map((f) => f.label).join(' + ') + '（组合须唯一）'),
    ),
)
const groups = copy.groups.filter((g) => g.key !== 'logs')
const logs = copy.groups.filter((g) => g.key === 'logs')
const detailCounts = computed(() =>
  Object.fromEntries(
    (current.value?.source.details ?? []).filter((d) => d.readable).map((d) => [d.table, d.count]),
  ),
)
const detailTabs = computed(() =>
  props.model.tabs.filter(
    (tab) => tab.display_mode !== 'I' && Object.hasOwn(detailCounts.value, tab.table),
  ),
)
const fieldErrors = ref<Record<string, string>>({})
provide(fieldErrorsKey, fieldErrors)
watch(
  () => (current.value ? copy.missing(current.value) : []),
  (fields) => {
    fieldErrors.value = Object.fromEntries(fields.map((f) => [f.key, f.label + '须填写']))
  },
  { immediate: true },
)
function openSource(d: CopyDraft) {
  opened.value = {
    table: props.model.name,
    id: Number(d.source.record.id),
    parent: props.parent && { table: props.parent.table, id: Number(props.parent.id) },
  }
}
function move(delta: number) {
  active.value = Math.max(0, Math.min(remaining.value.length - 1, active.value + delta))
}
async function enterRow() {
  rowView.value = true
  await nextTick()
  panel.value?.focus()
}
function keyboard(e: KeyboardEvent) {
  if (busy.value || !rowView.value || opened.value || e.isComposing || e.defaultPrevented) return
  if (e.ctrlKey && e.key === 'Enter') {
    e.preventDefault()
    void save()
  } else if (
    !e.altKey &&
    !e.metaKey &&
    !e.ctrlKey &&
    !e.shiftKey &&
    !(e.target as HTMLElement).closest(
      '.arco-input-number,.arco-picker,.arco-select,.reference-control,textarea,select,[contenteditable=true],[role=combobox]',
    ) &&
    (e.key === 'ArrowUp' || e.key === 'ArrowDown')
  ) {
    e.preventDefault()
    move(e.key === 'ArrowUp' ? -1 : 1)
    void nextTick(() => panel.value?.focus())
  }
}
async function save() {
  if (busy.value || !remaining.value.length) return
  busy.value = true
  error.value = ''
  try {
    const saved = await copy.execute()
    emit('copied', saved)
    if (!remaining.value.length) emit('complete')
    else move(0)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <a-modal
    :visible="true"
    :width="rowView ? 'min(1400px, calc(100vw - 40px))' : 'min(1100px, calc(100vw - 24px))'"
    :mask-closable="false"
    :esc-to-close="!busy && !opened"
    :closable="!busy"
    :modal-class="['a-more-modal', 'multi-copy-modal', { 'multi-copy-expanded': rowView }]"
    @cancel="emit('close')"
  >
    <template #title>
      <div class="copy-title">
        <small v-if="rowView">{{ model.path || model.label }} · 列表</small>
        <strong>复制选中行</strong>
        <span>{{ model.label }}</span>
        <span>
          {{
            rowView
              ? '第 ' + (active + 1) + ' / ' + remaining.length + ' 条'
              : '已选 ' + plan.rows.length + ' 条'
          }}
        </span>
        <a-tag v-if="rowView" color="arcoblue">新记录</a-tag>
      </div>
    </template>
    <div ref="panel" tabindex="-1" class="copy-body" :inert="busy" @keydown="keyboard">
      <a-alert v-if="prepareError" type="error">{{ prepareError }}</a-alert>
      <a-alert v-if="error" type="error">{{ error }}</a-alert>
      <template v-if="!rowView">
        <MultiCopyNotice
          :drafts="remaining"
          :rules="rules"
          :row-view="false"
          :heading="'已按来源填好可复制的字段，保存后才会新增 ' + remaining.length + ' 条记录'"
        />
        <div v-if="copy.name" class="copy-fill">
          <strong>批量填写{{ copy.name.label }}：</strong>
          <span>原{{ copy.name.label }}</span>
          +
          <a-input v-model="suffix" aria-label="名称后缀" />
          <a-link @click="copy.fillNames">应用到未填写的行</a-link>
          <small>只填空白行，保留手动填写的值</small>
        </div>
        <div class="copy-summary">
          <strong>复制草稿</strong>
          <a-tag color="arcoblue">
            {{ remaining.length }} 条记录 · {{ missingCount }} 条待填写
          </a-tag>
          <span v-if="failedCount" class="failed">{{ failedCount }} 条失败</span>
          <div class="view-switch">
            视图：表格 ｜
            <a-link @click="enterRow">逐行编辑（完整表单）</a-link>
            ·
            <a-link @click="all = !all">
              {{ all ? '收起其余字段' : '显示全部字段（' + copy.columns.length + '）' }}
            </a-link>
          </div>
        </div>
        <div class="copy-grid">
          <table>
            <thead>
              <tr>
                <th>#</th>
                <th>来源记录</th>
                <th v-for="f in tableFields" :key="f.key">
                  {{ f.label }}{{ copy.unique.has(f.key) ? ' *（须唯一）' : '' }}
                </th>
                <th>结果</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="d in remaining" :key="d.source.index">
                <td>{{ d.source.index }}</td>
                <td>
                  <a-link href="#" @click.prevent="openSource(d)">
                    {{ copy.sourceLabel(d) }} ↗
                  </a-link>
                </td>
                <td
                  v-for="f in tableFields"
                  :key="f.key"
                  :class="{ invalid: copy.missing(d).some((m) => m.key === f.key) }"
                >
                  <span v-if="copy.generated(f)">
                    {{
                      f.obtain === 'sheetNo'
                        ? '保存时生成'
                        : d.values[f.key] +
                          (String(d.values[f.key]) === String(d.source.draft[f.key])
                            ? '（按规则生成）'
                            : '（手动填写）')
                    }}
                  </span>
                  <FieldControl
                    v-else
                    :field="f"
                    :model-value="
                      f.key === copy.displayKey && !copy.writable.has(f.key)
                        ? d.source.record.values[f.key]
                        : d.values[f.key]
                    "
                    :reference-record="d.values"
                    :siblings="copy.fields"
                    :readonly="
                      !copy.writable.has(f.key) ||
                      f.key === parentKey ||
                      (!all && f.key === copy.displayKey && !copy.unique.has(f.key))
                    "
                    :validation-error="
                      copy.missing(d).some((m) => m.key === f.key) ? '请填写' + f.label : undefined
                    "
                    :aria-label="'第' + d.source.index + '行' + f.label"
                    popup-container=".multi-copy-modal"
                    @jump="(table, id) => (opened = { table, id })"
                    @update:model-value="copy.setField(d, f.key, $event)"
                  />
                </td>
                <td :class="d.error ? 'failed' : copy.missing(d).length ? 'waiting' : 'ready'">
                  {{ copy.status(d) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
      <template v-else-if="current">
        <div class="row-toolbar">
          <a-button type="primary" :loading="busy" @click="save">
            保存并新增（{{ remaining.length }} 条）
          </a-button>
          <a-button :disabled="!active" @click="move(-1)">上一条</a-button>
          <a-button :disabled="active + 1 >= remaining.length" @click="move(1)">下一条</a-button>
          <small>{{ remaining.length }} 条草稿尚未保存</small>
        </div>
        <RecordSectionTabs
          :active="section"
          :tabs="detailTabs"
          :counts="detailCounts"
          :persisted="false"
          :disabled="busy"
          @select="section = $event"
        />
        <div class="row-layout">
          <aside>
            <strong>草稿（{{ remaining.length }} 条）</strong>
            <small>
              {{ missingCount }} 条待填写 ·
              {{ remaining.filter((d) => !d.error && !copy.missing(d).length).length }} 条就绪
            </small>
            <button
              v-for="(d, i) in remaining"
              :key="d.source.index"
              type="button"
              :aria-current="active === i"
              @click="active = i"
            >
              {{ d.source.index }} · {{ copy.sourceLabel(d) }}
              <small :class="d.error ? 'failed' : copy.missing(d).length ? 'waiting' : 'ready'">
                {{ copy.status(d) }}
              </small>
            </button>
            <div class="row-back">
              <small>↑ ↓ 切换行，Ctrl+Enter 保存全部</small>
              <a-link @click="rowView = false">返回表格视图</a-link>
            </div>
          </aside>
          <main>
            <MultiCopyNotice
              :drafts="[current]"
              :rules="rules"
              row-view
              :heading="
                '第 ' +
                current.source.index +
                ' 条：已按 ' +
                copy.sourceLabel(current) +
                ' 填好 ' +
                copy.copiedFieldCount(current) +
                ' 个来源字段'
              "
              @source="openSource(current)"
            />
            <RecordDialogBody
              :key="current.source.index"
              :model-value="current.values"
              :model="model"
              :current="{
                table: model.name,
                id: null,
                parent: parent && { table: parent.table, id: Number(parent.id) },
              }"
              :groups="groups"
              :log-groups="logs"
              :readonly="false"
              :fields-readonly="false"
              :loading="false"
              :saving="busy"
              :section="section"
              dirty
              @update:model-value="copy.change(current, $event)"
              @save="save"
              @jump="(table, id) => (opened = { table, id })"
            />
          </main>
        </div>
      </template>
    </div>
    <template #footer>
      <div class="copy-footer">
        <small>
          {{ rowView ? '逐行编辑，切换时保留输入。' : '逐行保存，失败行可修改后重试。' }}
        </small>
        <a-link v-if="!rowView" :disabled="busy" @click="emit('reselect')">重新选择来源</a-link>
        <a-button :disabled="busy" @click="emit('close')">{{ rowView ? '关闭' : '取消' }}</a-button>
        <a-button v-if="!rowView" type="primary" :loading="busy" @click="save">
          保存并新增（{{ remaining.length }} 条）
        </a-button>
      </div>
    </template>
  </a-modal>
  <RecordPage
    v-if="opened"
    :table="opened.table"
    :label="model.label"
    :record="opened"
    :record-parent="opened.parent"
    @record-close="opened = undefined"
  />
</template>
<style scoped src="./multiCopy.css"></style>
