<script setup lang="ts">
import { confirmDiscard } from '../../components/common/discard'
import { computed, ref, watch } from 'vue'
import { api, type Field, type Model } from '../../api'
import FieldControl from '../../components/common/FieldControl.vue'
const props = defineProps<{
  modelValue: unknown
  table?: string
  disabled?: boolean
  label: string
}>()
const emit = defineEmits<{ 'update:modelValue': [value: unknown] }>()
const open = ref(false)
const fields = ref<Field[]>([])
const draft = ref<Record<string, unknown>>({})
const selected = ref('')
const error = ref('')
const baseline = ref('')
function close() {
  confirmDiscard(JSON.stringify(draft.value) !== baseline.value, () => {
    open.value = false
  })
}
const options = computed(() => fields.value.map((f) => ({ label: f.label, value: f.key })))
const chosen = computed(() => fields.value.filter((f) => Object.hasOwn(draft.value, f.key)))
const summary = computed(() => {
  if (!props.modelValue) return '未设置（全部符合）'
  try {
    const values = JSON.parse(String(props.modelValue)) as Record<string, unknown>
    return (
      Object.entries(values)
        .map(
          ([key, value]) =>
            `${fields.value.find((f) => f.key === key)?.label ?? key}：${typeof value === 'object' ? '已设置范围 / 引用' : String(value)}`,
        )
        .join('，') || '未设置（全部符合）'
    )
  } catch {
    return '条件格式无效，请重新设置'
  }
})
watch(
  () => props.table,
  async (table) => {
    fields.value = []
    if (!table) return
    try {
      fields.value = (await api<Model>(`/meta/${table}`)).fields.filter(
        (f) => f.physical && f.key !== 'version',
      )
    } catch (e) {
      error.value = (e as Error).message
    }
  },
  { immediate: true },
)
function edit() {
  error.value = ''
  try {
    draft.value = props.modelValue ? JSON.parse(String(props.modelValue)) : {}
  } catch {
    draft.value = {}
    error.value = '原条件无法解析，请重新设置'
  }
  baseline.value = JSON.stringify(draft.value)
  open.value = true
}
function add() {
  if (selected.value) draft.value = { ...draft.value, [selected.value]: '' }
}
function remove(key: string) {
  const next = { ...draft.value }
  delete next[key]
  draft.value = next
}
function save() {
  emit('update:modelValue', Object.keys(draft.value).length ? JSON.stringify(draft.value) : null)
  open.value = false
}
</script>
<template>
  <div class="rule-control">
    <span>{{ summary }}</span>
    <a-button :aria-label="'编辑' + label" :disabled="disabled || !table" @click="edit">
      设置条件
    </a-button>
    <a-modal
      :visible="open"
      :title="label"
      width="var(--density-dialog-medium)"
      :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
      :mask-closable="false"
      @cancel="close"
      @ok="save"
    >
      <a-alert v-if="error" type="error">{{ error }}</a-alert>
      <p>以下条件需同时满足。留空表示全部符合。</p>
      <a-space wrap>
        <a-select
          v-model="selected"
          aria-label="条件字段"
          :options="options"
          allow-search
          style="width: 220px"
        />
        <a-button @click="add">添加条件</a-button>
      </a-space>
      <div v-for="field in chosen" :key="field.key" class="condition-row">
        <label>{{ field.label }}</label>
        <FieldControl v-model="draft[field.key]" :field="field" :reference-record="draft" query />
        <a-button :aria-label="'移除' + field.label" @click="remove(field.key)">移除</a-button>
      </div>
    </a-modal>
  </div>
</template>
<style scoped>
.rule-control {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.rule-control > span {
  flex: 1;
  color: var(--color-text-2);
  min-width: 120px;
}
.condition-row {
  display: grid;
  grid-template-columns: 100px minmax(0, 1fr) 60px;
  gap: 10px;
  margin-top: 14px;
  align-items: center;
}
@media (max-width: 600px) {
  .condition-row {
    grid-template-columns: 1fr;
  }
}
</style>
