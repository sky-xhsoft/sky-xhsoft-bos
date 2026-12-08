<script setup lang="ts">
import { computed, ref } from 'vue'
import { api } from '../../api'

const props = defineProps<{ table: string; id: number }>()
const fieldView = computed(() => props.table === 'sys_column')
const definition = ref<Definition | null>(null)
type Pair = { key: string; value: string }
type Group = { mode: string; effect: string; fields: Record<string, string> }
type Relation = { table: string; field: string; policy: string }
type Definition = {
  groups?: Group[]
  keep?: string
  fields?: Record<string, string>
  relations?: Relation[]
  merge_action?: number
  archive_action?: number
}
const normal = { trim: '去首尾空白', fold: '忽略大小写', phone: '电话号码', email: '邮箱小写' }
const relationPolicies = { move: '迁移至目标', history: '保留历史引用', reject: '存在引用时拒绝' }
const policies = {
  target: '保留目标',
  source: '使用来源',
  fill: '填补空值',
  choose: '预览时选择',
  reject: '冲突时拒绝',
}
const kind = ref<'match' | 'merge'>('match')
const open = ref(false),
  busy = ref(false),
  error = ref(''),
  version = ref('')
const groups = ref<{ mode: string; effect: string; fields: Pair[] }[]>([])
const fields = ref<Pair[]>([]),
  relations = ref<Relation[]>([])
const keep = ref('selected'),
  mergeAction = ref<number>(),
  archiveAction = ref<number>()
const pairs = (values?: Record<string, string>) =>
  Object.entries(values ?? {}).map(([key, value]) => ({ key, value }))
