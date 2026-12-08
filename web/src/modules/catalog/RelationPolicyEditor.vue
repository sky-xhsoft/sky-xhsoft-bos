<script lang="ts">
import type { Scope } from './ScopeEditor.vue'

export interface AccessStep {
  direction: 'forward' | 'reverse'
  table: string
  field: string
  condition: Scope
}
export interface AccessRule {
  operations: string[]
  condition: Scope
  path?: AccessStep[]
}
export interface RelationPolicy {
  enabled: boolean
  rules?: AccessRule[]
}
</script>
<script setup lang="ts">
import { ref, watch } from 'vue'
import { api, type Field, type Model } from '../../api'
import ScopeEditor from './ScopeEditor.vue'

const policy = defineModel<RelationPolicy>({ required: true })
const props = defineProps<{ table: string; fields: Field[] }>()
const operations = {
  query: '查询',
  modify: '编辑',
  assign: '分配',
  claim: '领取',
  delegate: '转授',
  create: '新增',
  delete: '删除',
  void: '作废',
  submit: '提交',
  unsubmit: '反提交',
  batchSubmit: '批量提交',
}
const models = ref<Record<string, Field[]>>({})
const errors = ref<Record<string, string>>({})
const pending = new Set<string>()
async function load(table: string) {
  if (table === props.table || models.value[table] || pending.has(table)) return
  if (!/^[a-z_][a-z0-9_]*$/.test(table)) return
  pending.add(table)
  delete errors.value[table]
  try {
    const model = await api<Model>(`/meta/${table}`)
    models.value[table] = model.fields.filter((f) => f.physical)
  } catch (e) {
    errors.value[table] = (e as Error).message
  } finally {
    pending.delete(table)
  }
}
watch(
  () => policy.value.rules?.flatMap((rule) => rule.path?.map((step) => step.table) ?? []),
  (tables) => tables?.forEach((table) => void load(table)),
  { immediate: true },
)
function fieldsFor(table: string) {
  return table === props.table ? props.fields : (models.value[table] ?? [])
}
function enable(on: boolean) {
  policy.value = on ? { enabled: true, rules: [] } : { enabled: false }
}
function selectOperation(rule: AccessRule, operation: string, enabled: boolean) {
  rule.operations = enabled
    ? [...new Set([...rule.operations, operation])]
    : rule.operations.filter((item) => item !== operation)
}
function addRule() {
  policy.value.rules ??= []
  policy.value.rules.push({ operations: [], condition: { kind: 'false' }, path: [] })
}
function addStep(rule: AccessRule) {
  rule.path ??= []
  rule.path.push({ direction: 'forward', table: '', field: '', condition: { kind: 'true' } })
}
function updateStep(rule: AccessRule, index: number, change: Partial<AccessStep>) {
  const step = rule.path![index]!
  rule.path!.splice(index, rule.path!.length - index, {
    ...step,
    field: '',
    table: '',
    condition: { kind: 'true' },
    ...change,
  })
}
function parent(rule: AccessRule, index: number) {
  return index ? rule.path![index - 1]!.table : props.table
}
function forward(rule: AccessRule, index: number, key: string) {
  const field = fieldsFor(parent(rule, index)).find((f) => f.key === key)
  updateStep(rule, index, { field: key, table: field?.reference_name ?? '' })
}
</script>
<template>
  <section aria-label="按操作关系范围">
    <label>
      <input
        type="checkbox"
        :checked="policy.enabled"
        @change="enable(($event.target as HTMLInputElement).checked)"
      />
      启用按操作关系范围
    </label>
    <template v-if="policy.enabled">
      <p>
        仅所选操作可使用该规则。多条规则满足任一条即可，导出沿用查询范围。空规则列表拒绝所有操作。
      </p>
      <fieldset v-for="(rule, i) in policy.rules" :key="i">
        <legend>授权规则 {{ i + 1 }}</legend>
        <label v-for="(label, key) in operations" :key="key">
          <input
            type="checkbox"
            :value="key"
            :checked="rule.operations.includes(key)"
            @change="selectOperation(rule, key, ($event.target as HTMLInputElement).checked)"
          />
          {{ label }}
        </label>
        <p>主表生效条件 · {{ table }}</p>
        <ScopeEditor v-model="rule.condition" :fields="fields" />
        <fieldset v-for="(step, j) in rule.path" :key="j">
          <legend>关系 {{ j + 1 }} · {{ parent(rule, j) }}</legend>
          <select
            aria-label="关系方向"
            :value="step.direction"
            @change="
              updateStep(rule, j, {
                direction: ($event.target as HTMLSelectElement).value as AccessStep['direction'],
              })
            "
          >
            <option value="forward">沿当前表外键</option>
            <option value="reverse">沿引用当前表的外键</option>
          </select>
          <select
            v-if="step.direction === 'forward'"
            aria-label="当前表外键"
            :value="step.field"
            @change="forward(rule, j, ($event.target as HTMLSelectElement).value)"
          >
            <option value="">选择引用字段</option>
            <option
              v-for="f in fieldsFor(parent(rule, j)).filter((f) => f.reference_name)"
              :key="f.key"
              :value="f.key"
            >
              {{ f.label }} → {{ f.reference_name }}
            </option>
          </select>
          <template v-else>
            <label>
              关联表名
              <input
                :value="step.table"
                @change="
                  updateStep(rule, j, {
                    table: ($event.target as HTMLInputElement).value.trim().toLowerCase(),
                  })
                "
              />
            </label>
            <select v-model="step.field" aria-label="关联表外键">
              <option value="">选择引用字段</option>
              <option
                v-for="f in fieldsFor(step.table).filter(
                  (f) => f.reference_name === parent(rule, j),
                )"
                :key="f.key"
                :value="f.key"
              >
                {{ f.label }}
              </option>
            </select>
          </template>
          <p v-if="errors[step.table]" role="alert">
            {{ errors[step.table] }}
            <button type="button" @click="load(step.table)">重试</button>
          </p>
          <p>关联行生效条件 · {{ step.table }}</p>
          <ScopeEditor
            v-if="step.table && (models[step.table] || step.table === table)"
            v-model="step.condition"
            :fields="fieldsFor(step.table)"
          />
          <button type="button" @click="rule.path!.splice(j)">移除此步及后续路径</button>
        </fieldset>
        <button v-if="(rule.path?.length ?? 0) < 6" type="button" @click="addStep(rule)">
          添加关系
        </button>
        <button type="button" @click="policy.rules!.splice(i, 1)">删除规则</button>
      </fieldset>
      <button v-if="(policy.rules?.length ?? 0) < 32" type="button" @click="addRule">
        添加授权规则
      </button>
    </template>
  </section>
</template>
<style scoped>
fieldset {
  min-width: 0;
  margin: 8px 0;
  border: 1px solid var(--color-border-2);
}
label,
button,
select {
  margin: 3px;
}
</style>
