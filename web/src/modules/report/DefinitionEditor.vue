<script setup lang="ts">
// 修改报表模板: fact fields on the left; page, column, row and measure zones on the right.
// A dimension's zone is its position_ (P page, H column, V row); measures are facts. Group settings
// (per zone) and measure settings open in their own dialogs and apply only on OK.
import FiltersEditor from './FiltersEditor.vue'
import ReferenceDimensions from './ReferenceDimensions.vue'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useCloseGuard } from '../../components/common/closeScope'
import { Message } from '../../components/common/messages'
import { metadataDraftMessage } from '../../api/metadataDraft'
import {
  addDimension,
  addFact,
  definitionDraft,
  getDefinition,
  moveDefinition,
  saveDefinition,
  type Definition,
  type DefinitionView,
  type Dimension,
  type Fact,
} from './definition'
const props = defineProps<{ id: number; query?: boolean }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const view = ref<DefinitionView>()
const draft = ref<Definition>()
const original = ref('')
const error = ref('')
const loading = ref(false)
const saving = ref(false)
const fieldID = ref<number>()
const dirty = computed(() => !!draft.value && JSON.stringify(draft.value) !== original.value)
const requestClose = useCloseGuard(
  () => dirty.value,
  () => loading.value || saving.value,
)
let request = 0
async function load() {
  const ticket = ++request
  loading.value = true
  error.value = ''
  view.value = undefined
  draft.value = undefined
  try {
    const result = await getDefinition(props.id, props.query)
    if (ticket !== request) return
    view.value = result
    draft.value = definitionDraft(result)
    original.value = JSON.stringify(draft.value)
    fieldID.value = result.fields.find((f) => f.id > 0)?.id
  } catch (e) {
    if (ticket === request) error.value = (e as Error).message
  } finally {
    if (ticket === request) loading.value = false
  }
}
watch(() => props.id, load, { immediate: true })
onBeforeUnmount(() => request++)

const zoneDefs = [
  { code: 'P', title: '页定义', short: '页', hint: '仅在透视分析中有效' },
  { code: 'H', title: '列定义', short: '列', hint: '在透视分析中展开为列标题' },
  { code: 'V', title: '行定义', short: '行', hint: '' },
] as const
type Zone = (typeof zoneDefs)[number]['code']
const zoneTitle = (code: Zone) => zoneDefs.find((z) => z.code === code)!.title
const fields = computed(() => view.value?.fields.filter((f) => f.id > 0) ?? [])
const selectedField = computed(() => fields.value.find((f) => f.id === fieldID.value))
function zoneDims(code: Zone) {
  return (draft.value?.dimensions ?? [])
    .filter((d) => d.position_ === code)
    .sort((a, b) => a.orderno - b.orderno)
}
const nextOrder = (rows: { orderno: number }[]) =>
  rows.reduce((max, row) => Math.max(max, row.orderno), 0) + 10

function addToZone(code: Zone) {
  const field = selectedField.value
  if (!field || !view.value || !draft.value) return
  if (draft.value.dimensions.length >= 32) {
    error.value = '维度最多 32 个'
    return
  }
  const dimension: Dimension = {
    ...addDimension(field, view.value.source_table),
    position_: code,
    orderno: nextOrder(zoneDims(code)),
  }
  if (draft.value.dimensions.some((d) => d.columnlink === dimension.columnlink)) {
    error.value = '维度字段不能重复'
    return
  }
  draft.value.dimensions.push(dimension)
  error.value = ''
}
function addMeasure() {
  const field = selectedField.value
  if (!field || !draft.value) return
  if (draft.value.facts.length >= 32) {
    error.value = '度量最多 32 个'
    return
  }
  draft.value.facts.push(addFact(field, draft.value.facts))
  error.value = ''
}
function addComputed() {
  if (!draft.value || draft.value.facts.length >= 32) return
  draft.value.facts.push({
    ...addFact({ id: 0, key: '', label: '计算度量', type: 'number' }, draft.value.facts),
    userfact: '=1',
  })
}
function removeDimension(dim: Dimension) {
  const list = draft.value?.dimensions
  const index = list?.indexOf(dim) ?? -1
  if (list && index >= 0) list.splice(index, 1)
}
function removeFact(index: number) {
  draft.value?.facts.splice(index, 1)
}

