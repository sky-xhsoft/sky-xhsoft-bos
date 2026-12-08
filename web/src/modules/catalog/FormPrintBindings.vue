<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, type Field } from '../../api'
import ReferenceField from '../../components/common/ReferenceField.vue'

import SmsReportBinding from './SmsReportBinding.vue'

const props = defineProps<{ id: number }>()
type Binding = {
  id: number
  use_kind: string
  template_kind: string
  template_id: number | null
  relation_id: number | null
  style_ref: number | null
  priority: number
  is_default: boolean
  column_source: string
  isactive: string
  version: string
  inherited?: boolean
}
type Navigation = {
  subsystem_id: number
  directory_id: number
  category_mode: string
  sort_key: string
  label_key: string
  category_label: string
  isactive: string
  version: string
}
const uses: Record<string, string> = {
  object: '对象',
  list: '列表',
  child: '子关系',
  generate: '列表自动生成',
}
const families: Record<string, string> = {
  report: '自动打印模板',
  cross: '报表模板',
  grid: '表格套打模板',
}
const targets: Record<string, string> = {
  grid: 're_print_template',
  report: 're_report',
  cross: 're_v_cxtab',
}
const settings = ref<{
  references: Record<string, Field>
  bindings: Binding[]
  navigation?: Navigation
}>()
const ownBindings = computed(() => settings.value?.bindings.filter((b) => !b.inherited) ?? [])
const inheritedBindings = computed(() => settings.value?.bindings.filter((b) => b.inherited) ?? [])
const draft = ref<Binding>()
const busy = ref(false)
const error = ref('')
const notice = ref('')
const path = () => `/forms/${props.id}/print-bindings`
async function load() {
  settings.value = await api(path())
  draft.value = undefined
}
async function run(work: () => Promise<void>) {
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await work()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
function edit(b?: Binding) {
  draft.value = b
    ? { ...b }
    : {
        id: 0,
        use_kind: 'object',
        template_kind: 'report',
        template_id: null,
        relation_id: null,
        style_ref: null,
        priority: 100,
        is_default: false,
        column_source: 'published',
        isactive: 'Y',
        version: '',
      }
}
function changeUse() {
  const b = draft.value!
  if (b.use_kind === 'generate') b.template_kind = 'grid'
  if (b.use_kind === 'child' || (b.use_kind === 'object' && b.template_kind === 'grid'))
    b.template_kind = 'report'
  b.relation_id = null
  b.style_ref = null
  b.template_id = null
  b.is_default = false
  b.column_source = 'published'
}
async function save(navigation = false) {
  await run(async () => {
    if (navigation) await api(path(), 'PATCH', settings.value?.navigation)
    else if (draft.value) {
      const b = draft.value
      await api(path(), 'PUT', {
        ...b,
        template_id: b.template_id || null,
        relation_id: b.relation_id || null,
        style_ref: b.style_ref || null,
      })
    }
    await load()
    notice.value = '草稿已保存，发布后生效'
  })
}
</script>
<template>
  <section aria-label="报表与打印">
    <button v-if="!settings" type="button" :disabled="busy" @click="run(load)">报表与打印</button>
    <fieldset v-else :disabled="busy">
      <legend>报表与打印</legend>
      <template v-if="!draft">
        <p>本表专属模板覆盖；模板内容在对应模板详情维护。保存草稿后需发布才生效。</p>
        <p v-if="!ownBindings.length">
          暂无本表专属覆盖，按已发布的继承策略和可用模板选择打印输出。
        </p>
        <button v-for="b in ownBindings" :key="b.id" type="button" @click="edit(b)">
          {{ uses[b.use_kind] }} · {{ families[b.template_kind] }} {{ b.template_id }} · 顺序
          {{ b.priority }} {{ b.is_default ? '默认' : '' }} {{ b.isactive === 'N' ? '停用' : '' }}
        </button>
        <button type="button" @click="edit()">添加打印绑定</button>
        <details>
          <summary>系统继承策略与本表沿用模板</summary>
          <p>
            本表指定的覆盖按用途、模板家族和子关系参与选择；停用的专属覆盖也会影响候选模板。默认模板、顺序和样式仍按现有规则处理。
          </p>
          <p v-for="b in inheritedBindings" :key="b.id">
            本表沿用 · {{ uses[b.use_kind] }} · {{ families[b.template_kind] }}
            {{ b.template_id }} · 顺序 {{ b.priority }} {{ b.is_default ? '默认' : '' }}
            {{ b.isactive === 'N' ? '停用' : '' }}
            <button type="button" @click="edit(b)">设为本表覆盖</button>
          </p>
          <p v-if="!inheritedBindings.length">
            此处没有本表沿用的模板绑定；实际可用模板以发布后的打印入口为准。
          </p>
        </details>
      </template>
      <form v-else @submit.prevent="save()">
        <label>
          用途
          <select v-model="draft.use_kind" @change="changeUse">
            <option v-for="(v, k) in uses" :key="k" :value="k">{{ v }}</option>
          </select>
        </label>
        <label>
          模板家族
          <select
            v-model="draft.template_kind"
            @change="draft.template_id = draft.style_ref = null"
          >
            <option
              v-for="(v, k) in families"
              :key="k"
              :value="k"
              :disabled="
                draft.use_kind === 'generate'
                  ? k !== 'grid'
                  : draft.use_kind === 'child'
                    ? k !== 'report'
                    : draft.use_kind === 'object' && k === 'grid'
              "
            >
              {{ v }}
            </option>
          </select>
        </label>
        <label>
          {{ draft.use_kind === 'generate' ? '输出模板（留空新建）' : '模板' }}
          <ReferenceField
            v-if="settings.references[targets[draft.template_kind]]"
            v-model="draft.template_id"
            :field="settings.references[targets[draft.template_kind]]"
          />
        </label>
        <label v-if="draft.use_kind === 'child'">
          子关系
          <ReferenceField
            v-if="settings.references.sys_refbytable"
            v-model="draft.relation_id"
            :field="settings.references.sys_refbytable"
          />
        </label>
        <label v-if="draft.template_kind !== 'cross'">
          样式模板
          <ReferenceField
            v-if="settings.references[targets[draft.template_kind]]"
            v-model="draft.style_ref"
            :field="settings.references[targets[draft.template_kind]]"
          />
        </label>
        <label v-if="draft.use_kind === 'generate'">
          列来源
          <select v-model="draft.column_source">
            <option value="published">表单可打印列</option>
            <option value="template">样式模板列</option>
          </select>
        </label>
        <label>
          顺序
          <input v-model.number="draft.priority" required type="number" min="0" />
        </label>
        <label v-if="draft.use_kind !== 'generate'">
          <input v-model="draft.is_default" type="checkbox" />
          默认模板
        </label>
        <label>
          <input v-model="draft.isactive" type="checkbox" true-value="Y" false-value="N" />
          启用
        </label>
        <button type="submit">保存打印草稿</button>
        <button type="button" @click="draft = undefined">取消</button>
      </form>
      <details v-if="settings.navigation && !draft">
        <summary>自动报表导航</summary>
        <form @submit.prevent="save(true)">
          <label>
            子系统
            <ReferenceField
              v-if="settings.references.sys_subsystem"
              v-model="settings.navigation.subsystem_id"
              :field="settings.references.sys_subsystem"
            />
          </label>
          <label>
            入口目录
            <ReferenceField
              v-if="settings.references.sys_directory"
              v-model="settings.navigation.directory_id"
              :field="settings.references.sys_directory"
            />
          </label>
          <label>
            分组
            <select v-model="settings.navigation.category_mode">
              <option value="template">报表类别</option>
              <option value="directory">入口目录类别</option>
            </select>
          </label>
          <label>
            缺省类别名
            <input v-model="settings.navigation.category_label" required maxlength="120" />
          </label>
          <label>
            排序
            <select v-model="settings.navigation.sort_key">
              <option value="orderno">模板顺序</option>
              <option value="name">名称</option>
              <option value="id">ID</option>
            </select>
          </label>
          <label>
            显示名
            <select v-model="settings.navigation.label_key">
              <option value="name">名称</option>
              <option value="description">描述</option>
            </select>
          </label>
          <label>
            <input
              v-model="settings.navigation.isactive"
              type="checkbox"
              true-value="Y"
              false-value="N"
            />
            启用导航
          </label>
          <button type="submit">保存导航草稿</button>
        </form>
      </details>
      <SmsReportBinding v-if="!draft" :id="id" />
    </fieldset>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="notice" role="status">{{ notice }}</p>
  </section>
</template>