function dictionary(rows: Pair[]) {
  if (rows.some((p) => !p.key) || new Set(rows.map((p) => p.key)).size !== rows.length)
    throw Error('请填写不重复的字段名')
  return Object.fromEntries(rows.map((p) => [p.key, p.value]))
}
function path() {
  return (
    '/' +
    (props.table === 'sys_column' ? 'fields' : 'forms') +
    '/' +
    props.id +
    '/duplicate-rules/' +
    kind.value
  )
}
async function load(next: 'match' | 'merge') {
  busy.value = true
  kind.value = next
  error.value = ''
  open.value = false
  try {
    const d = await api<{ version: string; definition: Definition | null }>(path())
    definition.value = d.definition
    const def = d.definition ?? {}
    version.value = d.version
    groups.value = (def.groups ?? [{ mode: 'any', effect: 'warn', fields: {} }]).map((g) => ({
      ...g,
      fields: pairs(g.fields),
    }))
    fields.value = pairs(def.fields)
    relations.value = def.relations ?? []
    keep.value = def.keep ?? 'selected'
    mergeAction.value = def.merge_action
    archiveAction.value = def.archive_action
    open.value = true
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function save(method: 'PUT' | 'DELETE') {
  if (fieldView.value) return
  busy.value = true
  error.value = ''
  try {
    let definition: Definition | undefined
    if (method === 'PUT')
      definition =
        kind.value === 'match'
          ? { groups: groups.value.map((g) => ({ ...g, fields: dictionary(g.fields) })) }
          : {
              keep: keep.value,
              merge_action: mergeAction.value,
              archive_action: archiveAction.value,
              fields: dictionary(fields.value),
              relations: relations.value,
            }
    await api(path(), method, { version: version.value, definition })
    await load(kind.value)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section aria-label="查重与合并">
    <button type="button" :disabled="busy" @click="load('match')">查重规则</button>
    <button type="button" :disabled="busy" @click="load('merge')">合并规则</button>
    <template v-if="open && fieldView">
      <p>
        所属表单的{{
          kind === 'match' ? '查重' : '合并'
        }}规则（整表配置，只读）。请在所属表单「规则与参数」维护。
      </p>
      <p v-if="!definition">所属表单未配置此规则。</p>
      <ul v-else-if="kind === 'match'">
        <li v-for="(group, index) in definition.groups" :key="index">
          {{ group.mode === 'all' ? '全部匹配' : '任一匹配' }} ·
          {{ group.effect === 'block' ? '阻断' : '提醒' }}
          <ul>
            <li v-for="(mode, field) in group.fields" :key="field">
              {{ field }} · {{ normal[mode as keyof typeof normal] ?? mode }}
            </li>
          </ul>
        </li>
      </ul>
      <template v-else>
        <p>保留对象：{{ definition.keep === 'lowest_id' ? '较小 ID' : '用户选择' }}</p>
        <p v-if="definition.merge_action">合并动作 #{{ definition.merge_action }}</p>
        <p v-if="definition.archive_action">来源归档动作 #{{ definition.archive_action }}</p>
        <ul v-if="fields.length || relations.length">
          <li v-for="field in fields" :key="field.key">
            {{ field.key }} · {{ policies[field.value as keyof typeof policies] ?? field.value }}
          </li>
          <li v-for="relation in relations" :key="relation.table + '.' + relation.field">
            {{ relation.table }}.{{ relation.field }} ·
            {{
              relationPolicies[relation.policy as keyof typeof relationPolicies] ?? relation.policy
            }}
          </li>
        </ul>
      </template>
      <button type="button" @click="open = false">关闭</button>
    </template>
    <fieldset v-else-if="open" :disabled="busy">
      <legend>{{ kind === 'match' ? '查重' : '合并' }}规则 · 所属表单</legend>
      <template v-if="kind === 'match'">
        <fieldset v-for="(g, i) in groups" :key="i">
          <label>
            匹配方式
            <select v-model="g.mode">
              <option value="any">任一字段</option>
              <option value="all">全部字段</option>
            </select>
          </label>
          <label>
            命中后
            <select v-model="g.effect">
              <option value="warn">提醒</option>
              <option value="block">阻断</option>
            </select>
          </label>
          <div v-for="(f, k) in g.fields" :key="k">
            <input v-model.trim="f.key" aria-label="匹配字段名" />
            <select v-model="f.value" aria-label="归一化">
              <option v-for="(label, v) in normal" :key="v" :value="v">{{ label }}</option>
            </select>
            <button type="button" @click="g.fields.splice(k, 1)">移除字段</button>
          </div>
          <button type="button" @click="g.fields.push({ key: '', value: 'trim' })">
            添加匹配字段
          </button>
          <button type="button" @click="groups.splice(i, 1)">移除字段组</button>
        </fieldset>
        <button type="button" @click="groups.push({ mode: 'any', effect: 'warn', fields: [] })">
          添加字段组
        </button>
      </template>
      <template v-else>
        <label>
          保留对象
          <select v-model="keep">
            <option value="selected">用户选择</option>
            <option value="lowest_id">较小 ID</option>
          </select>
        </label>
        <label>
          合并动作 ID
          <input v-model.number="mergeAction" type="number" min="1" />
        </label>
        <label>
          来源归档动作 ID
          <input v-model.number="archiveAction" type="number" min="1" />
        </label>
        <div v-for="(f, i) in fields" :key="i">
          <input v-model.trim="f.key" aria-label="取舍字段名" />
          <select v-model="f.value" aria-label="取舍策略">
            <option v-for="(label, v) in policies" :key="v" :value="v">{{ label }}</option>
          </select>
          <button type="button" @click="fields.splice(i, 1)">移除字段</button>
        </div>
        <button type="button" @click="fields.push({ key: '', value: 'choose' })">
          添加取舍字段
        </button>
        <div v-for="(r, i) in relations" :key="i">
          <input v-model.trim="r.table" aria-label="引用表单名" />
          <input v-model.trim="r.field" aria-label="引用字段名" />
          <select v-model="r.policy" aria-label="关系处理">
            <option v-for="(label, value) in relationPolicies" :key="value" :value="value">
              {{ label }}
            </option>
          </select>
          <button type="button" @click="relations.splice(i, 1)">移除关系</button>
        </div>
        <button type="button" @click="relations.push({ table: '', field: '', policy: 'move' })">
          添加入向或子关系
        </button>
      </template>
      <button type="button" class="config-primary" @click="save('PUT')">保存草稿</button>
      <button v-if="version" type="button" @click="save('DELETE')">删除草稿</button>
      <button type="button" @click="open = false">关闭</button>
    </fieldset>
    <p v-if="error" role="alert">{{ error }}</p>
  </section>
</template>
