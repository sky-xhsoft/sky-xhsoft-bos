<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import {
  api,
  editable as isFieldEditable,
  listVisible as isFieldListVisible,
  visible as isFieldVisible,
  type Field,
  type Model,
} from '../../api'
import { Message } from '../../components/common/messages'
import {
  applyMaskSceneToggle,
  COLOR_TOKEN_HEX,
  COLOR_TOKEN_OPTIONS,
  errorMessage,
  extractCascadeVariables,
  isServerOwnedColumn,
  MASK_SCENES,
  normalizeMask,
  type DebugFieldLoadResponse,
  type SysColumnRow,
  type SysLimitValueRow,
} from './studioTypes'

const props = defineProps<{
  visible: boolean
  appKey: string
  table: string
  formId: number
  column: SysColumnRow | null
  allColumns: SysColumnRow[]
  writableFieldKeys: string[]
}>()

const emit = defineEmits<{
  'update:visible': [value: boolean]
  saved: []
}>()

const saving = ref(false)
const drawerError = ref('')

const form = reactive({
  id: 0,
  dbname: '',
  description: '',
  coltype: 'varchar',
  mask: '1111111000',
  nullable: 'Y',
  modifiable: 'Y',
  obtainmanner: 'byPage',
  defaultvalue: '',
  orderno: 10,
  isak: 'N',
  isdk: 'N',
  isactive: 'Y',
  displaytype: 'text',
  sequencename: '',
  regexpression: '',
  errmsg: '',
  sys_limitvalue_group_id: undefined as number | undefined,
  cascade_filter_expr: '',
  auto_fill_mapping_text: '{}',
})

// Inline sys_limitvalue state
const limitValues = ref<SysLimitValueRow[]>([])
const loadingOptions = ref(false)
const savingOptionId = ref<number | null>(null)
const optionError = ref('')
const limitValueWritableKeys = ref<string[]>([])
const newOption = reactive({
  value: '',
  description: '',
  orderno: 10,
  color_token: '',
  row_tint: '',
  is_terminal_lock: 'N',
})

// V2-11 Live field load debugger state
const contextVarsText = ref('{}')
const debugging = ref(false)
const debugError = ref('')
const debugResult = ref<DebugFieldLoadResponse | null>(null)
const autoFillPlaceholder = '{"owner_id": "account_id.owner_id"}'
const contextVarsPlaceholder = '{"ACCOUNT_ID": 10}'

const serverOwned = computed(() => isServerOwnedColumn(form.dbname, form.obtainmanner))

const previewRuntimeField = computed<Field>(() => ({
  id: form.id || 1,
  key: form.dbname.toLowerCase() || 'field',
  original: form.dbname || 'FIELD',
  label: form.description || form.dbname || '字段',
  type: form.coltype.toLowerCase().includes('number')
    ? 'number'
    : form.coltype.toLowerCase().includes('date')
      ? 'date'
      : 'text',
  mask: normalizeMask(form.mask),
  required: form.nullable === 'N',
  modifiable: form.modifiable !== 'N',
  obtain: form.obtainmanner || 'byPage',
  default: form.defaultvalue || null,
  physical: true,
}))

const sceneAlignment = computed(() => {
  const f = previewRuntimeField.value
  return {
    createVisible: isFieldVisible(f, true),
    createEditable: isFieldEditable(f, true),
    editVisible: isFieldVisible(f, false),
    editEditable: isFieldEditable(f, false),
    mainList: isFieldListVisible(f, false),
    childList: isFieldListVisible(f, true),
  }
})

const variableChips = computed(() => {
  const systemVars = ['@USER_ID', '@ORG_ID', '@CLIENT_ID', '@ACCOUNT_ID']
  const colVars = props.allColumns
    .map((c) => `@${String(c.dbname ?? '').toUpperCase()}`)
    .filter((v) => v.length > 1)
  return [...new Set([...systemVars, ...colVars])].slice(0, 14)
})

