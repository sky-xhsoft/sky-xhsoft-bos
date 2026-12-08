<script setup lang="ts">
import { computed, ref } from 'vue'
import { api } from '../../api'

const props = defineProps<{ id: number }>()
const sources = [
  { key: '', label: '普通发布查询', target: '' },
  { key: 'grade.tables', label: '字段等级表', target: 'sys_table' },
  { key: 'grade.columns', label: '字段等级列', target: 'sys_column' },
  { key: 'workflow.phase_instances', label: '流程阶段实例', target: 'au_phase' },
]
type Settings = {
  key: string
  target_id: number
  parent_id: number
  version: string
  targets: Record<string, number>
  parents: { value: number; label: string }[]
}
const path = () => `/fields/${props.id}/reference-source`
const settings = ref<Settings>()
const target = computed(() => sources.find(({ key }) => key === settings.value?.key)?.target ?? '')
const dependent = computed(() => settings.value?.key === 'grade.columns')
const error = ref('')
const status = ref('')
const busy = ref(false)

async function load() {
  error.value = ''
  busy.value = true
  try {
    settings.value = await api<Settings>(path())
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

async function save() {
  if (!settings.value) return
  const { key, parent_id, version, targets } = settings.value
  error.value = ''
  status.value = ''
  busy.value = true
  try {
    await api(path(), 'PUT', {
      key,
      target_id: targets[target.value] ?? 0,
      parent_id: dependent.value ? parent_id : 0,
      version,
    })
    await load()
    status.value = '草稿已保存，发布后生效'
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section aria-label="引用">
    <button v-if="!settings" type="button" :disabled="busy" @click="load">引用</button>
    <fieldset v-else :disabled="busy">
      <legend>引用</legend>
      <label>
        候选来源
        <select v-model="settings.key">
          <option
            v-for="source in sources"
            :key="source.key"
            :value="source.key"
            :disabled="!!source.target && !settings.targets[source.target]"
          >
            {{ source.label }}
          </option>
        </select>
      </label>
      <p v-if="target">目标表 {{ target }}</p>
      <label v-if="dependent">
        父字段
        <select v-model="settings.parent_id">
          <option :value="0" disabled>请选择</option>
          <option v-for="parent in settings.parents" :key="parent.value" :value="parent.value">
            {{ parent.label }}
          </option>
        </select>
      </label>
      <button
        type="button"
        class="config-primary"
        :disabled="dependent && !settings.parent_id"
        @click="save"
      >
        保存草稿
      </button>
      <button type="button" @click="load">刷新</button>
    </fieldset>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="status" role="status">{{ status }}</p>
  </section>
</template>
