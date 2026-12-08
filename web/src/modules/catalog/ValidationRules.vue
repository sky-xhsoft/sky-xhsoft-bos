<script setup lang="ts">
import { computed, ref } from 'vue'
import { api } from '../../api'
import { assertions, newRule } from './validationRules'
import type { Assertion, Draft, RuleState } from './validationRules'

const props = defineProps<{ table: string; id: number }>()
const fieldView = computed(() => props.table === 'sys_column')
const endpoint = computed(
  () => `/${props.table === 'sys_column' ? 'fields' : 'forms'}/${props.id}/validation-rules`,
)
const state = ref<RuleState>()
const edit = ref<Draft>()
const kind = ref<Assertion>('required')
const selectedKind = computed(() => edit.value?.rule.assertion ?? 'unique')
const quota = computed(() => ['sum_limit', 'count_limit'].includes(selectedKind.value))
const pending = ref(false)
const error = ref('')
const removing = ref(false)

async function load() {
  state.value = await api<RuleState>(endpoint.value)
}
async function open() {
  pending.value = true
  error.value = ''
  try {
    await load()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    pending.value = false
  }
}
function begin(draft?: Draft) {
  if (!state.value || fieldView.value) return
  edit.value = draft
    ? (JSON.parse(JSON.stringify(draft)) as Draft)
    : newRule(kind.value, state.value.field)
  removing.value = false
  error.value = ''
}
async function save(method: 'PUT' | 'DELETE') {
  if (!edit.value || pending.value || fieldView.value) return
  pending.value = true
  error.value = ''
  try {
    await api(endpoint.value, method, edit.value)
    edit.value = undefined
    await load()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    pending.value = false
  }
}
function path(index: number, value: string) {
  const r = edit.value!.rule
  const next = [...(r.reference_path ?? [])]
  next[index] = value
  r.reference_path = next.some(Boolean) ? next : []
}
</script>
<template>
  <section class="validation-rules" aria-label="校验规则">
    <button v-if="!state" type="button" :disabled="pending" @click="open">校验规则</button>
    <template v-else>
      <h3>校验规则</h3>
      <p>
        {{
          fieldView
            ? '这里只读展示以当前字段为错误定位字段的规则；整张表的规则在所属表单「规则与参数」维护。'
            : '草稿随表单发布生效。'
        }}
      </p>
      <ul v-if="state.rules.length">
        <li v-for="item in state.rules" :key="item.source + item.id">
          <span v-if="fieldView">
            {{ item.rule.code }} · {{ assertions[item.rule.assertion ?? 'unique'] }}
          </span>
          <button v-else type="button" :disabled="pending || !!edit" @click="begin(item)">
            {{ item.rule.code }} · {{ assertions[item.rule.assertion ?? 'unique'] }}
          </button>
          {{ item.rule.message }}
          <details v-if="fieldView">
            <summary>查看规则定义</summary>
            <pre>{{ JSON.stringify(item.rule, null, 2) }}</pre>
          </details>
        </li>
      </ul>
      <p v-if="fieldView && !state.rules.length">没有以当前字段为错误定位字段的规则。</p>
      <button v-if="fieldView" type="button" :disabled="pending" @click="open">刷新</button>
      <div v-else-if="!edit">
        <label>
          规则类型
          <select v-model="kind">
            <option v-for="(label, k) in assertions" :key="k" :value="k">{{ label }}</option>
          </select>
        </label>
        <button type="button" :disabled="pending" @click="begin()">新增规则</button>
        <button type="button" :disabled="pending" @click="open">刷新</button>
      </div>
      <fieldset v-else :disabled="pending">
        <legend>{{ assertions[selectedKind] }}</legend>
        <label>
          规则编码
          <input v-model.trim="edit.rule.code" maxlength="63" />
        </label>
        <label v-if="edit.source === 'sys_validation_rule'">
          事件
          <select v-model="edit.rule.event">
            <option value="save">保存、动作及提交</option>
            <option value="action">动作</option>
            <option value="submit">提交</option>
          </select>
        </label>
        <template v-if="selectedKind === 'date_order'">
          <label v-for="(label, i) in ['开始日期', '结束日期']" :key="label">
            {{ label }}
            <select v-model="edit.rule.fields[i]">
              <option v-for="k in state.fields" :key="k">{{ k }}</option>
            </select>
          </label>
        </template>
        <label v-else-if="selectedKind !== 'count_limit'">
          断言字段
          <select
            v-if="['required', 'exactly_one', 'unique'].includes(selectedKind)"
            v-model="edit.rule.fields"
            multiple
          >
            <option v-for="k in state.fields" :key="k">{{ k }}</option>
          </select>
          <select v-else v-model="edit.rule.fields[0]">
            <option v-for="k in state.fields" :key="k">{{ k }}</option>
          </select>
        </label>
        <label v-if="quota || selectedKind === 'unique'">
          分区键
          <select v-model="edit.rule.partition_keys" multiple>
            <option v-for="k in state.fields" :key="k">{{ k }}</option>
          </select>
        </label>
        <template v-if="selectedKind === 'reference_equal' || quota">
          <label>
            引用路径起点
            <select
              :value="edit.rule.reference_path?.[0] ?? ''"
              @change="path(0, ($event.target as HTMLSelectElement).value)"
            >
              <option value="">选择本表外键</option>
              <option v-for="k in state.fields" :key="k">{{ k }}</option>
            </select>
          </label>
          <label>
            目标字段
            <input
              :value="edit.rule.reference_path?.[1]"
              @input="path(1, ($event.target as HTMLInputElement).value.trim())"
            />
          </label>
        </template>
        <template v-if="selectedKind === 'range'">
          <label>
            下限
            <input
              :value="edit.rule.options.min"
              type="number"
              step="any"
              @input="edit.rule.options.min = ($event.target as HTMLInputElement).value"
            />
          </label>
          <label>
            <input v-model="edit.rule.options.exclusive_min" type="checkbox" />
            不含下限
          </label>
        </template>
        <label v-if="quota || selectedKind === 'range'">
          {{ quota ? '固定上限（与引用路径二选一）' : '上限' }}
          <input
            :value="edit.rule.options.max"
            type="number"
            step="any"
            @input="edit.rule.options.max = ($event.target as HTMLInputElement).value"
          />
        </label>
        <label v-if="selectedKind === 'range'">
          <input v-model="edit.rule.options.exclusive_max" type="checkbox" />
          不含上限
        </label>
        <label v-if="selectedKind === 'attachment_type'">
          允许的 MIME 类型（逗号分隔）
          <input
            :value="edit.rule.options.mime_types?.join(', ')"
            placeholder="application/pdf"
            @change="
              edit.rule.options.mime_types = ($event.target as HTMLInputElement).value
                .split(',')
                .map((s) => s.trim())
                .filter(Boolean)
            "
          />
        </label>
        <h4>有效条件（全部满足）</h4>
        <div v-for="(c, i) in edit.rule.condition" :key="i">
          <select v-model="c.field" aria-label="条件字段">
            <option v-for="k in state.fields" :key="k">{{ k }}</option>
          </select>
          <select v-model="c.op" aria-label="比较方式" @change="delete c.value">
            <option value="eq">等于</option>
            <option value="ne">不等于</option>
            <option value="empty">为空</option>
            <option value="present">非空</option>
          </select>
          <input v-if="c.op === 'eq' || c.op === 'ne'" v-model="c.value" aria-label="比较值" />
          <button type="button" @click="edit.rule.condition.splice(i, 1)">移除条件</button>
        </div>
        <button
          type="button"
          @click="edit.rule.condition.push({ field: state.field || '', op: 'eq' })"
        >
          添加条件
        </button>
        <label>
          错误字段
          <select v-model="edit.rule.error_field" :disabled="!!state.field">
            <option v-for="k in state.fields" :key="k">{{ k }}</option>
          </select>
        </label>
        <label>
          错误文案
          <input v-model="edit.rule.message" maxlength="300" />
        </label>
        <button type="button" class="config-primary" @click="save('PUT')">保存草稿</button>
        <button type="button" @click="edit = undefined">取消</button>
        <button v-if="edit.id && !removing" type="button" @click="removing = true">删除规则</button>
        <button v-if="removing" type="button" @click="save('DELETE')">确认删除草稿规则</button>
      </fieldset>
    </template>
    <p v-if="error" role="alert">{{ error }}</p>
  </section>
</template>
<style scoped>
pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