function initFromColumn(col: SysColumnRow | null) {
  drawerError.value = ''
  optionError.value = ''
  debugError.value = ''
  debugResult.value = null
  limitValues.value = []
  if (!col) return

  form.id = col.id
  form.dbname = String(col.dbname ?? '')
  form.description = String(col.description ?? '')
  form.coltype = String(col.coltype ?? 'varchar')
  form.mask = normalizeMask(col.mask ?? '1111111000')
  form.nullable = col.nullable === 'N' ? 'N' : 'Y'
  form.modifiable = col.modifiable === 'N' ? 'N' : 'Y'
  form.obtainmanner = String(col.obtainmanner ?? 'byPage')
  form.defaultvalue = String(col.defaultvalue ?? '')
  form.orderno = Number(col.orderno ?? 10)
  form.isak = col.isak === 'Y' ? 'Y' : 'N'
  form.isdk = col.isdk === 'Y' ? 'Y' : 'N'
  form.isactive = col.isactive === 'N' ? 'N' : 'Y'
  form.displaytype = String(col.displaytype ?? 'text')
  form.sequencename = String(col.sequencename ?? '')
  form.regexpression = String(col.regexpression ?? '')
  form.errmsg = String(col.errmsg ?? '')
  form.sys_limitvalue_group_id =
    typeof col.sys_limitvalue_group_id === 'number' && col.sys_limitvalue_group_id > 0
      ? col.sys_limitvalue_group_id
      : undefined
  form.cascade_filter_expr = String(col.cascade_filter_expr ?? '')
  if (typeof col.auto_fill_mapping === 'string') {
    form.auto_fill_mapping_text = col.auto_fill_mapping || '{}'
  } else if (col.auto_fill_mapping && typeof col.auto_fill_mapping === 'object') {
    form.auto_fill_mapping_text = JSON.stringify(col.auto_fill_mapping, null, 2)
  } else {
    form.auto_fill_mapping_text = '{}'
  }

  syncContextVarsFromExpr(form.cascade_filter_expr)
  if (form.sys_limitvalue_group_id) {
    void loadLimitValues(form.sys_limitvalue_group_id)
  }
}

function syncContextVarsFromExpr(expr: string) {
  const vars = extractCascadeVariables(expr)
  if (!vars.length) {
    contextVarsText.value = '{}'
    return
  }
  const existing: Record<string, unknown> = {}
  try {
    Object.assign(existing, JSON.parse(contextVarsText.value || '{}') as Record<string, unknown>)
  } catch {
    /* Ignore invalid JSON while regenerating template. */
  }
  const next: Record<string, unknown> = {}
  for (const name of vars) {
    next[name] = existing[name] ?? (name.endsWith('_ID') ? 10 : '')
  }
  contextVarsText.value = JSON.stringify(next, null, 2)
}

function toggleMask(index: number, checked: boolean) {
  const updated = applyMaskSceneToggle({
    mask: form.mask,
    index,
    checked,
    modifiable: form.modifiable,
    serverOwned: serverOwned.value,
  })
  form.mask = updated.mask
  form.modifiable = updated.modifiable
}

function onModifiableChange(val: boolean) {
  if (serverOwned.value) return
  form.modifiable = val ? 'Y' : 'N'
  if (!val) {
    const updated = applyMaskSceneToggle({
      mask: form.mask,
      index: 3,
      checked: false,
      modifiable: 'N',
      serverOwned: serverOwned.value,
    })
    form.mask = updated.mask
  }
}

function onNullableChange(required: boolean) {
  form.nullable = required ? 'N' : 'Y'
  if (required && !form.defaultvalue && !serverOwned.value && form.obtainmanner === 'byPage') {
    const updated = applyMaskSceneToggle({
      mask: form.mask,
      index: 1,
      checked: true,
      modifiable: form.modifiable,
      serverOwned: false,
    })
    form.mask = updated.mask
  }
}

function insertVarChip(chip: string) {
  form.cascade_filter_expr = form.cascade_filter_expr
    ? `${form.cascade_filter_expr} ${chip}`
    : `account_id = ${chip}`
  syncContextVarsFromExpr(form.cascade_filter_expr)
}