// Group settings: edits go to a copy and apply on OK.
const groupZone = ref<Zone>()
const groupDraft = ref<Dimension[]>([])
function openGroup(code: Zone) {
  groupZone.value = code
  groupDraft.value = zoneDims(code).map((d) => ({ ...d }))
}
function applyGroup() {
  if (!groupZone.value) return
  zoneDims(groupZone.value).forEach((dim, i) => Object.assign(dim, groupDraft.value[i]))
  groupZone.value = undefined
}

// Measure settings: same pattern as group settings.
const factsOpen = ref(false)
const factDraft = ref<Fact[]>([])
function openFacts() {
  factsOpen.value = true
  factDraft.value = (draft.value?.facts ?? []).map((f) => ({ ...f }))
}
function applyFacts() {
  draft.value?.facts.forEach((fact, i) => Object.assign(fact, factDraft.value[i]))
  factsOpen.value = false
}

async function save() {
  if (!draft.value || saving.value || loading.value) return
  saving.value = true
  error.value = ''
  try {
    await saveDefinition(props.id, draft.value, props.query)
    original.value = JSON.stringify(draft.value)
    Message.success(metadataDraftMessage)
    emit('saved')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    saving.value = false
  }
}
const formats = ['#0', '#0.00', '#0.0000', '###,###,###', '###,###,##0.00', '0%', '0.00%']
const bucketOptions = [
  { value: '', label: '原值' },
  { value: 'year', label: '年' },
  { value: 'month', label: '月' },
  { value: 'day', label: '日' },
]
const orderOptions = [
  { value: '', label: '维度顺序' },
  { value: 'A', label: '升序' },
  { value: 'D', label: '降序' },
]
</script>
<template>
  <a-modal
    :visible="true"
    :title="view ? `修改报表模板 · ${view.name}` : '修改报表模板'"
    :width="1200"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    :mask-closable="false"
    :esc-to-close="false"
    modal-class="ba-definition-dialog"
    @cancel="requestClose(() => emit('close'))"
  >
    <div class="definition-editor" data-testid="ba-definition">
      <a-alert v-if="error" type="error">{{ error }}</a-alert>
      <a-spin v-if="loading" tip="正在读取报表定义…" />
      <template v-if="view && draft">
        <p class="def-sub">事实表 {{ view.source_table.toUpperCase() }}</p>
        <a-alert v-for="warning in view.warnings" :key="warning" type="warning">
          {{ warning }}
        </a-alert>

        <div class="def-body">
          <aside class="def-tree" aria-label="事实表字段">
            <h3>事实表字段</h3>
            <div v-if="selectedField" class="tree-add" aria-label="添加所选字段">
              <span class="tree-add-label">{{ selectedField.label }} 添加到</span>
              <a-button size="mini" :disabled="saving" @click="addToZone('P')">页</a-button>
              <a-button size="mini" :disabled="saving" @click="addToZone('H')">列</a-button>
              <a-button size="mini" :disabled="saving" @click="addToZone('V')">行</a-button>
              <a-button size="mini" :disabled="saving" @click="addMeasure">汇总</a-button>
            </div>
            <ul class="tree-list">
              <li v-for="field in fields" :key="field.id">
                <button
                  type="button"
                  class="tree-row"
                  :class="{ selected: field.id === fieldID }"
                  :aria-pressed="field.id === fieldID"
                  @click="fieldID = field.id"
                >
                  <span class="tree-icon" aria-hidden="true" />
                  <span class="tree-label">{{ field.label }}</span>
                  <span class="tree-key">{{ field.key }}</span>
                </button>
              </li>
            </ul>
            <ReferenceDimensions
              :table="view.source_table"
              :disabled="saving"
              @add="draft.dimensions.push($event)"
            />
          </aside>

          <div class="def-main">
            <div class="def-zones">
              <section
                v-for="zone in zoneDefs"
                :key="zone.code"
                class="zone"
                :aria-label="zone.title"
              >
                <header class="zone-head">
                  <strong>{{ zone.title }}</strong>
                  <span class="zone-count">{{ zoneDims(zone.code).length }}</span>
                  <span class="zone-spacer" />
                  <a-button size="mini" type="text" @click="openGroup(zone.code)">
                    分组字段设置
                  </a-button>
                </header>
                <p v-if="zone.hint" class="zone-hint">{{ zone.hint }}</p>
                <ul class="zone-list">
                  <li v-if="!zoneDims(zone.code).length" class="zone-empty">
                    从左侧选择字段，点“{{ zone.short }}”添加
                  </li>
                  <li
                    v-for="(dim, i) in zoneDims(zone.code)"
                    :key="dim.columnlink"
                    class="zone-item"
                  >
                    <span class="zone-name">{{ dim.description || dim.columnlink }}</span>
                    <a-button
                      size="mini"
                      type="text"
                      :aria-label="`${zone.title} ${dim.description} 上移`"
                      :disabled="i === 0 || saving"
                      @click="moveDefinition(zoneDims(zone.code), i, -1)"
                    >
                      ↑
                    </a-button>
                    <a-button
                      size="mini"
                      type="text"
                      :aria-label="`${zone.title} ${dim.description} 下移`"
                      :disabled="i === zoneDims(zone.code).length - 1 || saving"
                      @click="moveDefinition(zoneDims(zone.code), i, 1)"
                    >
                      ↓
                    </a-button>
                    <a-button
                      size="mini"
                      type="text"
                      status="danger"
                      :aria-label="`${zone.title} ${dim.description} 移除`"
                      :disabled="saving"
                      @click="removeDimension(dim)"
                    >
                      ×
                    </a-button>
                  </li>
                </ul>
              </section>

              <section class="zone" aria-label="汇总字段">
                <header class="zone-head">
                  <strong>汇总字段</strong>
                  <span class="zone-count">{{ draft.facts.length }}</span>
                  <span class="zone-spacer" />
                  <a-button size="mini" type="text" @click="openFacts">汇总字段设置</a-button>
                  <a-button size="mini" type="text" :disabled="saving" @click="addComputed">
                    新增
                  </a-button>
                </header>
                <ul class="zone-list">
                  <li v-if="!draft.facts.length" class="zone-empty">
                    从左侧选择字段，点“汇总”添加
                  </li>
                  <li v-for="(fact, i) in draft.facts" :key="i" class="zone-item">
                    <span class="zone-name">{{ fact.description || fact.valuename }}</span>
                    <span class="zone-func">{{ fact.userfact ? '公式' : fact.function_ }}</span>
                    <a-button
                      size="mini"
                      type="text"
                      :aria-label="`汇总字段 ${fact.description} 上移`"
                      :disabled="i === 0 || saving"
                      @click="moveDefinition(draft.facts, i, -1)"
                    >
                      ↑
                    </a-button>
                    <a-button
                      size="mini"
                      type="text"
                      :aria-label="`汇总字段 ${fact.description} 下移`"
                      :disabled="i === draft.facts.length - 1 || saving"
                      @click="moveDefinition(draft.facts, i, 1)"
                    >
                      ↓
                    </a-button>
                    <a-button
                      size="mini"
                      type="text"
                      status="danger"
                      :aria-label="`汇总字段 ${fact.description} 移除`"
                      :disabled="saving"
                      @click="removeFact(i)"
                    >
                      ×
                    </a-button>
                  </li>
                </ul>
              </section>
            </div>

            <p class="def-tip">
              <strong>提示</strong>
              分组字段越少，Cube 生成的时间越短。执行快速导出时，仅行定义的分组字段会被使用。
            </p>

            <div class="def-options">
              <a-checkbox v-model="draft.row_totals">行小计/总计</a-checkbox>
              <a-checkbox v-model="draft.column_totals">列小计/总计</a-checkbox>
            </div>
            <FiltersEditor
              v-model="draft.filters"
              :fields="view.fields"
              :table="view.source_table"
              :disabled="saving"
            />
          </div>
        </div>

        <a-modal
          v-if="groupZone"
          :visible="true"
          :title="`分组字段设置 · ${zoneTitle(groupZone)}`"
          :width="860"
          :mask-closable="false"
          :esc-to-close="false"
          modal-class="ba-group-dialog"
          ok-text="确定"
          cancel-text="取消"
          @ok="applyGroup"
          @cancel="groupZone = undefined"
        >
          <table class="set-table">
            <thead>
              <tr>
                <th>字段</th>
                <th>描述</th>
                <th>按汇总排序</th>
                <th>日期粒度</th>
                <th>在报表中隐藏</th>
                <th>序号</th>
                <th>可用</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!groupDraft.length">
                <td colspan="7" class="set-empty">该区域还没有字段</td>
              </tr>
              <tr v-for="(dim, i) in groupDraft" :key="dim.columnlink">
                <td>
                  <strong>{{ dim.description }}</strong>
                  <code>{{ dim.columnlink }}</code>
                </td>
                <td>
                  <a-input
                    v-model="dim.description"
                    :aria-label="`维度描述 ${i + 1}`"
                    :max-length="80"
                  />
                </td>
                <td>
                  <a-select
                    v-model="dim.measure_order"
                    :aria-label="`按汇总排序 ${i + 1}`"
                    :options="orderOptions"
                  />
                </td>
                <td>
                  <a-select
                    v-model="dim.ba_bucket"
                    :aria-label="`日期粒度 ${i + 1}`"
                    :options="bucketOptions"
                  />
                </td>
                <td>
                  <a-checkbox
                    :model-value="dim.hidehtml === 'Y'"
                    @update:model-value="dim.hidehtml = $event === true ? 'Y' : 'N'"
                  >
                    隐藏
                  </a-checkbox>
                </td>
                <td>
                  <a-input-number
                    v-model="dim.orderno"
                    :aria-label="`维度序号 ${i + 1}`"
                    :min="0"
                    :precision="0"
                  />
                </td>
                <td>
                  <a-checkbox
                    :model-value="dim.isactive === 'Y'"
                    @update:model-value="dim.isactive = $event === true ? 'Y' : 'N'"
                  >
                    可用
                  </a-checkbox>
                </td>
              </tr>
            </tbody>
          </table>
          <p class="set-hint">排序按汇总字段进行；隐藏后该字段仍参与分组，只是不显示在报表中。</p>
        </a-modal>

        <a-modal
          v-if="factsOpen"
          :visible="true"
          title="汇总字段设置"
          :width="1000"
          :mask-closable="false"
          :esc-to-close="false"
          modal-class="ba-measure-dialog"
          ok-text="确定"
          cancel-text="取消"
          @ok="applyFacts"
          @cancel="factsOpen = false"
        >
          <table class="set-table">
            <thead>
              <tr>
                <th>描述</th>
                <th>统计函数</th>
                <th>变量名</th>
                <th>计算公式（填写后代替汇总字段和函数）</th>
                <th>显示格式</th>
                <th>安全级别</th>
                <th>序号</th>
                <th>可用</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(fact, i) in factDraft" :key="i">
                <td>
                  <a-input
                    v-model="fact.description"
                    :aria-label="`度量描述 ${i + 1}`"
                    :max-length="80"
                  />
                </td>
                <td>
                  <a-select
                    v-model="fact.function_"
                    :aria-label="`统计函数 ${i + 1}`"
                    :options="['SUM', 'AVG', 'MIN', 'MAX', 'COUNT', 'VAR', 'STDEV', 'MEDIAN']"
                  />
                </td>
                <td>
                  <a-input
                    v-model="fact.valuename"
                    :aria-label="`变量名 ${i + 1}`"
                    :max-length="20"
                  />
                </td>
                <td>
                  <a-input
                    v-model="fact.userfact"
                    :aria-label="`计算公式 ${i + 1}`"
                    :max-length="255"
                    placeholder="=TOTAL / QUANTITY"
                  />
                </td>
                <td>
                  <a-select
                    v-model="fact.valueformat"
                    :aria-label="`显示格式 ${i + 1}`"
                    :options="formats"
                  />
                </td>
                <td>
                  <a-input-number
                    v-model="fact.sgrade"
                    :aria-label="`安全级别 ${i + 1}`"
                    :min="0"
                    :max="999"
                    :precision="0"
                  />
                </td>
                <td>
                  <a-input-number
                    v-model="fact.orderno"
                    :aria-label="`度量序号 ${i + 1}`"
                    :min="0"
                    :precision="0"
                  />
                </td>
                <td>
                  <a-checkbox
                    :model-value="fact.isactive === 'Y'"
                    @update:model-value="fact.isactive = $event === true ? 'Y' : 'N'"
                  >
                    可用
                  </a-checkbox>
                </td>
              </tr>
            </tbody>
          </table>
          <p class="set-hint">
            公式支持度量变量与四则运算；除零结果为空。VAR/STDEV采用样本统计，MEDIAN保留十进制精度。
          </p>
        </a-modal>
      </template>
    </div>
    <template #footer>
      <div class="def-footer">
        <span v-if="dirty" class="def-dirty">有未保存的修改</span>
        <span class="def-footer-spacer" />
        <a-button :disabled="loading || saving" @click="requestClose(load)">重新加载</a-button>
        <a-button :disabled="loading || saving" @click="requestClose(() => emit('close'))">
          取消
        </a-button>
        <a-button type="primary" :loading="saving" :disabled="!draft || loading" @click="save">
          保存交叉表定义
        </a-button>
      </div>
    </template>
  </a-modal>
