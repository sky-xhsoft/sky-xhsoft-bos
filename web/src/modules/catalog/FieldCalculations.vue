<script setup lang="ts">
import { computed, ref } from 'vue'
import { api } from '../../api'

const props = defineProps<{ table: string; id: number }>()
const field = computed(() => props.table === 'sys_column')
const title = computed(() => (field.value ? '字段计算与汇总' : '字段计算参数'))
const endpoint = computed(() =>
  field.value ? `/fields/${props.id}/calculation` : `/forms/${props.id}/parameters`,
)
type Mode = 'snapshot' | 'formula' | 'aggregate'
interface Definition {
  mode?: Mode
  timing?: string
  expression?: string
  source_form?: string
  source_field?: string
  relation?: string
  filter?: string
  aggregate?: string
  precision?: number
  allow_override?: boolean
  type?: string
  value?: string
  tenant_parameter?: string
  business_readable?: boolean
}
interface Draft {
  id: number
  version: string
  code?: string
  definition: Definition
}
const labels = { snapshot: '关联取值快照', formula: '字段公式', aggregate: '明细汇总' }
const drafts = ref<Draft[]>()
const edit = ref<Draft>()
const busy = ref(false)
const error = ref('')
const binding = ref(false)
const measure = ref(false)
const precision = ref('')
const removing = ref(false)