async function loadLimitValues(groupId: number) {
  loadingOptions.value = true
  optionError.value = ''
  try {
    const filter = encodeURIComponent(JSON.stringify({ sys_limitvalue_group_id: groupId }))
    const [dataRes, metaRes] = await Promise.allSettled([
      api<{ rows?: SysLimitValueRow[] }>(`/data/sys_limitvalue?filter=${filter}&page_size=100`),
      api<Model>('/meta/sys_limitvalue'),
    ])
    if (dataRes.status === 'fulfilled') {
      limitValues.value = Array.isArray(dataRes.value?.rows)
        ? dataRes.value.rows.map((r) => ({
            ...r,
            color_token: r.color_token ?? '',
            row_tint: r.row_tint ?? '',
            is_terminal_lock: r.is_terminal_lock === 'Y' ? 'Y' : 'N',
          }))
        : []
    }
    if (metaRes.status === 'fulfilled' && Array.isArray(metaRes.value?.fields)) {
      limitValueWritableKeys.value = metaRes.value.fields
        .filter((f) => isFieldEditable(f, false))
        .map((f) => f.key)
    }
  } catch (err) {
    optionError.value = errorMessage(err, '加载选项值失败')
  } finally {
    loadingOptions.value = false
  }
}

async function createPrivateOptionGroup() {
  optionError.value = ''
  try {
    const groupName = `${props.table.toLowerCase()}.${form.dbname.toLowerCase()}`
    const created = await api<{ id: number }>('/data/sys_limitvalue_group', 'POST', {
      name: groupName,
      comments: `应用 ${props.appKey} 私有选项组`,
    })
    form.sys_limitvalue_group_id = created.id
    if (form.displaytype === 'text') {
      form.displaytype = 'select'
    }
    Message.success(`已创建选项组 ${groupName} (#${created.id})，请保存字段以绑定`)
    await loadLimitValues(created.id)
  } catch (err) {
    optionError.value = errorMessage(err, '创建选项组失败')
  }
}

function buildOptionPayload(
  opt: Partial<SysLimitValueRow>,
  isNew: boolean,
): Record<string, unknown> {
  const raw: Record<string, unknown> = {
    value: opt.value ?? '',
    description: opt.description ?? '',
    orderno: Number(opt.orderno ?? 10),
    cssclass: opt.cssclass || (opt.color_token ? `tag-${opt.color_token}` : ''),
    color_token: opt.color_token ?? '',
    row_tint: opt.row_tint ?? '',
    is_terminal_lock: opt.is_terminal_lock === 'Y' ? 'Y' : 'N',
    isactive: opt.isactive === 'N' ? 'N' : 'Y',
  }
  if (isNew) {
    raw.sys_limitvalue_group_id = form.sys_limitvalue_group_id
  }
  if (!limitValueWritableKeys.value.length) return raw
  const allowed = new Set(limitValueWritableKeys.value)
  if (isNew) allowed.add('sys_limitvalue_group_id')
  return Object.fromEntries(Object.entries(raw).filter(([k]) => allowed.has(k)))
}

async function addLimitValueOption() {
  if (!form.sys_limitvalue_group_id) return
  if (!newOption.value.trim() || !newOption.description.trim()) {
    optionError.value = '选项存储值与显示文本不能为空'
    return
  }
  optionError.value = ''
  savingOptionId.value = -1
  try {
    await api(
      '/data/sys_limitvalue',
      'POST',
      buildOptionPayload(
        {
          value: newOption.value.trim(),
          description: newOption.description.trim(),
          orderno: newOption.orderno,
          color_token: newOption.color_token,
          row_tint: newOption.row_tint,
          is_terminal_lock: newOption.is_terminal_lock,
          isactive: 'Y',
        },
        true,
      ),
    )
    newOption.value = ''
    newOption.description = ''
    newOption.color_token = ''
    newOption.row_tint = ''
    newOption.is_terminal_lock = 'N'
    await loadLimitValues(form.sys_limitvalue_group_id)
    Message.success('选项值已新增')
  } catch (err) {
    optionError.value = errorMessage(err, '新增选项值失败')
  } finally {
    savingOptionId.value = null
  }
}

