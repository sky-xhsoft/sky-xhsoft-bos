<script lang="ts">
export interface Scope {
  kind: string
  terms?: Scope[]
  field?: string
  op?: string
  values?: (string | number | boolean)[]
  context?: string
}
</script>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, type Field, type Row } from '../../api'
import FieldControl from '../../components/common/FieldControl.vue'
import { isCancelled, useLatestRequest } from '../../composables/useLatestRequest'
import type { Choice } from '../../components/common/selectionControl'
const scope = defineModel<Scope>({ required: true })
const props = defineProps<{
  fields: Field[]
  depth?: number
  disabled?: boolean
  popupContainer?: string
}>()
const selectedField = computed(() => props.fields.find((field) => field.key === scope.value.field))
const numericField = computed(() => selectedField.value?.type === 'number')
const multipleValues = computed(() => ['in', 'notIn'].includes(scope.value.op ?? ''))
function changeField(key: string) {
  scope.value = { kind: 'predicate', field: key, op: 'eq', values: [''] }
}
const choices = ref<Choice[]>([])
const choiceError = ref('')
const reads = useLatestRequest()
watch(
  selectedField,
  async (field) => {
    const signal = reads.start()
    choices.value = []
    choiceError.value = ''
    if (!field) return
    if (field.profile_choices?.length || field.source_choices?.length) {
      choices.value = field.profile_choices ?? field.source_choices ?? []
      return
    }
    if (!field.option_group && (field.type === 'boolean' || field.display_type === 'check')) {
      choices.value =
        field.display_type === 'check'
          ? [
              { label: '是', value: 'Y' },
              { label: '否', value: 'N' },
            ]
          : [
              { label: '是', value: 'true' },
              { label: '否', value: 'false' },
            ]
      return
    }
    if (!field.option_group) return
    try {
      const rows: Row[] = []
      for (let page = 1; ; page++) {
        const data = await api<{ rows: Row[]; total: number }>(
          `/data/sys_limitvalue?filter=${encodeURIComponent(JSON.stringify({ sys_limitvalue_group_id: field.option_group }))}&page_size=100${page === 1 ? '' : `&page=${page}`}`,
          'GET',
          undefined,
          { signal },
        )
        if (signal.aborted) return
        rows.push(...data.rows)
        if (rows.length >= data.total || !data.rows.length || !data.total) break
      }
      choices.value = rows.map((row) => ({
        label: String(row.description) + (row.isactive === 'N' ? '（已停用）' : ''),
        value: String(row.value),
        disabled: row.isactive === 'N',
      }))
    } catch (e) {
      if (!signal.aborted && !isCancelled(e)) choiceError.value = (e as Error).message
    }
  },
  { immediate: true },
)
function referenceChange(index: number, value: unknown) {
  const values = [...(scope.value.values ?? [])]
  values[index] = (value ?? '') as string | number
  scope.value.values = values
}
const optionSelection = computed<string | string[]>({
  get: () =>
    multipleValues.value
      ? (scope.value.values ?? []).map(String)
      : String(scope.value.values?.[0] ?? ''),
  set: (value) => {
    scope.value.values = Array.isArray(value) ? value : [value]
  },
})
function kind(value: string) {
  scope.value =
    value === 'predicate'
      ? { kind: value, field: props.fields[0]?.key ?? '', op: 'eq', values: [''] }
      : value === 'and' || value === 'or' || value === 'not'
        ? { kind: value, terms: [{ kind: 'true' }] }
        : { kind: value }
}
function constant(event: Event) {
  const value = (event.target as HTMLInputElement).value
  scope.value.values =
    scope.value.op === 'in' || scope.value.op === 'notIn'
      ? value.split(',').map((x) => x.trim())
      : [value]
}
function source(value: string) {
  if (value) {
    scope.value.context = value
    if (value === 'orgAndDescendants') {
      scope.value.op = scope.value.op === 'ne' || scope.value.op === 'notIn' ? 'notIn' : 'in'
    }
    delete scope.value.values
  } else {
    delete scope.value.context
    scope.value.values = ['']
  }
}
function operator(value: string) {
  scope.value.op = value
  if (!multipleValues.value && scope.value.values)
    scope.value.values = scope.value.values.slice(0, 1)
  if (value === 'isNull' || value === 'notNull') {
    delete scope.value.context
    delete scope.value.values
  } else if (!scope.value.context && !scope.value.values) scope.value.values = ['']
}
</script>
<template>
  <div class="b-scope">
    <select
      aria-label="条件组合"
      :disabled="disabled"
      :value="scope.kind"
      @change="kind(($event.target as HTMLSelectElement).value)"
    >
      <option value="true">不限</option>
      <option value="false">不允许任何记录</option>
      <option value="predicate">字段条件</option>
      <option value="and">满足全部条件</option>
      <option value="or">满足任一条件</option>
      <option value="not">排除以下条件</option>
    </select>
    <template v-if="scope.kind === 'predicate'">
      <select
        :value="scope.field"
        aria-label="范围字段"
        :disabled="disabled"
        @change="changeField(($event.target as HTMLSelectElement).value)"
      >
        <option v-for="field in fields" :key="field.key" :value="field.key">
          {{ field.label }}
        </option>
      </select>
      <select
        :value="scope.op"
        aria-label="比较方式"
        :disabled="disabled"
        @change="operator(($event.target as HTMLSelectElement).value)"
      >
        <template v-if="scope.context !== 'orgAndDescendants'">
          <option value="eq">等于</option>
          <option value="ne">不等于</option>
          <option value="gt">大于</option>
          <option value="gte">大于等于</option>
          <option value="lt">小于</option>
          <option value="lte">小于等于</option>
        </template>
        <option value="in">包含在</option>
        <option value="notIn">不包含在</option>
        <template v-if="scope.context !== 'orgAndDescendants'">
          <option value="contains">文字包含</option>
          <option value="isNull">为空</option>
          <option value="notNull">非空</option>
        </template>
      </select>
      <select
        v-if="!['isNull', 'notNull'].includes(scope.op ?? '')"
        :value="scope.context ?? ''"
        aria-label="取值来源"
        :disabled="disabled"
        @change="source(($event.target as HTMLSelectElement).value)"
      >
        <option value="">固定值</option>
        <option value="userId">当前用户</option>
        <option value="clientId">当前客户</option>
        <option value="orgId">当前组织</option>
        <option v-if="numericField" value="orgAndDescendants">当前组织及下级</option>
      </select>
      <select
        v-if="
          !scope.context &&
          (selectedField?.option_group ||
            selectedField?.profile_choices?.length ||
            selectedField?.source_choices?.length ||
            choices.length) &&
          !['isNull', 'notNull'].includes(scope.op ?? '')
        "
        v-model="optionSelection"
        aria-label="条件值"
        :disabled="disabled"
        :multiple="multipleValues"
      >
        <option v-if="!multipleValues" value="">请选择</option>
        <option
          v-for="choice in choices"
          :key="String(choice.value)"
          :value="String(choice.value)"
          :disabled="choice.disabled"
        >
          {{ choice.label }}（{{ choice.value }}）
        </option>
      </select>
      <template
        v-else-if="
          !scope.context &&
          selectedField?.reference &&
          !['isNull', 'notNull'].includes(scope.op ?? '')
        "
      >
        <template v-for="(value, i) in scope.values?.length ? scope.values : ['']" :key="i">
          <FieldControl
            :field="{ ...selectedField, multiple: false }"
            :model-value="value"
            :disabled="disabled"
            :popup-container="popupContainer"
            @update:model-value="referenceChange(i, $event)"
          />
          <a-button
            v-if="multipleValues && scope.values?.length"
            :disabled="disabled"
            @click="scope.values.splice(i, 1)"
          >
            删除条件值
          </a-button>
        </template>
        <a-button
          v-if="multipleValues"
          :disabled="disabled"
          @click="(scope.values ??= []).push('')"
        >
          添加条件值
        </a-button>
      </template>
      <input
        v-else-if="!scope.context && !['isNull', 'notNull'].includes(scope.op ?? '')"
        aria-label="条件值"
        :disabled="disabled"
        :type="
          multipleValues
            ? 'text'
            : selectedField?.type === 'number'
              ? 'number'
              : selectedField?.type === 'date'
                ? 'date'
                : 'text'
        "
        :value="scope.values?.join(',')"
        :placeholder="multipleValues ? '多个值用英文逗号分隔' : '请输入条件值'"
        @input="constant"
      />
      <small v-if="choiceError" class="field-error" role="alert">{{ choiceError }}</small>
    </template>
    <template v-for="(_, i) in scope.terms" :key="i">
      <ScopeEditor
        v-model="scope.terms![i]!"
        :fields="fields"
        :depth="(depth ?? 0) + 1"
        :disabled="disabled"
        :popup-container="popupContainer"
      />
      <a-button
        v-if="scope.kind !== 'not' && scope.terms!.length > 1"
        :disabled="disabled"
        @click="scope.terms!.splice(i, 1)"
      >
        删除条件
      </a-button>
    </template>
    <a-button
      v-if="['and', 'or'].includes(scope.kind) && (depth ?? 0) < 8"
      :disabled="disabled"
      @click="
        scope.terms!.push({
          kind: 'predicate',
          field: fields[0]?.key ?? '',
          op: 'eq',
          values: [''],
        })
      "
    >
      添加条件
    </a-button>
  </div>
</template>
<style scoped>
.b-scope {
  padding: 10px;
  margin: 8px 0;
  border: 1px solid var(--color-border-2);
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.b-scope > .b-scope {
  flex-basis: 100%;
}
select,
input {
  min-width: 110px;
  max-width: 100%;
  border: 1px solid var(--color-border-3);
  padding: 7px;
  background: var(--color-bg-2);
  color: var(--color-text-1);
}
</style>