</template>
<style scoped>
.definition-editor {
  display: grid;
  gap: 8px;
  font-family: 'Noto Sans SC', Inter, 'PingFang SC', 'Microsoft YaHei', sans-serif;
}
.def-sub {
  margin: 0;
  font-size: 12px;
  color: var(--color-text-3);
}
.def-body {
  display: grid;
  grid-template-columns: 260px minmax(0, 1fr);
  gap: 12px;
  align-items: start;
}
.def-tree {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px;
  border: 1px solid var(--color-border-2);
  border-radius: 3px;
  background: var(--color-bg-2);
  max-height: 640px;
  overflow: auto;
}
.def-tree h3 {
  margin: 0;
  font-size: 13px;
}
.tree-add {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  padding: 6px;
  border-radius: 3px;
  background: var(--color-primary-light-1);
}
.tree-add-label {
  width: 100%;
  font-size: 12px;
  color: var(--color-text-2);
}
.tree-list {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
}
.tree-row {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  height: 26px;
  padding: 0 6px;
  border: 0;
  border-radius: 3px;
  background: transparent;
  color: var(--color-text-1);
  font-size: 13px;
  text-align: left;
  cursor: pointer;
}
.tree-row:hover {
  background: var(--color-fill-2);
}
.tree-row.selected {
  background: var(--color-primary-light-1);
  color: var(--color-primary-6);
}
.tree-icon {
  width: 10px;
  height: 10px;
  flex: none;
  border-radius: 2px;
}
.tree-icon {
  background: rgb(var(--arcoblue-6));
}
.def-footer {
  display: flex;
  align-items: center;
  gap: 8px;
}
.def-footer-spacer {
  flex: 1;
}
.def-dirty {
  font-size: 12px;
  color: rgb(var(--orange-6));
}
.tree-label {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tree-key {
  font-family: var(--font-mono, ui-monospace, monospace);
  font-size: 11px;
  color: var(--color-text-3);
}
.def-main {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}
.def-zones {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.zone {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
  padding: 10px;
  border: 1px solid var(--color-border-2);
  border-radius: 3px;
  background: var(--color-bg-2);
}
.zone-head {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 13px;
}
.zone-count {
  padding: 0 8px;
  border-radius: 10px;
  background: var(--color-fill-2);
  font-size: 11px;
  color: var(--color-text-2);
}
.zone-spacer {
  flex: 1;
}
.zone-hint {
  margin: 0;
  font-size: 11px;
  color: var(--color-text-3);
}
.zone-list {
  display: flex;
  flex-direction: column;
  height: 210px;
  margin: 0;
  padding: 4px 0;
  overflow: auto;
  list-style: none;
  border: 1px solid var(--color-border-2);
  border-radius: 3px;
  background: var(--color-bg-1);
}
.zone-item {
  display: flex;
  align-items: center;
  gap: 2px;
  height: 28px;
  padding: 0 6px 0 10px;
}
.zone-name {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 13px;
}
.zone-func {
  font-size: 11px;
  color: var(--color-text-3);
}
.zone-empty {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  color: var(--color-text-4);
}
.def-tip {
  margin: 0;
  padding: 8px 12px;
  border-radius: 3px;
  background: var(--color-primary-light-1);
  font-size: 12px;
  color: var(--color-text-2);
}
.def-tip strong {
  margin-right: 8px;
  color: var(--color-primary-6);
}
.def-options {
  display: flex;
  gap: 20px;
}
.set-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}
.set-table th,
.set-table td {
  padding: 6px 8px;
  border-bottom: 1px solid var(--color-border-2);
  text-align: left;
  vertical-align: middle;
}
.set-table th {
  font-size: 12px;
  font-weight: 500;
  color: var(--color-text-2);
  background: var(--color-fill-2);
}
.set-table .arco-checkbox {
  white-space: nowrap;
}
/* Narrow screens: keep inputs editable and let the dialog body scroll sideways. */
.set-table td > :deep(.arco-input-wrapper),
.set-table td > :deep(.arco-select-view) {
  min-width: 96px;
}
.set-table td strong,
.set-table td code {
  display: block;
}
.set-table td code {
  font-size: 11px;
  color: var(--color-text-3);
  overflow-wrap: anywhere;
}
.set-empty {
  padding: 16px 8px;
  text-align: center;
  color: var(--color-text-4);
}
.set-hint {
  margin: 8px 0 0;
  font-size: 12px;
  color: var(--color-text-3);
}
@media (max-width: 900px) {
  .def-body,
  .def-zones {
    grid-template-columns: 1fr;
  }
}
</style>