async function saveLimitValueOption(opt: SysLimitValueRow) {
  optionError.value = ''
  savingOptionId.value = opt.id
  try {
    await api(`/data/sys_limitvalue/${opt.id}`, 'PATCH', buildOptionPayload(opt, false))
    Message.success(`选项「${opt.description}」已保存`)
  } catch (err) {
    optionError.value = errorMessage(err, '保存选项值失败')
  } finally {
    savingOptionId.value = null
  }
}

async function runDebugFieldLoad() {
  if (debugging.value) return
  debugging.value = true
  debugError.value = ''
  try {
    const parsedVars = JSON.parse(contextVarsText.value || '{}') as Record<string, unknown>
    debugResult.value = await api<DebugFieldLoadResponse>(
      `/studio/apps/${encodeURIComponent(props.appKey)}/debug-field-load`,
      'POST',
      {
        table: props.table,
        column: form.dbname.toLowerCase(),
        cascade_filter_expr: form.cascade_filter_expr.trim(),
        context_vars: parsedVars,
      },
    )
  } catch (err) {
    debugError.value = errorMessage(err, '字段加载调试失败')
  } finally {
    debugging.value = false
  }
}

async function saveColumn() {
  if (saving.value || !form.id) return
  drawerError.value = ''
  saving.value = true
  try {
    const parsedAutoFill = JSON.parse(form.auto_fill_mapping_text || '{}') as Record<
      string,
      unknown
    >
    const candidatePayload: Record<string, unknown> = {
      description: form.description.trim(),
      coltype: form.coltype.trim(),
      mask: normalizeMask(form.mask),
      nullable: form.nullable,
      modifiable: form.modifiable,
      defaultvalue: form.defaultvalue,
      orderno: Number(form.orderno),
      isak: form.isak,
      isdk: form.isdk,
      isactive: form.isactive,
      displaytype: form.displaytype,
      sequencename: form.sequencename.trim(),
      regexpression: form.regexpression,
      errmsg: form.errmsg,
      sys_limitvalue_group_id: form.sys_limitvalue_group_id ?? null,
      cascade_filter_expr: form.cascade_filter_expr.trim(),
      auto_fill_mapping: parsedAutoFill,
    }
    const payload = props.writableFieldKeys.length
      ? Object.fromEntries(
          Object.entries(candidatePayload).filter(([k]) => props.writableFieldKeys.includes(k)),
        )
      : candidatePayload

    await api(`/data/sys_column/${form.id}`, 'PATCH', payload)
    Message.success(`字段 ${form.dbname} 草稿已保存`)
    emit('saved')
    emit('update:visible', false)
  } catch (err) {
    drawerError.value = errorMessage(err, '保存字段失败')
  } finally {
    saving.value = false
  }
}

watch(
  () => [props.visible, props.column] as const,
  ([open, col]) => {
    if (open && col) {
      initFromColumn(col)
    }
  },
  { immediate: true },
)
</script>