async function request(fn: () => Promise<void>) {
  busy.value = true
  error.value = ''
  try {
    await fn()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function load() {
  drafts.value = await api<Draft[]>(endpoint.value)
}
function begin(d?: Draft) {
  edit.value = d
    ? (JSON.parse(JSON.stringify(d)) as Draft)
    : {
        id: 0,
        version: '',
        code: '',
        definition: field.value ? { mode: 'formula', timing: 'save' } : { type: 'N', value: '' },
      }
  binding.value = !!edit.value.definition.tenant_parameter
  measure.value = !!edit.value.definition.expression
  precision.value = edit.value.definition.precision?.toString() ?? ''
  removing.value = false
}
function modeChanged() {
  const mode = edit.value!.definition.mode
  edit.value!.definition = {
    mode,
    timing: mode === 'snapshot' ? 'reference_change' : 'save',
    ...(mode === 'aggregate' ? { aggregate: 'SUM' } : {}),
  }
  precision.value = ''
  measure.value = false
}
async function save(method: 'PUT' | 'DELETE') {
  const draft = edit.value!
  const d = { ...draft.definition }
  if (field.value) {
    if (precision.value !== '') d.precision = Number(precision.value)
    else delete d.precision
    if (d.mode === 'aggregate') {
      if (d.aggregate === 'COUNT' || measure.value) delete d.source_field
      if (d.aggregate === 'COUNT' || !measure.value) delete d.expression
    }
  } else {
    if (binding.value) delete d.value
    else delete d.tenant_parameter
    if (!d.business_readable) delete d.business_readable
  }
  await request(async () => {
    await api(endpoint.value, method, { ...draft, definition: d })
    edit.value = undefined
    await load()
  })
}
</script>
<template>
  <section :aria-label="title">
    <button v-if="!drafts" type="button" :disabled="busy" @click="request(load)">
      {{ title }}
    </button>
    <template v-else>
      <h3>{{ title }}</h3>
      <p>保存草稿后，发布表单配置生效。</p>
      <p v-if="field">
        此处维护当前字段的公式、关联取值快照或明细汇总；共享参数在所属表单「规则与参数 →
        字段计算参数」维护。字段缺省值仍由字段基础属性维护。
      </p>
      <p v-else>供本表字段公式引用的共享参数，字段自己的公式在字段详情维护。</p>
      <template v-if="!edit">
        <button v-for="d in drafts" :key="d.id" type="button" @click="begin(d)">
          {{ field && d.definition.mode ? labels[d.definition.mode] : d.code }}
        </button>
        <button v-if="!field || !drafts.length" type="button" @click="begin()">
          新增{{ field ? '计算配置' : '参数' }}
        </button>
        <button type="button" :disabled="busy" @click="request(load)">刷新</button>
      </template>
      <fieldset v-else :disabled="busy">
        <template v-if="field">
          <label>
            模式
            <select v-model="edit.definition.mode" @change="modeChanged">
              <option v-for="(label, k) in labels" :key="k" :value="k">{{ label }}</option>
            </select>
          </label>
          <template v-if="edit.definition.mode !== 'formula'">
            <label>
              来源表单名
              <input v-model.trim="edit.definition.source_form" />
            </label>
            <label>
              {{
                edit.definition.mode === 'aggregate' ? '明细指向本表的外键' : '本表指向来源的外键'
              }}
              <input v-model.trim="edit.definition.relation" />
            </label>
          </template>
          <template v-if="edit.definition.mode === 'aggregate'">
            <label>
              聚合
              <select v-model="edit.definition.aggregate">
                <option v-for="a in ['COUNT', 'SUM', 'MAX', 'MIN']" :key="a">{{ a }}</option>
              </select>
            </label>
            <label>
              明细筛选
              <!-- eslint-disable-next-line vue/html-quotes -->
              <input v-model.trim="edit.definition.filter" placeholder='detail.isactive == "Y"' />
            </label>
            <label v-if="edit.definition.aggregate !== 'COUNT'">
              <input v-model="measure" type="checkbox" />
              使用明细表达式
            </label>
          </template>
          <label
            v-if="
              edit.definition.mode === 'snapshot' ||
              (edit.definition.mode === 'aggregate' &&
                edit.definition.aggregate !== 'COUNT' &&
                !measure)
            "
          >
            来源字段
            <input v-model.trim="edit.definition.source_field" />
          </label>
          <label
            v-if="
              edit.definition.mode === 'formula' ||
              (edit.definition.mode === 'aggregate' &&
                edit.definition.aggregate !== 'COUNT' &&
                measure)
            "
          >
            表达式
            <input v-model.trim="edit.definition.expression" maxlength="2048" />
          </label>
          <template v-if="edit.definition.mode === 'snapshot'">
            <label>
              触发时点
              <select v-model="edit.definition.timing">
                <option value="reference_change">新增或更换引用</option>
                <option value="insert">仅新增</option>
              </select>
            </label>
            <label>
              <input v-model="edit.definition.allow_override" type="checkbox" />
              允许手工覆盖
            </label>
          </template>
          <label>
            小数位数
            <input v-model="precision" type="number" min="0" max="12" placeholder="保留原精度" />
          </label>
        </template>
        <template v-else>
          <label>
            参数编码
            <input v-model.trim="edit.code" />
          </label>
          <label>
            类型
            <select v-model="edit.definition.type">
              <option value="N">数字</option>
              <option value="B">布尔</option>
              <option value="S">文本</option>
              <option value="D">日期</option>
            </select>
          </label>
          <label>
            <input v-model="binding" type="checkbox" />
            绑定已有租户参数
          </label>
          <label v-if="binding">
            租户参数名称
            <input v-model.trim="edit.definition.tenant_parameter" />
          </label>
          <label v-else>
            参数值
            <input v-model="edit.definition.value" />
          </label>
          <label>
            <input v-model="edit.definition.business_readable" type="checkbox" />
            业务可读（有该表单查询权限的用户可读取当前值）
          </label>
        </template>
        <button type="button" class="config-primary" @click="save('PUT')">保存草稿</button>
        <button v-if="edit.id && !removing" type="button" @click="removing = true">删除</button>
        <button v-if="removing" type="button" @click="save('DELETE')">确认删除草稿</button>
        <button type="button" @click="edit = undefined">取消</button>
      </fieldset>
    </template>
    <p v-if="error" role="alert">{{ error }}</p>
  </section>
</template>