<template>
  <a-drawer
    :visible="props.visible"
    :title="`字段配置抽屉 · ${form.dbname || ''}`"
    :width="740"
    :mask-closable="false"
    unmount-on-close
    @cancel="emit('update:visible', false)"
  >
    <a-alert v-if="drawerError" type="error" style="margin-bottom: 12px">{{ drawerError }}</a-alert>

    <form class="studio-form" @submit.prevent="saveColumn">
      <div class="studio-grid-2">
        <div class="studio-field">
          <label class="studio-field-label">表内列名 (dbname)</label>
          <a-input v-model="form.dbname" disabled size="small" />
        </div>
        <div class="studio-field">
          <label class="studio-field-label required">显示名称 (description)</label>
          <a-input v-model="form.description" size="small" />
        </div>
        <div class="studio-field">
          <label class="studio-field-label">物理类型 (coltype)</label>
          <a-input v-model="form.coltype" size="small" placeholder="varchar / number / date" />
        </div>
        <div class="studio-field">
          <label class="studio-field-label">显示控件 (displaytype)</label>
          <a-select v-model="form.displaytype" size="small">
            <a-option value="text">单行文本 (text)</a-option>
            <a-option value="textarea">多行文本 (textarea)</a-option>
            <a-option value="select">下拉单选 (select)</a-option>
            <a-option value="multiselect">多选标签 (multiselect)</a-option>
            <a-option value="check">勾选框 (check)</a-option>
            <a-option value="number">数字 (number)</a-option>
            <a-option value="date">日期 (date)</a-option>
            <a-option value="datetime">日期时间 (datetime)</a-option>
            <a-option value="json">JSON 编辑器 (json)</a-option>
          </a-select>
        </div>
        <div class="studio-field">
          <label class="studio-field-label">缺省值 (defaultvalue)</label>
          <a-input v-model="form.defaultvalue" size="small" />
        </div>
        <div class="studio-field">
          <label class="studio-field-label">单据编号器 (sequencename)</label>
          <a-input v-model="form.sequencename" size="small" placeholder="sys_sequence 编码" />
        </div>
      </div>

      <!-- Required (nullable) & Modifiable -->
      <div class="studio-drawer-box">
        <div class="studio-toolbar" style="margin-bottom: 8px">
          <strong>10 位 MASK 场景矩阵与可写约束（对齐 form.ts）</strong>
          <a-space>
            <code>{{ normalizeMask(form.mask) }}</code>
            <a-tag v-if="serverOwned" color="orange" size="small">服务端归属列 (ServerOwned)</a-tag>
          </a-space>
        </div>

        <a-space wrap size="large" style="margin-bottom: 10px">
          <a-checkbox
            :model-value="form.nullable === 'N'"
            @change="(v) => onNullableChange(Boolean(v))"
          >
            必填 (nullable='N')
          </a-checkbox>
          <a-checkbox
            :model-value="form.modifiable === 'Y'"
            :disabled="serverOwned"
            @change="(v) => onModifiableChange(Boolean(v))"
          >
            允许界面修改 (modifiable='Y')
          </a-checkbox>
          <a-checkbox :model-value="form.isak === 'Y'" @change="(v) => (form.isak = v ? 'Y' : 'N')">
            输入键 (AK)
          </a-checkbox>
          <a-checkbox :model-value="form.isdk === 'Y'" @change="(v) => (form.isdk = v ? 'Y' : 'N')">
            显示键 (DK)
          </a-checkbox>
          <a-checkbox
            :model-value="form.isactive === 'Y'"
            @change="(v) => (form.isactive = v ? 'Y' : 'N')"
          >
            启用 (isactive)
          </a-checkbox>
        </a-space>

        <div class="mask-scene-grid">
          <label v-for="scene in MASK_SCENES" :key="scene.index" class="mask-scene-item">
            <a-checkbox
              :model-value="form.mask[scene.index] === '1'"
              :disabled="serverOwned && (scene.index === 1 || scene.index === 3)"
              @change="(checked) => toggleMask(scene.index, Boolean(checked))"
            >
              <span>[{{ scene.index }}] {{ scene.label }}</span>
            </a-checkbox>
            <small class="studio-muted">{{ scene.hint }}</small>
          </label>
        </div>

        <div class="mask-alignment-bar">
          <span class="studio-muted">运行态判定对齐 (api/form.ts)：</span>
          <a-tag size="small" :color="sceneAlignment.createVisible ? 'green' : 'gray'">
            新增可见: {{ sceneAlignment.createVisible ? '是' : '否' }}
          </a-tag>
          <a-tag size="small" :color="sceneAlignment.createEditable ? 'green' : 'gray'">
            新增可写: {{ sceneAlignment.createEditable ? '是' : '否' }}
          </a-tag>
          <a-tag size="small" :color="sceneAlignment.editVisible ? 'green' : 'gray'">
            修改可见: {{ sceneAlignment.editVisible ? '是' : '否' }}
          </a-tag>
          <a-tag size="small" :color="sceneAlignment.editEditable ? 'green' : 'gray'">
            修改可写: {{ sceneAlignment.editEditable ? '是' : '否' }}
          </a-tag>
          <a-tag size="small" :color="sceneAlignment.mainList ? 'green' : 'gray'">
            主列表: {{ sceneAlignment.mainList ? '是' : '否' }}
          </a-tag>
          <a-tag size="small" :color="sceneAlignment.childList ? 'green' : 'gray'">
            子表: {{ sceneAlignment.childList ? '是' : '否' }}
          </a-tag>
        </div>
      </div>

      <!-- Inline sys_limitvalue editor (V2-09) -->
      <div class="studio-drawer-box">
        <div class="studio-toolbar" style="margin-bottom: 8px">
          <div>
            <strong>内联选项组与色点/终态锁 (sys_limitvalue · V2-09)</strong>
            <div class="studio-muted">
              当前选项组 ID：{{ form.sys_limitvalue_group_id ?? '未绑定' }}
            </div>
          </div>
          <a-space>
            <a-input-number
              v-model="form.sys_limitvalue_group_id"
              placeholder="选项组 ID"
              size="small"
              :min="1"
              style="width: 120px"
            />
            <a-button
              v-if="form.sys_limitvalue_group_id"
              size="small"
              :loading="loadingOptions"
              @click="loadLimitValues(form.sys_limitvalue_group_id)"
            >
              加载选项
            </a-button>
            <a-button v-else size="small" type="outline" @click="createPrivateOptionGroup">
              新建私有选项组
            </a-button>
          </a-space>
        </div>

        <a-alert v-if="optionError" type="error" style="margin-bottom: 8px">
          {{ optionError }}
        </a-alert>

        <template v-if="form.sys_limitvalue_group_id">
          <a-table
            :data="limitValues"
            :pagination="false"
            row-key="id"
            size="mini"
            :columns="[
              { title: '存储值', slotName: 'val', width: 90 },
              { title: '显示文本', slotName: 'desc', width: 110 },
              { title: '色点 (color_token)', slotName: 'color', width: 130 },
              { title: '行着色 (row_tint)', slotName: 'tint', width: 100 },
              { title: '终态锁', slotName: 'lock', width: 70 },
              { title: '操作', slotName: 'optAction', width: 75 },
            ]"
          >
            <template #val="{ record }">
              <a-input v-model="(record as SysLimitValueRow).value" size="mini" />
            </template>
            <template #desc="{ record }">
              <a-input v-model="(record as SysLimitValueRow).description" size="mini" />
            </template>
            <template #color="{ record }">
              <a-select v-model="(record as SysLimitValueRow).color_token" size="mini">
                <a-option v-for="opt in COLOR_TOKEN_OPTIONS" :key="opt.value" :value="opt.value">
                  <span
                    v-if="opt.value"
                    class="studio-color-dot"
                    :style="{ background: COLOR_TOKEN_HEX[opt.value] }"
                  />
                  {{ opt.label }}
                </a-option>
              </a-select>
            </template>
            <template #tint="{ record }">
              <a-input
                v-model="(record as SysLimitValueRow).row_tint"
                size="mini"
                placeholder="如 soft-green"
              />
            </template>
            <template #lock="{ record }">
              <a-switch
                size="small"
                :model-value="(record as SysLimitValueRow).is_terminal_lock === 'Y'"
                @change="(v) => ((record as SysLimitValueRow).is_terminal_lock = v ? 'Y' : 'N')"
              />
            </template>
            <template #optAction="{ record }">
              <a-button
                size="mini"
                type="text"
                :loading="savingOptionId === record.id"
                @click="saveLimitValueOption(record as SysLimitValueRow)"
              >
                保存
              </a-button>
            </template>
            <template #empty>当前选项组暂无选项行</template>
          </a-table>

          <div class="option-add-row">
            <a-input
              v-model="newOption.value"
              size="small"
              placeholder="存储值"
              style="width: 90px"
            />
            <a-input
              v-model="newOption.description"
              size="small"
              placeholder="显示文本"
              style="width: 110px"
            />
            <a-select v-model="newOption.color_token" size="small" style="width: 120px">
              <a-option v-for="opt in COLOR_TOKEN_OPTIONS" :key="opt.value" :value="opt.value">
                {{ opt.label }}
              </a-option>
            </a-select>
            <a-input
              v-model="newOption.row_tint"
              size="small"
              placeholder="row_tint"
              style="width: 95px"
            />
            <a-checkbox
              :model-value="newOption.is_terminal_lock === 'Y'"
              @change="(v) => (newOption.is_terminal_lock = v ? 'Y' : 'N')"
            >
              终态锁
            </a-checkbox>
            <a-button
              size="small"
              type="primary"
              :loading="savingOptionId === -1"
              @click="addLimitValueOption"
            >
              内联新增选项
            </a-button>
          </div>
        </template>
      </div>

      <!-- V2-11 Cascade Filter & Auto-Fill & Live Debugger -->
      <div class="studio-drawer-box">
        <strong>@变量 级联过滤、自动带出与加载调试台 (V2-11)</strong>
        <div class="var-chips-row">
          <span class="studio-muted">快速插入 @变量：</span>
          <a-tag
            v-for="chip in variableChips"
            :key="chip"
            size="small"
            color="arcoblue"
            style="cursor: pointer"
            @click="insertVarChip(chip)"
          >
            {{ chip }}
          </a-tag>
        </div>

        <div class="studio-field">
          <label class="studio-field-label">级联过滤表达式 (cascade_filter_expr)</label>
          <a-textarea
            v-model="form.cascade_filter_expr"
            :auto-size="{ minRows: 2, maxRows: 4 }"
            placeholder="例如：account_id = @ACCOUNT_ID AND isactive = 'Y'"
            @blur="syncContextVarsFromExpr(form.cascade_filter_expr)"
          />
        </div>

        <div class="studio-field">
          <label class="studio-field-label">引用自动带出映射 JSON (auto_fill_mapping)</label>
          <a-textarea
            v-model="form.auto_fill_mapping_text"
            :auto-size="{ minRows: 2, maxRows: 4 }"
            :placeholder="autoFillPlaceholder"
          />
        </div>

        <div class="studio-field">
          <label class="studio-field-label">上下文变量模拟值 (context_vars JSON)</label>
          <a-textarea
            v-model="contextVarsText"
            :auto-size="{ minRows: 2, maxRows: 4 }"
            :placeholder="contextVarsPlaceholder"
          />
        </div>

        <a-space>
          <a-button :loading="debugging" @click="runDebugFieldLoad">执行加载调试</a-button>
        </a-space>

        <a-alert v-if="debugError" type="error" style="margin-top: 8px">{{ debugError }}</a-alert>
        <div v-if="debugResult" style="margin-top: 10px">
          <dl class="studio-kv-grid">
            <div class="studio-kv-item">
              <dt>命中参数个数</dt>
              <dd>{{ debugResult.matched_count }}</dd>
            </div>
            <div class="studio-kv-item">
              <dt>绑定参数</dt>
              <dd>
                <code>{{ JSON.stringify(debugResult.params) }}</code>
              </dd>
            </div>
          </dl>
          <pre class="studio-code-pre">{{ debugResult.parameterized_sql }}</pre>
        </div>
      </div>
    </form>

    <template #footer>
      <a-space>
        <a-button @click="emit('update:visible', false)">取消</a-button>
        <a-button type="primary" :loading="saving" @click="saveColumn">保存字段草稿</a-button>
      </a-space>
    </template>
  </a-drawer>
</template>

<style scoped>
.studio-drawer-box {
  border: 1px solid #e5eaf1;
  border-radius: 6px;
  padding: 12px;
  margin-bottom: 14px;
  background: #fafbfd;
}

.mask-scene-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

.mask-scene-item {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 6px;
  padding: 4px 8px;
  background: #ffffff;
  border: 1px solid #eaedf3;
  border-radius: 4px;
}

.mask-alignment-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-top: 10px;
  padding-top: 8px;
  border-top: 1px solid #eaedf3;
}

.option-add-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-top: 10px;
}

.var-chips-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin: 8px 0;
}
</style>
